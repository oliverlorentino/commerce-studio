package agent

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/oliverlorentino/commerce-studio/internal/agentloop"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

type Call = agentloop.Call
type Turn = agentloop.Turn
type Input = agentloop.Input

type SearchHit = domain.SearchHit
type Searcher interface {
	Search(context.Context, string) ([]SearchHit, error)
}

type Model interface {
	agentloop.Model
	Searcher
}

var (
	ErrLimit      = agentloop.ErrLimit
	ErrPermission = errors.New("provider access denied")
	ErrBalance    = errors.New("provider balance exhausted")
	ErrNoSources  = errors.New("no verifiable search sources")
	ErrQuota      = errors.New("provider rate or quota limit")
)

func Run(ctx context.Context, model Model, p domain.Product, question, stage, mode string) (domain.Message, error) {
	return Execute(ctx, model, p, domain.Request{Question: question, Stage: stage, Mode: mode}, Background{}, func(string, []string) error { return nil })
}

type Progress func(string, []string) error

func Execute(ctx context.Context, model Model, p domain.Product, r domain.Request, background Background, progress Progress) (domain.Message, error) {
	question, mode := r.Question, r.Mode
	msg := domain.Message{Question: question}
	if len(question) > 8000 || strings.TrimSpace(question) == "" {
		return msg, domain.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return msg, err
	}
	c := Change{Product: p}
	// These shortcuts execute the same deterministic tools without a provider.
	if mode == "budget" {
		return c.BudgetDraft(question)
	}
	if mode == "profit" || mode == "quotes" {
		name := "calculate_profit"
		if mode == "quotes" {
			name = "compare_quotes"
		}
		msg.Answer, _ = c.Execute(name, "{}")
		msg.Steps = c.Steps
		return msg, nil
	}
	if r.WebBudget() < 0 || r.WebBudget() > domain.DefaultSearchLimit {
		return msg, domain.ErrInvalid
	}
	s := sessionState{Change: c, message: msg, brief: workingBrief(p, background.Recent), search: model, limit: r.WebBudget(), queries: map[string]bool{}}
	if mode == "compare" {
		saved := background.Research
		if saved == nil || len(saved.Hits) == 0 || len(saved.Hits) > 18 {
			return msg, domain.ErrInvalid
		}
		s.brief = saved.Brief
		for _, hit := range saved.Hits {
			s.AddSource(hit.URL)
		}
		if len(s.Sources) != len(saved.Hits) {
			return msg, domain.ErrInvalid
		}
		s.hits = saved.Hits
		s.Steps = append(s.Steps, fmt.Sprintf("复用 %d 个已保存来源 · 未重新联网", len(s.hits)))
	}
	prompt, err := promptFor(p, background, r, s.brief)
	if err != nil {
		return msg, err
	}
	session := agentloop.Session{
		Model: model, Instructions: instructions, Tools: s.tools(mode == "compare", background.Reports),
		Limits:  agentloop.Limits{Rounds: 12, Calls: 20, HistoryBytes: 150000},
		Observe: func(e agentloop.Event) error { return s.observe(progress, e) },
	}
	answer, err := session.Run(ctx, prompt)
	return s.finish(r, background.Research, answer, err)
}

func (s *sessionState) tools(review bool, reports []ReportSnapshot) []agentloop.Tool {
	tools := []agentloop.Tool{s.reportTool()}
	if !review {
		tools = append(tools, s.bind()...)
		if len(reports) > 0 {
			tools = append(tools, readReportTool(reports))
		}
		tools = append(tools, s.requirementTool(false), s.requirementTool(true))
		if s.limit > 0 {
			tools = append(tools, s.searchTool())
		}
	}

	return tools
}

func (s *sessionState) observe(progress Progress, e agentloop.Event) error {
	if e.Rejected && e.Tool == reportToolName {
		s.reportRejected = true
	}
	if e.Step != "" {
		s.Steps = append(s.Steps, e.Step)
	}
	if progress == nil {
		return nil
	}
	if e.Tool == "web_search" && e.Step == "" {
		return progress(fmt.Sprintf("正在检索 · 第 %d 次，上限 %d 次", len(s.queries)+1, s.limit), s.Steps)
	}
	if e.Tool != "" && e.Step == "" {
		return nil
	}
	return progress(fmt.Sprintf("正在分析 · 第 %d 轮", e.Round), s.Steps)
}

func (s *sessionState) finish(r domain.Request, saved *domain.ResearchInput, answer string, err error) (domain.Message, error) {
	s.message.Steps = s.Steps
	if s.reportRejected && len(s.hits) > 0 && len(s.message.Options) == 0 && (err == nil || errors.Is(err, ErrLimit) || errors.Is(err, agentloop.ErrProtocol)) {
		// Never publish a failed comparison as a report or commit its drafts.
		question := r.Question
		if r.Mode == "compare" {
			question = saved.Question
		}
		s.message.Research = &domain.ResearchInput{Version: 1, Brief: s.brief, Question: question, Hits: s.hits}
		s.message.Sources = s.Sources
		return s.message, ErrComparison
	}
	if err != nil {
		return s.message, err
	}
	s.message.Answer = answer
	for _, e := range s.Draft.Evidence {
		if !slices.Contains(s.message.Sources, e.Source) {
			s.message.Sources = append(s.message.Sources, e.Source)
		}
	}
	// A free-form answer may legitimately end a search. Keep the observations
	// for reanalysis without promoting that answer to a validated report.
	if len(s.hits) > 0 && len(s.message.Sources) == 0 && r.Mode != "compare" {
		s.message.Retrieved = s.Sources
		s.message.Research = &domain.ResearchInput{Version: 1, Brief: s.brief, Question: r.Question, Hits: s.hits}
	}
	if s.hasEdits() || s.Draft.Brief != nil {
		s.message.Draft = &s.Draft
		s.message.Decision = string(domain.Pending)
	}
	return s.message, nil
}

//go:embed instructions.md
var instructions string

// Only local state is mutated by tools. Replaying the same operation receipts
// reconstructs it without external calls or writes to the user's product.
type sessionState struct {
	Change
	message        domain.Message
	brief          domain.Brief
	search         Searcher
	limit          int
	hits           []SearchHit
	queries        map[string]bool
	reportRejected bool
}

func (s *sessionState) hasEdits() bool {
	return len(s.Draft.Evidence)+len(s.Draft.Plans) > 0 || s.Draft.Design != nil
}

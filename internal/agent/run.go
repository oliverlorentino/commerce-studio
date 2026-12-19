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
	ErrMissingPlan = errors.New("尚未收到商品方案草稿。请用 propose_plan 提交至少一个规格方案，缺少关键输入时用 ask_user 提问。")
	ErrLimit       = agentloop.ErrLimit
	ErrPermission  = errors.New("provider access denied")
	ErrBalance     = errors.New("provider balance exhausted")
	ErrNoSources   = errors.New("no verifiable search sources")
	ErrQuota       = errors.New("provider rate or quota limit")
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
	c := Change{Product: p, requireSpec: mode == "plan"}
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
		Model: model, Instructions: instructions, Tools: s.tools(mode, background.Reports),
		Limits:  agentloop.Limits{Rounds: 12, Calls: 20, HistoryBytes: 150000},
		Observe: func(e agentloop.Event) error { return s.observe(progress, e) },
	}
	if mode == "cad" {
		if p.Choice < 0 || p.Choice >= len(p.Plans) {
			return msg, domain.ErrInvalid
		}
		session.Instructions += "\n" + cadInstructions
		session.CheckAnswer = func() error { return ErrMissingCAD }
	} else if mode == "plan" {
		session.Instructions += "\n" + planInstructions
		session.CheckAnswer = func() error {
			if len(s.Draft.Plans) == 0 {
				return ErrMissingPlan
			}
			return nil
		}
	}
	if mode == "compare" {
		session.Instructions += "\n用户选择重新分析已保存的调研资料并生成待确认的结构化报告。有可引用的资料时请调用 submit_research_report。"
	}
	if session.CheckAnswer == nil {
		session.CheckAnswer = func() error {
			if (s.reportRejected || mode == "compare" && slices.ContainsFunc(s.hits, func(h SearchHit) bool { return len([]rune(h.Title)) >= 6 || len([]rune(h.Excerpt)) >= 6 })) && len(s.hits) > 0 {
				s.repairReport = true
				return errRepairReport
			}
			return nil
		}
	}
	answer, err := session.Run(ctx, prompt)
	return s.finish(r, background.Research, answer, err)
}

func (s *sessionState) tools(mode string, reports []ReportSnapshot) []agentloop.Tool {
	if mode == "compare" {
		return []agentloop.Tool{s.reportTool()}
	}
	var tools []agentloop.Tool
	if mode == "cad" {
		tools = []agentloop.Tool{s.cadTool(), s.questionTool()}
	} else if mode == "plan" {
		tools = s.planTools()
	} else {
		tools = append(s.bind(), s.reportTool(), s.requirementTool(false), s.requirementTool(true))
	}
	if len(reports) > 0 {
		tools = append(tools, readReportTool(reports))
	}
	if s.limit > 0 {
		tools = append(tools, s.searchTool())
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
	if (s.reportRejected || s.repairReport) && len(s.hits) > 0 && len(s.message.Options) == 0 && (err == nil || errors.Is(err, errRepairReport) || errors.Is(err, ErrLimit) || errors.Is(err, agentloop.ErrProtocol)) {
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
	// Sources attached to evidence drafts and standalone comparisons both
	// require explicit publication. Raw observations are never reports.
	s.Draft.Report = len(s.message.Sources) > 0
	if s.hasEdits() || s.Draft.Brief != nil || s.Draft.Report {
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
	repairReport   bool
}

func (s *sessionState) hasEdits() bool {
	return len(s.Draft.Evidence)+len(s.Draft.Plans) > 0 || s.Draft.Design != nil
}

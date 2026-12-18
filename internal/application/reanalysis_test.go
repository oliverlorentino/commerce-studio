package application_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/oliverlorentino/commerce-studio/internal/agent"
	"github.com/oliverlorentino/commerce-studio/internal/application"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

type comparisonOnly struct {
	agent.Model // Any attempt to use another capability fails the test.
	prompts     chan string
}

func (c comparisonOnly) Compare(_ context.Context, prompt string) (agent.Comparison, error) {
	c.prompts <- prompt
	return agent.Comparison{Recommendation: "验证钥匙扣\n", Options: []agent.Option{
		{Name: "钥匙扣", Finding: "可以刻字", Source: 1, Evidence: "custom keychain"},
		{Name: "挂件", Finding: "需核对", Source: 0},
	}}, nil
}
func TestReanalyzeStoredSources(t *testing.T) {
	db, s, p := setup(t)
	ctx := t.Context()
	parent := domain.Task{Project: p.ID, Request: domain.Request{ID: application.NewID(), Mode: "explore", Stage: "市场调研", Question: "原问题", Revision: p.Revision, Provider: "deepseek"}, State: domain.Running}
	if _, err := db.BeginTask(ctx, parent); err != nil {
		t.Fatal(err)
	}
	hit := agent.SearchHit{URL: "https://example.org/1", Excerpt: "custom keychain"}
	msg := domain.Message{Question: parent.Question, Sources: []string{hit.URL}, Research: &domain.ResearchInput{Hits: []domain.SearchHit{hit}, Question: parent.Question}}
	parent = application.Complete(ctx, parent, msg, agent.ErrComparison)
	if err := db.Transition(ctx, parent, domain.Running, nil); err != nil {
		t.Fatal(err)
	}
	saved, err := s.Get(ctx, p.ID, parent.ID)
	if err != nil || saved.Result.Research == nil || saved.State != domain.Failed {
		t.Fatal(err, saved)
	}
	wire, _ := json.Marshal(saved)
	if strings.Contains(string(wire), hit.Excerpt) {
		t.Fatal("raw checkpoint leaked")
	}
	if reports, err := s.Reports(ctx, p.ID, 0); err != nil || len(reports) > 0 {
		t.Fatal("invalid report published")
	}
	retry := domain.Request{Mode: "compare", Question: "重新分析", Provider: "deepseek", Stage: parent.Stage, ReviewOf: parent.ID, ID: application.NewID(), Revision: p.Revision}
	model := comparisonOnly{prompts: make(chan string, 2)}
	wrong := retry
	wrong.Provider = "openai"
	if _, err := s.Start(ctx, p.ID, wrong, model); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("cross-provider access", err)
	}
	wrong = retry
	wrong.SearchLimit = 1
	if _, err := s.Start(ctx, p.ID, wrong, model); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("accepted search budget", err)
	}
	if _, err := s.Start(ctx, p.ID, retry, model); err != nil {
		t.Fatal(err)
	}
	result := waitTask(t, s, p.ID, retry.ID, domain.Done)
	if result.ReviewOf != parent.ID || len(result.Result.Options) != 2 || result.Result.Sources[0] != hit.URL {
		t.Fatal(result)
	}
	if _, err := s.Start(ctx, p.ID, retry, model); err != nil {
		t.Fatal(err)
	}
	if len(model.prompts) != 1 {
		t.Fatal("expected one model call")
	}
	prompt := <-model.prompts
	if !strings.Contains(prompt, hit.Excerpt) || !strings.Contains(prompt, parent.Question) || !strings.Contains(prompt, `"ID":1`) {
		t.Fatal(prompt)
	}
}

func TestRejectedCheckpointHasSafeAlternatives(t *testing.T) {
	db, s, p := setup(t)
	ctx := t.Context()
	b := domain.Brief{Market: "美国", Direction: domain.Direction{Item: "宠物纪念品"}}
	req := domain.Request{ID: application.NewID(), Mode: "explore", Provider: "deepseek", Question: "调研", Stage: "市场调研", Revision: p.Revision}
	report := domain.Task{Project: p.ID, Request: req, State: domain.Running}
	if _, err := db.BeginTask(ctx, report); err != nil {
		t.Fatal(err)
	}
	report.State = domain.Done
	report.Result = domain.Message{Answer: "旧资料", Options: []string{"骨灰吊坠", "刻字纪念石"}, Sources: []string{"https://example.org/stone"}, Intake: &b}
	if err := db.Transition(ctx, report, domain.Running, nil); err != nil {
		t.Fatal(err)
	}
	req.ID = application.NewID()
	parent := domain.Task{Project: p.ID, Request: req, State: domain.Running}
	if _, err := db.BeginTask(ctx, parent); err != nil {
		t.Fatal(err)
	}
	b.Constraints = "排除骨灰类纪念品"
	hit := domain.SearchHit{Title: "Pet urn necklace", URL: "https://example.org/urn"}
	parent.State = domain.Failed
	parent.Result = domain.Message{Sources: []string{hit.URL}, Research: &domain.ResearchInput{Brief: b, Hits: []domain.SearchHit{hit}}}
	if err := db.Transition(ctx, parent, domain.Running, nil); err != nil {
		t.Fatal(err)
	}
	rows, err := s.History(ctx, p.ID, 0)
	if err != nil || len(rows) != 2 {
		t.Fatal(err)
	}
	current, err := s.Get(ctx, p.ID, parent.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []domain.Task{current, rows[0]} {
		if !row.Result.NoMatches || len(row.Result.Sources) != 0 || row.Previous == nil || row.Previous.ID != report.ID || len(row.Previous.Options) != 1 || row.Previous.Options[0] != "刻字纪念石" {
			t.Fatal(row)
		}
	}
	raw, err := db.Task(ctx, p.ID, parent.ID)
	if err != nil || len(raw.Result.Research.Hits) != 1 {
		t.Fatal("changed original checkpoint")
	}
	req.ID, req.Mode, req.ReviewOf = application.NewID(), "compare", parent.ID
	if _, err := s.Start(ctx, p.ID, req, nil); !errors.Is(err, domain.ErrTransition) {
		t.Fatal("unsafe reanalysis", err)
	}
}

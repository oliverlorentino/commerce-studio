package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/oliverlorentino/commerce-studio/internal/agent"
	"github.com/oliverlorentino/commerce-studio/internal/application"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

type intakeModel struct {
	reply  agent.Interpretation
	prompt chan string
}

func (m intakeModel) Interpret(_ context.Context, prompt string) (agent.Interpretation, error) {
	m.prompt <- prompt
	return m.reply, nil
}
func (m intakeModel) Next(_ context.Context, in agent.Input) (agent.Turn, error) {
	if in.Required {
		return agent.Turn{}, errors.New("unexpected search")
	}
	return agent.Turn{Text: "普通回答"}, nil
}

func TestRevisingProjectBrief(t *testing.T) {
	db, s, p := setup(t)
	ctx := t.Context()
	unrelated := startBudget(t, s, p)
	run := func(provider, question string, reply agent.Interpretation, state domain.State) (domain.Task, string) {
		t.Helper()
		req := domain.Request{ID: application.NewID(), Revision: p.Revision, Stage: "概览", Mode: "chat", Provider: provider, Question: question}
		model := intakeModel{reply, make(chan string, 1)}
		if _, err := s.Start(ctx, p.ID, req, model); err != nil {
			t.Fatal(err)
		}
		task := waitTask(t, s, p.ID, req.ID, state)
		select {
		case prompt := <-model.prompt:
			return task, prompt
		default:
			t.Fatal("missing intent pass")
			return task, ""
		}
	}
	b := domain.Brief{Direction: domain.Direction{Item: "桌面收纳架", Audience: "租客", Goal: "整理文具", Research: "当地热销尺寸？"}, Market: "待定", Summary: "未完成"}
	reply := agent.Interpretation{Intent: "brief", Brief: b}
	first, _ := run("deepseek", "做一款桌面收纳架", reply, domain.Done)
	if first.Result.Intake == nil || first.Result.Intake.Summary != "" || first.Result.Draft != nil || !strings.Contains(first.Result.Answer, "地区") {
		t.Fatal(first.Result)
	}
	normal, prompt := run("openai", "MOQ 是什么意思", agent.Interpretation{Intent: "other"}, domain.Done)
	if strings.Contains(prompt, b.Item) || normal.Result.Answer != "普通回答" {
		t.Fatal(prompt, normal.Result)
	}
	reply.Market = "美国"
	reply.Summary = "为美国租客整理文具的桌面收纳架"
	old, prompt := run("deepseek", "美国", reply, domain.Pending)
	if !strings.Contains(prompt, b.Audience) || !strings.Contains(prompt, first.Result.Answer) {
		t.Fatal(prompt)
	}
	for range 5 {
		run("deepseek", "FBA 是什么", agent.Interpretation{Intent: "other"}, domain.Done)
	}
	waitTask(t, s, p.ID, old.ID, domain.Pending)
	reply.Market = "日本"
	reply.Summary = "为日本租客整理文具的桌面收纳架"
	fresh, prompt := run("deepseek", "改到日本", reply, domain.Pending)
	if !strings.Contains(prompt, "美国") {
		t.Fatal(prompt)
	}
	if prev := waitTask(t, s, p.ID, old.ID, domain.Superseded); prev.Result.Decision != "superseded" {
		t.Fatal(prev)
	}
	if _, err := s.Decide(ctx, p.ID, old.ID, domain.Approved); !errors.Is(err, domain.ErrTransition) {
		t.Fatal(err)
	}
	waitTask(t, s, p.ID, unrelated.ID, domain.Pending)
	if unchanged, err := db.Load(ctx, p.ID); err != nil || unchanged.Revision != p.Revision || unchanged.Product.Direction != nil {
		t.Fatal(unchanged, err)
	}
	next, err := s.Decide(ctx, p.ID, fresh.ID, domain.Approved)
	if err != nil || next.Product.Brief() != reply.Brief || next.Revision != p.Revision+1 || next.Product.Name != p.Product.Name || next.Product.Costs != p.Product.Costs || len(next.Product.Plans) != 1 {
		t.Fatal(err, next)
	}
	p = next
	_, prompt = run("deepseek", "调整目标", agent.Interpretation{Intent: "clarify", Question: "改成什么？", Brief: reply.Brief}, domain.Done)
	if strings.Contains(prompt, "美国") || !strings.Contains(prompt, "日本") {
		t.Fatal(prompt)
	}
}

func (intakeModel) Compare(context.Context, string) (agent.Comparison, error) {
	return agent.Comparison{}, errors.New("unexpected exploration")
}

func (intakeModel) Search(context.Context, string) ([]agent.SearchHit, error) {
	panic("unexpected search")
}

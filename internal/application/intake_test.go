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

type decision struct {
	Tool, Question string
	domain.Brief
}
type intakeModel struct {
	reply  decision
	prompt chan string
}

func (m intakeModel) Next(_ context.Context, in agent.Input) (agent.Turn, error) {
	if len(in.History) == 0 {
		m.prompt <- in.Prompt
		if m.reply.Tool != "" {
			raw, _ := json.Marshal(m.reply.Brief)
			return agent.Turn{Calls: []agent.Call{{Name: m.reply.Tool, Arguments: string(raw), ID: "brief"}}}, nil
		}
	}
	if m.reply.Question != "" {
		return agent.Turn{Text: m.reply.Question}, nil
	}
	return agent.Turn{Text: "普通回答"}, nil
}
func TestRevisingProjectBrief(t *testing.T) {
	db, s, p := setup(t)
	ctx := t.Context()
	unrelated := startBudget(t, s, p)
	run := func(provider, question string, reply decision, state domain.State) (domain.Task, string) {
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
			t.Fatal("missing model input")
			return task, ""
		}
	}
	b := domain.Brief{Direction: domain.Direction{Item: "桌面收纳架", Audience: "租客", Goal: "整理文具", Research: "当地热销尺寸？"}, Market: "", Summary: ""}
	reply := decision{Tool: "update_requirements", Question: "哪个地区？", Brief: b}
	first, _ := run("deepseek", "做一款桌面收纳架", reply, domain.Done)
	if first.Result.Intake == nil || first.Result.Intake.Summary != "" || first.Result.Draft != nil || !strings.Contains(first.Result.Answer, "地区") {
		t.Fatal(first.Result)
	}
	normal, prompt := run("openai", "MOQ 是什么意思", decision{}, domain.Done)
	if strings.Contains(prompt, b.Item) || normal.Result.Answer != "普通回答" {
		t.Fatal(prompt, normal.Result)
	}
	reply.Tool, reply.Question = "propose_requirements", "请确认需求"
	reply.Market = "美国"
	reply.Summary = "为美国租客整理文具的桌面收纳架"
	old, prompt := run("deepseek", "美国", reply, domain.Pending)
	if !strings.Contains(prompt, b.Audience) || !strings.Contains(prompt, first.Result.Answer) {
		t.Fatal(prompt)
	}
	for range 5 {
		run("deepseek", "FBA 是什么", decision{}, domain.Done)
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
	_, prompt = run("deepseek", "调整目标", decision{Tool: "update_requirements", Question: "改成什么？", Brief: reply.Brief}, domain.Done)
	if strings.Contains(prompt, "美国") || !strings.Contains(prompt, "日本") {
		t.Fatal(prompt)
	}
}

func (intakeModel) Search(context.Context, string) ([]agent.SearchHit, error) {
	panic("unexpected search")
}

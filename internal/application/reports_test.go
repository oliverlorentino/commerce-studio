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

type planModel struct {
	agent.Model
	prompt chan string
}

func (m planModel) Next(_ context.Context, prompt string, _ []agent.Call, _ bool) (agent.Turn, error) {
	m.prompt <- prompt
	return agent.Turn{Text: "方案"}, nil
}

func TestReportsAndDirection(t *testing.T) {
	db, tasks, p := setup(t)
	ctx := t.Context()
	ws := application.Workspace{Store: db}
	insert := func(state domain.State, result domain.Message) domain.Task {
		t.Helper()
		row, err := db.BeginTask(ctx, domain.Task{
			Request: domain.Request{ID: application.NewID(), Mode: "chat", Stage: "概览", Revision: p.Revision, Provider: "deepseek", Question: "调研"},
			Project: p.ID, State: domain.Running,
		})
		if err != nil {
			t.Fatal(err)
		}
		row.State, row.Result = state, result
		if err := db.Transition(ctx, row, domain.Running, nil); err != nil {
			t.Fatal(err)
		}
		return row
	}
	report := domain.Message{Answer: "旧报告的独有发现", Sources: []string{"https://example.org"}, Options: []string{"收纳架", "抽屉"}, Intake: &domain.Brief{Market: "日本"}}
	oldest := insert(domain.Done, report)
	for range 10 {
		insert(domain.Done, report)
	}
	insert(domain.Failed, report)
	for range 21 {
		insert(domain.Done, domain.Message{Answer: "普通问答"})
	}
	first, err := tasks.Reports(ctx, p.ID, 0)
	if err != nil || len(first) != 10 || first[0].Seq != oldest.Seq+10 {
		t.Fatalf("first page: %v, %d reports", err, len(first))
	}
	last, err := tasks.Reports(ctx, p.ID, first[9].Seq)
	if err != nil || len(last) != 1 || last[0].ID != oldest.ID {
		t.Fatalf("last page: %v, %d reports", err, len(last))
	}
	list, err := db.List(ctx)
	if err != nil || len(list) != 1 || list[0].Reports != 11 || list[0].Evidence != 0 {
		t.Fatal(list, err)
	}
	p.Product.ResearchReport = oldest.ID
	if _, err = ws.Save(ctx, p); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("missing direction", err)
	}
	p.Product.Direction = &domain.Direction{Item: "其他", Goal: "整理文具", Audience: "租客", Research: "当地热销尺寸？"}
	p.Product.Idea, p.Product.Market = "日本租客的桌面收纳", "日本"
	if _, err = ws.Save(ctx, p); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("invalid option", err)
	}
	p.Product.Direction.Item = "收纳架"
	other, err := ws.Save(ctx, domain.Project{Product: domain.Product{Name: "other", Choice: -1, Selected: -1}})
	if err != nil {
		t.Fatal(err)
	}
	if rows, err := tasks.Reports(ctx, other.ID, 0); err != nil || len(rows) != 0 {
		t.Fatal("cross-project listing", err)
	}
	other.Product = p.Product
	if _, err = ws.Save(ctx, other); !errors.Is(err, domain.ErrMissing) {
		t.Fatal("cross-project link", err)
	}
	saved, err := ws.Save(ctx, p)
	if err != nil || saved.Product.ResearchReport != oldest.ID || len(saved.Product.Evidence) > 0 {
		t.Fatal("save direction", err)
	}
	for _, provider := range []string{"deepseek", "openai"} {
		model := planModel{prompt: make(chan string, 1)}
		req := domain.Request{ID: application.NewID(), Revision: saved.Revision, Mode: "chat", Stage: "商品方案", Question: "拟方案", Provider: provider}
		if _, err := tasks.Start(ctx, p.ID, req, model); err != nil {
			t.Fatal(err)
		}
		waitTask(t, tasks, p.ID, req.ID, domain.Done)
		if strings.Contains(<-model.prompt, report.Answer) != (provider == "deepseek") {
			t.Fatal("wrong report context", provider)
		}
	}
}

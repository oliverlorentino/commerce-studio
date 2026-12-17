package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

type modelFunc func(string, []Call, bool) Turn

func (fn modelFunc) Next(_ context.Context, p string, h []Call, web bool) (Turn, error) {
	return fn(p, h, web), nil
}

func TestSearchPlanAndProfit(t *testing.T) {
	const url = "https://example.org/item"
	p := domain.Product{Choice: -1, Selected: -1, Costs: domain.Costs{Sale: 3000, Production: 1100}}
	model := modelFunc(func(prompt string, h []Call, web bool) Turn {
		if web {
			return Turn{Text: "source data", Sources: []string{url, "javascript:bad"}}
		}
		if !strings.Contains(prompt, url) {
			t.Fatal("missing citations")
		}
		switch len(h) {
		case 0:
			return Turn{Calls: []Call{
				{Name: "propose_evidence", Arguments: `{"Name":"small","Source":"https://invented.example/"}`},
				{Name: "calculate_profit", Arguments: "{}"},
			}}
		case 2:
			if !strings.Contains(h[0].Result, "未执行") || !strings.Contains(h[1].Result, "$19.00") {
				t.Fatal(h)
			}
			return Turn{Calls: []Call{
				{Name: "propose_evidence", Arguments: `{"Name":"small","SKU":"8cm","Source":"https://example.org/item","Price":2100}`},
				{Name: "propose_plan", Arguments: `{"Name":"mini","Height":80}`},
				{Name: "propose_design", Arguments: `{"Name":"stand","Base":65,"Height":80,"Label":"Luna"}`},
			}}
		default:
			return Turn{Text: "please review"}
		}
	})
	msg, err := Run(context.Background(), model, p, "research", "market", "search")
	if err != nil || msg.Decision != "pending" || len(msg.Sources) != 1 || len(msg.Draft.Evidence) != 1 || msg.Draft.Plans[0].Height != 80 || msg.Draft.Design.Label != "Luna" || len(p.Evidence) > 0 {
		t.Fatal(err, msg)
	}
}
func TestRunBound(t *testing.T) {
	fn := modelFunc(func(string, []Call, bool) Turn { return Turn{Calls: []Call{{Name: "invalid"}}} })
	_, err := Run(context.Background(), fn, domain.Product{}, "loop", "", "chat")
	if !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
}
func TestBudget(t *testing.T) {
	p := domain.Product{Choice: 0, Selected: -1, Plans: []domain.Plan{{Name: "A", Height: 30}}, Costs: domain.Costs{Sale: 1000, Shipping: 100, Rate: 1000, Target: 3000}}
	msg, err := Run(context.Background(), nil, p, "budget", "", "budget")
	if err != nil || !strings.Contains(msg.Draft.Plans[0].Spec, "$5.00") {
		t.Fatal(err, msg)
	}
}

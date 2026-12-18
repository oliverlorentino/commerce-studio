package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

type modelFunc func(string, []Call, bool) Turn

func (fn modelFunc) Interpret(context.Context, string) (Interpretation, error) {
	return Interpretation{Intent: "other"}, nil
}
func (fn modelFunc) Next(_ context.Context, in Input) (Turn, error) {
	turn := fn(in.Prompt, in.History, in.Required)
	for i := range turn.Calls {
		turn.Calls[i].ID = fmt.Sprint(len(in.History) + i)
	}
	return turn, nil
}
func (modelFunc) Search(context.Context, string) ([]SearchHit, error) {
	return []SearchHit{{URL: "https://example.org/item", Excerpt: "source data"}, {URL: "javascript:bad", Excerpt: "ignore"}}, nil
}
func searchTurn(h []Call) Turn {
	if len(h) == 0 {
		return Turn{Calls: []Call{{ID: "s", Name: "web_search", Arguments: `{"Query":"lamp"}`}}}
	}
	return Turn{Calls: []Call{{ID: "f", Name: "finish_research", Arguments: `{"IDs":[1]}`}}}
}

func TestSearchPlanAndProfit(t *testing.T) {
	const url = "https://example.org/item"
	p := domain.Product{Choice: -1, Selected: -1, Costs: domain.Costs{Sale: 3000, Production: 1100}}
	model := modelFunc(func(prompt string, h []Call, web bool) Turn {
		if web {
			return searchTurn(h)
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
				{Name: "propose_evidence", Arguments: `{"Name":"small","SKU":"8cm","Source":"https://example.org/item","Price":2100,"Finding":"price"}`},
				{Name: "propose_plan", Arguments: `{"Name":"mini","Height":80,"Material":"","Process":"","Customization":"","Spec":""}`},
				{Name: "propose_design", Arguments: `{"Name":"stand","Base":65,"Height":80,"Label":"Luna"}`},
			}}
		default:
			return Turn{Text: "please review"}
		}
	})
	msg, err := Run(context.Background(), model, p, "research", "设计空间", "search")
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

func TestSearchBoundaryAndToolSchema(t *testing.T) {
	p := domain.Product{Name: "lamp", Idea: "private idea", Quotes: []domain.Quote{{Supplier: "private supplier"}}}
	fn := modelFunc(func(prompt string, h []Call, web bool) Turn {
		if web && strings.Contains(prompt, "private") {
			t.Fatal("private fields leaked to search")
		}
		if !web && !strings.Contains(prompt, "private supplier") {
			t.Fatal("missing local context")
		}
		if web {
			return searchTurn(h)
		}
		return Turn{Text: "ok"}
	})
	if _, err := Run(t.Context(), fn, p, "find similar", "overview", "search"); err != nil {
		t.Fatal(err)
	}
	for _, args := range []string{`{"Name":"a","Height":20}`, `{"Name":"a","Height":20,"Base":30,"Label":null}`, `{"Name":"a","Height":20,"Base":30,"Label":"","Model":"other"}`} {
		var c Change
		if _, err := c.Execute("propose_design", args); err == nil || c.Draft.Design != nil {
			t.Fatal(args)
		}
	}
}

func (modelFunc) Compare(context.Context, string) (Comparison, error) {
	return Comparison{}, errors.New("unexpected exploration")
}

func TestStageCapabilities(t *testing.T) {
	c := Change{}
	if c.permitted("propose_design", "市场调研", "search") || !c.permitted("propose_design", "设计空间", "chat") || c.permitted("propose_evidence", "市场调研", "search") || c.permitted("web_search", "市场调研", "search") {
		t.Fatal("unexpected capability")
	}
	c.Sources = []string{"https://example.org"}
	if !c.permitted("propose_evidence", "市场调研", "search") {
		t.Fatal("missing evidence tool")
	}
}

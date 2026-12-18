package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

// Replay the decision sequence without making a provider call. The planner
// deliberately violates the constraint on its first turn.
type filteredFixture struct {
	explorationFixture
	queries     []string
	turns       int
	allExcluded bool
}

func (m *filteredFixture) Next(_ context.Context, in Input) (Turn, error) {
	m.turns++
	m.query = in.Prompt
	switch m.turns {
	case 1:
		return Turn{Calls: []Call{{ID: "bad", Name: "web_search", Arguments: `{"Query":"pet memorial urns jewelry"}`}}}, nil
	case 2:
		if len(in.History) != 1 || !strings.Contains(in.History[0].Result, "未执行") {
			return Turn{}, errors.New("expected corrective feedback")
		}
		return Turn{Calls: []Call{{ID: "retry", Name: "web_search", Arguments: `{"Query":"personalized pet memorial stones USA"}`}}}, nil
	case 3:
		if len(in.History) != 2 || strings.Contains(in.History[1].Result, "Cremation") {
			return Turn{}, errors.New("excluded observation")
		}
		return Turn{Calls: []Call{{ID: "finish", Name: "finish_research", Arguments: `{"IDs":[1]}`}}}, nil
	}
	return Turn{}, fmt.Errorf("unexpected decision %d", m.turns)
}
func (m *filteredFixture) Search(_ context.Context, q string) ([]SearchHit, error) {
	m.queries = append(m.queries, q)
	hits := []SearchHit{{Title: "Pet Cremation Pendant Urn", URL: "https://example.org/1"}}
	if !m.allExcluded {
		hits = append(hits, SearchHit{Title: "Custom memorial stone", URL: "https://example.org/2", Excerpt: "public material"})
	}
	return hits, nil
}
func TestEvaluationExcludeAndResearch(t *testing.T) {
	ctx := t.Context()
	b := domain.Brief{Market: "美国", Direction: domain.Direction{Item: "宠物纪念品", Constraints: "私人报价 80"}}
	history := []domain.Message{{Answer: "旧报告", Intake: &b, Options: []string{"骨灰吊坠", "定制照片钥匙扣", "纪念石"}, Sources: []string{"https://example.org"}}}
	m := &filteredFixture{}
	m.reply = Interpretation{Intent: "offer", Brief: b}
	run := func(mode, q string) (domain.Message, error) {
		return Execute(ctx, m, domain.Product{}, domain.Request{Stage: "市场调研", Mode: mode, Question: q, SearchLimit: 1}, Background{Recent: history}, func(string, []string) error { return nil })
	}
	response, err := run("chat", "不想要骨灰的，还有没有别的更好的方向")
	if err != nil || len(m.queries) != 0 || !strings.Contains(response.Answer, "纪念石") || strings.Contains(response.Answer, "骨灰吊坠") || response.Intake == nil {
		t.Fatal(response, err)
	}
	history = append(history, response)
	m.reply = Interpretation{Intent: "explore", Brief: b}
	msg, err := run("explore", "按现有信息继续调研")
	if err != nil || len(m.queries) != 1 || strings.Contains(m.queries[0], "urn") || !strings.Contains(m.query, "骨灰") || strings.Contains(m.query, "私人") || len(msg.Sources) != 1 || msg.Sources[0] != "https://example.org/2" || strings.Contains(m.comparison, "Cremation") {
		t.Fatal(msg, m.queries, m.query, err)
	}
	m.turns, m.comparison, m.allExcluded = 0, "", true
	_, err = run("explore", "先调研")
	if !errors.Is(err, ErrExcluded) || len(m.queries) != 2 || m.comparison != "" || m.turns != 2 {
		t.Fatal("attempted to compare rejected evidence", m.turns, err)
	}
}
func TestLiftExclusion(t *testing.T) {
	prev := domain.Brief{Direction: domain.Direction{Item: "宠物纪念品", Constraints: "排除骨灰类"}}
	b := domain.Brief{Direction: domain.Direction{Item: prev.Item}}
	carryConstraints(&b, prev, "不再排除骨灰类")
	if b.Constraints != "" {
		t.Fatal("retained stale exclusion")
	}
}
func TestPublicExclusions(t *testing.T) {
	f := restrictions("不想要骨灰的，还能做什么？排除玻璃；供应商报价300")
	for _, word := range []string{"urns", "ASHES", "Cremains", "火葬", "Glass", "骨灰盒"} {
		if !f.blocked(word) {
			t.Errorf("missed %q", word)
		}
	}
	for _, word := range []string{"returns", "turning", "memorial stone", "photo frame", "silver jewelry"} {
		if f.blocked(word) {
			t.Errorf("unexpectedly excluded %q", word)
		}
	}
	if strings.Contains(f.plannerPrompt(), "300") || len(restrictions("想调研骨灰吊坠")) != 0 || len(restrictions("不再排除骨灰类")) != 0 {
		t.Fatal("privacy or negation error")
	}
}

package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

type scenario struct {
	decide  func(Input) Turn
	queries []string
}

func (m *scenario) Next(_ context.Context, in Input) (Turn, error) {
	turn := m.decide(in)
	for i := range turn.Calls {
		turn.Calls[i].ID = fmt.Sprint(len(in.History) + i)
	}
	return turn, nil
}
func (m *scenario) Search(_ context.Context, q string) ([]SearchHit, error) {
	m.queries = append(m.queries, q)
	if q == "empty" {
		return nil, nil
	}
	hit := SearchHit{Title: "Custom memorial stone", URL: fmt.Sprintf("https://example.org/%d", len(m.queries))}
	return []SearchHit{{URL: "javascript:bad", Title: "invalid"}, hit, hit}, nil
}
func available(in Input, name string) bool {
	for _, d := range in.Tools {
		if d.Name == name {
			return true
		}
	}
	return false
}
func invoke(name, args string) Turn { return Turn{Calls: []Call{{Name: name, Arguments: args}}} }

func TestEvaluationExcludeAndResearch(t *testing.T) {
	b := domain.Brief{Market: "美国", Direction: domain.Direction{Item: "宠物纪念品", Constraints: "不接受寄送任何实物样本"}}
	history := []domain.Message{{Answer: "旧报告", Intake: &b, Options: []string{"定制照片钥匙扣", "纪念石"}}}
	m := &scenario{decide: func(in Input) Turn {
		if !strings.Contains(in.Prompt, b.Constraints) || !strings.Contains(in.Prompt, "纪念石") {
			t.Fatal(in)
		}
		switch len(in.History) {
		case 0:
			if available(in, reportToolName) || !available(in, "web_search") {
				t.Fatal(in.Tools)
			}
			return invoke("web_search", `{"Query":"empty"}`)
		case 1:
			if !strings.Contains(in.History[0].Result, `"Remaining":2`) {
				t.Fatal(in.History)
			}
			return invoke("web_search", `{"Query":"custom pet memorial stone"}`)
		case 2:
			if !available(in, reportToolName) || strings.Contains(in.History[1].Result, "javascript:") || !strings.Contains(in.History[1].Result, "Custom memorial stone") {
				t.Fatal(in)
			}
			return invoke(reportToolName, `{"Options":[{"Name":"纪念石","Finding":"定制","Source":1,"Evidence":"made up"}],"Recommendation":"看样品"}`)
		case 3:
			if !strings.Contains(in.History[2].Result, "第 1 项") {
				t.Fatal(in.History)
			}
			return invoke(reportToolName, `{"Options":[{"Name":"纪念石","Finding":"定制","Source":1,"Evidence":"Custom memorial stone"}],"Recommendation":"看样品"}`)
		}
		t.Fatal("unexpected turn")
		return Turn{}
	}}
	msg, err := Execute(t.Context(), m, domain.Product{}, domain.Request{Mode: "explore", Question: "再换个方向"}, Background{Recent: history}, nil)
	if err != nil || len(m.queries) != 2 || len(msg.Options) != 1 || len(msg.Sources) != 1 || msg.Intake == nil || msg.Intake.Constraints != b.Constraints {
		t.Fatal(err, msg)
	}
}

func TestSearchAvailableButOptional(t *testing.T) {
	for _, mode := range []string{"chat", "explore", "search"} {
		m := &scenario{decide: func(in Input) Turn {
			if !available(in, "web_search") || !available(in, "propose_design") || !available(in, "propose_plan") || available(in, "propose_evidence") {
				t.Fatal(in.Tools)
			}
			return Turn{Text: "根据现有资料即可回答"}
		}}
		msg, err := Run(t.Context(), m, domain.Product{}, "概括之前的结论", "需求梳理", mode)
		if err != nil || msg.Answer != "根据现有资料即可回答" || len(m.queries) != 0 || len(msg.Sources) != 0 {
			t.Fatal(msg, err)
		}
	}
}

func TestSearchCeilingAndPrivacy(t *testing.T) {
	for _, limit := range []int{0, 1, 2, 3} {
		want := limit
		if want == 0 {
			want = 3
		}
		m := &scenario{decide: func(in Input) Turn {
			n := len(in.History)
			queries := []string{"sk-private", "my supplier", "hello@example.org", "lamp", " LAMP ", "shade", "desk", "extra"}
			if n >= len(queries) {
				return Turn{Text: "end"}
			}
			return invoke("web_search", fmt.Sprintf(`{"Query":%q}`, queries[n]))
		}}
		p := domain.Product{Quotes: []domain.Quote{{Supplier: "My Supplier"}}}
		msg, err := Execute(t.Context(), m, p, domain.Request{Question: "search", Mode: "search", SearchLimit: limit}, Background{}, nil)
		if err != nil || len(m.queries) != want || m.queries[0] != "lamp" || len(msg.Sources) != 0 {
			t.Fatal(limit, m.queries, msg, err)
		}
	}
}

func TestFailedSubmissionRetainsEvidence(t *testing.T) {
	m := &scenario{decide: func(in Input) Turn {
		switch len(in.History) {
		case 0:
			return invoke("web_search", `{"Query":"stone"}`)
		case 1:
			return invoke(reportToolName, `{"Recommendation":"A","Options":[{"Name":"a","Source":1,"Evidence":null,"Finding":"b"}]}`)
		}
		return Turn{Text: "unverified"}
	}}
	msg, err := Run(t.Context(), m, domain.Product{}, "查一下", "市场调研", "search")
	if !errors.Is(err, ErrComparison) || msg.Answer != "" || msg.Research == nil || len(msg.Research.Hits) != 1 || msg.Research.Version != 1 {
		t.Fatal(msg, err)
	}
}

func TestReadReportIsScopedAndCannotAuthorizeEvidence(t *testing.T) {
	row := domain.Task{Request: domain.Request{Provider: "deepseek", Revision: 1, Question: "previous"}, Seq: 5, State: domain.Done, Result: domain.Message{Answer: "historical excerpt", Sources: []string{"https://example.org/old"}}}
	other, stale, failed := row, row, row
	other.Provider = "openai"
	stale.Revision = 2
	failed.State = domain.Failed
	reports := RecentReports([]domain.Task{other, stale, failed, row}, "deepseek", 1)
	if len(reports) != 1 {
		t.Fatal(reports)
	}
	m := &scenario{decide: func(in Input) Turn {
		if !available(in, "read_report") || !available(in, "web_search") || available(in, "propose_evidence") || available(in, reportToolName) || strings.Contains(in.Prompt, row.Result.Answer) {
			t.Fatal(in)
		}
		switch len(in.History) {
		case 0:
			return invoke("read_report", `{"Seq":9}`)
		case 1:
			if !strings.Contains(in.History[0].Result, "未执行") {
				t.Fatal("unscoped access")
			}
			return invoke("read_report", `{"Seq":5}`)
		}
		if in.History[1].Result != row.Result.Answer {
			t.Fatal(in.History)
		}
		return Turn{Text: "基于之前的调研回答"}
	}}
	msg, err := Execute(t.Context(), m, domain.Product{}, domain.Request{Mode: "chat", Question: "还有哪些方向"}, Background{Reports: reports}, nil)
	if err != nil || len(msg.Sources) > 0 || msg.Draft != nil {
		t.Fatal(err, msg)
	}
}

// A small-product follow-up previously rejected both calls as exclusive,
// leaving neither the user's revised constraints nor any search results.
func TestChatUpdatesRequirementsAndSearchesTogether(t *testing.T) {
	for _, mode := range []string{"chat", "explore"} {
		t.Run(mode, func(t *testing.T) {
			m := &scenario{decide: func(in Input) Turn {
				if len(in.History) == 0 {
					if !available(in, "web_search") || !available(in, "update_requirements") {
						t.Fatal(in.Tools)
					}
					return Turn{Calls: []Call{
						{Name: "update_requirements", Arguments: `{"Item":"宠物纪念品","Market":"美国","Constraints":"适合创业的小物件","Channel":"","Audience":"","Goal":"","Summary":"","Research":""}`},
						{Name: "web_search", Arguments: `{"Query":"small memorial gifts"}`},
						{Name: "web_search", Arguments: `{"Query":"another term"}`},
					}}
				}
				if len(in.History) != 3 || strings.Contains(in.History[0].Result, "未执行") || !strings.Contains(in.History[1].Result, `"Remaining":2`) || !strings.Contains(in.History[2].Result, "未执行") {
					t.Fatal(in.History)
				}
				return Turn{Text: "已整理小件商品的资料"}
			}}
			msg, err := Run(t.Context(), m, domain.Product{}, "考虑到创业，商品小一点", "需求梳理", mode)
			if err != nil || msg.Intake == nil || msg.Intake.Constraints != "适合创业的小物件" || len(m.queries) != 1 || len(msg.Retrieved) != 1 {
				t.Fatal(msg, err, m.queries)
			}
		})
	}
}

func TestPlanOutputContract(t *testing.T) {
	for _, path := range []string{"correct", "clarify", "missing"} {
		t.Run(path, func(t *testing.T) {
			rounds := 0
			m := &scenario{decide: func(in Input) Turn {
				rounds++
				if !available(in, "propose_plan") || available(in, reportToolName) {
					t.Fatal(in.Tools)
				}
				if path == "clarify" {
					return invoke("ask_user", `{"Question":"需要解决什么问题？"}`)
				}
				if rounds == 1 {
					return invoke("web_search", `{"Query":"compact organizer"}`)
				}
				if rounds == 2 || path == "missing" {
					return Turn{Text: "只有讨论，没有草稿"}
				}
				if rounds == 3 {
					if !strings.Contains(in.Instructions, ErrMissingPlan.Error()) || len(in.History) != 1 {
						t.Fatal("correction lost observations")
					}
					return invoke("propose_plan", `{"Name":"折叠收纳架","Width":100,"Depth":60,"Floor":0,"Height":80,"Material":"铝","Process":"冲压","Customization":"刻字","Spec":" "}`)
				}
				if rounds == 4 {
					if len(in.History) != 2 || !strings.Contains(in.History[1].Result, "规格说明") {
						t.Fatal("missing specification feedback")
					}
					return invoke("propose_plan", `{"Name":"折叠收纳架","Width":100,"Depth":60,"Floor":0,"Height":80,"Material":"铝","Process":"冲压","Customization":"刻字","Spec":"待验证稳定性"}`)
				}
				return Turn{Text: "请确认草稿"}
			}}
			msg, err := Run(t.Context(), m, domain.Product{}, "生成商品方案", "商品方案", "plan")
			switch path {
			case "correct":
				if err != nil || len(m.queries) != 1 || msg.Draft == nil || len(msg.Draft.Plans) != 1 || msg.Draft.Plans[0].Floor != 0 || msg.Draft.Report || len(msg.Sources) > 0 {
					t.Fatal(msg, err)
				}
			case "clarify":
				if err != nil || msg.Draft != nil || msg.Answer != "需要解决什么问题？" {
					t.Fatal(msg, err)
				}
			case "missing":
				if !errors.Is(err, ErrMissingPlan) || rounds != 3 || msg.Draft != nil {
					t.Fatal(msg, err)
				}
			}
		})
	}
}

func TestReportCorrectionUsesExistingSourcesAndExactSchema(t *testing.T) {
	rounds := 0
	m := &scenario{decide: func(in Input) Turn {
		rounds++
		switch rounds {
		case 1:
			return invoke("web_search", `{"Query":"engraved stone"}`)
		case 2:
			return invoke(reportToolName, `{"Options":[{"Name":"stone","Source":1,"Evidence":"Custom memorial stone","Finding":"engraved","Recommendation":"extra"}],"Recommendation":"sample"}`)
		case 3:
			if !strings.Contains(in.History[1].Result, "Options[0]") || strings.Contains(in.History[1].Result, "extra") {
				t.Fatal(in.History[1].Result)
			}
			return Turn{Text: "free text only"}
		case 4:
			if available(in, "web_search") {
				t.Fatal("unexpected search during repair")
			}
			return invoke(reportToolName, `{"Options":[{"Name":"stone","Source":1,"Evidence":"Custom memorial stone","Finding":"engraved"}],"Recommendation":"sample"}`)
		}
		t.Fatal("unexpected turn")
		return Turn{}
	}}
	msg, err := Run(t.Context(), m, domain.Product{}, "生成报告", "市场调研", "chat")
	if err != nil || len(m.queries) != 1 || msg.Draft == nil || !msg.Draft.Report || len(msg.Sources) != 1 {
		t.Fatal(msg, err)
	}
}

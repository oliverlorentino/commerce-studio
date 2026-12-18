package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

type explorationFixture struct {
	reply                     Interpretation
	intake, query, comparison string
	sources                   []string
	searches                  int
}

func (m *explorationFixture) Interpret(_ context.Context, prompt string) (Interpretation, error) {
	m.intake = prompt
	return m.reply, nil
}
func (m *explorationFixture) Next(_ context.Context, in Input) (Turn, error) {
	if !in.Required {
		return Turn{}, errors.New("unexpected business tool loop")
	}
	m.query = in.Prompt
	return searchTurn(in.History), nil
}
func (m *explorationFixture) Search(context.Context, string) ([]SearchHit, error) {
	m.searches++
	var hits []SearchHit
	for _, s := range m.sources {
		hits = append(hits, SearchHit{URL: s, Excerpt: "public material"})
	}
	return hits, nil
}
func (m *explorationFixture) Compare(_ context.Context, prompt string) (Comparison, error) {
	m.comparison = prompt
	return Comparison{Recommendation: "先验证摆件", Options: []Option{{"定制摆件", "适合展示", 1, "public material"}, {"纪念吊坠", "适合随身携带", 0, ""}}}, nil
}
func TestExplorationFromPartialBrief(t *testing.T) {
	ctx := t.Context()
	p := domain.Product{Name: "private title", Choice: -1, Selected: -1}
	b := domain.Brief{Market: "美国", Direction: domain.Direction{Item: "宠物纪念品", Audience: "失去宠物的主人", Goal: "纪念离世宠物", Constraints: "private costs"}}
	history := []domain.Message{{Question: "我想做一款给美国用户的宠物纪念品", Answer: "想做哪种形式？", Intake: &b}}
	m := &explorationFixture{reply: Interpretation{Intent: "clarify", Question: "想做哪种形式？"}, sources: []string{"javascript:bad", "https://example.com/memorial", "https://example.com/memorial"}}
	run := func(q string) domain.Message {
		t.Helper()
		res, err := Execute(ctx, m, p, domain.Request{Stage: "概览", Mode: "chat", Question: q}, Background{Recent: history}, func(string, []string) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		history = append(history, res)
		return res
	}
	clarify := run("不确定")
	if clarify.Answer == m.reply.Question || clarify.Intake == nil || *clarify.Intake != b || m.searches != 0 {
		t.Fatal(clarify)
	}
	explored := run("你直接调研吧")
	if m.searches != 1 || strings.Contains(m.query, "private") || strings.Contains(m.query, "你直接") || !strings.Contains(m.query, b.Item) || !strings.Contains(m.query, b.Market) {
		t.Fatal(m.searches, m.query)
	}
	if !strings.Contains(m.comparison, "public material") || !strings.Contains(m.comparison, b.Audience) {
		t.Fatal(m.comparison)
	}
	if explored.Draft != nil || len(explored.Options) != 2 || len(explored.Sources) != 1 || !strings.Contains(explored.Answer, "待验证的假设") || !strings.Contains(explored.Answer, explored.Sources[0]) {
		t.Fatal(explored)
	}
	b.Item = explored.Options[1]
	b.Summary = "美国宠物纪念吊坠"
	b.Research = "同类吊坠的售价？"
	m.reply = Interpretation{Intent: "brief", Brief: b}
	selected := run("选第二个")
	if !strings.Contains(m.intake, "纪念吊坠") || selected.Draft == nil || selected.Draft.Brief.Item != b.Item || m.searches != 1 || p.Direction != nil {
		t.Fatal(selected)
	}
}

func TestSearchConsentAndMissingContext(t *testing.T) {
	for _, q := range []string{"不确定", "暂时不要调研", "别联网搜索", "调研方法是什么", "如何调研", "我还没想好", "他说“你直接调研吧”", "不调研", "不要联网，直接帮我整理"} {
		if researchRequested(q, "explore") {
			t.Errorf("unauthorized search: %q", q)
		}
	}
	for _, q := range []string{"你直接调研吧", "都调研", "请先调研一下", "不确定，先调研吧", "形式没有定好，这个不应该你来调研下，再定义吗"} {
		if !researchRequested(q, "explore") {
			t.Errorf("missed request: %q", q)
		}
	}
	m := &explorationFixture{reply: Interpretation{Intent: "explore"}}
	msg, err := Run(t.Context(), m, domain.Product{}, "你直接调研吧", "概览", "chat")
	if err != nil || msg.Answer == "" || m.searches != 0 {
		t.Fatal(msg, err)
	}
	m.reply.Brief.Item = "宠物纪念品"
	_, err = Run(t.Context(), m, domain.Product{}, "探索方向", "概览", "explore")
	if !errors.Is(err, ErrNoSources) || m.comparison != "" || m.searches != 1 {
		t.Fatal(err, m)
	}
}
func TestResearchCitationValidation(t *testing.T) {
	c := Comparison{Recommendation: "先验证摆件", Options: []Option{{"摆件", "假设", 0, ""}, {"饰品", "假设", 0, ""}}}
	urls := []SearchHit{{URL: "https://example.com", Title: "test material"}}
	if _, _, err := c.render(urls); !errors.Is(err, ErrNoSources) {
		t.Fatal("uncited comparison", err)
	}
	c.Options[0].Evidence = "test material"
	c.Options[0].Source = 2
	if _, _, err := c.render(urls); !errors.Is(err, ErrComparison) {
		t.Fatal("unverified citation", err)
	}
	c.Options[0].Source = 1
	c.Options[1].Finding = "[伪造来源](https://invalid.example)"
	if _, _, err := c.render(urls); !errors.Is(err, ErrComparison) {
		t.Fatal("injected links", err)
	}
}

func TestComparisonWhitespaceAndMisplacedCitation(t *testing.T) {
	hits := []SearchHit{{URL: "https://example.org/necklace", Excerpt: "Pet Cremation Jewelry\nNecklace Pendant"}, {URL: "https://example.org/keychain", Title: "Dog Memorial Personalized Keychain"}}
	c := Comparison{Recommendation: " 优先验证钥匙扣。\r\n", Options: []Option{
		{Name: "吊坠\n", Finding: "\t可随身佩戴\r\n", Source: 2, Evidence: "Jewelry Necklace Pendant"},
		{Name: "钥匙扣", Finding: "可定制", Source: 2, Evidence: "Personalized Keychain"},
	}}
	answer, names, err := c.render(hits)
	if err != nil || names[0] != "吊坠" || !strings.HasSuffix(answer, "优先验证钥匙扣。") || !strings.Contains(answer, "可随身佩戴 [来源 1](<https://example.org/necklace>)") {
		t.Fatal(answer, err)
	}
	for _, bad := range []string{"", "\n ", "虚构不存在的商品", "Key"} {
		c.Options[0].Evidence = bad
		if _, _, err := c.render(hits); !errors.Is(err, ErrComparison) {
			t.Fatal("unsupported evidence", bad)
		}
	}
	c.Options[0].Evidence = "Jewelry Necklace Pendant"
	c.Recommendation = "中间\n分行"
	if _, _, err = c.render(hits); !errors.Is(err, ErrComparison) {
		t.Fatal("embedded newline accepted")
	}
	hits = append(hits, hits[0])
	if _, ok := resolveCitation(hits, 2, c.Options[0].Evidence); ok {
		t.Fatal("ambiguous source remapped")
	}
}

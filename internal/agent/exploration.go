package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/oliverlorentino/commerce-studio/internal/agentloop"
)

var errRepairReport = errors.New("报告尚未通过核对。使用已有资料按工具反馈修正后单独提交。Evidence 优先逐字复制对应资料的完整短标题。无依据项标为假设，不得编造。")
var ErrComparison = errors.New("invalid research comparison")

type Comparison struct {
	Recommendation string
	Options        []Option
}

type Option struct {
	Name, Finding string
	Source        int
	Evidence      string
}

// The model selects numbered sources. Only the server can create links.
func (c Comparison) render(sources []SearchHit) (string, []string, error) {
	c.Recommendation = strings.TrimSpace(c.Recommendation)
	if len(c.Options) < 1 || len(c.Options) > 4 || !validText(c.Recommendation, 2400) {
		return "", nil, ErrComparison
	}
	var out strings.Builder
	names := make([]string, 0, len(c.Options))
	seen := map[string]bool{}
	cited := false
	for i, o := range c.Options {
		name := strings.TrimSpace(o.Name)
		o.Finding = strings.TrimSpace(o.Finding)
		if seen[name] || !validText(name, 150) || !validText(o.Finding, 2000) || o.Source < 0 || o.Source > len(sources) {
			return "", nil, ErrComparison
		}
		var ok bool
		o.Source, ok = resolveCitation(sources, o.Source, o.Evidence)
		if !ok {
			return "", nil, ErrComparison
		}
		seen[name] = true
		names = append(names, name)
		fmt.Fprintf(&out, "**%d. %s**\n\n", i+1, name)
		if o.Source == 0 {
			fmt.Fprintf(&out, "待验证的假设 · %s\n\n", o.Finding)
		} else {
			cited = true
			fmt.Fprintf(&out, "%s [来源 %d](<%s>)\n\n", o.Finding, o.Source, sources[o.Source-1].URL)
		}
	}
	if !cited {
		return "", nil, ErrNoSources
	}
	fmt.Fprintf(&out, "**建议优先验证**\n\n%s", c.Recommendation)
	return out.String(), names, nil
}

func validText(s string, limit int) bool {
	return strings.TrimSpace(s) != "" && len(s) <= limit && !strings.Contains(s, "://") && !strings.ContainsAny(s, "<>\r\n")
}

// A numbered source can be in range and still point to the wrong product.
// Repair a misplaced ID only when the copied text identifies one unique page.
func resolveCitation(hits []SearchHit, id int, evidence string) (int, bool) {
	normalize := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	quote := normalize(evidence)
	if id == 0 {
		return 0, quote == ""
	}
	if id < 1 || id > len(hits) || len(quote) > 600 || len([]rune(quote)) < 6 {
		return 0, false
	}
	match := 0
	for i, h := range hits {
		if !strings.Contains(normalize(h.Title), quote) && !strings.Contains(normalize(h.Excerpt), quote) {
			continue
		}
		if i+1 == id {
			return id, true
		}
		if match == 0 {
			match = i + 1
		} else {
			match = -1
		}
	}
	return match, match > 0
}

const reportToolName = "submit_research_report"

func (s *sessionState) reportTool() agentloop.Tool {
	return agentloop.Tool{
		Definition: agentloop.Definition{Name: reportToolName,
			Description: "单独调用，生成待确认的调研报告并结束任务。不能替代商品方案。Options 提交 1 至 4 个具体方向。Recommendation 仅在顶层出现一次。Options 每项只有 Name、Finding、Source、Evidence 四个字段。文本单行，不写网址。Source 填资料 ID，Evidence 从对应 Title 或 Excerpt 连续逐字摘录至少 6 个字符，优先直接复制支持结论的完整短标题，保留原语言。假设填 0 和空摘录。至少一条有证据。",
			Fields:      map[string]string{"Recommendation": "string", "Options": "object[]"},
			Items:       map[string]map[string]string{"Options": {"Name": "string", "Finding": "string", "Source": "integer", "Evidence": "string"}}},
		Exclusive: true, Enabled: func(_, _ int) bool { return len(s.hits) > 0 }, Run: s.submitReport}
}

func (s *sessionState) submitReport(_ context.Context, raw string) (agentloop.Result, error) {
	var c Comparison
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return agentloop.Result{}, err
	}
	if len(c.Options) < 1 || len(c.Options) > 4 {
		return agentloop.Result{}, agentloop.Rejection("Options 应有 1 到 4 个方向")
	}
	// Translate observation IDs to a compact, stable list of cited URLs.
	var selected []SearchHit
	var links []string
	mapped := make(map[int]int)
	for i, o := range c.Options {
		id, ok := resolveCitation(s.hits, o.Source, o.Evidence)
		if !ok {
			return agentloop.Result{}, agentloop.Rejection(fmt.Sprintf("第 %d 项引用不匹配。请从已返回的 Title 或 Excerpt 连续复制原文并核对 Source 编号，假设填 0 和空摘录。", i+1))
		}
		if id == 0 {
			continue
		}
		if mapped[id] == 0 {
			selected = append(selected, s.hits[id-1])
			links = append(links, s.hits[id-1].URL)
			mapped[id] = len(selected)
		}
		c.Options[i].Source = mapped[id]
	}
	if len(selected) == 0 {
		return agentloop.Result{}, agentloop.Rejection("至少一项需要可核对的摘录，无可靠证据可直接解释缺口")
	}
	answer, names, err := c.render(selected)
	if err != nil {
		return agentloop.Result{}, agentloop.Rejection("请检查名称不重复，名称、发现、建议为非空的单行纯文本且不含链接")
	}
	s.message.Options = names
	s.message.Sources = links
	if s.Draft.Brief == nil {
		s.message.Intake = &s.brief
	}
	return agentloop.Result{Final: true, Output: answer, Step: fmt.Sprintf("整理 %d 个方向 · 引用 %d 个来源", len(names), len(links))}, nil
}

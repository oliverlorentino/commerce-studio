package agent

import (
	"encoding/json"
	"fmt"
	"unicode/utf8"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

func tail[T any](v []T, n int) []T {
	if len(v) > n {
		return v[len(v)-n:]
	}
	return v
}
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// Background separates selected research from recent chat. The former must
// never become a fresh intake turn or authorize new competitor URLs.
type Background struct {
	Recent   []domain.Message
	Report   string
	Research *domain.ResearchInput `json:",omitempty"`
}

func promptFor(p domain.Product, background Background, question, stage string) (string, error) {
	// References to selected records cannot be indices into a truncated slice.
	info := map[string]any{"名称": p.Name, "市场": p.Market, "渠道": p.Channel, "目标": clip(p.Idea, 8000), "成本": p.Costs, "示例": p.Sample,
		"近期方案": tail(p.Plans, 5), "近期竞品": tail(p.Evidence, 8), "近期报价": tail(p.Quotes, 8), "最新设计": tail(p.Designs, 1), "近期打样": tail(p.Reviews, 3)}
	if p.Direction != nil {
		info["商品需求"] = p.Direction
	}
	if p.Choice >= 0 && p.Choice < len(p.Plans) {
		info["选定方案"] = p.Plans[p.Choice]
	}
	if p.Selected >= 0 && p.Selected < len(p.Quotes) {
		info["选定报价"] = p.Quotes[p.Selected]
	}
	if background.Report != "" {
		info["已选方向的原始调研（未核实，仅作参考）"] = clip(background.Report, 16000)
	}
	var messages []map[string]string
	for _, m := range tail(background.Recent, 4) {
		messages = append(messages, map[string]string{"问题": clip(m.Question, 1000), "答复": clip(m.Answer, 2000), "决定": m.Decision})
	}
	info["历史"] = messages
	data, err := json.Marshal(info)
	if err != nil || len(data) > 90000 {
		return "", domain.ErrInvalid
	}
	return fmt.Sprintf("项目摘要（金额为美分，费率为基点。列表仅含近期记录，计算工具使用完整项目）%s\n当前页 %s\n用户请求 %s", data, stage, question), nil
}

// The web search pass does not need the project's private history or costs.
func searchPrompt(p domain.Product, question string) string {
	item := p.Name
	if p.Direction != nil {
		item = p.Direction.Item
	}
	data, _ := json.Marshal(map[string]string{"商品": item, "市场": clip(p.Market, 500), "渠道": clip(p.Channel, 500), "请求": question})
	return string(data)
}

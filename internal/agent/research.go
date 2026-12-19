package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/oliverlorentino/commerce-studio/internal/agentloop"
)

type observation struct {
	ID int
	SearchHit
}

func numbered(hits []SearchHit, offset int) []observation {
	items := make([]observation, len(hits))
	for i, hit := range hits {
		items[i] = observation{offset + i + 1, hit}
	}
	return items
}

func (s *sessionState) searchTool() agentloop.Tool {
	return agentloop.Tool{
		Definition:  agentloop.Definition{Name: "web_search", Description: "每轮可检索一条公开商品查询，可与需求更新一起调用。Query 使用目标市场的关键词。返回带 ID 的新来源及剩余预算。", Fields: map[string]string{"Query": "string"}},
		Enabled:     func(_, _ int) bool { return !s.repairReport && len(s.queries) < s.limit },
		OncePerTurn: true, Run: s.lookup}
}

func (s *sessionState) lookup(ctx context.Context, raw string) (agentloop.Result, error) {
	var args struct{ Query string }
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return agentloop.Result{}, err
	}
	q := strings.Join(strings.Fields(args.Query), " ")
	key := strings.ToLower(q)
	if !s.publicQuery(key) {
		return agentloop.Result{}, agentloop.Rejection("请仅提交公开商品关键词，禁止网址、凭据与供应商信息")
	}
	if s.queries[key] {
		return agentloop.Result{}, agentloop.Rejection("已搜索相同内容，可使用已有资料或更换关键词")
	}
	if len(s.queries) >= s.limit {
		return agentloop.Result{}, agentloop.Rejection("检索预算已用完")
	}
	s.queries[key] = true
	hits, err := s.search.Search(ctx, q)
	if err != nil {
		return agentloop.Result{}, err
	}
	before := len(s.hits)
	for _, hit := range hits {
		if len(s.hits)-before >= 6 {
			break
		}
		if strings.TrimSpace(hit.Title+hit.Excerpt) == "" {
			continue
		}
		s.AddSource(hit.URL)
		if len(s.Sources) == len(s.hits) {
			continue
		}
		hit.Title = clip(hit.Title, 300)
		hit.Excerpt = clip(hit.Excerpt, 2300)
		s.hits = append(s.hits, hit)
	}
	fresh := numbered(s.hits[before:], before)
	data, err := json.Marshal(map[string]any{"Remaining": s.limit - len(s.queries), "NewSources": fresh})
	step := fmt.Sprintf("检索 %d/%d · 新增 %d 个来源 · %s", len(s.queries), s.limit, len(fresh), q)
	return agentloop.Result{Output: string(data), Step: step}, err
}

func (s *sessionState) publicQuery(key string) bool {
	if key == "" || utf8.RuneCountInString(key) > 256 || strings.ContainsAny(key, "@\x00") || strings.Contains(key, "://") || strings.Contains(key, "sk-") {
		return false
	}
	for _, quote := range s.Product.Quotes {
		supplier := strings.ToLower(strings.Join(strings.Fields(quote.Supplier), " "))
		if supplier != "" && strings.Contains(key, supplier) {
			return false
		}
	}
	return true
}

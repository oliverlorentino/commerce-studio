package ai

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/oliverlorentino/commerce-studio/internal/agent"
)

// Flash ignores the Responses web_search tool. Generate one bounded query
// from the public brief, then take citations only from the Search API.
func (c Client) search(ctx context.Context, brief string) (agent.Turn, error) {
	body := c.responseParams()
	body["input"] = brief
	body["instructions"] = "只生成一条适合目标市场的商品搜索词，采用当地语言，明确包含目标国家或地区的当地名称，优先匹配当地零售网站，保留用户指定的平台、品牌、型号、站点和关键规格。仅输出搜索词，不输出分析、引号、代码或个人信息。"
	body["max_output_tokens"] = 128
	var reply responseEnvelope
	if err := c.post(ctx, "responses", body, &reply); err != nil {
		return agent.Turn{}, err
	}
	if reply.Status != "completed" {
		return agent.Turn{}, ErrUnavailable
	}
	var query string
	for _, item := range reply.Output {
		if item.Type == "message" {
			for _, part := range item.Content {
				query += part.Text
			}
		}
	}
	query = strings.Join(strings.Fields(query), " ")
	if query == "" || utf8.RuneCountInString(query) > 512 {
		return agent.Turn{}, ErrUnavailable
	}
	var data struct {
		Results []struct{ URL, Title, Summary, Content string }
	}
	req := map[string]any{"query": query, "count": 6, "need_content": true}
	if err := c.post(ctx, "v1/tools/search", req, &data); err != nil {
		return agent.Turn{}, err
	}
	var turn agent.Turn
	var excerpts []json.RawMessage
	size := 0
	for _, result := range data.Results {
		if len(turn.Sources) >= 6 {
			break
		}
		if result.URL == "" || len(result.URL) > 2048 {
			continue
		}
		row, err := json.Marshal(map[string]string{"url": result.URL, "title": excerpt(result.Title, 350), "summary": excerpt(result.Summary, 900), "excerpt": excerpt(result.Content, 1800)})
		if err != nil {
			return agent.Turn{}, err
		}
		if size+len(row) > 31000 {
			continue
		}
		excerpts = append(excerpts, row)
		size += len(row)
		turn.Sources = append(turn.Sources, result.URL)
	}
	if len(excerpts) == 0 {
		return agent.Turn{}, agent.ErrNoSources
	}
	encoded, err := json.Marshal(excerpts)
	turn.Text = string(encoded)
	return turn, err
}

func excerpt(text string, maxBytes int) string {
	if len(text) <= maxBytes {
		return text
	}
	for !utf8.RuneStart(text[maxBytes]) {
		maxBytes--
	}
	return text[:maxBytes] + "…"
}

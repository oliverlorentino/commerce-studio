package ai

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/oliverlorentino/commerce-studio/internal/agent"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

func TestReportToolContract(t *testing.T) {
	for _, provider := range []string{DeepSeek, OpenAI} {
		t.Run(provider, func(t *testing.T) {
			c := Client{Provider: provider, Key: "test", Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				var req struct {
					Tools []struct {
						Name       string
						Strict     bool
						Parameters struct {
							Properties map[string]struct {
								Type  string
								Items struct {
									Required             []string
									AdditionalProperties bool
									Properties           map[string]struct{ Type string }
								}
							}
						}
					}
					ToolChoice any `json:"tool_choice"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Fatal(err)
				}
				if len(req.Tools) != 1 || !req.Tools[0].Strict || req.Tools[0].Name != "submit_research_report" || req.ToolChoice != nil {
					t.Fatal(req)
				}
				opts := req.Tools[0].Parameters.Properties["Options"]
				if opts.Type != "array" || len(opts.Items.Required) != 4 || opts.Items.Properties["Source"].Type != "integer" || opts.Items.AdditionalProperties {
					t.Fatal(opts)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":[{"type":"message","content":[{"text":"资料不足"}]}]}`))}, nil
			})}
			msg, err := agent.Execute(t.Context(), c, domain.Product{}, domain.Request{Mode: "compare", Question: "分析"}, agent.Background{Research: &domain.ResearchInput{Hits: []domain.SearchHit{{URL: "https://example.org"}}}}, nil)
			if err != nil || msg.Answer != "资料不足" || len(msg.Sources) > 0 {
				t.Fatal(msg, err)
			}
		})
	}
}

package ai

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/oliverlorentino/commerce-studio/internal/agent"
)

func TestIntakeContract(t *testing.T) {
	providers, err := NewProviders("test-ds", "test-oa", "")
	if err != nil {
		t.Fatal(err)
	}
	const valid = `{"Intent":"clarify","Item":"收纳架","Market":"","Channel":"","Audience":"","Goal":"","Constraints":"","Summary":"","Research":"","Question":"想卖到哪里？"}`
	for _, provider := range []string{DeepSeek, OpenAI} {
		t.Run(provider, func(t *testing.T) {
			client, err := providers.For(provider, "")
			if err != nil {
				t.Fatal(err)
			}
			for _, args := range []string{valid, strings.Replace(valid, `"Market":""`, `"Market":null`, 1), `{"Intent":"other"}`} {
				client.Transport = roundTrip(func(req *http.Request) (*http.Response, error) {
					var body struct {
						Tools []struct {
							Name   string
							Strict bool
						}
						Choice struct{ Name string } `json:"tool_choice"`
					}
					if json.NewDecoder(req.Body).Decode(&body) != nil || len(body.Tools) != 1 || !body.Tools[0].Strict || body.Tools[0].Name != "interpret_project" || body.Choice.Name != body.Tools[0].Name {
						t.Fatal("expected single forced interpretation tool")
					}
					raw, _ := json.Marshal(args)
					data := `{"status":"completed","output":[{"type":"function_call","name":"interpret_project","arguments":` + string(raw) + `}]}`
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
				})
				got, err := client.Interpret(t.Context(), "test")
				if args == valid {
					if err != nil || got.Item != "收纳架" || got.Intent != "clarify" {
						t.Fatal(got, err)
					}
				} else if !errors.Is(err, agent.ErrInterpretation) {
					t.Fatal("invalid fields accepted", err)
				}
			}
		})
	}
}

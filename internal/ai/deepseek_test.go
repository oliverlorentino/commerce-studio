package ai

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/oliverlorentino/commerce-studio/internal/agent"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

func TestProviderIsolation(t *testing.T) {
	p, err := NewProviders("deep-key", "open-key", "")
	if err != nil || p.Default != DeepSeek {
		t.Fatal("incorrect default")
	}
	for _, tc := range []struct{ name, temp, want string }{
		{"", "", "deep-key"}, {OpenAI, "", "open-key"}, {DeepSeek, "ignored", "deep-key"}, {"", "legacy-temp", "open-key"},
	} {
		c, err := p.For(tc.name, tc.temp)
		if err != nil || c.Key != tc.want {
			t.Fatal("unexpected key selection", tc.name)
		}
	}
	if _, err = p.For("https://example.com", "anything"); err == nil {
		t.Fatal("accepted untrusted provider")
	}
	if _, err = NewProviders("", "", "unknown"); err == nil {
		t.Fatal("invalid default")
	}
	p, _ = NewProviders("", "open-key", "")
	if _, err = p.For(DeepSeek, ""); err == nil {
		t.Fatal("used another provider's key")
	}
	c, err := p.For(DeepSeek, "session")
	if err != nil || c.Key != "session" || p.Configured(DeepSeek) {
		t.Fatal("session credential persisted")
	}
	c.Transport = roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("image request escaped"); return nil, nil })
	if _, err = c.Image(t.Context(), "test"); err == nil {
		t.Fatal("DeepSeek cannot generate images")
	}
}

func TestDeepSeekResearchAndProposal(t *testing.T) {
	p, err := NewProviders("fixture-ds", "fixture-oa", "")
	if err != nil {
		t.Fatal(err)
	}
	client, err := p.For("", "")
	if err != nil {
		t.Fatal(err)
	}
	steps := 0
	client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		steps++
		if r.URL.Host != "api.deepseek.com" || r.Header.Get("Authorization") != "Bearer fixture-ds" {
			t.Fatal("wrong destination")
		}
		raw, _ := io.ReadAll(r.Body)
		body := map[string]any{}
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatal(err)
		}
		if steps <= 3 && strings.Contains(string(raw), "private") {
			t.Fatal("search included internal details")
		}
		if steps != 2 && (r.URL.Path != "/responses" || body["model"] != "deepseek-flash" || body["include"] != nil || body["store"] != nil) {
			t.Fatal("invalid Responses request")
		}
		var result string
		switch steps {
		case 1:
			if body["tool_choice"] != "required" {
				t.Fatal("expected tool choice")
			}
			result = `{"status":"completed","output":[{"type":"function_call","call_id":"q","name":"web_search","arguments":"{\"Query\":\"ceramic vase\"}"}]}`
		case 2:
			if r.URL.Path != "/v1/tools/search" || body["query"] != "ceramic vase" {
				t.Fatal("bad search")
			}
			result = `{"results":[{"url":"https://shop.example/vase","title":"Vase","summary":"100 mm","content":"USD 9.99"},{"url":"javascript:bad","summary":"untrusted"}]}`
		case 3:
			if !strings.Contains(string(raw), "USD 9.99") {
				t.Fatal("missing observation")
			}
			result = `{"status":"completed","output":[{"type":"function_call","call_id":"f","name":"finish_research","arguments":"{\"IDs\":[1]}"}]}`
		case 4:
			if !strings.Contains(string(raw), "USD 9.99") || !strings.Contains(string(raw), "private") || body["tools"] == nil {
				t.Fatal("missing context")
			}
			result = `{"status":"completed","output":[{"type":"function_call","call_id":"e","name":"propose_evidence","arguments":"{\"Name\":\"Vase\",\"SKU\":\"100mm\",\"Price\":999,\"Source\":\"https://shop.example/vase\",\"Finding\":\"review\"}"},{"type":"function_call","call_id":"p","name":"propose_plan","arguments":"{\"Name\":\"mini\",\"Height\":80,\"Material\":\"clay\",\"Process\":\"kiln\",\"Customization\":\"\",\"Spec\":\"sample\"}"}]}`
		case 5:
			if strings.Count(string(raw), "function_call_output") != 2 {
				t.Fatal("missing tool outputs")
			}
			result = `{"status":"completed","output":[{"type":"reasoning","content":[{"text":"do not display"}]},{"type":"message","content":[{"text":"review draft"}]}]}`
		default:
			t.Fatal("extra provider call")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(result))}, nil
	})
	product := domain.Product{Name: "vase", Idea: "private", Choice: -1, Selected: -1}
	msg, err := agent.Run(t.Context(), client, product, "research and design", "market", "search")
	if err != nil || steps != 5 || msg.Answer != "review draft" || msg.Decision != "pending" || len(msg.Sources) != 1 || len(msg.Draft.Plans) != 1 || len(msg.Draft.Evidence) != 1 {
		t.Fatalf("bad proposal: %v %v", msg, err)
	}
}

func TestBalanceAndRateLimit(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   error
	}{
		{402, "", agent.ErrBalance}, {429, `{"error":{"type":"insufficient_quota"}}`, agent.ErrBalance}, {429, "", agent.ErrQuota},
	} {
		calls := 0
		c := Client{Provider: DeepSeek, Key: "fixture", Transport: roundTrip(func(*http.Request) (*http.Response, error) {
			calls++
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}
		_, err := c.Next(t.Context(), agent.Input{Prompt: "test"})
		if !errors.Is(err, tc.want) || calls != 1 {
			t.Fatal(err, calls)
		}
	}
}

func TestBalance(t *testing.T) {
	calls := 0
	c := Client{Provider: DeepSeek, Key: "fixture", Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.String() != "https://api.deepseek.com/user/balance" || r.Header.Get("Authorization") != "Bearer fixture" {
			t.Fatal("incorrect balance request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"is_available":true,"balance_infos":[{"currency":"CNY","total_balance":"10.10","other":"private"}]}`))}, nil
	})}
	b, err := c.Balance(t.Context())
	if err != nil || !b.Available || len(b.Credits) != 1 || b.Credits[0].Total != "10.10" {
		t.Fatal(err)
	}
	c.Provider = OpenAI
	if _, err = c.Balance(t.Context()); err == nil || calls != 1 {
		t.Fatal("balance request escaped")
	}
}

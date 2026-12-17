package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/oliverlorentino/commerce-studio/internal/agent"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Test the wire format and the loop together without charging a real account.
func TestResponsesToolLoop(t *testing.T) {
	requests := 0
	transport := roundTrip(func(r *http.Request) (*http.Response, error) {
		requests++
		var body struct {
			Input []map[string]string
			Tools []map[string]any
			Store bool
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Store || r.URL.Path != "/v1/responses" {
			t.Fatal("unexpected request")
		}
		var output string
		switch requests {
		case 1:
			if body.Tools[0]["type"] != "web_search" {
				t.Fatal("missing search")
			}
			output = `[{"type":"message","content":[{"text":"example","annotations":[{"url":"https://shop.example/item"}]}]}]`
		case 2:
			if !strings.Contains(body.Input[0]["content"], "https://shop.example/item") || len(body.Tools) != len(agent.Tools) {
				t.Fatal("missing sources or functions")
			}
			output = `[{"type":"function_call","call_id":"call_1","name":"propose_evidence","arguments":"{\"Name\":\"sample\",\"Source\":\"https://shop.example/item\",\"SKU\":\"small\",\"Price\":900,\"Finding\":\"test\"}"}]`
		case 3:
			last := body.Input[len(body.Input)-1]
			if last["type"] != "function_call_output" || last["call_id"] != "call_1" || !strings.Contains(last["output"], "待用户确认") {
				t.Fatal("tool result missing")
			}
			output = `[{"type":"message","content":[{"text":"ok"}]}]`
		default:
			t.Fatal("unexpected extra request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":` + output + `}`))}, nil
	})
	msg, err := agent.Run(context.Background(), Client{Key: "test", Transport: transport}, domain.Product{Choice: -1, Selected: -1}, "调研", "市场", "search")
	if err != nil || requests != 3 || msg.Draft == nil || msg.Draft.Evidence[0].Price != 900 {
		t.Fatal(err, msg)
	}
}

func TestProviderFailureDoesNotReplayOrLeak(t *testing.T) {
	for _, v := range []struct {
		status int
		want   error
	}{{401, agent.ErrPermission}, {429, agent.ErrQuota}, {502, ErrUnavailable}} {
		calls := 0
		c := Client{Key: "test", Transport: roundTrip(func(*http.Request) (*http.Response, error) {
			calls++
			return &http.Response{StatusCode: v.status, Body: io.NopCloser(strings.NewReader("sensitive provider details"))}, nil
		})}
		_, err := c.Next(t.Context(), "test", nil, false)
		if err != v.want || calls != 1 {
			t.Fatal(err, calls)
		}
	}
}

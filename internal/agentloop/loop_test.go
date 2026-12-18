package agentloop

import (
	"context"
	"errors"
	"testing"
)

type decide func(Input) Turn

func (f decide) Next(_ context.Context, in Input) (Turn, error) { return f(in), nil }

func TestToolBoundary(t *testing.T) {
	d := Definition{Name: "collect", Fields: map[string]string{"IDs": "integer[]"}}
	for _, raw := range []string{`{"IDs":null}`, `{"IDs":[1,null]}`, `{"IDs":[],"IDs":[1]}`, `{"IDs":[0.1]}`, `{"IDs":[1],"extra":0}`, `{"IDs":[]}{}`, `{}`} {
		if d.valid(raw) {
			t.Errorf("accepted %s", raw)
		}
	}
	calls := 0
	tool := Tool{Definition: d, MaxCalls: 1, Run: func(context.Context, string) (Result, error) { calls++; return Result{Output: "observation"}, nil }}
	s := Session{Tools: []Tool{tool}, Limits: Limits{Rounds: 3, Calls: 4, HistoryBytes: 2000}}
	s.Model = decide(func(in Input) Turn {
		if len(in.History) == 0 {
			return Turn{Calls: []Call{{ID: "1", Name: "collect", Arguments: `{"IDs":[1]}`}, {ID: "2", Name: "collect", Arguments: `{"IDs":[1]}`}}}
		}
		if len(in.Tools) != 0 || len(in.History) != 2 || in.History[0].Result != "observation" || in.History[1].Result == "" {
			t.Fatal(in)
		}
		return Turn{Text: "ok"}
	})
	if out, err := s.Run(t.Context(), ""); out != "ok" || err != nil || calls != 1 {
		t.Fatal(out, err, calls)
	}
}
func TestInvalidBatchHasNoEffects(t *testing.T) {
	calls := 0
	tool := Tool{Definition: Definition{Name: "lookup"}, Run: func(context.Context, string) (Result, error) { calls++; return Result{}, nil }}
	call := Call{ID: "a", Name: "lookup", Arguments: "{}"}
	s := Session{Tools: []Tool{tool}, Limits: Limits{Rounds: 2, Calls: 2, HistoryBytes: 512}, Model: decide(func(Input) Turn { return Turn{Calls: []Call{call, call}} })}
	if _, err := s.Run(t.Context(), ""); !errors.Is(err, ErrProtocol) || calls != 0 {
		t.Fatal(err, calls)
	}
	s.Tools[0].Exclusive = true
	s.Model = decide(func(in Input) Turn {
		if len(in.History) > 0 {
			return Turn{Text: "corrected"}
		}
		other := call
		other.ID = "b"
		return Turn{Calls: []Call{call, other}}
	})
	if _, err := s.Run(t.Context(), ""); err != nil || calls != 0 {
		t.Fatal(err, calls)
	}
}

func TestNestedSchema(t *testing.T) {
	d := Definition{Name: "report", Fields: map[string]string{"Options": "object[]"}, Items: map[string]map[string]string{"Options": {"Name": "string", "Source": "integer"}}}
	if !d.valid(`{"Options":[{"Name":"a","Source":1}]}`) {
		t.Fatal("valid object rejected")
	}
	for _, v := range []string{`null`, `[null]`, `[{}]`, `[{"Name":"a","Source":1,"Name":"b"}]`, `[{"Name":"a","Source":null}]`, `[{"Name":"a","Source":1.5}]`, `[{"Name":"a","Source":1,"Unknown":0}]`} {
		if d.valid(`{"Options":` + v + `}`) {
			t.Fatalf("accepted %s", v)
		}
	}
}

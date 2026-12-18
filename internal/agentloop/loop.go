// Package agentloop runs bounded, stateless model/tool conversations. It has
// no knowledge of providers, commerce, storage, or which tools use a network.
package agentloop

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

var (
	ErrLimit    = errors.New("agent execution limit")
	ErrProtocol = errors.New("invalid agent turn")
)

type Call struct{ ID, Name, Arguments, Result string }
type Turn struct {
	Text  string
	Calls []Call
}

// Input contains only the tools available for this decision. Previous
// observations must be replayed as tool outputs, never as instructions.
type Input struct {
	Prompt, Instructions string
	History              []Call
	Tools                []Definition
}

type Model interface {
	Next(context.Context, Input) (Turn, error)
}

type Limits struct {
	Rounds, Calls, HistoryBytes int
}

type Event struct {
	Round      int
	Tool, Step string
	Rejected   bool
}

type Session struct {
	Model        Model
	Instructions string
	Tools        []Tool
	Limits       Limits

	Observe func(Event) error
	// Optional output contract. Allow one correction in the same history
	// without repeating any previous tool calls.
	CheckAnswer func() error
}

func (s Session) emit(ctx context.Context, e Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.Observe != nil {
		return s.Observe(e)
	}
	return nil
}

func (s Session) Run(ctx context.Context, prompt string) (string, error) {
	if s.Model == nil || s.Limits.Rounds < 1 || s.Limits.Calls < 1 || s.Limits.HistoryBytes < 1 {
		return "", ErrProtocol
	}
	if err := validateTools(s.Tools); err != nil {
		return "", err
	}
	var history []Call
	seen := map[string]bool{}
	used := map[string]int{}
	remaining := s.Limits.HistoryBytes
	corrected := false
	for round := 1; round <= s.Limits.Rounds; round++ {
		if err := s.emit(ctx, Event{Round: round}); err != nil {
			return "", err
		}
		input := Input{Prompt: prompt, Instructions: s.Instructions, History: slices.Clone(history)}
		allowed := make(map[string]Tool)
		// Snapshot permissions before calling the model. A tool cannot grant
		// another call in the same batch a capability it did not have.
		if len(history) < s.Limits.Calls && round < s.Limits.Rounds {
			for _, t := range s.Tools {
				if t.MaxCalls > 0 && used[t.Name] >= t.MaxCalls {
					continue
				}
				if t.Enabled != nil && !t.Enabled(round, s.Limits.Rounds-round) {
					continue
				}
				input.Tools = append(input.Tools, t.Definition)
				allowed[t.Name] = t
			}
		}
		turn, err := s.Model.Next(ctx, input)
		if err != nil {
			return "", err
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if len(turn.Text) > 32000 {
			return "", ErrLimit
		}
		if len(turn.Calls) == 0 {
			if strings.TrimSpace(turn.Text) == "" {
				return "", ErrProtocol
			}
			if s.CheckAnswer != nil {
				if err := s.CheckAnswer(); err != nil {
					if corrected || len(allowed) == 0 || round+1 >= s.Limits.Rounds {
						return "", err
					}
					s.Instructions += "\n" + err.Error()
					corrected = true
					continue
				}
			}
			return turn.Text, nil
		}
		if len(history)+len(turn.Calls) > s.Limits.Calls || len(allowed) == 0 {
			return "", ErrLimit
		}
		// Check the full envelope before any side effects. Never silently replay
		// a call ID, including one repeated across two different turns.
		exclusive := false
		for _, call := range turn.Calls {
			if call.ID == "" || seen[call.ID] || len(call.ID) > 256 || len(call.Name) > 128 || call.Result != "" {
				return "", ErrProtocol
			}
			seen[call.ID] = true
			if len(call.Arguments) > 12000 {
				return "", ErrLimit
			}
			remaining -= len(call.ID) + len(call.Name) + len(call.Arguments)
			if remaining < 0 {
				return "", ErrLimit
			}
			if allowed[call.Name].Exclusive && len(turn.Calls) > 1 {
				exclusive = true
			}
		}
		called := map[string]bool{}
		for _, call := range turn.Calls {
			tool, ok := allowed[call.Name]
			var result Result
			var rejected Rejection
			switch {
			case exclusive:
				rejected = "本轮只允许单独请求一个工具，请根据返回结果再决策"
			case !ok || (tool.MaxCalls > 0 && used[call.Name] >= tool.MaxCalls):
				rejected = "本轮未授权此工具或已达调用上限"
			case tool.OncePerTurn && called[call.Name]:
				rejected = "本轮已执行过该工具，请先检查返回结果再决定是否追加调用"
			case !tool.valid(call.Arguments):
				rejected = Rejection("工具参数与定义不符。" + tool.schemaHint(call.Arguments))
			default:
				if err := s.emit(ctx, Event{Round: round, Tool: call.Name}); err != nil {
					return "", err
				}
				called[call.Name] = true
				used[call.Name]++
				result, err = tool.Run(ctx, call.Arguments)
				if err != nil && !errors.As(err, &rejected) {
					return "", err
				}
			}
			if rejected != "" {
				result = Result{Output: "未执行 · " + string(rejected), Step: "未执行 · " + string(rejected)}
			}
			remaining -= len(result.Output)
			if remaining < 0 || len(result.Output) > 32000 {
				return "", ErrLimit
			}
			if err := s.emit(ctx, Event{Round: round, Tool: call.Name, Step: result.Step, Rejected: rejected != ""}); err != nil {
				return "", err
			}
			if result.Final {
				if !tool.Exclusive {
					return "", fmt.Errorf("%w: final tool must be exclusive", ErrProtocol)
				}
				return result.Output, nil
			}
			call.Result = result.Output
			history = append(history, call)
		}
	}
	return "", ErrLimit
}

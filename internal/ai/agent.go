package ai

import (
	"context"
	"slices"
	"strings"

	"github.com/oliverlorentino/commerce-studio/internal/agent"
	"github.com/oliverlorentino/commerce-studio/internal/agentloop"
)

func parameters(t agentloop.Definition) map[string]any {
	props := map[string]any{}
	required := []string{}
	for field, kind := range t.Fields {
		props[field] = map[string]string{"type": kind}
		if kind == "object[]" {
			props[field] = map[string]any{"type": "array", "items": parameters(agentloop.Definition{Fields: t.Items[field]})}
		}
		if kind == "integer[]" {
			props[field] = map[string]any{"type": "array", "items": map[string]string{"type": "integer"}}
		}
		required = append(required, field)
	}
	slices.Sort(required)
	return map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
}
func definitions(specs []agentloop.Definition) []any {
	var tools []any
	for _, t := range specs {
		schema := parameters(t)
		tools = append(tools, map[string]any{"type": "function", "name": t.Name, "description": t.Description, "strict": true, "parameters": schema})
	}
	return tools
}

type responseEnvelope struct {
	Status string
	Output []responseItem
}

func (c Client) responseParams() map[string]any {
	if c.Provider == DeepSeek {
		// Stateless tool history must not require reasoning tokens to be replayed.
		return map[string]any{"model": "deepseek-flash", "max_output_tokens": 2600, "reasoning": map[string]string{"effort": "none"}}
	}
	return map[string]any{"model": "gpt-4.1-mini", "max_output_tokens": 2600, "store": false}
}

type responseItem struct {
	Type, Name, Arguments string
	CallID                string `json:"call_id"`
	Content               []struct {
		Text        string
		Annotations []struct{ URL string }
	}
	Action struct{ Sources []struct{ URL string } }
}

func (c Client) Next(ctx context.Context, in agent.Input) (agent.Turn, error) {
	prompt, history := in.Prompt, in.History
	input := []map[string]string{{"role": "user", "content": prompt}}
	for _, call := range history {
		input = append(input, map[string]string{"type": "function_call", "call_id": call.ID, "name": call.Name, "arguments": call.Arguments}, map[string]string{"type": "function_call_output", "call_id": call.ID, "output": call.Result})
	}
	body := c.responseParams()
	if len(in.Tools) > 0 {
		body["tools"] = definitions(in.Tools)
	}
	body["input"] = input

	if in.Instructions != "" {
		body["instructions"] = in.Instructions
	}
	var response responseEnvelope
	var turn agent.Turn
	if err := c.post(ctx, "responses", body, &response); err != nil {
		return turn, err
	}
	if response.Status != "completed" {
		return turn, ErrUnavailable
	}
	seen := map[string]bool{}
	for _, item := range response.Output {
		if item.Type == "function_call" {
			if item.CallID == "" || seen[item.CallID] {
				return agent.Turn{}, ErrUnavailable
			}
			seen[item.CallID] = true
			turn.Calls = append(turn.Calls, agent.Call{ID: item.CallID, Name: item.Name, Arguments: item.Arguments})
		}
		if item.Type == "message" {
			for _, part := range item.Content {
				turn.Text += part.Text + "\n"
			}
		}
	}
	turn.Text = strings.TrimSpace(turn.Text)
	return turn, nil
}

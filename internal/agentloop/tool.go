package agentloop

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

type Definition struct {
	Name, Description string
	// All fields are mandatory. The same contract is used on the wire and
	// checked locally before invoking a tool, even for non-strict providers.
	Fields map[string]string
	Items  map[string]map[string]string `json:",omitempty"` // schema of each object[] field
}

type Tool struct {
	Definition
	Exclusive   bool
	OncePerTurn bool // permit other tools in the batch but require feedback before repeating this tool
	MaxCalls    int  // zero inherits the session limit
	Enabled     func(round, roundsLeft int) bool
	Run         func(context.Context, string) (Result, error)
}

type Result struct {
	Output string // visible to the model
	Step   string // safe, concise progress for the user
	Final  bool
}

// Rejection is the only error safe to show the model and user. All other
// errors abort the run; in particular transport failures never auto-retry.
type Rejection string

func (r Rejection) Error() string { return string(r) }

func validateTools(tools []Tool) error {
	seen := map[string]bool{}
	for _, t := range tools {
		if t.Name == "" || t.Run == nil || t.MaxCalls < 0 || seen[t.Name] {
			return ErrProtocol
		}
		seen[t.Name] = true
		for field, fields := range t.Items {
			if t.Fields[field] != "object[]" || len(fields) == 0 {
				return ErrProtocol
			}
			for _, kind := range fields {
				if kind != "integer" && kind != "string" && kind != "number" && kind != "boolean" {
					return ErrProtocol
				}
			}
		}
		for field, kind := range t.Fields {
			switch kind {
			case "object[]":
				if len(t.Items[field]) == 0 {
					return ErrProtocol
				}
			case "string", "integer", "number", "boolean", "integer[]":
			default:
				return ErrProtocol
			}
		}
	}
	return nil
}

func (d Definition) valid(raw string) bool {
	// Decoding into a map alone would silently accept duplicate keys.
	dec := json.NewDecoder(strings.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for dec.More() {
		tok, err := dec.Token()
		name, ok := tok.(string)
		if err != nil || !ok || seen[name] {
			return false
		}
		seen[name] = true
		var target any
		switch d.Fields[name] {
		case "string":
			target = new(string)
		case "integer":
			target = new(int64)
		case "number":
			target = new(float64)
		case "boolean":
			target = new(bool)
		case "object[]":
			target = new([]json.RawMessage)
		case "integer[]":
			target = new([]*int)
		default:
			return false
		}
		var value json.RawMessage
		if dec.Decode(&value) != nil || string(value) == "null" || json.Unmarshal(value, target) != nil {
			return false
		}
		if records, ok := target.(*[]json.RawMessage); ok {
			item := Definition{Fields: d.Items[name]}
			for _, record := range *records {
				if !item.valid(string(record)) {
					return false
				}
			}
		}
		if ids, ok := target.(*[]*int); ok {
			for _, id := range *ids {
				if id == nil {
					return false
				}
			}
		}
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') || len(seen) != len(d.Fields) {
		return false
	}
	return dec.Decode(new(any)) == io.EOF
}

// Explain a schema mismatch with the trusted contract only. Never reflect
// arbitrary argument keys, web snippets or model-provided values into the UI.
func (d Definition) schemaHint(raw string) string {
	var args map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &args) == nil {
		for _, field := range slices.Sorted(maps.Keys(d.Items)) {
			var records []json.RawMessage
			if json.Unmarshal(args[field], &records) != nil {
				continue
			}
			item := Definition{Fields: d.Items[field]}
			for i, row := range records {
				if !item.valid(string(row)) {
					shape, _ := json.Marshal(item.Fields)
					return fmt.Sprintf("%s[%d] 的字段与类型必须恰好为 %s，删除额外字段。", field, i, shape)
				}
			}
		}
	}
	shape, _ := json.Marshal(d.Fields)
	return "根对象需要且仅允许 " + string(shape) + "，不能重复字段或填 null。"
}

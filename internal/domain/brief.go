package domain

import "strings"

// Direction supplements the existing market, channel and product description
// without keeping two independently editable copies of those fields.
type Direction struct {
	Item, Audience, Goal, Constraints, Research string
}

type Brief struct {
	Direction
	Market, Channel, Summary string
}

func (p Product) Brief() Brief {
	b := Brief{Market: p.Market, Channel: p.Channel, Summary: p.Idea}
	if p.Direction != nil {
		b.Direction = *p.Direction
	}
	return b
}

func (b Brief) Validate() error {
	for _, s := range []string{b.Item, b.Market, b.Channel, b.Audience, b.Goal} {
		if len(s) > 900 {
			return ErrInvalid
		}
	}
	if len(b.Summary) > 8000 || len(b.Constraints) > 3000 || len(b.Research) > 1800 {
		return ErrInvalid
	}
	return nil
}

func specific(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "未定", "待定", "暂未确定", "待确认", "未明确", "未知", "未提供", "不限", "不知道", "不确定", "暂无", "无", "tbd", "unknown", "n/a", "null", "-":
		return false
	}
	return true
}
func (b Brief) Ready() bool {
	return b.Validate() == nil && specific(b.Item) && specific(b.Market) && specific(b.Audience) && specific(b.Goal) && specific(b.Summary) && specific(b.Research)
}

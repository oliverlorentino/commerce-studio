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

// A category is enough to investigate competing forms. Choosing a form and
// approving the resulting product brief remain separate user decisions.
func (b Brief) CanExplore() bool {
	return specific(b.Item)
}

// Unknown optional information stays blank. A vague project cannot graduate
// to an actionable brief even if a provider labels it ready.
func (b Brief) Missing() string {
	switch {
	case !specific(b.Item):
		return "你想做的具体商品是什么？可以从一个使用场景说起。"
	case !specific(b.Market):
		return "你想先在哪个国家或地区销售这款商品？"
	case !specific(b.Audience):
		return "谁最可能购买或使用它？比如他们在什么场景下会用到它？"
	case !specific(b.Goal):
		return "这款产品最想替他们解决什么问题，或者带来什么体验？"
	}
	return ""
}
func specific(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "未定", "待定", "暂未确定", "待确认", "未明确", "未知", "未提供", "不限", "不知道", "不确定", "暂无", "无", "tbd", "unknown", "n/a", "null", "-":
		return false
	}
	return true
}
func (b Brief) Ready() bool {
	return b.Validate() == nil && b.Missing() == "" && specific(b.Summary) && specific(b.Research)
}

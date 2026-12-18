package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

// Interpretation has no authority to change a project or issue a web request.
type Interpretation struct {
	Intent   string
	Question string
	domain.Brief
}

var ErrInterpretation = errors.New("invalid project interpretation")

func shouldInterpret(p domain.Product, r domain.Request, recent []domain.Message) bool {
	if r.Mode == "explore" {
		return true
	}
	if r.Mode != "chat" {
		return false
	}
	if r.Stage == "概览" || r.Stage == "需求梳理" || (p.Direction == nil && p.Idea == "" && len(p.Plans)+len(p.Evidence)+len(p.Designs)+len(p.Quotes) == 0) {
		return true
	}
	if n := len(recent); n > 0 {
		return recent[n-1].WorkingBrief() != nil
	}
	return false
}

// Send only project basics and the user's recent requirements to the intake
// pass. Each partial brief carries forward facts from earlier turns.
func interpret(ctx context.Context, model Model, p domain.Product, r domain.Request, recent []domain.Message, progress Progress) (domain.Message, bool, error) {
	question := r.Question
	msg := domain.Message{Question: question}
	type exchange struct {
		User, Assistant string
		Options         []string
	}
	dialogue := []exchange{}
	var working *domain.Brief
	var choices []string
	for _, m := range tail(recent, 4) {
		if m.Draft != nil && m.Draft.Brief != nil && m.Decision != string(domain.Pending) {
			working = nil
			choices = nil
			dialogue = nil
			continue
		}
		if b := m.WorkingBrief(); b != nil {
			working = b
			choices = m.Options
			dialogue = append(dialogue, exchange{clip(m.Question, 3000), clip(m.Answer, 1000), m.Options})
		}
	}
	current := p.Brief()
	current.Summary = clip(current.Summary, 8000)
	data, err := json.Marshal(map[string]any{"本轮显式选择探索": r.Mode == "explore", "项目标题": p.Name, "已确认资料": current, "对话中的需求": working, "近期澄清": dialogue, "本次用户输入": question})
	if err != nil || len(data) > 64000 {
		return msg, true, domain.ErrInvalid
	}
	result, err := model.Interpret(ctx, string(data))
	if err != nil {
		return msg, true, err
	}
	requested := r.Mode == "explore" || researchRequested(question, result.Intent)
	uncertain := unknownChoice.MatchString(compactReply(question))
	explicit := restrictions(question)
	if result.Intent == "other" && !requested && !uncertain && len(explicit) == 0 {
		return msg, false, nil
	}
	switch result.Intent {
	case "clarify", "brief", "offer", "explore", "other":
	default:
		return msg, true, ErrInterpretation
	}
	b := result.Brief
	for _, v := range []*string{&b.Item, &b.Market, &b.Channel, &b.Audience, &b.Goal, &b.Constraints, &b.Summary, &b.Research} {
		*v = strings.TrimSpace(*v)
	}
	if b.Validate() != nil {
		return msg, true, ErrInterpretation
	}
	prev := current
	if working != nil {
		prev = *working
	}
	// A short reply may contain no new facts. Do not drop the known topic.
	if requested || uncertain || result.Intent == "offer" || result.Intent == "explore" || len(explicit) > 0 && result.Intent != "brief" {
		b.Item = cmp.Or(b.Item, prev.Item)
		b.Market = cmp.Or(b.Market, prev.Market)
		b.Channel = cmp.Or(b.Channel, prev.Channel)
		b.Audience = cmp.Or(b.Audience, prev.Audience)
		b.Goal = cmp.Or(b.Goal, prev.Goal)
		carryConstraints(&b, prev, question)
		b.Summary, b.Research = "", ""
		msg.Intake = &b
		if b.Validate() != nil {
			return msg, true, ErrInterpretation
		}
		if !b.CanExplore() {
			msg.Answer = "先给我一个想探索的品类或想解决的问题就可以，不用确定具体商品形式。"
			return msg, true, nil
		}
		if requested {
			research, err := explore(ctx, model, b, question, r.SearchLimit, progress)
			return research, true, err
		}
		switch {
		case len(restrictions(b.Constraints)) > 0:
			msg.Answer = alternativeReply(b, recent, result.Question)
		case uncertain && len(choices) > 0:
			msg.Options = choices
			msg.Answer = "不用急着选。可以先对比上面几个方向的成本、定制难度和使用场景，再决定要验证哪一个。"
		case uncertain:
			msg.Answer = "这个条件先留空。可以把不同形式都纳入调研，看看哪些方向有市场证据支持。"
		default:
			msg.Answer = "可以先不定形式。我可以比较几种商品方向、公开价格和适用场景，再给出建议。点击下方按钮或直接说“先调研”就能开始。"
		}
		return msg, true, nil
	}
	carryConstraints(&b, prev, question)
	if b.Validate() != nil {
		return msg, true, ErrInterpretation
	}
	missing := b.Missing()
	if result.Intent == "clarify" || missing != "" {
		ask := strings.TrimSpace(result.Question)
		if ask == "" || result.Intent == "brief" {
			ask = missing
		}
		if working != nil && b.Item != "" && b.Item == working.Item && b.Audience == working.Audience && b.Market == working.Market && b.Goal == working.Goal {
			ask = "先把还没定的条件留空。可以直接调研几种可行方向，再根据市场证据选择。"
		}
		if ask == "" || len(ask) > 1500 {
			return msg, true, ErrInterpretation
		}
		b.Summary, b.Research = "", ""
		msg.Intake = &b
		msg.Answer = ask
		return msg, true, nil
	}
	if !b.Ready() {
		return msg, true, ErrInterpretation
	}
	msg.Answer = "我把你的想法整理成了这份需求。你可以直接补充或纠正，也可以确认后写入项目需求。"
	msg.Draft = &domain.Proposal{Brief: &b}
	msg.Decision = string(domain.Pending)
	return msg, true, nil
}

package agent

import (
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
	if r.Mode != "chat" {
		return false
	}
	if r.Stage == "概览" || (p.Direction == nil && p.Idea == "" && len(p.Plans)+len(p.Evidence)+len(p.Designs)+len(p.Quotes) == 0) {
		return true
	}
	if n := len(recent); n > 0 {
		return recent[n-1].WorkingBrief() != nil
	}
	return false
}

// Send only project basics and the user's recent requirements to the intake
// pass. Each partial brief carries forward facts from earlier turns.
func interpret(ctx context.Context, model Model, p domain.Product, question string, recent []domain.Message) (domain.Message, bool, error) {
	msg := domain.Message{Question: question}
	type exchange struct{ User, Assistant string }
	dialogue := []exchange{}
	var working *domain.Brief
	for _, m := range tail(recent, 4) {
		if m.Draft != nil && m.Draft.Brief != nil && m.Decision != string(domain.Pending) {
			working = nil
			dialogue = nil
			continue
		}
		if b := m.WorkingBrief(); b != nil {
			working = b
			dialogue = append(dialogue, exchange{clip(m.Question, 3000), clip(m.Answer, 1000)})
		}
	}
	current := p.Brief()
	current.Summary = clip(current.Summary, 8000)
	data, err := json.Marshal(map[string]any{"项目标题": p.Name, "已确认资料": current, "对话中的需求": working, "近期澄清": dialogue, "本次用户输入": question})
	if err != nil || len(data) > 64000 {
		return msg, true, domain.ErrInvalid
	}
	result, err := model.Interpret(ctx, string(data))
	if err != nil {
		return msg, true, err
	}
	if result.Intent == "other" {
		return msg, false, nil
	}
	if result.Intent != "clarify" && result.Intent != "brief" {
		return msg, true, ErrInterpretation
	}
	b := result.Brief
	for _, v := range []*string{&b.Item, &b.Market, &b.Channel, &b.Audience, &b.Goal, &b.Constraints, &b.Summary, &b.Research} {
		*v = strings.TrimSpace(*v)
	}
	if b.Validate() != nil {
		return msg, true, ErrInterpretation
	}
	missing := b.Missing()
	if result.Intent == "clarify" || missing != "" {
		ask := strings.TrimSpace(result.Question)
		if ask == "" || result.Intent == "brief" {
			ask = missing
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
	msg.Answer = "我把你的想法整理成了这份需求。你可以直接补充或纠正，也可以确认后写入概览。"
	msg.Draft = &domain.Proposal{Brief: &b}
	msg.Decision = string(domain.Pending)
	return msg, true, nil
}

package agent

import (
	"errors"
	"regexp"
	"strings"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

var ErrExcluded = errors.New("no eligible sources after applying product exclusions")

// Constraints also contains private business information. Translate only known
// public product categories into search rules, never the surrounding text.
type exclusion struct {
	label, hint string
	terms       *regexp.Regexp
}
type filters []exclusion

var categories = filters{
	{"骨灰类", "urns, cremation, ashes, cremains", regexp.MustCompile(`(?i)骨灰|遺灰|遗灰|火葬|\b(?:urns?|cremation|cremains|ashes|ash[ -]holder|holds? ash)\b`)},
	{"首饰", "jewelry, necklaces, bracelets, earrings", regexp.MustCompile(`(?i)首饰|珠宝|\b(?:jewell?ery|necklaces?|bracelets?|earrings?)\b`)},
	{"钥匙扣", "keychains, keyrings", regexp.MustCompile(`(?i)钥匙扣|钥匙链|\bkey[ -]?(?:chains?|rings?)\b`)},
	{"玻璃", "glass", regexp.MustCompile(`(?i)玻璃|\bglass\b`)},
	{"塑料", "plastic", regexp.MustCompile(`(?i)塑料|塑胶|\bplastics?\b`)},
	{"皮革", "leather", regexp.MustCompile(`(?i)皮革|真皮|\bleather\b`)},
	{"陶瓷", "ceramic, porcelain", regexp.MustCompile(`(?i)陶瓷|\b(?:ceramics?|porcelain)\b`)},
}

var (
	rejectPrefix       = regexp.MustCompile(`(?i)(?:排除|不想要?|不要|不考虑|不需要|避免|拒绝|不含|禁止|不涉及|不接受|不做|不选|不带|不使用|去掉|\b(?:exclude|without|avoid|no)\s+)\s*[：:]?\s*`)
	clauseBoundary     = regexp.MustCompile(`[，,。；;！？!?\n]|但是|换成|改成|只要|保留|希望|想做|可以考虑|还想要|只考虑`)
	undoPrefix         = regexp.MustCompile(`(?:不再|不用|无需|不要|取消|解除|不必)\s*(?:排除|避免|禁止)`)
	negativeSearchTerm = regexp.MustCompile(`(?:^|\s)-[\p{L}]+\b`)
)

func restrictions(text string) filters {
	var out filters
	for _, clause := range clauseBoundary.Split(text, -1) {
		if undoPrefix.MatchString(clause) || strings.Contains(clause, "不排除") {
			continue
		}
		loc := rejectPrefix.FindStringIndex(clause)
		if loc == nil {
			continue
		}
		for _, rule := range categories {
			if rule.terms.MatchString(clause[loc[1]:]) {
				out = out.merge(filters{rule})
			}
		}
	}
	return out
}
func (f filters) merge(extra filters) filters {
	for _, next := range extra {
		found := false
		for _, old := range f {
			if next.label == old.label {
				found = true
				break
			}
		}
		if !found {
			f = append(f, next)
		}
	}
	return f
}

// Keep restrictions through short follow-ups. Do not reintroduce a
// restriction after an explicit request to remove it or a topic change.
func carryConstraints(b *domain.Brief, prev domain.Brief, question string) {
	rules := restrictions(question)
	if sameTopic(*b, prev) && !undoPrefix.MatchString(question) {
		if b.Constraints == "" {
			b.Constraints = prev.Constraints
		}
		rules = rules.merge(restrictions(prev.Constraints))
	}
	for _, rule := range rules {
		if !restrictions(b.Constraints).blocked(rule.label) {
			if b.Constraints != "" {
				b.Constraints += "；"
			}
			b.Constraints += "排除" + rule.label
		}
	}
}
func (f filters) labels() string {
	var labels []string
	for _, rule := range f {
		labels = append(labels, rule.label)
	}
	return strings.Join(labels, "、")
}
func (f filters) blocked(s string) bool {
	for _, rule := range f {
		if rule.terms.MatchString(s) {
			return true
		}
	}
	return false
}
func (f filters) rejectHit(hit SearchHit) bool {
	if len(f) == 0 {
		return false
	}
	return f.blocked(hit.Title + " " + hit.Excerpt)
}
func (f filters) plannerPrompt() string {
	if len(f) == 0 {
		return ""
	}
	var terms []string
	for _, rule := range f {
		terms = append(terms, rule.label+" ("+rule.hint+")")
	}
	return "\n硬性排除：" + strings.Join(terms, "；") + "。只用其他商品形态的正向关键词检索，不得将被排除的词作为检索目标。无合格来源且还有次数时换一个方向。"
}

// EligibleResearch also checks old checkpoints written before filtering was
// introduced. Keep the original evidence and receipt order intact in storage.
func EligibleResearch(input domain.ResearchInput) domain.ResearchInput {
	f := restrictions(input.Brief.Constraints).merge(restrictions(input.Question))
	if len(f) == 0 {
		return input
	}
	hits := input.Hits
	input.Hits = nil
	for _, hit := range hits {
		if !f.rejectHit(hit) {
			input.Hits = append(input.Hits, hit)
		}
	}
	return input
}

func sameTopic(a, b domain.Brief) bool {
	return a.Item != "" && a.Item == b.Item && a.Market == b.Market && a.Channel == b.Channel
}

// Options are suggestions from a previous report, never fresh evidence.
func Alternatives(b domain.Brief, previous domain.Message) []string {
	if previous.Intake == nil || !sameTopic(b, *previous.Intake) || len(previous.Sources) == 0 {
		return nil
	}
	f := restrictions(b.Constraints)
	if len(f) == 0 {
		return nil
	}
	var names []string
	for _, name := range previous.Options {
		if !f.blocked(name) {
			names = append(names, name)
		}
	}
	return names
}

func alternativeReply(b domain.Brief, recent []domain.Message, suggestion string) string {
	f := restrictions(b.Constraints)
	lead := "已排除" + f.labels() + "。"
	for i := len(recent) - 1; i >= 0; i-- {
		if names := Alternatives(b, recent[i]); len(names) > 0 {
			return lead + "之前的调研里还有" + strings.Join(names, "、") + "。可以先从这几种里选，也可以补查其他方向。"
		}
	}
	suggestion = strings.TrimSpace(suggestion)
	if validText(suggestion, 1000) && !f.blocked(suggestion) {
		return lead + "以下方向还需要验证。" + suggestion
	}
	return lead + "可以换一种使用场景或商品形式继续比较。"
}

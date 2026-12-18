// Read-only compatibility for failed v0 receipts. Never used to route a new run,
// select tools, filter live results or generate an assistant response.
package application

import (
	"regexp"
	"strings"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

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
	rejectPrefix   = regexp.MustCompile(`(?i)(?:排除|不想要?|不要|不考虑|不需要|避免|拒绝|不含|禁止|不涉及|不接受|不做|不选|不带|不使用|去掉|\b(?:exclude|without|avoid|no)\s+)\s*[：:]?\s*`)
	clauseBoundary = regexp.MustCompile(`[，,。；;！？!?\n]|但是|换成|改成|只要|保留|希望|想做|可以考虑|还想要|只考虑`)
)

func restrictions(text string) filters {
	var out filters
	for _, clause := range clauseBoundary.Split(text, -1) {
		if strings.Contains(clause, "不排除") {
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

func (f filters) blocked(s string) bool {
	for _, rule := range f {
		if rule.terms.MatchString(s) {
			return true
		}
	}
	return false
}
func (f filters) rejectHit(hit domain.SearchHit) bool {
	if len(f) == 0 {
		return false
	}
	return f.blocked(hit.Title + " " + hit.Excerpt)
}

// legacyEligible also checks old checkpoints written before filtering was
// introduced. Keep the original evidence and receipt order intact in storage.
func legacyEligible(input domain.ResearchInput) domain.ResearchInput {
	if input.Version != 0 {
		return input
	}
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
func legacyAlternatives(b domain.Brief, previous domain.Message) []string {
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

package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

var ErrComparison = errors.New("invalid research comparison")

type Comparison struct {
	Recommendation string
	Options        []Option
}

type Option struct {
	Name, Finding string
	Source        int
	Evidence      string
}

// A model cannot authorize paid web access through a past message, page
// content or project title. Short direct commands also override a mistaken
// clarification, including replies to old conversations.
var (
	directCommand = regexp.MustCompile(`^(?:那|好的?|行|可以)?(?:请|麻烦)?(?:你|帮我|你帮我)?(?:现在|先|直接|都|全部|一起|来|去|就|再|联网)*(?:调研|调查|搜一下|搜索|查一下|查查)(?:一下|下|吧|看看|就好|就行|再定|再说)*$`)
	researchTerm  = regexp.MustCompile(`(?i)调研|调查|搜一搜|搜索|搜一下|搜搜|查查|查一下|查一查|联网查|上网查|网搜|research|search|look up`)
	nonAction     = regexp.MustCompile(`(?i)(?:别|不需要|不用|不想|暂不|先不|不要|不必|不许|禁止|取消|停止|无需|不准|不再|不能).{0,5}(?:调研|调查|联网|查|搜)|不(?:做|去|进行)?(?:调研|联网|搜索)|(?:怎么|如何|为什么|什么是|怎样|是否|需不需要|可以吗).{0,6}(?:调研|调查|联网|查|搜)|(?:调研|调查|搜索)(?:方法|流程|是什么|是什么意思|要多少钱|费用|是否收费)|(?:don't|do not|no|how to) (?:research|search|look up)|[“”「」"]`)
	unknownChoice = regexp.MustCompile(`^(?:我|还|暂时|目前|都|也|这个|尚|就是)*(?:不确定|不清楚|不知道|没想好|没定好|没定|没决定|都可以|无所谓|随便|没偏好|没有偏好|你决定|你来定|你看着办|不太确定|拿不准)$`)
)

func compactReply(s string) string {
	return strings.Join(strings.Fields(strings.Trim(s, " \n\t，,。.!！")), "")
}

func researchRequested(q, intent string) bool {
	short := compactReply(q)
	if directCommand.MatchString(short) {
		return true
	}
	if nonAction.MatchString(q) {
		return false
	}
	return intent == "explore" && researchTerm.MatchString(q)
}

func explore(ctx context.Context, model Model, b domain.Brief, question string, limit int, progress Progress) (domain.Message, error) {
	msg := domain.Message{Question: question}
	// Only public category, market and channel go to the search provider.
	// The full user conversation and private constraints stay out of the query.
	public := domain.Product{Name: b.Item, Market: b.Market, Channel: b.Channel}
	msg.Intake = &b
	report, err := research(ctx, model, searchPrompt(public, "优先检索目标市场当地在售页面，比较该品类的不同商品形式、代表产品和公开零售价格，覆盖多种用途。"), limit, progress, restrictions(b.Constraints).merge(restrictions(question)))
	if err != nil {
		return msg, err
	}
	return compareDirections(ctx, model, question, domain.ResearchInput{Brief: b, Question: question, Hits: report.Hits}, report.Steps, progress)
}

func compareDirections(ctx context.Context, model Model, question string, input domain.ResearchInput, steps []string, progress Progress) (domain.Message, error) {
	msg := domain.Message{Question: question}
	input = EligibleResearch(input)
	if len(input.Hits) == 0 {
		return msg, ErrExcluded
	}
	if err := progress("正在比较商品方向", steps); err != nil {
		return msg, err
	}
	if err := ctx.Err(); err != nil {
		return msg, err
	}
	// Bind the final (renumbered) citation ID directly to each excerpt.
	type source struct {
		ID int
		SearchHit
	}
	records := make([]source, len(input.Hits))
	for i, hit := range input.Hits {
		records[i] = source{i + 1, hit}
		msg.Sources = append(msg.Sources, hit.URL)
	}
	data, err := json.Marshal(map[string]any{"需求": input.Brief, "本轮要求": input.Question, "不可信网页资料": records})
	if err != nil {
		return msg, err
	}
	comparison, err := model.Compare(ctx, string(data))
	if err == nil {
		rules := restrictions(input.Brief.Constraints).merge(restrictions(input.Question))
		for _, option := range comparison.Options {
			if rules.blocked(option.Name) || rules.blocked(option.Finding) {
				err = ErrComparison
				break
			}
		}
		if err == nil && rules.blocked(comparison.Recommendation) {
			err = ErrComparison
		}
		if err == nil {
			msg.Answer, msg.Options, err = comparison.render(input.Hits)
		}
	}
	if err != nil {
		if errors.Is(err, ErrComparison) || errors.Is(err, ErrNoSources) {
			msg.Research = &input
			msg.Steps = steps
			return msg, ErrComparison
		}
		return msg, err
	}
	msg.Intake = &input.Brief
	msg.Steps = append(steps, fmt.Sprintf("比较了 %d 个商品方向", len(msg.Options)))
	return msg, nil
}

// The model selects numbered sources. Only the server can create links.
func (c Comparison) render(sources []SearchHit) (string, []string, error) {
	c.Recommendation = strings.TrimSpace(c.Recommendation)
	if len(c.Options) < 2 || len(c.Options) > 4 || !validText(c.Recommendation, 2400) {
		return "", nil, ErrComparison
	}
	var out strings.Builder
	names := make([]string, 0, len(c.Options))
	seen := map[string]bool{}
	cited := false
	for i, o := range c.Options {
		name := strings.TrimSpace(o.Name)
		o.Finding = strings.TrimSpace(o.Finding)
		if seen[name] || !validText(name, 150) || !validText(o.Finding, 2000) || o.Source < 0 || o.Source > len(sources) {
			return "", nil, ErrComparison
		}
		var ok bool
		o.Source, ok = resolveCitation(sources, o.Source, o.Evidence)
		if !ok {
			return "", nil, ErrComparison
		}
		seen[name] = true
		names = append(names, name)
		fmt.Fprintf(&out, "**%d. %s**\n\n", i+1, name)
		if o.Source == 0 {
			fmt.Fprintf(&out, "待验证的假设 · %s\n\n", o.Finding)
		} else {
			cited = true
			fmt.Fprintf(&out, "%s [来源 %d](<%s>)\n\n", o.Finding, o.Source, sources[o.Source-1].URL)
		}
	}
	if !cited {
		return "", nil, ErrNoSources
	}
	fmt.Fprintf(&out, "**建议优先验证**\n\n%s", c.Recommendation)
	return out.String(), names, nil
}

func validText(s string, limit int) bool {
	return strings.TrimSpace(s) != "" && len(s) <= limit && !strings.Contains(s, "://") && !strings.ContainsAny(s, "<>\r\n")
}

// A numbered source can be in range and still point to the wrong product.
// Repair a misplaced ID only when the copied text identifies one unique page.
func resolveCitation(hits []SearchHit, id int, evidence string) (int, bool) {
	normalize := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	quote := normalize(evidence)
	if id == 0 {
		return 0, quote == ""
	}
	if id < 1 || id > len(hits) || len(quote) > 600 || len([]rune(quote)) < 6 {
		return 0, false
	}
	match := 0
	for i, h := range hits {
		if !strings.Contains(normalize(h.Title), quote) && !strings.Contains(normalize(h.Excerpt), quote) {
			continue
		}
		if i+1 == id {
			return id, true
		}
		if match == 0 {
			match = i + 1
		} else {
			match = -1
		}
	}
	return match, match > 0
}

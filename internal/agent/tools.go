// Package agent coordinates model decisions and local product tools.
// A run only produces proposals. The project is updated after a user decision.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/oliverlorentino/commerce-studio/internal/agentloop"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

type Tool struct {
	Name, Description string
	Fields            map[string]string
	handle            func(*Change, string) (string, error)
}

var Tools = []Tool{
	{"calculate_profit", "按已保存的成本计算贡献利润、利润目标和可接受的最高生产成本。", nil, (*Change).calculateProfit},
	{"compare_quotes", "用每条报价分别重算利润，保留工艺和版本差异。", nil, (*Change).compareQuotes},
	{"propose_evidence", "提议新增一条竞品记录。Source 必须逐字引用本次搜索返回的网址。Price 为整数美分，没有可靠美元价格时填 0。", map[string]string{"Name": "string", "SKU": "string", "Price": "integer", "Finding": "string", "Source": "string"}, (*Change).proposeEvidence},
	{"propose_plan", "提议新增一个独立命名的商品方案。Height 为毫米。Spec 写明依据、假设及风险。", map[string]string{"Name": "string", "Height": "number", "Material": "string", "Process": "string", "Customization": "string", "Spec": "string"}, (*Change).proposePlan},
	{"propose_design", "基于最新模型提出一个新版本，仅允许改主体高度 Height（毫米）、附加底座直径 Base（0 或 30 至 500 毫米）与英文数字刻字 Label（最多 16 字符）。无主体时仅能生成底座。", map[string]string{"Name": "string", "Height": "number", "Base": "number", "Label": "string"}, (*Change).proposeDesign},
}

type Change struct {
	Product domain.Product
	Draft   domain.Proposal
	Steps   []string
	Sources []string
}

func (c *Change) AddSource(link string) {
	if len(link) > 2048 {
		return
	}
	u, err := url.Parse(link)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return
	}
	for _, s := range c.Sources {
		if s == link {
			return
		}
	}
	if len(c.Sources) < 30 {
		c.Sources = append(c.Sources, link)
	}
}
func (c *Change) margin(price int64) string {
	costs := c.Product.Costs
	costs.Production = price
	if costs.Sale <= 0 {
		return "请先保存售价。"
	}
	r, err := costs.Calculate()
	if err != nil {
		return "请检查已保存的费率。"
	}
	return fmt.Sprintf("按已保存的假设，售价 $%.2f，生产 $%.2f，变动成本 $%.2f，贡献利润 $%.2f（%.1f%%）。目标利润率 %.1f%%，生产成本上限 $%.2f，最低售价 $%.2f。未填费用按零计。", float64(costs.Sale)/100, float64(price)/100, float64(r.Total)/100, float64(r.Contribution)/100, 100*float64(r.Contribution)/float64(costs.Sale), float64(costs.Target)/100, float64(r.Ceiling)/100, float64(r.Minimum)/100)
}
func (c *Change) quotes() string {
	if len(c.Product.Quotes) == 0 {
		return "项目还没有报价，请先在供应链与成本中录入。"
	}
	var lines []string
	for _, q := range c.Product.Quotes {
		lines = append(lines, fmt.Sprintf("%s · %s · %s · %s · 起订 %d 件 · %d 天\n%s", q.Supplier, q.Plan, q.Design, q.Process, q.MOQ, q.Days, c.margin(q.Price)))
	}
	return strings.Join(lines, "\n\n")
}

var lettering = regexp.MustCompile("^[A-Za-z0-9 ]{0,16}$")

func (c *Change) Execute(name string, raw string) (string, error) {
	for _, tool := range Tools {
		if name != tool.Name {
			continue
		}
		var args map[string]json.RawMessage
		if len(raw) > 12000 || json.Unmarshal([]byte(raw), &args) != nil || args == nil || len(args) != len(tool.Fields) {
			return "", fmt.Errorf("工具参数与定义不符")
		}
		for field := range tool.Fields {
			if value, ok := args[field]; !ok || string(value) == "null" {
				return "", fmt.Errorf("缺少必填参数 %s", field)
			}
		}
		return tool.handle(c, raw)
	}
	return "", fmt.Errorf("未注册的工具")
}
func (c *Change) proposed(step string) (string, error) {
	c.Steps = append(c.Steps, step)
	return step + "，待用户确认", nil
}
func (c *Change) calculateProfit(raw string) (string, error) {
	c.Steps = append(c.Steps, "计算单件利润")
	return c.margin(c.Product.Costs.Production), nil
}
func (c *Change) compareQuotes(raw string) (string, error) {
	c.Steps = append(c.Steps, "逐笔比较报价")
	return c.quotes(), nil
}
func (c *Change) proposeEvidence(raw string) (string, error) {
	var e domain.Evidence
	if json.Unmarshal([]byte(raw), &e) != nil || strings.TrimSpace(e.Name) == "" || e.Price < 0 || e.Price > 100000000 || len(c.Draft.Evidence) >= 8 {
		return "", fmt.Errorf("检查竞品名称、价格，每次最多 8 条")
	}
	found := false
	for _, source := range c.Sources {
		if e.Source == source {
			found = true
			break
		}
	}
	if !found {
		return "", fmt.Errorf("只能引用本次检索来源，无法核实时请说明缺失信息")
	}
	for _, list := range [][]domain.Evidence{c.Product.Evidence, c.Draft.Evidence} {
		for _, old := range list {
			if old.Source == e.Source && old.SKU == e.SKU {
				return "", fmt.Errorf("已有相同来源及规格")
			}
		}
	}
	e.Finding = "待核实 · " + e.Finding
	c.Draft.Evidence = append(c.Draft.Evidence, e)
	return c.proposed("整理竞品 · " + e.Name)
}
func (c *Change) proposePlan(raw string) (string, error) {
	var p domain.Plan
	if json.Unmarshal([]byte(raw), &p) != nil || strings.TrimSpace(p.Name) == "" || p.Height <= 0 || p.Height > 10000 || len(c.Draft.Plans) >= 3 {
		return "", fmt.Errorf("方案需要名称和有效高度，每次最多 3 项")
	}
	for _, list := range [][]domain.Plan{c.Product.Plans, c.Draft.Plans} {
		for _, old := range list {
			if strings.TrimSpace(p.Name) == strings.TrimSpace(old.Name) {
				return "", fmt.Errorf("方案重名，请换一个名称")
			}
		}
	}
	c.Draft.Plans = append(c.Draft.Plans, p)
	return c.proposed("拟定方案 · " + p.Name)
}
func (c *Change) proposeDesign(raw string) (string, error) {
	var args struct {
		Name, Label  string
		Height, Base float64
	}
	if json.Unmarshal([]byte(raw), &args) != nil || strings.TrimSpace(args.Name) == "" || args.Height <= 0 || args.Height > 10000 || args.Base > 500 || (args.Base != 0 && args.Base < 30) || !lettering.MatchString(args.Label) || c.Draft.Design != nil {
		return "", fmt.Errorf("请检查高度、底座、英文刻字，每次限一个版本")
	}
	var d domain.Design
	if n := len(c.Product.Designs); n > 0 {
		d = c.Product.Designs[n-1]
	}
	if args.Base == 0 && (args.Label != "" || d.Model == "" && c.Product.Sample == "") {
		return "", fmt.Errorf("刻字或无主体时需要底座")
	}
	d.Name = args.Name
	d.Base = args.Base
	d.Height = args.Height
	d.Label = args.Label
	d.Note = "参数修改稿，需核实尺寸、连接和刻字位置。"
	if d.Plan == "" {
		d.Plan = c.Product.Name
		if c.Product.Choice >= 0 {
			d.Plan = c.Product.Plans[c.Product.Choice].Name
		}
	}
	c.Draft.Design = &d
	return c.proposed("准备模型参数 · " + d.Name)
}

// Enforce capabilities in the executor as well as the prompt. The research
// subtask owns web access. The business loop can only consume selected facts.
func (c *Change) permitted(name, stage, mode string) bool {
	switch name {
	case "calculate_profit", "compare_quotes":
		return true
	case "propose_evidence":
		return len(c.Sources) > 0
	case "propose_plan":
		return mode == "search" || stage == "商品方案" || stage == "供应链与成本" || stage == "设计空间"
	case "propose_design":
		return stage == "设计空间"
	default:
		return false
	}
}

func (c *Change) bind(stage, mode string) []agentloop.Tool {
	var out []agentloop.Tool
	for _, t := range Tools {
		if !c.permitted(t.Name, stage, mode) {
			continue
		}
		out = append(out, agentloop.Tool{
			Definition: agentloop.Definition{Name: t.Name, Description: t.Description, Fields: t.Fields},
			Run: func(_ context.Context, raw string) (agentloop.Result, error) {
				output, err := t.handle(c, raw)
				if err != nil {
					return agentloop.Result{}, agentloop.Rejection(err.Error())
				}
				return agentloop.Result{Output: output, Step: c.Steps[len(c.Steps)-1]}, nil
			},
		})
	}
	return out
}

package agent

import (
	"encoding/json"
	"fmt"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

// BudgetDraft uses the same calculations as the supply view, including rate-based fees.
func (c *Change) BudgetDraft(question string) (domain.Message, error) {
	p := c.Product
	msg := domain.Message{Question: question}
	msg.Answer, _ = c.Execute("calculate_profit", "{}")
	msg.Steps = c.Steps
	if p.Choice < 0 || p.Costs.Sale == 0 {
		msg.Answer += "\n先选定商品方案并保存售价，才能按预算生成询价规格。"
		return msg, nil
	}
	budget, err := p.Costs.Calculate()
	if err != nil {
		return msg, err
	}
	if budget.Ceiling <= 0 {
		msg.Answer += "\n当前售价无法覆盖其他费用和目标利润，请先复核定价。"
		return msg, nil
	}
	plan := p.Plans[p.Choice]
	plan.Name = fmt.Sprintf("%s · 成本验证 %d", plan.Name, len(p.Plans)+1)
	plan.Spec = fmt.Sprintf("售价 $%.2f，目标利润率 %.1f%%，单件生产预算上限 $%.2f。请核实材料用量、后处理和定制附加费。", float64(p.Costs.Sale)/100, float64(p.Costs.Target)/100, float64(budget.Ceiling)/100)
	if len(p.Quotes) > 0 {
		comparisons, _ := c.Execute("compare_quotes", "{}")
		msg.Answer += "\n\n" + comparisons
	}
	data, err := json.Marshal(plan)
	if err != nil {
		return msg, err
	}
	result, err := c.proposePlan(string(data))
	if err != nil {
		return msg, err
	}
	c.Steps = append(c.Steps, result.Step)
	msg.Steps = c.Steps
	msg.Draft = &c.Draft
	msg.Decision = "pending"
	return msg, nil
}

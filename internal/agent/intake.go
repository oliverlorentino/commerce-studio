package agent

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/oliverlorentino/commerce-studio/internal/agentloop"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

func workingBrief(p domain.Product, history []domain.Message) domain.Brief {
	for i := len(history) - 1; i >= 0; i-- {
		m := history[i]
		if b := m.WorkingBrief(); b != nil {
			return *b
		}
		if m.Draft != nil && m.Draft.Brief != nil {
			break
		}
	}
	return p.Brief()
}

func (s *sessionState) requirementTool(proposal bool) agentloop.Tool {
	d := agentloop.Definition{Name: "update_requirements", Description: "记录讨论中的完整需求快照，合并新旧信息，保留限制。允许不完整，未知字段填空字符串。不会写入项目。",
		Fields: map[string]string{"Item": "string", "Market": "string", "Channel": "string", "Audience": "string", "Goal": "string", "Constraints": "string", "Summary": "string", "Research": "string"}}
	if proposal {
		d.Name = "propose_requirements"
		d.Description = "提交完整需求供用户确认，单独审批。必填商品 Item、市场 Market、客群 Audience、目标 Goal、摘要 Summary 和调研问题 Research。渠道和限制未知可留空。"
	}
	return agentloop.Tool{Definition: d, Exclusive: proposal, OncePerTurn: true,
		Enabled: func(_, _ int) bool { return s.Draft.Brief == nil && (!proposal || !s.hasEdits()) },
		Run: func(_ context.Context, raw string) (agentloop.Result, error) {
			var b domain.Brief
			if err := json.Unmarshal([]byte(raw), &b); err != nil {
				return agentloop.Result{}, err
			}
			for _, v := range []*string{&b.Item, &b.Market, &b.Channel, &b.Audience, &b.Goal, &b.Constraints, &b.Summary, &b.Research} {
				*v = strings.TrimSpace(*v)
			}
			if b.Validate() != nil || b == (domain.Brief{}) {
				return agentloop.Result{}, agentloop.Rejection("需求为空或字段过长，请检查快照")
			}
			if proposal && !b.Ready() {
				return agentloop.Result{}, agentloop.Rejection("缺少有效的商品、市场、客群、目标、摘要或调研问题。信息不足可以只更新讨论快照。")
			}
			s.brief = b
			if proposal {
				s.Draft.Brief = &b
				s.message.Intake = nil
				return agentloop.Result{Output: "需求草稿待确认", Step: "整理需求草稿"}, nil
			}
			s.message.Intake = &b
			return agentloop.Result{Output: "已更新本轮讨论的需求快照", Step: "整理讨论中的需求"}, nil
		}}
}

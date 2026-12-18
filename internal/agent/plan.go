package agent

import (
	"context"
	"encoding/json"
	"maps"
	"strings"

	"github.com/oliverlorentino/commerce-studio/internal/agentloop"
)

// Explicit deliverable selected by the user, independent of which page is open.
const planInstructions = `用户选择生成商品方案。目标是可供确认、询价和打样的商品规格。依据已选方向、调研和用户约束，调用 propose_plan 提交 1 至 3 个方案。Width、Depth、Height 分别为 X、Y、Z 外形尺寸。Floor 是底面以上最低的平底盲槽或凹腔底厚，等于总高减槽深，沿 X 或 Y 贯穿侧面的开放槽仍有底板，Floor 需填写剩余底板厚度。仅当没有槽、腔或只有贯穿 Z 轴的通孔时才填 0。Height 表示平放时 Z 方向的总高度或板材厚度（毫米），Spec 中明确 XYZ 外形尺寸。请检查各轴的排布能否容纳所有特征，区分槽的延伸轴和间距轴。每个方案给出名称、毫米尺寸、材质、工艺、定制方式和可验证的卖点。在 Spec 中说明尺寸含义、依据、风险和待验证项。合理估计应标为打样假设。只有缺少关键目标而无法拟案时才用 ask_user 提问。完成后简述取舍并提醒用户确认。`

func (s *sessionState) planTools() []agentloop.Tool {
	var tools []agentloop.Tool
	for _, tool := range s.bind() {
		switch tool.Name {
		case "propose_plan":
			tool.Fields = maps.Clone(tool.Fields)
			for _, name := range []string{"Width", "Depth", "Floor"} {
				tool.Fields[name] = "number"
			}
			tool.Description += " Width/Depth/Height 是外形 XYZ 毫米。Floor 填平底凹腔或槽底剩余厚度（包括两端开口的槽），若没有则填 0。"
			tools = append(tools, tool)
		case "calculate_profit", "compare_quotes":
			tools = append(tools, tool)
		}
	}
	return append(tools, s.questionTool())
}
func (s *sessionState) questionTool() agentloop.Tool {
	return agentloop.Tool{
		Definition: agentloop.Definition{Name: "ask_user", Description: "缺少关键输入或工具无法实现所需结构时，单独调用以澄清关键问题，结束本轮。", Fields: map[string]string{"Question": "string"}},
		Exclusive:  true, Enabled: func(_, _ int) bool { return len(s.Draft.Plans) == 0 },
		Run: func(_ context.Context, raw string) (agentloop.Result, error) {
			var args struct{ Question string }
			if err := json.Unmarshal([]byte(raw), &args); err != nil {
				return agentloop.Result{}, err
			}
			if strings.TrimSpace(args.Question) == "" {
				return agentloop.Result{}, agentloop.Rejection("问题不能为空")
			}
			return agentloop.Result{Output: args.Question, Step: "等待补充商品目标", Final: true}, nil
		}}
}

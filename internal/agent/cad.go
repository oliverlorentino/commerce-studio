package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/oliverlorentino/commerce-studio/internal/agentloop"
	"github.com/oliverlorentino/commerce-studio/internal/cad"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

var ErrMissingCAD = errors.New("尚未生成 CAD。请按已采用的方案调用 propose_cad，或在确实无法建模时调用 ask_user 说明障碍和所需的调整。")

const cadInstructions = "当前交付是选定方案的单个可制造零件的 STEP 草稿。请基于需求、已选方案和工艺，用 propose_cad 建模，优先保留功能结构和指定尺寸。以选定方案的 Height 为成品 Z 向总高度，底面在 Z=0。记录打样假设、遗漏的外购件和风险。不支持的复杂曲面或多件装配应使用 ask_user 提议具体的拆件或简化选择，不要用无关的底座替代主体。只使用可用工具。"

func (s *sessionState) cadTool() agentloop.Tool {
	return agentloop.Tool{
		Definition: agentloop.Definition{Name: "propose_cad",
			Description: "创建单个连通实体并验证 STEP，成功即结束，单独调用。单位 mm。Features 顺序执行 1 至 16 个圆角矩形拉伸。Op 为 add 并集或 cut 切除。首项 add。X,Y 是截面中心，Z 是拉伸起点，Width 沿 X，Depth 沿 Y，Height 沿正 Z。Radius=0 为直角，等于宽深一半时为圆孔或圆柱。通孔切刀可两端各超出 1 mm。等宽贯穿直槽用 Radius=0 的矩形切刀，不能把外壁圆角复制给槽口。沿 Y 贯穿的槽在 X 轴排列，宽度沿 X，沿 X 贯穿则反之。盲槽和内腔底面 Z 须精确等于要求的底厚 Floor，切刀仅在顶部超出。Note 写结构、关键尺寸和待验证点。",
			Fields:      map[string]string{"Name": "string", "Note": "string", "Features": "object[]"},
			Items:       map[string]map[string]string{"Features": {"Op": "string", "X": "number", "Y": "number", "Z": "number", "Width": "number", "Depth": "number", "Height": "number", "Radius": "number"}}},
		Exclusive: true, MaxCalls: 4, Run: s.proposeCAD}
}

func (s *sessionState) proposeCAD(ctx context.Context, raw string) (agentloop.Result, error) {
	var a struct {
		Name, Note string
		Features   []domain.Feature
	}
	if json.Unmarshal([]byte(raw), &a) != nil || strings.TrimSpace(a.Name) == "" || strings.TrimSpace(a.Note) == "" || len(a.Name) > 200 || len(a.Note) > 3600 {
		return agentloop.Result{}, agentloop.Rejection("请提供简短的零件名和结构说明")
	}
	p := s.Product
	if p.Choice < 0 || p.Choice >= len(p.Plans) {
		return agentloop.Result{}, domain.ErrInvalid
	}
	plan := p.Plans[p.Choice]
	b, err := cad.Build(ctx, a.Features)
	var invalid cad.Invalid
	if errors.As(err, &invalid) {
		return agentloop.Result{}, agentloop.Rejection(invalid.Error())
	}
	if err != nil {
		return agentloop.Result{}, err
	}
	d := domain.Design{Name: a.Name, Note: a.Note, Plan: plan.Name, Height: plan.Height, CAD: &domain.CAD{Version: 1, Features: a.Features, Size: b.Size, Volume: b.Volume, Floor: b.Floor}}
	if !d.CAD.Matches(plan, d) {
		return agentloop.Result{}, agentloop.Rejection(fmt.Sprintf("实测 XYZ 为 %.3f × %.3f × %.3f mm，最低台面 Z=%.3f mm。方案要求 XYZ 为 %.3f × %.3f × %.3f mm，底厚 %.3f mm（0 表示未约束）。请将挖槽起点设在准确的底厚处，不能额外向下切。", b.Size[0], b.Size[1], b.Size[2], b.Floor, plan.Width, plan.Depth, plan.Height, plan.Floor))
	}
	s.Draft.Design = &d
	return agentloop.Result{Final: true, Step: "STEP 回读通过 · 1 个实体", Output: fmt.Sprintf("已按「%s」生成 CAD 草稿，外形 %.2f × %.2f × %.2f mm。请核对结构和尺寸，确认后保存为新版本。", plan.Name, b.Size[0], b.Size[1], b.Size[2])}, nil
}

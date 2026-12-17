package main

import (
	"context"

	"github.com/oliverlorentino/commerce-studio/internal/application"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

func examples(w application.Workspace) error {
	ctx := context.Background()
	existing, err := w.List(ctx)
	if err != nil || len(existing) > 0 {
		return err
	}
	for _, s := range []struct {
		slug, name, market, idea, material, process string
		height                                      float64
	}{
		{"vessel", "陶土肌理花器", "日本", "为小户型设计的桌面花器，探索竖纹表面与低饱和陶土色。", "陶土", "注浆成型", 180},
		{"lamp", "蘑菇氛围台灯", "德国", "探索柔和的床头照明与可拆装灯罩。", "金属与木材", "旋压与车削", 235},
		{"puppy", "宠物纪念摆件", "美国", "为宠物主人设计带刻字底座的桌面纪念品，验证小批量生产和单件定制成本。", "光敏树脂", "SLA 打印与手工上色", 100},
	} {
		plan := domain.Plan{Name: s.name + " · 基础款", Height: s.height, Material: s.material, Process: s.process, Spec: s.idea}
		v := domain.Product{Name: s.name, Sample: s.slug, Market: s.market, Idea: s.idea, Choice: 0, Selected: -1, Plans: []domain.Plan{plan}, Designs: []domain.Design{{Name: "造型研究", Height: s.height, Plan: plan.Name, Note: "示例模型，待供应商核实结构"}}, Costs: domain.Costs{Target: 3000}}
		if s.slug == "puppy" {
			v.Channel = "Etsy 调研"
			v.Plans[0].Customization = "底座姓名 · 最多 16 个字符"
			v.Evidence = []domain.Evidence{
				{Name: "手绘宠物雕像", SKU: "8 cm", Price: 4986, Source: "https://www.etsy.com/listing/4576481999/custom-pet-figurine-from-photo-hand", Finding: "加急选项不含雕像，按成品规格比较。"},
				{Name: "照片定制雕塑", SKU: "8 英寸含底座", Price: 11999, Source: "https://www.etsy.com/listing/4519854909/custom-pet-sculpture-from-photo-dog", Finding: "预览确认后生产，留意修改时间。"}}
			v.Quotes = []domain.Quote{{Supplier: "树脂工坊（示例）", Price: 2000, MOQ: 1, Days: 7, Plan: plan.Name, Process: s.process, Design: "V1", Source: "估算，待实报"}}
			v.Selected = 0
			v.Costs = domain.Costs{Sale: 6999, Production: 2000, Labor: 750, Shipping: 900, Packaging: 200, Risk: 300, Other: 1000, Rate: 1000, Target: 3000}
		}
		if _, err = w.Save(ctx, domain.Project{Product: v}); err != nil {
			return err
		}
	}
	return nil
}

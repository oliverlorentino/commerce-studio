//go:build live

package application_test

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/oliverlorentino/commerce-studio/internal/ai"
	"github.com/oliverlorentino/commerce-studio/internal/application"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

// Explicit opt-in only. This test incurs provider fees. All project data
// is synthetic and the database is discarded when the test ends.
func TestDeepSeekLive(t *testing.T) {
	providers, err := ai.NewProviders(os.Getenv("DEEPSEEK_API_KEY"), "", "")
	if err != nil {
		t.Fatal(err)
	}
	model, err := providers.For("", "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 140*time.Second)
	defer cancel()
	balance, err := model.Balance(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !balance.Available {
		t.Fatal("DeepSeek balance unavailable")
	}
	db, tasks, _ := setup(t)
	ws := application.Workspace{Store: db}
	project, err := ws.Save(ctx, domain.Project{Product: domain.Product{
		Name: "ceramic coffee mug", Market: "USA", Choice: -1, Selected: -1,
		Costs: domain.Costs{Sale: 2000, Production: 890, Shipping: 110, Rate: 1000, Target: 3000},
	}})
	if err != nil {
		t.Fatal(err)
	}
	req := domain.Request{ID: application.NewID(), Provider: model.Provider, Mode: "search", Stage: "市场调研", Revision: project.Revision,
		Question: "调研美国市场一款 12 oz 陶瓷咖啡杯。用 propose_evidence 整理一条有来源的竞品，未知价格填 0。调用 calculate_profit 测算本项目利润，再用 propose_plan 拟一款差异化商品。"}
	row, err := tasks.Start(ctx, project.ID, req, model)
	if err != nil {
		t.Fatal(err)
	}
	for row.State == domain.Running {
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(500 * time.Millisecond):
		}
		row, err = tasks.Get(ctx, project.ID, req.ID)
		if err != nil {
			t.Fatal(err)
		}
	}
	if row.State != domain.Pending || row.Provider != ai.DeepSeek || row.Result.Draft == nil || !slices.Contains(row.Result.Steps, "计算单件利润") {
		t.Fatalf("unexpected task state %s, %s, %d steps", row.State, row.Detail, len(row.Result.Steps))
	}
	next, err := tasks.Decide(ctx, project.ID, row.ID, domain.Approved)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Product.Plans) < 1 || len(next.Product.Evidence) < 1 || !slices.Contains(row.Result.Sources, next.Product.Evidence[0].Source) {
		t.Fatal("missing plan or verified source")
	}
	t.Logf("approved with %d sources, %d records and %d plans", len(row.Result.Sources), len(next.Product.Evidence), len(next.Product.Plans))
}

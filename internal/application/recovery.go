package application

import (
	"context"
	"fmt"

	"github.com/oliverlorentino/commerce-studio/internal/agent"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

// Evaluate retained material on read as well as on retry. Existing receipts
// stay intact even when a newer filter rejects all their sources.
func (s *Tasks) withRecovery(ctx context.Context, t domain.Task) (domain.Task, error) {
	if t.State != domain.Failed {
		return t, nil
	}
	if checkpoint := t.Result.Research; checkpoint != nil {
		eligible := agent.EligibleResearch(*checkpoint)
		if len(eligible.Hits) > 0 && len(eligible.Hits) == len(checkpoint.Hits) {
			return t, nil
		}
		t.Result.Research = &eligible
		t.Result.Sources = nil
		for _, hit := range eligible.Hits {
			t.Result.Sources = append(t.Result.Sources, hit.URL)
		}
		if len(eligible.Hits) > 0 {
			return t, nil
		}
		t.Result.NoMatches = true
		t.Result.Intake = &eligible.Brief
		t.Detail = fmt.Sprintf("本次保留的 %d 个来源都涉及已排除的商品，未生成新报告。", len(checkpoint.Hits))
	}
	if !t.Result.NoMatches || t.Result.Intake == nil {
		return t, nil
	}
	reports, err := s.store.Reports(ctx, t.Project, t.Seq, 10)
	if err != nil {
		return t, err
	}
	for _, ref := range reports {
		if ref.Provider != t.Provider || ref.Revision != t.Revision || ref.State != domain.Done {
			continue
		}
		options := agent.Alternatives(*t.Result.Intake, ref.Result)
		if len(options) == 0 {
			continue
		}
		t.Previous = &domain.ReportReference{ID: ref.ID, Seq: ref.Seq, Options: options}
		break
	}
	return t, nil
}

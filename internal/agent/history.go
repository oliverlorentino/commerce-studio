package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/oliverlorentino/commerce-studio/internal/agentloop"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

// ReportSnapshot is a bounded, immutable excerpt from the same project.
// History is scoped during admission, never fetched on a model-provided URL.
type ReportSnapshot struct {
	Seq              int64
	Question, Answer string
	Options          []string
}

func RecentReports(rows []domain.Task, provider string, revision int64) []ReportSnapshot {
	var reports []ReportSnapshot
	for _, row := range rows {
		publishedAt := row.Revision
		if row.State == domain.Approved {
			publishedAt++
		}
		if row.Provider != provider || publishedAt != revision || !row.HasReport() {
			continue
		}
		reports = append(reports, ReportSnapshot{Seq: row.Seq, Question: clip(row.Question, 500), Answer: clip(row.Result.Answer, 16000), Options: row.Result.Options})
		if len(reports) == 5 {
			break
		}
	}
	return reports
}

func readReportTool(reports []ReportSnapshot) agentloop.Tool {
	return agentloop.Tool{
		Definition: agentloop.Definition{Name: "read_report", Description: "按 Seq 读取项目近期的调研报告节选，帮助复盘或比较备选方向。旧资料未经复核，不能作为本轮新证据。", Fields: map[string]string{"Seq": "integer"}},
		Run: func(_ context.Context, raw string) (agentloop.Result, error) {
			var args struct{ Seq int64 }
			if err := json.Unmarshal([]byte(raw), &args); err != nil {
				return agentloop.Result{}, err
			}
			for _, v := range reports {
				if v.Seq == args.Seq {
					return agentloop.Result{Output: v.Answer, Step: fmt.Sprintf("查阅已有报告 #%d", v.Seq)}, nil
				}
			}
			return agentloop.Result{}, agentloop.Rejection("请选择当前项目上下文提供的报告编号")
		}}
}

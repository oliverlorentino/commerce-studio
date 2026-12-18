package durable

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oliverlorentino/commerce-studio/internal/ai"
	"github.com/oliverlorentino/commerce-studio/internal/application"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
	"github.com/oliverlorentino/commerce-studio/internal/transport"
)

func TestControlsAndSSE(t *testing.T) {
	r, _, tasks, j := setup(t)
	ctx := t.Context()
	api := transport.New(application.Workspace{Store: r.DB}, ai.Providers{}, tasks, t.TempDir())
	request := func(method, path, body, cursor string, want int) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(ctx, method, "/api/projects/"+j.Project+"/tasks/"+j.ID+path, strings.NewReader(body))
		req.Header.Set("X-Studio", "1")
		req.Header.Set("Last-Event-ID", cursor)
		api.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%d: %s", rec.Code, rec.Body)
		}
		return rec
	}
	request("POST", "/control", `{"ControlVersion":0,"Paused":true}`, "", 200)
	request("POST", "/control", `{"ControlVersion":0,"Paused":false}`, "", 409)
	request("POST", "/cancel", "{}", "", 200)
	request("GET", "/events", "", "-1", 400)
	rows, err := tasks.Events(ctx, j.Project, j.ID, 0)
	check(t, err)
	if len(rows) != 3 {
		t.Fatal(rows)
	}
	rec := request("GET", "/events", "", fmt.Sprint(rows[1].Seq), 200)
	if rec.Header().Get("Content-Type") != "text/event-stream" || strings.Count(rec.Body.String(), "data:") != 1 || !strings.Contains(rec.Body.String(), `"State":"cancelled"`) {
		t.Fatal(rec.Body)
	}
	if status, err := r.Advance(ctx, j); status != done || err != nil {
		t.Fatal(status, err)
	}
}

func TestOutboxRollbackAndEmptySources(t *testing.T) {
	r, _, tasks, j := setup(t)
	ctx := t.Context()
	_, err := tasks.Cancel(ctx, j.Project, j.ID)
	check(t, err)
	req := domain.Request{ID: strings.Repeat("f", 32), Revision: 1, Question: "quote", Mode: "quotes"}
	_, err = r.DB.Exec("ALTER TABLE outbox ADD CONSTRAINT reject_test CHECK (task <> '" + req.ID + "')")
	check(t, err)
	if _, err = tasks.Start(ctx, j.Project, req, nil); err == nil {
		t.Fatal("outbox insertion should fail")
	}
	for _, table := range []string{"tasks", "run_inputs", "run_events"} {
		var n int
		column := "task"
		if table == "tasks" {
			column = "id"
		}
		check(t, r.DB.QueryRow("SELECT count(*) FROM "+table+" WHERE "+column+"=$1", req.ID).Scan(&n))
		if n != 0 {
			t.Fatal("partial admission", table)
		}
	}
	req.ID = strings.Repeat("c", 32)
	_, err = tasks.Start(ctx, j.Project, req, nil)
	check(t, err)
	status, err := r.Advance(ctx, Job{j.Project, req.ID})
	check(t, err)
	if status != done {
		t.Fatal(status)
	}
	reports, err := tasks.Reports(ctx, j.Project, 0)
	check(t, err)
	if len(reports) != 0 {
		t.Fatal("included a conversation without sources")
	}
}

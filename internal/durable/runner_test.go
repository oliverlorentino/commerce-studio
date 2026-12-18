package durable

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oliverlorentino/commerce-studio/internal/agent"
	"github.com/oliverlorentino/commerce-studio/internal/application"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
	"github.com/oliverlorentino/commerce-studio/internal/storage"
	"go.temporal.io/sdk/client"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func database(t *testing.T) storage.Store {
	dsn := os.Getenv("STUDIO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set STUDIO_TEST_DATABASE_URL to a PostgreSQL test database (keyword DSN)")
	}
	base, err := sql.Open("pgx", dsn)
	check(t, err)
	name := fmt.Sprintf("test_%d", time.Now().UnixNano())
	_, err = base.Exec("CREATE SCHEMA " + name)
	check(t, err)
	t.Cleanup(func() { defer base.Close(); _, err := base.Exec("DROP SCHEMA " + name + " CASCADE"); check(t, err) })
	db, err := storage.OpenPostgres(t.Context(), dsn+" search_path="+name)
	check(t, err)
	t.Cleanup(func() { db.Close() })
	return db
}

type fixture struct {
	agent.Model
	calls, searches atomic.Int32
}

func (f *fixture) Next(ctx context.Context, in agent.Input) (agent.Turn, error) {
	f.calls.Add(1)
	c := agent.Call{ID: "first", Name: "web_search", Arguments: `{"Query":"lamp"}`}
	switch len(in.History) {
	case 1:
		if !strings.Contains(in.History[0].Result, "first offer") {
			return agent.Turn{}, errors.New("missing observation")
		}
		c = agent.Call{ID: "next", Name: "web_search", Arguments: `{"Query":"lamp price"}`}
	case 2, 3:
		for _, d := range in.Tools {
			if d.Name == "web_search" {
				return agent.Turn{}, errors.New("budget exceeded")
			}
		}
		if !strings.Contains(in.History[1].Result, "second offer") {
			return agent.Turn{}, errors.New("missing second offer")
		}
		if len(in.History) == 2 {
			c = agent.Call{ID: "bad", Name: "submit_research_report", Arguments: `{"Options":[],"Recommendation":"test"}`}
			break
		}
		if !strings.Contains(in.History[2].Result, "未执行") {
			return agent.Turn{}, errors.New("expected feedback")
		}
		c = agent.Call{ID: "finish", Name: "submit_research_report", Arguments: `{"Options":[{"Name":"light","Finding":"verified","Source":2,"Evidence":"second offer"}],"Recommendation":"verify price"}`}

	}
	return agent.Turn{Calls: []agent.Call{c}}, nil
}
func (f *fixture) Search(_ context.Context, q string) ([]agent.SearchHit, error) {
	f.searches.Add(1)
	if q == "lamp" {
		return []agent.SearchHit{{URL: "https://example.org/a", Excerpt: "first offer"}}, nil
	}
	return []agent.SearchHit{{URL: "https://example.org/b", Excerpt: "second offer"}}, nil
}
func setup(t *testing.T) (Runner, *fixture, *application.Tasks, Job) {
	db := database(t)
	ctx := t.Context()
	model := &fixture{}
	r := Runner{DB: db, Resolve: func(string) (agent.Model, error) { return model, nil }}
	j := Job{strings.Repeat("a", 32), strings.Repeat("b", 32)}
	check(t, db.Store(ctx, domain.Project{ID: j.Project, Revision: 1, Product: domain.Product{Name: "desk lamp", Choice: -1, Selected: -1}}))
	tasks, err := application.NewTasks(ctx, db, 1)
	check(t, err)
	t.Cleanup(tasks.Close)
	tasks.Queue = r
	req := domain.Request{ID: j.ID, Revision: 1, Mode: "search", Question: "find price", Provider: "deepseek", Stage: "市场调研", SearchLimit: 2}
	for range 2 {
		task, err := tasks.Start(ctx, j.Project, req, model)
		check(t, err)
		if !task.Durable {
			t.Fatal("task not durable")
		}
	}
	return r, model, tasks, j
}

func TestPauseReplayAndSearch(t *testing.T) {
	ctx := t.Context()
	r, m, tasks, j := setup(t)
	advance := func(want outcome) {
		t.Helper()
		got, err := r.Advance(ctx, j)
		check(t, err)
		if got != want {
			task, _ := tasks.Get(ctx, j.Project, j.ID)
			t.Fatalf("%s want %s: %s", got, want, task.Detail)
		}
	}
	advance(again)
	_, err := tasks.Control(ctx, j.Project, j.ID, 0, true)
	check(t, err)
	advance(wait)
	if _, err := tasks.Control(ctx, j.Project, j.ID, 0, false); !errors.Is(err, domain.ErrTransition) {
		t.Fatal("accepted stale control", err)
	}
	_, err = tasks.Control(ctx, j.Project, j.ID, 1, false)
	check(t, err)
	for range 4 {
		advance(again)
	}
	advance(done)
	advance(done)
	reports, err := tasks.Reports(ctx, j.Project, 0)
	check(t, err)
	if len(reports) != 0 {
		t.Fatal("pending report visible")
	}
	current, err := tasks.Get(ctx, j.Project, j.ID)
	check(t, err)
	if current.State != domain.Pending || !current.Result.Draft.Report {
		t.Fatal(current.State)
	}
	list, err := r.DB.List(ctx)
	check(t, err)
	if list[0].Reports != 0 {
		t.Fatal("pending report counted")
	}
	_, err = tasks.Decide(ctx, j.Project, j.ID, domain.Approved)
	check(t, err)
	reports, err = tasks.Reports(ctx, j.Project, 0)
	check(t, err)
	if len(reports) != 1 || !strings.Contains(reports[0].Result.Answer, "verified") || len(reports[0].Result.Sources) != 1 || reports[0].Result.Sources[0] != "https://example.org/b" || m.calls.Load() != 4 || m.searches.Load() != 2 {
		t.Fatal("replay failed", reports, m.calls.Load(), m.searches.Load())
	}
	events, err := tasks.Events(ctx, j.Project, j.ID, 0)
	check(t, err)
	last := events[len(events)-1]
	more, err := tasks.Events(ctx, j.Project, j.ID, last.Seq-1)
	check(t, err)
	if last.State != domain.Approved || len(more) != 1 {
		t.Fatal(events)
	}
}
func TestMissingReceipt(t *testing.T) {
	ctx := t.Context()
	r, m, tasks, j := setup(t)
	_, err := r.Advance(ctx, j)
	check(t, err)
	_, err = r.DB.Exec("UPDATE operations SET state='dispatching',response=NULL")
	check(t, err)
	_, err = r.Advance(ctx, j)
	check(t, err)
	task, err := tasks.Get(ctx, j.Project, j.ID)
	check(t, err)
	if m.calls.Load() != 1 || m.searches.Load() != 0 || task.State != domain.Interrupted {
		t.Fatal("ambiguous operation retried", task)
	}
}
func TestOutboxRestart(t *testing.T) {
	addr := os.Getenv("STUDIO_TEST_TEMPORAL_ADDR")
	if addr == "" {
		t.Skip("set STUDIO_TEST_TEMPORAL_ADDR to a dev Temporal server")
	}
	r, m, tasks, j := setup(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	c, err := client.DialContext(ctx, client.Options{HostPort: addr})
	check(t, err)
	defer c.Close()
	queue := fmt.Sprintf("commerce-test-%d", time.Now().UnixNano())
	d, err := r.DB.Claim(ctx)
	check(t, err)
	check(t, deliver(ctx, c, queue, d))
	// Lost start acknowledgement. Let another relay recover the expired lease.
	_, err = r.DB.Exec("UPDATE outbox SET due_at=now()")
	check(t, err)
	d, err = r.DB.Claim(ctx)
	check(t, err)
	check(t, deliver(ctx, c, queue, d))
	check(t, r.DB.Ack(ctx, d.ID))
	_, err = tasks.Control(ctx, j.Project, j.ID, 0, true)
	check(t, err)
	stop, err := r.serve(ctx, c, queue)
	check(t, err)
	defer stop()
	_, err = tasks.Control(ctx, j.Project, j.ID, 1, false)
	check(t, err)
	check(t, c.GetWorkflow(ctx, queue+"-"+j.ID, "").Get(ctx, nil))
	task, err := tasks.Get(ctx, j.Project, j.ID)
	check(t, err)
	if m.calls.Load() != 4 || m.searches.Load() != 2 || task.State != domain.Pending {
		t.Fatal("unexpected workflow result", task)
	}
}

func TestReconcileMissingAndTerminated(t *testing.T) {
	addr := os.Getenv("STUDIO_TEST_TEMPORAL_ADDR")
	if addr == "" {
		t.Skip("set STUDIO_TEST_TEMPORAL_ADDR to a dev Temporal server")
	}
	r, m, tasks, j := setup(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	c, err := client.DialContext(ctx, client.Options{HostPort: addr})
	check(t, err)
	defer c.Close()
	queue := fmt.Sprintf("reconcile-%d", time.Now().UnixNano())
	d, err := r.DB.Claim(ctx)
	check(t, err)
	// A restored database says the workflow started but the server has no record.
	check(t, r.DB.Ack(ctx, d.ID))
	_, err = r.DB.Exec("UPDATE outbox SET due_at=now()")
	check(t, err)
	d, err = r.DB.Probe(ctx)
	check(t, err)
	check(t, r.reconcile(ctx, c, queue, d))
	id := queue + "-" + j.ID
	check(t, inspect(ctx, c, queue, id))
	check(t, c.TerminateWorkflow(ctx, id, "", "operator stop"))
	check(t, r.reconcile(ctx, c, queue, d))
	task, err := tasks.Get(ctx, j.Project, j.ID)
	check(t, err)
	if task.State != domain.Interrupted || m.calls.Load() != 0 {
		t.Fatal("revived terminated task", task.State)
	}
}

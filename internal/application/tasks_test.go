package application_test

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/oliverlorentino/commerce-studio/internal/agent"
	"github.com/oliverlorentino/commerce-studio/internal/application"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
	"github.com/oliverlorentino/commerce-studio/internal/storage"
)

func setup(t *testing.T) (storage.Store, *application.Tasks, domain.Project) {
	t.Helper()
	db, err := storage.Open(filepath.Join(t.TempDir(), "studio.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	tasks, err := application.NewTasks(t.Context(), db, 2)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tasks.Close)
	ws := application.Workspace{Store: db}
	p, err := ws.Save(t.Context(), domain.Project{Product: domain.Product{Name: "P", Choice: 0, Selected: -1, Plans: []domain.Plan{{Name: "A", Height: 80}}, Costs: domain.Costs{Sale: 3000}}})
	if err != nil {
		t.Fatal(err)
	}
	return db, tasks, p
}

func waitTask(t *testing.T, s *application.Tasks, project, id string, state domain.State) domain.Task {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		row, err := s.Get(t.Context(), project, id)
		if err != nil {
			t.Fatal(err)
		}
		if row.State == state {
			return row
		}
		if time.Now().After(deadline) {
			t.Fatalf("task %s got %s want %s: %s", id, row.State, state, row.Detail)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func startBudget(t *testing.T, s *application.Tasks, p domain.Project) domain.Task {
	t.Helper()
	req := domain.Request{ID: application.NewID(), Revision: p.Revision, Question: "budget", Mode: "budget"}
	if _, err := s.Start(t.Context(), p.ID, req, nil); err != nil {
		t.Fatal(err)
	}
	return waitTask(t, s, p.ID, req.ID, domain.Pending)
}

func TestApprovalExactlyOnce(t *testing.T) {
	db, s, p := setup(t)
	ctx := t.Context()
	row := startBudget(t, s, p)
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			_, err := s.Decide(ctx, p.ID, row.ID, domain.Approved)
			if err != nil {
				t.Errorf("duplicate: %v", err)
			}
		})
	}
	wg.Wait()
	if _, err := s.Decide(ctx, p.ID, row.ID, domain.Rejected); !errors.Is(err, domain.ErrTransition) {
		t.Fatal(err)
	}
	fresh, err := db.Load(ctx, p.ID)
	if err != nil || fresh.Revision != 2 || len(fresh.Product.Plans) != 2 {
		t.Fatal(err, fresh)
	}
	if _, err := s.Get(ctx, application.NewID(), row.ID); !errors.Is(err, domain.ErrMissing) {
		t.Fatal("task leaked", err)
	}
}

func TestStaleAndRollback(t *testing.T) {
	db, s, p := setup(t)
	ctx := t.Context()
	row := startBudget(t, s, p)
	ws := application.Workspace{Store: db}
	p.Product.Name = "changed"
	if _, err := ws.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Decide(ctx, p.ID, row.ID, domain.Approved); !errors.Is(err, domain.ErrStale) {
		t.Fatal(err)
	}
	// A change between reading the project and committing the approval
	// must roll back both sides of the transaction.
	p.Revision++
	row.State = domain.Approved
	if err := db.Transition(ctx, row, domain.Pending, &p); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
	waitTask(t, s, p.ID, row.ID, domain.Pending)
	if _, err := s.Decide(ctx, p.ID, row.ID, domain.Rejected); err != nil {
		t.Fatal(err)
	}
}

type blocked struct{ called chan struct{} }

func (b blocked) Interpret(context.Context, string) (agent.Interpretation, error) {
	return agent.Interpretation{Intent: "other"}, nil
}
func (b blocked) Next(ctx context.Context, _ agent.Input) (agent.Turn, error) {
	close(b.called)
	<-ctx.Done()
	return agent.Turn{Text: "late reply"}, nil
}

func TestDisconnectIdempotencyAndCancel(t *testing.T) {
	_, s, p := setup(t)
	ctx, cancel := context.WithCancel(t.Context())
	req := domain.Request{ID: application.NewID(), Revision: 1, Mode: "chat", Question: "test"}
	model := blocked{make(chan struct{})}
	defer cancel()
	if _, err := s.Start(ctx, p.ID, req, model); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case <-model.called:
	case <-time.After(time.Second):
		t.Fatal("request cancellation stopped execution")
	}
	ctx = t.Context()
	if dup, err := s.Start(ctx, p.ID, req, model); err != nil || dup.State != domain.Running || dup.Detail == "" {
		t.Fatal(dup, err)
	}
	req.Question = "other"
	if _, err := s.Start(ctx, p.ID, req, model); !errors.Is(err, domain.ErrTransition) {
		t.Fatal(err)
	}
	conflict := req
	conflict.ID = application.NewID()
	if _, err := s.Start(ctx, p.ID, conflict, model); !errors.Is(err, domain.ErrBusy) {
		t.Fatal(err)
	}
	if _, err := s.Cancel(ctx, p.ID, req.ID); err != nil {
		t.Fatal(err)
	}
	s.Close()
	row := waitTask(t, s, p.ID, req.ID, domain.Cancelled)
	if row.Result.Answer != "" {
		t.Fatal("late answer saved")
	}
}

func TestInterruptedAfterRestart(t *testing.T) {
	db, s, p := setup(t)
	s.Close()
	task, err := db.BeginTask(t.Context(), domain.Task{Project: p.ID, Request: domain.Request{ID: application.NewID(), Revision: 1}, State: domain.Running})
	if err != nil {
		t.Fatal(err)
	}
	next, err := application.NewTasks(t.Context(), db, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	waitTask(t, next, p.ID, task.ID, domain.Interrupted)
	startBudget(t, next, p)
}

func (blocked) Compare(context.Context, string) (agent.Comparison, error) {
	return agent.Comparison{}, errors.New("unexpected exploration")
}

func (blocked) Search(context.Context, string) ([]agent.SearchHit, error) { panic("unexpected search") }

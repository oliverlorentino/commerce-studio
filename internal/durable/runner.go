// Package durable hosts the application loop behind a Temporal activity
// boundary. Temporal history contains IDs and control flow only.
package durable

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/oliverlorentino/commerce-studio/internal/agent"
	"github.com/oliverlorentino/commerce-studio/internal/application"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
	"github.com/oliverlorentino/commerce-studio/internal/storage"
)

type Runner struct {
	DB      storage.Store
	Resolve func(string) (agent.Model, error)
}
type Job struct{ Project, ID string }
type snapshot struct {
	Product    domain.Product
	Background agent.Background
}

func (r Runner) Accepts(req domain.Request) bool {
	if req.Local() {
		return true
	}
	_, err := r.Resolve(req.Provider)
	return err == nil
}

func (r Runner) Enqueue(ctx context.Context, t domain.Task, p domain.Product, b agent.Background) (domain.Task, error) {
	data, err := json.Marshal(snapshot{p, b})
	if err != nil {
		return t, err
	}
	return r.DB.Enqueue(ctx, t, data)
}

type outcome string

const (
	done  outcome = "done"
	wait  outcome = "wait"
	again outcome = "again"
)

func (r Runner) Advance(ctx context.Context, j Job) (outcome, error) {
	t, err := r.DB.Task(ctx, j.Project, j.ID)
	if err != nil {
		return "", err
	}
	if t.State != domain.Running {
		return done, nil
	}
	if t.Paused {
		return wait, nil
	}
	input, prior, err := r.DB.Replay(ctx, t.ID)
	if err != nil {
		return "", err
	}
	var snap snapshot
	if err = json.Unmarshal(input, &snap); err != nil {
		return r.interrupt(ctx, t, "任务快照不可读，请核对后重新提交。")
	}
	m := &journal{db: r.DB, task: t, prior: prior}
	if !t.Local() {
		m.model, err = r.Resolve(t.Provider)
		if err != nil {
			return r.interrupt(ctx, t, "服务端密钥不可用，任务已中断。")
		}
	}
	progress := func(detail string, steps []string) error {
		if m.pos < len(prior) || detail == t.Detail && slices.Equal(t.Result.Steps, steps) {
			return nil
		}
		t.Detail = detail
		t.Result.Steps = slices.Clone(steps)
		m.storageErr = r.DB.Transition(ctx, t, domain.Running, nil)
		return m.storageErr
	}
	msg, err := agent.Execute(ctx, m, snap.Product, t.Request, snap.Background, progress)
	switch {
	case errors.Is(m.storageErr, domain.ErrTransition):
		return again, nil
	case m.storageErr != nil:
		return "", m.storageErr
	case ctx.Err() != nil:
		return "", ctx.Err()
	case errors.Is(err, errYield):
		return again, nil
	case errors.Is(err, errUnknown):
		return r.interrupt(ctx, t, "外部请求未取得可验证回执，已停止自动重发。请先核对供应商账单。")
	case errors.Is(err, errMismatch) || m.pos < len(prior):
		return r.interrupt(ctx, t, "任务输入与已保存的调用不一致，已停止自动执行。")
	}
	return r.finish(ctx, application.Complete(ctx, t, msg, err))
}
func (r Runner) interrupt(ctx context.Context, t domain.Task, detail string) (outcome, error) {
	t.State, t.Detail = domain.Interrupted, detail
	return r.finish(ctx, t)
}
func (r Runner) finish(ctx context.Context, t domain.Task) (outcome, error) {
	err := r.DB.Transition(ctx, t, domain.Running, nil)
	if errors.Is(err, domain.ErrTransition) {
		return again, nil
	}
	return done, err
}

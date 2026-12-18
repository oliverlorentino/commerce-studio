package durable

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/oliverlorentino/commerce-studio/internal/storage"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

const taskQueue = "commerce-studio-v1"
const signal = "control"

func RunWorkflow(ctx workflow.Context, j Job) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 150 * time.Second,
		RetryPolicy:         &temporal.RetryPolicy{InitialInterval: time.Second, MaximumInterval: time.Minute},
	})
	var runner Runner
	ch := workflow.GetSignalChannel(ctx, signal)
	for round := 0; ; round++ {
		if round == 200 {
			return workflow.NewContinueAsNewError(ctx, RunWorkflow, j)
		}
		var status outcome
		if err := workflow.ExecuteActivity(ctx, runner.Advance, j).Get(ctx, &status); err != nil {
			return err
		}
		switch status {
		case done:
			// The database already has a terminal result. Discard stale wake-ups.
			var unused string
			for ch.ReceiveAsync(&unused) {
			}
			return nil
		case wait:
			// A timer also catches cancellations and delayed relay deliveries.
			timer, cancel := workflow.WithCancel(ctx)
			sel := workflow.NewSelector(ctx)
			sel.AddReceive(ch, func(c workflow.ReceiveChannel, _ bool) { var ignored string; c.Receive(ctx, &ignored) })
			sel.AddFuture(workflow.NewTimer(timer, 30*time.Second), func(workflow.Future) {})
			sel.Select(ctx)
			cancel()
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

func (r Runner) Start(ctx context.Context, addr string) (func(), error) {
	c, err := client.DialContext(ctx, client.Options{HostPort: addr})
	if err != nil {
		return nil, err
	}
	stop, err := r.serve(ctx, c, taskQueue)
	if err != nil {
		c.Close()
		return nil, err
	}
	return func() { stop(); c.Close() }, nil
}

func (r Runner) serve(ctx context.Context, c client.Client, queue string) (func(), error) {
	w := worker.New(c, queue, worker.Options{MaxConcurrentActivityExecutionSize: 2, WorkerStopTimeout: 10 * time.Second})
	w.RegisterWorkflow(RunWorkflow)
	w.RegisterActivity(r.Advance)
	if err := w.Start(); err != nil {
		return nil, err
	}
	run, cancel := context.WithCancel(ctx)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		var nextProbe time.Time
		for run.Err() == nil {
			d, err := r.DB.Claim(run)
			if errors.Is(err, sql.ErrNoRows) && time.Now().After(nextProbe) {
				d, err = r.DB.Probe(run)
				if err != nil {
					nextProbe = time.Now().Add(10 * time.Second)
				} else {
					probe, stop := context.WithTimeout(run, 6*time.Second)
					err = r.reconcile(probe, c, queue, d)
					stop()
				}
			} else if err == nil {
				send, stop := context.WithTimeout(run, 6*time.Second)
				err = deliver(send, c, queue, d)
				if errors.Is(err, errClosed) {
					err = r.reconcile(send, c, queue, d)
				}
				stop()
				if err == nil {
					err = r.DB.Ack(run, d.ID)
				}
			}
			if err == nil {
				continue
			}
			if !errors.Is(err, sql.ErrNoRows) && run.Err() == nil {
				slog.Warn("outbox retry scheduled", "delivery", d.ID, "error", err)
			}
			select {
			case <-run.Done():
				return
			case <-time.After(400 * time.Millisecond):
			}
		}
	}()
	return func() { cancel(); <-stopped; w.Stop() }, nil
}

func deliver(ctx context.Context, c client.Client, queue string, d storage.Delivery) error {
	if !d.Running {
		return nil
	}
	id := queue + "-" + d.Task
	if d.Kind != "start" {
		return c.SignalWorkflow(ctx, id, "", signal, d.Kind)
	}
	_, err := c.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID: id, TaskQueue: queue, WorkflowIDReusePolicy: enumspb.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE,
		WorkflowExecutionErrorWhenAlreadyStarted: true,
	}, RunWorkflow, Job{d.Project, d.Task})
	var duplicate *serviceerror.WorkflowExecutionAlreadyStarted
	if errors.As(err, &duplicate) {
		return inspect(ctx, c, queue, id)
	}
	return err
}

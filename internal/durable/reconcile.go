package durable

import (
	"context"
	"errors"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
	"github.com/oliverlorentino/commerce-studio/internal/storage"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
)

var errClosed = errors.New("workflow no longer running")

// A missing workflow can be safely recreated from the operation log. Never
// resurrect an explicitly terminated workflow or override an operator action.
func (r Runner) reconcile(ctx context.Context, c client.Client, queue string, d storage.Delivery) error {
	err := inspect(ctx, c, queue, queue+"-"+d.Task)
	var missing *serviceerror.NotFound
	if errors.As(err, &missing) {
		return deliver(ctx, c, queue, d)
	}
	if !errors.Is(err, errClosed) {
		return err
	}
	t, err := r.DB.Task(ctx, d.Project, d.Task)
	if err != nil || t.State != domain.Running {
		return err
	}
	_, err = r.interrupt(ctx, t, "工作流已在调度端停止，请核对已执行步骤和费用。")
	return err
}

func inspect(ctx context.Context, c client.Client, queue, id string) error {
	desc, err := c.DescribeWorkflowExecution(ctx, id, "")
	if err != nil {
		return err
	}
	info := desc.GetWorkflowExecutionInfo()
	if info.GetType().GetName() != "RunWorkflow" || info.GetTaskQueue() != queue {
		return errors.New("workflow identity conflict")
	}
	if info.GetStatus() != enumspb.WORKFLOW_EXECUTION_STATUS_RUNNING {
		return errClosed
	}
	return nil
}

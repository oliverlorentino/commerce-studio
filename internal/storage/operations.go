package storage

import (
	"context"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

type Operation struct {
	Position              int
	Kind, State           string
	Fingerprint, Response []byte
}

func (db Store) Replay(ctx context.Context, task string) ([]byte, []Operation, error) {
	var input []byte
	if err := db.QueryRowContext(ctx, "SELECT snapshot FROM run_inputs WHERE task=$1", task).Scan(&input); err != nil {
		return nil, nil, err
	}
	rows, err := db.QueryContext(ctx, "SELECT position,kind,state,fingerprint,response FROM operations WHERE task=$1 ORDER BY position", task)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var ops []Operation
	for rows.Next() {
		var op Operation
		if err = rows.Scan(&op.Position, &op.Kind, &op.State, &op.Fingerprint, &op.Response); err != nil {
			return nil, nil, err
		}
		ops = append(ops, op)
	}
	return input, ops, rows.Err()
}

// Same row lock as pause/cancel, released before sending any network request.
func (db Store) Reserve(ctx context.Context, t domain.Task, op Operation) error {
	res, err := db.ExecContext(ctx, `INSERT INTO operations(task,position,kind,fingerprint,state)
 SELECT id,$2,$3,$4,'dispatching' FROM tasks WHERE id=$1 AND durable AND state='running' AND NOT paused
 AND control_version=$5 FOR UPDATE ON CONFLICT DO NOTHING`, t.ID, op.Position, op.Kind, op.Fingerprint, t.ControlVersion)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return domain.ErrTransition
	}
	return err
}

func (db Store) SaveReceipt(ctx context.Context, task string, op Operation) error {
	res, err := db.ExecContext(ctx, `UPDATE operations SET state=$3,response=$4 WHERE task=$1 AND position=$2 AND state='dispatching' AND fingerprint=$5`, task, op.Position, op.State, op.Response, op.Fingerprint)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n != 1 {
		return domain.ErrTransition
	}
	return err
}

package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

func (db Store) Enqueue(ctx context.Context, t domain.Task, input []byte) (domain.Task, error) {
	t.Durable = true
	t.Detail = "等待调度"
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return t, err
	}
	defer tx.Rollback()
	t, err = insertTask(ctx, tx, t)
	if err != nil {
		return t, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO run_inputs(task,snapshot) VALUES($1,$2)", t.ID, input); err != nil {
		return t, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO outbox(task,kind) VALUES($1,'start')", t.ID); err != nil {
		return t, err
	}
	return t, tx.Commit()
}

// Control changes the authoritative state immediately. Signals only reduce
// wake-up latency and can be delivered more than once or out of order.
func (db Store) Control(ctx context.Context, project, id string, version int64, paused bool) (domain.Task, error) {
	if !db.pg {
		return domain.Task{}, domain.ErrTransition
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Task{}, err
	}
	defer tx.Rollback()
	t, err := readTask(tx.QueryRowContext(ctx, `UPDATE tasks SET paused=$1,control_version=control_version+1,updated=$2
 WHERE project=$3 AND id=$4 AND control_version=$5 AND durable AND state='running' AND paused<>$1 RETURNING `+taskFields, paused, time.Now().UnixMilli(), project, id, version))
	if errors.Is(err, sql.ErrNoRows) {
		return t, domain.ErrTransition
	}
	if err != nil {
		return t, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO outbox(task,kind) VALUES($1,'control-' || $2::bigint)", id, t.ControlVersion); err != nil {
		return t, err
	}
	return t, tx.Commit()
}

func (db Store) Events(ctx context.Context, project, id string, after int64) ([]domain.TaskEvent, error) {
	if !db.pg {
		return nil, domain.ErrTransition
	}
	rows, err := db.QueryContext(ctx, `SELECT e.seq,e.state,e.detail,e.paused,e.control_version FROM run_events e JOIN tasks t ON t.id=e.task
 WHERE t.project=$1 AND e.task=$2 AND e.seq>$3 ORDER BY e.seq LIMIT 100`, project, id, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []domain.TaskEvent
	for rows.Next() {
		var e domain.TaskEvent
		if err = rows.Scan(&e.Seq, &e.State, &e.Detail, &e.Paused, &e.ControlVersion); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

type Delivery struct {
	ID                  int64
	Task, Project, Kind string
	Running             bool
}

// A lease, not a lock held during network I/O. An abandoned lease expires.
func (db Store) Claim(ctx context.Context) (Delivery, error) {
	var d Delivery
	err := db.QueryRowContext(ctx, `WITH candidate AS (
 SELECT id FROM outbox WHERE delivered_at IS NULL AND due_at<=now()
 ORDER BY due_at,id FOR UPDATE SKIP LOCKED LIMIT 1
 ) UPDATE outbox o SET attempts=o.attempts+1,due_at=now()+make_interval(secs=>least(120,10*power(2,least(o.attempts,4))))
 FROM candidate c,tasks t WHERE o.id=c.id AND t.id=o.task RETURNING o.id,o.task,t.project,o.kind,t.state='running'`).Scan(&d.ID, &d.Task, &d.Project, &d.Kind, &d.Running)
	return d, err
}

func (db Store) Ack(ctx context.Context, id int64) error {
	_, err := db.ExecContext(ctx, "UPDATE outbox SET delivered_at=now() WHERE id=$1 AND delivered_at IS NULL", id)
	return err
}

// Probe checks the oldest active workflow after delivery. The outbox ack
// stays immutable, while due_at schedules the next independent health check.
func (db Store) Probe(ctx context.Context) (Delivery, error) {
	var d Delivery
	err := db.QueryRowContext(ctx, `WITH candidate AS (
 SELECT o.id FROM tasks t JOIN outbox o ON o.task=t.id
 WHERE t.state='running' AND t.durable AND o.kind='start'
 AND o.delivered_at IS NOT NULL AND o.due_at<=now()
 ORDER BY o.due_at LIMIT 1 FOR UPDATE OF o SKIP LOCKED
 ) UPDATE outbox o SET due_at=now()+interval '2 minutes'
 FROM candidate c,tasks t WHERE o.id=c.id AND t.id=o.task
 RETURNING o.id,o.task,t.project,o.kind,t.state='running'`).Scan(&d.ID, &d.Task, &d.Project, &d.Kind, &d.Running)
	return d, err
}

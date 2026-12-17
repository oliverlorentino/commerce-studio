package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

func (db SQLite) Interrupt(ctx context.Context) error {
	_, err := db.ExecContext(ctx, "UPDATE tasks SET state='interrupted',updated=?,detail='服务重启，任务已中断。' WHERE state='running'", time.Now().UnixMilli())
	return err
}

const taskFields = "seq,id,project,revision,mode,stage,question,provider,created,updated,state,detail,result"

func readTask(row interface{ Scan(...any) error }) (domain.Task, error) {
	var t domain.Task
	var data []byte
	if err := row.Scan(&t.Seq, &t.ID, &t.Project, &t.Revision, &t.Mode, &t.Stage, &t.Question, &t.Provider, &t.Created, &t.Updated, &t.State, &t.Detail, &data); err != nil {
		return t, err
	}
	err := json.Unmarshal(data, &t.Result)
	return t, err
}

func (db SQLite) Task(ctx context.Context, project, id string) (domain.Task, error) {
	t, err := readTask(db.QueryRowContext(ctx, "SELECT "+taskFields+" FROM tasks WHERE project=? AND id=?", project, id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, domain.ErrMissing
	}
	return t, err
}

// Reports are a read model of completed retrievals, including old chat-mode
// explorations. A decision applies to a draft, never to the source report.
const reportPredicate = `state IN ('done','pending','approved','rejected','superseded')
 AND json_array_length(CAST(result AS TEXT),'$.Sources')>0`

func (db SQLite) History(ctx context.Context, project string, before int64, limit int) ([]domain.Task, error) {
	return db.listTasks(ctx, project, before, limit, false)
}

func (db SQLite) Reports(ctx context.Context, project string, before int64, limit int) ([]domain.Task, error) {
	return db.listTasks(ctx, project, before, limit, true)
}

func (db SQLite) listTasks(ctx context.Context, project string, before int64, limit int, reports bool) ([]domain.Task, error) {
	if before == 0 {
		before = math.MaxInt64
	}
	where := "project=? AND seq<?"
	if reports {
		where += " AND " + reportPredicate
	}
	rows, err := db.QueryContext(ctx, "SELECT "+taskFields+" FROM tasks WHERE "+where+" ORDER BY seq DESC LIMIT ?", project, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Task{}
	for rows.Next() {
		t, err := readTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (db SQLite) BeginTask(ctx context.Context, t domain.Task) (domain.Task, error) {
	data, err := json.Marshal(t.Result)
	if err != nil {
		return t, err
	}
	err = db.QueryRowContext(ctx, `INSERT INTO tasks(id,project,revision,mode,stage,question,provider,created,updated,state,detail,result)
 SELECT ?,?,?,?,?,?,?,?,?,?,?,? WHERE EXISTS(SELECT 1 FROM projects WHERE id=? AND revision=?)
 ON CONFLICT DO NOTHING RETURNING seq`, t.ID, t.Project, t.Revision, t.Mode, t.Stage, t.Question, t.Provider, t.Created, t.Updated, t.State, t.Detail, data, t.Project, t.Revision).Scan(&t.Seq)
	if errors.Is(err, sql.ErrNoRows) {
		var running bool
		if e := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM tasks WHERE project=? AND state='running')", t.Project).Scan(&running); e != nil {
			return t, e
		}
		if running {
			return t, domain.ErrBusy
		}
		err = domain.ErrConflict
	}
	return t, err
}

// A cancellation and a late provider reply race on the same state predicate.
// Exactly one terminal write wins. A decision and its product update also
// share one transaction, including the revision comparison.
func (db SQLite) Transition(ctx context.Context, t domain.Task, from domain.State, product *domain.Project) error {
	if !t.CanTransition(from, product) {
		return domain.ErrTransition
	}
	data, err := json.Marshal(t.Result)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE tasks SET state=?,detail=?,updated=?,result=? WHERE project=? AND id=? AND state=?`, t.State, t.Detail, time.Now().UnixMilli(), data, t.Project, t.ID, from)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return domain.ErrTransition
	}
	// Only the latest interpretation can be approved. Retire the previous
	// brief in this transaction, leaving unrelated proposals untouched.
	if from == domain.Running && t.Result.WorkingBrief() != nil {
		_, err = tx.ExecContext(ctx, `UPDATE tasks SET state=?, updated=?,
 result=CAST(json_set(CAST(result AS TEXT),'$.Decision',?) AS BLOB)
 WHERE project=? AND revision=? AND provider=? AND seq<? AND state=?
 AND json_type(CAST(result AS TEXT),'$.Draft.Brief')='object'`,
			domain.Superseded, time.Now().UnixMilli(), domain.Superseded,
			t.Project, t.Revision, t.Provider, t.Seq, domain.Pending)
		if err != nil {
			return err
		}
	}
	if product != nil {
		if err = store(ctx, tx, *product); err != nil {
			return err
		}
	}
	return tx.Commit()
}

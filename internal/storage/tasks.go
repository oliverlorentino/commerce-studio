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

func (db Store) Interrupt(ctx context.Context) error {
	_, err := db.ExecContext(ctx, "UPDATE tasks SET state='interrupted',updated=$1,detail='服务重启，任务已中断。' WHERE state='running' AND NOT durable", time.Now().UnixMilli())
	return err
}

const taskFields = "seq,id,project,revision,mode,stage,question,provider,created,updated,state,detail,result,search_limit,durable,paused,control_version"

// Use the existing result envelope for optional run metadata so older
// histories remain readable. Only the public Message is serialized by HTTP.
type storedResult struct {
	domain.Message
	ReviewOf   string                `json:",omitempty"`
	Checkpoint *domain.ResearchInput `json:",omitempty"`
}

func encodeResult(t domain.Task) ([]byte, error) {
	return json.Marshal(storedResult{Message: t.Result, ReviewOf: t.ReviewOf, Checkpoint: t.Result.Research})
}

func readTask(row interface{ Scan(...any) error }) (domain.Task, error) {
	var t domain.Task
	var data []byte
	if err := row.Scan(&t.Seq, &t.ID, &t.Project, &t.Revision, &t.Mode, &t.Stage, &t.Question, &t.Provider, &t.Created, &t.Updated, &t.State, &t.Detail, &data, &t.SearchLimit, &t.Durable, &t.Paused, &t.ControlVersion); err != nil {
		return t, err
	}
	var stored storedResult
	err := json.Unmarshal(data, &stored)
	t.Result, t.ReviewOf = stored.Message, stored.ReviewOf
	t.Result.Research = stored.Checkpoint
	return t, err
}

func (db Store) Task(ctx context.Context, project, id string) (domain.Task, error) {
	t, err := readTask(db.QueryRowContext(ctx, "SELECT "+taskFields+" FROM tasks WHERE project=$1 AND id=$2", project, id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, domain.ErrMissing
	}
	return t, err
}

// Reports are a read model of completed retrievals, including old chat-mode
// explorations. A decision applies to a draft, never to the source report.
const reportPredicate = `state IN ('done','pending','approved','rejected','superseded')
 AND json_array_length(CAST(result AS TEXT),'$.Sources')>0`

func (db Store) History(ctx context.Context, project string, before int64, limit int) ([]domain.Task, error) {
	return db.listTasks(ctx, project, before, limit, false)
}

func (db Store) Reports(ctx context.Context, project string, before int64, limit int) ([]domain.Task, error) {
	return db.listTasks(ctx, project, before, limit, true)
}

func (db Store) listTasks(ctx context.Context, project string, before int64, limit int, reports bool) ([]domain.Task, error) {
	if before == 0 {
		before = math.MaxInt64
	}
	where := "project=$1 AND seq<$2"
	if reports {
		where += " AND " + db.reportFilter()
	}
	rows, err := db.QueryContext(ctx, "SELECT "+taskFields+" FROM tasks WHERE "+where+" ORDER BY seq DESC LIMIT $3", project, before, limit)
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

func (db Store) BeginTask(ctx context.Context, t domain.Task) (domain.Task, error) {
	return insertTask(ctx, db.DB, t)
}

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func insertTask(ctx context.Context, db queryer, t domain.Task) (domain.Task, error) {
	data, err := encodeResult(t)
	if err != nil {
		return t, err
	}
	err = db.QueryRowContext(ctx, `INSERT INTO tasks(id,project,revision,mode,stage,question,provider,created,updated,state,detail,result,search_limit,durable)
 SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14 WHERE EXISTS(SELECT 1 FROM projects WHERE id=$15 AND revision=$16)
 ON CONFLICT DO NOTHING RETURNING seq`, t.ID, t.Project, t.Revision, t.Mode, t.Stage, t.Question, t.Provider, t.Created, t.Updated, t.State, t.Detail, data, t.SearchLimit, t.Durable, t.Project, t.Revision).Scan(&t.Seq)
	if errors.Is(err, sql.ErrNoRows) {
		var running bool
		if e := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM tasks WHERE project=$1 AND state='running')", t.Project).Scan(&running); e != nil {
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
func (db Store) Transition(ctx context.Context, t domain.Task, from domain.State, product *domain.Project) error {
	if !t.CanTransition(from, product) {
		return domain.ErrTransition
	}
	data, err := encodeResult(t)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE tasks SET state=$1,detail=$2,updated=$3,result=$4 WHERE project=$5 AND id=$6 AND state=$7 AND (NOT durable OR $8 OR (NOT paused AND control_version=$9))`, t.State, t.Detail, time.Now().UnixMilli(), data, t.Project, t.ID, from, from != domain.Running || t.State == domain.Cancelled || t.State == domain.Interrupted, t.ControlVersion)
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
		query := `UPDATE tasks SET state=$1, updated=$2,
 result=CAST(json_set(CAST(result AS TEXT),'$.Decision',$3) AS BLOB)
 WHERE project=$4 AND revision=$5 AND provider=$6 AND seq<$7 AND state=$8
 AND json_type(CAST(result AS TEXT),'$.Draft.Brief')='object'`
		if db.pg {
			query = `UPDATE tasks SET state=$1, updated=$2,
   result=convert_to(jsonb_set(convert_from(result,'UTF8')::jsonb,'{Decision}',to_jsonb($3::text))::text,'UTF8')
   WHERE project=$4 AND revision=$5 AND provider=$6 AND seq<$7 AND state=$8
   AND jsonb_typeof(convert_from(result,'UTF8')::jsonb #> '{Draft,Brief}')='object'`
		}
		_, err = tx.ExecContext(ctx, query,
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

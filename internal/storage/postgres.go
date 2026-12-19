package storage

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

//go:embed postgres.sql
var schema string

func OpenPostgres(ctx context.Context, dsn string) (Store, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return Store{}, err
	}
	db.SetMaxOpenConns(14)
	db.SetMaxIdleConns(6)
	db.SetConnMaxLifetime(30 * time.Minute)
	if _, err = db.ExecContext(ctx, schema); err != nil {
		db.Close()
		return Store{}, fmt.Errorf("prepare PostgreSQL: %w", err)
	}
	return Store{DB: db, pg: true}, nil
}

func (db Store) reportFilter() string {
	if !db.pg {
		return reportPredicate
	}
	return `state IN ('done','approved') AND
 length(convert_from(result,'UTF8')::jsonb->>'Answer')>0 AND jsonb_typeof(convert_from(result,'UTF8')::jsonb->'Sources'->0)='string'`
}

// Import runs before accepting requests. Never merge two live workspaces.
func (db Store) Import(ctx context.Context, src Store) error {
	if !db.pg || src.pg {
		return errors.New("expected SQLite source and PostgreSQL destination")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM projects)").Scan(&exists); err != nil {
		return err
	}
	if exists {
		return errors.New("import requires empty destination")
	}
	for _, spec := range []struct {
		table, cols, order string
		n                  int
	}{
		{"projects", "id,revision,updated,body,summary", "rowid", 5},
		{"assets", "id,project,mime,body", "rowid", 4},
		{"tasks", taskFields, "seq", 17},
	} {
		rows, err := src.QueryContext(ctx, "SELECT "+spec.cols+" FROM "+spec.table+" ORDER BY "+spec.order)
		if err != nil {
			return err
		}
		defer rows.Close()
		vals, refs := make([]any, spec.n), make([]any, spec.n)
		binds := ""
		for i := range vals {
			refs[i] = &vals[i]
			if i > 0 {
				binds += ","
			}
			binds += fmt.Sprintf("$%d", i+1)
		}
		for rows.Next() {
			if err := rows.Scan(refs...); err != nil {
				return err
			}
			if spec.table == "tasks" && vals[10] == "running" {
				return errors.New("stop active tasks before import")
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO "+spec.table+"("+spec.cols+") VALUES("+binds+")", vals...); err != nil {
				return err
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "SELECT setval('tasks_seq_seq',COALESCE(max(seq),0)+1,false) FROM tasks"); err != nil {
		return err
	}
	return tx.Commit()
}

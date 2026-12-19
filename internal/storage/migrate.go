package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

// The old UI stored messages in the product blob. Move them once, together
// with the schema version, so a crash cannot create duplicate messages.
func migrate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > 3 {
		return fmt.Errorf("unsupported database version %d", version)
	}
	if version == 0 {
		if err = migrateHistory(tx); err != nil {
			return err
		}
	}
	if version < 2 {
		if _, err = tx.Exec(`ALTER TABLE tasks ADD COLUMN provider TEXT NOT NULL DEFAULT '';
 UPDATE tasks SET provider='openai' WHERE mode IN ('chat','search');
 PRAGMA user_version=2;`); err != nil {
			return err
		}
	}
	if version < 3 {
		if _, err := tx.Exec(`ALTER TABLE tasks ADD COLUMN search_limit INTEGER NOT NULL DEFAULT 0;
 ALTER TABLE tasks ADD COLUMN durable BOOLEAN NOT NULL DEFAULT FALSE;
 ALTER TABLE tasks ADD COLUMN paused BOOLEAN NOT NULL DEFAULT FALSE;
 ALTER TABLE tasks ADD COLUMN control_version INTEGER NOT NULL DEFAULT 0;
 PRAGMA user_version=3;`); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("CREATE INDEX IF NOT EXISTS published_reports ON tasks(project,seq DESC) WHERE " + reportPredicate); err != nil {
		return err
	}
	return tx.Commit()
}
func migrateHistory(tx *sql.Tx) error {
	_, err := tx.Exec(`CREATE TABLE tasks(
 seq INTEGER PRIMARY KEY, id TEXT NOT NULL UNIQUE, project TEXT NOT NULL REFERENCES projects(id),
 revision INTEGER NOT NULL, mode TEXT NOT NULL, stage TEXT NOT NULL, question TEXT NOT NULL,
 created INTEGER NOT NULL, updated INTEGER NOT NULL, state TEXT NOT NULL, detail TEXT NOT NULL, result BLOB NOT NULL);
 CREATE INDEX project_history ON tasks(project,seq DESC);
 CREATE UNIQUE INDEX active_task ON tasks(project) WHERE state='running';
 PRAGMA user_version=1;`)
	if err != nil {
		return err
	}
	rows, err := tx.Query("SELECT id FROM projects")
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		var updated int64
		var body []byte
		if err = tx.QueryRow("SELECT updated,body FROM projects WHERE id=?", id).Scan(&updated, &body); err != nil {
			return err
		}
		var old struct {
			domain.Product
			Messages []domain.Message
		}
		if err = json.Unmarshal(body, &old); err != nil {
			return err
		}
		for i, msg := range old.Messages {
			state := domain.State(msg.Decision)
			if state == "" {
				state = domain.Done
			}
			data, err := json.Marshal(msg)
			if err != nil {
				return err
			}
			// Older drafts have no provable base revision. Keep them readable and discardable.
			_, err = tx.Exec(`INSERT INTO tasks(id,project,revision,mode,stage,question,created,updated,state,detail,result)
 VALUES(?,?,0,'legacy','',?,?,?,?,'',?)`, fmt.Sprintf("legacy-%s-%d", id, i), id, msg.Question, updated, updated, state, data)
			if err != nil {
				return err
			}
		}
		data, err := json.Marshal(old.Product)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("UPDATE projects SET body=? WHERE id=?", data, id); err != nil {
			return err
		}
	}
	return nil
}

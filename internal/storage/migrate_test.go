package storage

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

func TestMigrateHistoryOnce(t *testing.T) {
	file := filepath.Join(t.TempDir(), "old.db")
	raw, err := sql.Open("sqlite3", file)
	if err != nil {
		t.Fatal(err)
	}
	_, err = raw.Exec(`CREATE TABLE projects(id TEXT PRIMARY KEY,revision INTEGER,updated INTEGER,body BLOB,summary BLOB);
 INSERT INTO projects VALUES('old',7,100,'{"Name":"v1","Messages":[{"Question":"Q1","Answer":"A1"},{"Question":"Q2","Decision":"pending","Draft":{"Plans":[{"Name":"P"}]}}]}','{}')`)
	if err != nil {
		t.Fatal(err)
	}
	raw.Close()
	for range 2 {
		db, err := Open(file)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := db.History(t.Context(), "old", 0, 20)
		if err != nil || len(rows) != 2 || rows[0].State != domain.Pending || rows[0].Revision != 0 || rows[0].Result.Draft.Plans[0].Name != "P" || rows[1].Result.Answer != "A1" {
			t.Fatal(rows, err)
		}
		older, err := db.History(t.Context(), "old", rows[0].Seq, 1)
		if err != nil || len(older) != 1 || older[0].Question != "Q1" {
			t.Fatal(older, err)
		}
		p, err := db.Load(t.Context(), "old")
		if err != nil || p.Revision != 7 || p.Product.Name != "v1" {
			t.Fatal(p, err)
		}
		db.Close()
	}
}

func TestProviderMigration(t *testing.T) {
	file := filepath.Join(t.TempDir(), "v1.db")
	raw, err := sql.Open("sqlite3", file)
	if err != nil {
		t.Fatal(err)
	}
	_, err = raw.Exec(`CREATE TABLE tasks(seq INTEGER PRIMARY KEY,id TEXT,project TEXT,revision INTEGER,mode TEXT,stage TEXT,question TEXT,created INTEGER,updated INTEGER,state TEXT,detail TEXT,result BLOB);
 INSERT INTO tasks VALUES(1,'a','p',2,'search','','question',1,2,'done','','{"Answer":"answer"}'),(2,'b','p',2,'profit','','question',2,3,'done','','{}');
 PRAGMA user_version=1;`)
	if err != nil {
		t.Fatal(err)
	}
	raw.Close()
	db, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	history, err := db.History(t.Context(), "p", 0, 10)
	if err != nil || len(history) != 2 || history[0].Provider != "" || history[1].Provider != "openai" || history[1].Result.Answer != "answer" {
		t.Fatal(history, err)
	}
}

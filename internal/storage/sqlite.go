package storage

import (
	"context"
	"database/sql"
	"encoding/json"

	_ "github.com/mattn/go-sqlite3"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

type Store struct {
	*sql.DB
	pg bool
}

func Open(path string) (Store, error) {
	db, err := sql.Open("sqlite3", path+"?_journal_mode=WAL&_busy_timeout=5000&_foreign_keys=on&_synchronous=FULL&_txlock=immediate")
	if err != nil {
		return Store{}, err
	}
	db.SetMaxOpenConns(6)
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS projects(id TEXT PRIMARY KEY, revision INTEGER NOT NULL, updated INTEGER NOT NULL, body BLOB NOT NULL, summary BLOB NOT NULL);
 CREATE INDEX IF NOT EXISTS recent ON projects(updated DESC);
 CREATE TABLE IF NOT EXISTS assets(id TEXT PRIMARY KEY, project TEXT REFERENCES projects(id), mime TEXT, body BLOB);`)
	if err == nil {
		err = migrate(db)
	}
	if err != nil {
		db.Close()
	}
	return Store{DB: db}, err
}

func (db Store) List(ctx context.Context) ([]domain.Summary, error) {
	order := "updated DESC,rowid DESC"
	if db.pg {
		order = "updated DESC,ordinal DESC"
	}
	rows, err := db.QueryContext(ctx, `SELECT summary, (SELECT COUNT(*) FROM tasks WHERE project=projects.id AND `+db.reportFilter()+`) FROM projects ORDER BY `+order)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Summary{}
	for rows.Next() {
		var s domain.Summary
		var raw []byte
		var reports int
		if err = rows.Scan(&raw, &reports); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		s.Reports = reports
		out = append(out, s)
	}
	return out, rows.Err()
}

func (db Store) Load(ctx context.Context, id string) (domain.Project, error) {
	p := domain.Project{ID: id}
	var raw []byte
	if err := db.QueryRowContext(ctx, "SELECT revision,updated,body FROM projects WHERE id=$1", id).Scan(&p.Revision, &p.Updated, &raw); err != nil {
		return p, err
	}
	err := json.Unmarshal(raw, &p.Product)
	return p, err
}

func (db Store) Store(ctx context.Context, p domain.Project) error {
	return store(ctx, db, p)
}

type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func store(ctx context.Context, db executor, p domain.Project) error {
	v := p.Product
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(body) > 1900<<10 {
		return domain.ErrInvalid
	}
	summary, err := json.Marshal(domain.Summary{ID: p.ID, Name: v.Name, Market: v.Market, Updated: p.Updated, Sample: v.Sample, Archived: v.Archived, Evidence: len(v.Evidence), Plans: len(v.Plans), Designs: len(v.Designs)})
	if err != nil {
		return err
	}
	if p.Revision == 1 {
		_, err = db.ExecContext(ctx, "INSERT INTO projects(id,revision,updated,body,summary) VALUES($1,$2,$3,$4,$5)", p.ID, 1, p.Updated, body, summary)
		return err
	}
	result, err := db.ExecContext(ctx, "UPDATE projects SET revision=$1,updated=$2,body=$3,summary=$4 WHERE id=$5 AND revision=$6", p.Revision, p.Updated, body, summary, p.ID, p.Revision-1)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrConflict
	}
	return nil
}

func (db Store) PutAsset(ctx context.Context, project, id, mime string, data []byte) error {
	_, err := db.ExecContext(ctx, "INSERT INTO assets VALUES($1,$2,$3,$4)", id, project, mime, data)
	return err
}

func (db Store) Asset(ctx context.Context, project, id string) (string, []byte, error) {
	var mime string
	var data []byte
	err := db.QueryRowContext(ctx, "SELECT mime,body FROM assets WHERE id=$1 AND project=$2", id, project).Scan(&mime, &data)
	return mime, data, err
}

func (db Store) AssetType(ctx context.Context, project, id string) (string, error) {
	var mime string
	err := db.QueryRowContext(ctx, "SELECT mime FROM assets WHERE project=$1 AND id=$2", project, id).Scan(&mime)
	return mime, err
}

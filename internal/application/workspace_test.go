package application_test

import (
	"context"
	"errors"
	"github.com/oliverlorentino/commerce-studio/internal/application"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
	"github.com/oliverlorentino/commerce-studio/internal/storage"
	"path/filepath"
	"testing"
)

func TestRevisionAndDurability(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "test.db")
	db, err := storage.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	ws := application.Workspace{Store: db}
	v := domain.Product{Name: "test", Choice: -1, Selected: -1, Designs: []domain.Design{{Name: "first", Height: 100, Base: 80}}}
	row, err := ws.Save(ctx, domain.Project{Product: v})
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for range 2 {
		go func() { _, err := ws.Save(ctx, row); results <- err }()
	}
	a, b := <-results, <-results
	if !((a == nil && errors.Is(b, domain.ErrConflict)) || (b == nil && errors.Is(a, domain.ErrConflict))) {
		t.Fatalf("expected only one write: %v %v", a, b)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = storage.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ws = application.Workspace{Store: db}
	saved, err := ws.Load(ctx, row.ID)
	if err != nil || saved.Revision != 2 {
		t.Fatal("data lost on reopen", err)
	}
	saved.Product.Designs[0].Name = "changed"
	if _, err = ws.Save(ctx, saved); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("previous design overwritten")
	}
}

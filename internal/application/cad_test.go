package application_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/oliverlorentino/commerce-studio/internal/application"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

func TestSolidVersionsAreServerOwned(t *testing.T) {
	db, _, p := setup(t)
	ws := application.Workspace{Store: db}
	ctx := t.Context()
	d := domain.Design{Name: "part", Plan: "A", Height: 80, CAD: &domain.CAD{Version: 1, Features: []domain.Feature{{Op: "add", Width: 20, Depth: 30, Height: 80}}, Size: [3]float64{20, 30, 80}, Volume: 48000}}
	p.Product.Designs = []domain.Design{d}
	if err := p.Product.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := ws.Save(ctx, p); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("client injected a recipe", err)
	}
	p.Revision++
	if err := db.Store(ctx, p); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(p)
	var input domain.Project
	if err := json.Unmarshal(data, &input); err != nil {
		t.Fatal(err)
	}
	input.Product.Name = "renamed"
	saved, err := ws.Save(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	saved.Product.Designs[0].CAD.Features[0].X = 3
	if _, err := ws.Save(ctx, saved); !errors.Is(err, domain.ErrInvalid) {
		t.Fatal("mutated past version", err)
	}
}

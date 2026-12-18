package cad

import (
	"errors"
	"math"
	"os"
	"testing"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

func TestSolid(t *testing.T) {
	if os.Getenv("STUDIO_TEST_CAD") != "1" {
		t.Skip("requires CadQuery")
	}
	ops := []domain.Feature{{Op: "add", Width: 50, Depth: 20, Height: 3, Radius: 3}, {Op: "cut", Width: 4, Depth: 4, Radius: 2, X: -20, Z: -1, Height: 5}}
	b, err := Build(t.Context(), ops)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(b.Volume-3*(1000-9*(4-math.Pi)-4*math.Pi)) > 0.001 || math.Abs(b.Size[2]-3) > 0.001 {
		t.Fatal(b.Volume, b.Size)
	}
	ops[1].X = -80
	var invalid Invalid
	if _, err := Build(t.Context(), ops); !errors.As(err, &invalid) {
		t.Fatal(err)
	}
}

func TestRejectInvalidFeaturesBeforeExecution(t *testing.T) {
	box := domain.Feature{Op: "add", Width: 12, Depth: 15, Height: 6}
	badRadius := box
	badRadius.Radius = 8
	firstCut := box
	firstCut.Op = "cut"
	unknown := box
	unknown.Op = "shell"
	for _, features := range [][]domain.Feature{nil, {firstCut}, {badRadius}, {box, unknown}, make([]domain.Feature, 17)} {
		var invalid Invalid
		if _, err := Build(t.Context(), features); !errors.As(err, &invalid) {
			t.Fatal(features, err)
		}
	}
}

func TestReimportedPocketMustMatchApprovedFloor(t *testing.T) {
	if os.Getenv("STUDIO_TEST_CAD") != "1" {
		t.Skip("requires CadQuery")
	}
	plan := domain.Plan{Name: "tray", Width: 90, Depth: 60, Height: 16, Floor: 3}
	d := domain.Design{Plan: plan.Name, Height: plan.Height}
	for _, floor := range []float64{2.9, 3} {
		ops := []domain.Feature{{Op: "add", Width: 90, Depth: 60, Height: 16, Radius: 8}, {Op: "cut", Width: 84, Depth: 54, Height: 15, Z: floor, Radius: 5}}
		b, err := Build(t.Context(), ops)
		if err != nil {
			t.Fatal(err)
		}
		recipe := domain.CAD{Version: 1, Features: ops, Size: b.Size, Floor: b.Floor, Volume: b.Volume}
		if math.Abs(b.Floor-floor) > 0.001 || recipe.Matches(plan, d) != (floor == 3) {
			t.Fatal("floor", floor, b.Floor)
		}
	}
}

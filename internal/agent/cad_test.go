package agent

import (
	"testing"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

func TestSlotsKeepTheirFullWidthThroughBothEnds(t *testing.T) {
	plan := domain.Plan{Width: 60, Depth: 22, Height: 14, Floor: 6}
	features := []domain.Feature{
		{Op: "add", X: 30, Y: 11, Width: 60, Depth: 22, Height: 14, Radius: 2},
		{Op: "slot_y", X: 12, Width: 6, Z: 6, Radius: 2},
		{Op: "slot_x", Y: 3, Depth: 4, Z: 6},
		{Op: "cut", Width: 6, Depth: 24, Radius: 2},
	}
	pocket := features[3]
	if err := expandSlots(features, plan); err != nil {
		t.Fatal(err)
	}
	if features[1] != (domain.Feature{Op: "cut", X: 12, Y: 11, Z: 6, Width: 6, Depth: 24, Height: 9}) ||
		features[2] != (domain.Feature{Op: "cut", X: 30, Y: 3, Z: 6, Width: 62, Depth: 4, Height: 9}) || features[3] != pocket {
		t.Fatal(features)
	}
	if err := expandSlots([]domain.Feature{{Op: "slot_y"}}, plan); err == nil {
		t.Fatal("slot before stock")
	}
}

package domain

import "math"

// Each feature is an upright extrusion. X,Y are the profile centre, Z
// is the lower face. All coordinates are millimetres.
type Feature struct {
	Op                           string
	X, Y, Z                      float64
	Width, Depth, Height, Radius float64
}

type CAD struct {
	Version  int
	Features []Feature
	Size     [3]float64
	Floor    float64 `json:",omitempty"`
	Volume   float64
}

func ValidFeatures(features []Feature) bool {
	if len(features) < 1 || len(features) > 16 {
		return false
	}
	for i, f := range features {
		if f.Op != "add" && (i == 0 || f.Op != "cut") {
			return false
		}
		for _, v := range []float64{f.X, f.Y, f.Z, f.Width, f.Depth, f.Height, f.Radius} {
			if math.IsNaN(v) || math.Abs(v) > 2000 {
				return false
			}
		}
		if min(f.Width, f.Depth, f.Height) < 0.1 || f.Radius < 0 || 2*f.Radius > min(f.Width, f.Depth) {
			return false
		}
	}
	return true
}

// Older and manually entered plans may only specify height.
func (p Plan) ValidSize() bool {
	return height(p.Height) && (p.Width == 0 && p.Depth == 0 || height(p.Width) && height(p.Depth)) && p.Floor >= 0 && p.Floor < p.Height
}

func (c CAD) Matches(plan Plan, d Design) bool {
	return c.Version == 1 && ValidFeatures(c.Features) && c.Volume > 0 && min(c.Size[0], c.Size[1], c.Size[2]) > 0 &&
		d.Model == "" && d.Base == 0 && d.Label == "" && d.Plan == plan.Name && d.Height == plan.Height && math.Abs(c.Size[2]-d.Height) < 0.001 &&
		(plan.Width == 0 || math.Abs(c.Size[0]-plan.Width) < 0.001 && math.Abs(c.Size[1]-plan.Depth) < 0.001) &&
		(plan.Floor == 0 || math.Abs(c.Floor-plan.Floor) < 0.001)
}

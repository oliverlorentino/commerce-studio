package domain

import (
	"reflect"
	"slices"
	"strings"
)

// Appending a new version keeps historic sample packages reproducible.
func (p Product) CanReplace(previous Product) bool {
	return p.Sample == previous.Sample &&
		len(p.Designs) >= len(previous.Designs) &&
		slices.EqualFunc(p.Designs[:len(previous.Designs)], previous.Designs, func(a, b Design) bool { return reflect.DeepEqual(a, b) }) &&
		len(p.Plans) >= len(previous.Plans) &&
		slices.Equal(p.Plans[:len(previous.Plans)], previous.Plans)
}

func (p Product) validReferences() bool {
	names := make(map[string]bool)
	for _, plan := range p.Plans {
		name := strings.TrimSpace(plan.Name)
		if name == "" || names[name] {
			return false
		}
		names[name] = true
	}
	if p.Selected >= 0 && p.Costs.Production != p.Quotes[p.Selected].Price {
		return false
	}
	for _, d := range p.Designs {
		if len(d.Label) > 16 || d.Label != "" && d.Base < 30 {
			return false
		}
		if d.CAD != nil {
			if !slices.ContainsFunc(p.Plans, func(v Plan) bool { return d.CAD.Matches(v, d) }) {
				return false
			}
			continue
		}
		if p.Sample == "" && d.Model == "" && d.Base == 0 {
			return false
		}
	}
	return true
}

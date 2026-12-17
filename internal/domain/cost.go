package domain

// All prices are USD cents. Rate and target margin are basis points.
type Costs struct {
	Sale, Production, Labor, Shipping, Packaging, Risk, Other, Rate, Target int64
}

type Profit struct{ Total, Contribution, Ceiling, Minimum int64 }

func money(c int64) bool { return c >= 0 && c <= 100000000 }

func (c Costs) Valid() bool {
	for _, v := range []int64{c.Sale, c.Production, c.Labor, c.Shipping, c.Packaging, c.Risk, c.Other} {
		if !money(v) {
			return false
		}
	}
	return c.Rate >= 0 && c.Target >= 0 && c.Rate < 10000 && c.Target < 10000-c.Rate
}

func (c Costs) Calculate() (Profit, error) {
	if !c.Valid() {
		return Profit{}, ErrInvalid
	}
	other := c.Labor + c.Shipping + c.Packaging + c.Risk + c.Other
	available := 10000 - c.Rate - c.Target
	total := other + c.Production + (c.Sale*c.Rate+5000)/10000
	return Profit{total, c.Sale - total, c.Sale*available/10000 - other, ((other+c.Production)*10000 + available - 1) / available}, nil
}

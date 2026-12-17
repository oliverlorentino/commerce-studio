package domain

import "testing"

func TestUnitEconomics(t *testing.T) {
	c := Costs{Sale: 6999, Production: 2000, Labor: 750, Shipping: 900, Packaging: 200, Risk: 300, Other: 1000, Rate: 1000, Target: 3000}
	result, err := c.Calculate()
	if err != nil || result != (Profit{Total: 5850, Contribution: 1149, Ceiling: 1049, Minimum: 8584}) {
		t.Fatalf("%+v %v", result, err)
	}
	c.Target = 9000
	if _, err = c.Calculate(); err == nil {
		t.Fatal("accepted zero denominator")
	}
	c.Target = 0
	c.Labor = -1
	if _, err = c.Calculate(); err == nil {
		t.Fatal("accepted negative costs")
	}
}

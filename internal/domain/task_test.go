package domain

import (
	"errors"
	"testing"
)

func TestTaskStateMachine(t *testing.T) {
	p := Project{ID: "p", Revision: 5}
	row := Task{Project: p.ID, Request: Request{Revision: 4}, Result: Message{Draft: &Proposal{}, Decision: "pending"}}
	for _, from := range []State{Running, Pending, Approved, Rejected, Done, Cancelled, Interrupted, Failed} {
		for _, to := range []State{Running, Pending, Approved, Rejected, Done, Cancelled, Interrupted, Failed} {
			row.State = to
			want := from == Running && to != Approved && to != Rejected || from == Pending && to == Rejected
			if row.CanTransition(from, nil) != want || row.CanTransition(from, &p) != (from == Pending && to == Approved) {
				t.Fatal(from, to)
			}
		}
	}
}
func TestProposalApproval(t *testing.T) {
	p := Project{ID: "p", Revision: 1, Product: Product{Name: "p", Choice: -1, Selected: -1}}
	draft := &Proposal{Plans: []Plan{{Name: "item", Height: 100}}, Evidence: []Evidence{{Name: "source", Source: "https://example.com", SKU: "A"}}, Design: &Design{Name: "stand", Height: 50, Base: 40, Label: "Ok"}}
	row := Task{Project: p.ID, Request: Request{Revision: 1}, State: Pending, Result: Message{Draft: draft}}
	next, err := row.Decide(p, Approved)
	if err != nil || next.Revision != 2 || len(next.Product.Plans) != 1 || len(next.Product.Designs) != 1 || len(next.Product.Evidence) != 1 || len(p.Product.Plans) != 0 {
		t.Fatal(next, err)
	}
	if _, err = row.Decide(next, Approved); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	if _, err = row.Decide(next, Rejected); err != nil {
		t.Fatal(err)
	}
	row.Revision++
	if _, err = row.Decide(next, Approved); !errors.Is(err, ErrInvalid) {
		t.Fatal("duplicate proposal", err)
	}
	draft.Design.Label = "invalid!"
	row.Revision = 1
	if _, err = row.Decide(p, Approved); !errors.Is(err, ErrInvalid) {
		t.Fatal("invalid design", err)
	}
}
func TestValidateRequest(t *testing.T) {
	r := Request{ID: "00000000000000000000000000000000", Revision: 1, Question: "q"}
	for _, mode := range []string{"chat", "search", "profit", "quotes", "budget", "unknown", "image", ""} {
		r.Mode = mode
		if (r.Validate() == nil) != (mode != "" && mode != "unknown" && mode != "image") {
			t.Fatal(mode)
		}
	}
}

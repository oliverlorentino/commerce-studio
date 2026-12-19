package domain

import (
	"errors"
	"strings"
)

var (
	ErrMissing    = errors.New("task not found")
	ErrBusy       = errors.New("task capacity reached")
	ErrStale      = errors.New("proposal based on older revision")
	ErrTransition = errors.New("conflicting task action")
)

type State string

const (
	Running     State = "running"
	Done        State = "done"
	Pending     State = "pending"
	Approved    State = "approved"
	Rejected    State = "rejected"
	Superseded  State = "superseded"
	Cancelled   State = "cancelled"
	Interrupted State = "interrupted"
	Failed      State = "failed"
)

type Request struct {
	ID, Mode, Stage, Question, Provider string
	Revision                            int64
	SearchLimit                         int
	ReviewOf                            string `json:",omitempty"`
}

const DefaultSearchLimit = 3

func (r Request) AllowsSearch() bool {
	return r.Mode == "chat" || r.Mode == "plan" || r.Mode == "cad" || r.Mode == "search" || r.Mode == "explore"
}

// Model conversations can use search by default. Local shortcuts and
// checkpoint-only reviews never acquire a web budget.
func (r Request) WebBudget() int {
	if !r.AllowsSearch() {
		return 0
	}

	if r.SearchLimit == 0 {
		return DefaultSearchLimit
	}
	return r.SearchLimit
}

func (r Request) Local() bool {
	return r.Mode == "profit" || r.Mode == "quotes" || r.Mode == "budget"
}
func (r Request) Validate() error {
	if !ID.MatchString(r.ID) || r.Revision < 1 || len(r.Stage) > 100 || len(r.Question) > 8000 || strings.TrimSpace(r.Question) == "" {
		return ErrInvalid
	}
	if r.Mode == "compare" {
		if !ID.MatchString(r.ReviewOf) || r.ReviewOf == r.ID || r.SearchLimit != 0 {
			return ErrInvalid
		}
		return nil
	}
	if r.ReviewOf != "" || r.SearchLimit < 0 || r.SearchLimit > DefaultSearchLimit {
		return ErrInvalid
	}
	if r.AllowsSearch() {
		return nil
	}
	if !r.Local() || r.SearchLimit > 1 {
		return ErrInvalid
	}
	return nil
}

type ReportReference struct {
	ID      string
	Seq     int64
	Options []string
}
type Task struct {
	Previous *ReportReference `json:",omitempty"`
	Request
	Project               string
	Durable, Paused       bool
	ControlVersion        int64
	Seq, Created, Updated int64
	State                 State
	Detail                string
	Result                Message
}

// Done preserves historical reports created before explicit approval.
// New research enters Pending and is only published after approval.
func (t Task) HasReport() bool {
	switch t.State {
	case Done, Approved:
		return len(t.Result.Sources) > 0 && t.Result.Answer != ""
	}
	return false
}

// Decide returns a new snapshot. The stored proposal is the sole source of edits.
func (t Task) Decide(p Project, decision State) (Project, error) {
	if decision != Approved && decision != Rejected || t.Project != p.ID {
		return p, ErrInvalid
	}
	if t.State != Pending || t.Result.Draft == nil {
		return p, ErrTransition
	}
	if decision == Rejected {
		return p, nil
	}
	if p.Revision != t.Revision {
		return p, ErrStale
	}
	d := t.Result.Draft
	if d.Report && (len(t.Result.Sources) == 0 || t.Result.Answer == "") {
		return p, ErrInvalid
	}
	v := p.Product
	if b := d.Brief; b != nil {
		if !b.Ready() || len(d.Evidence)+len(d.Plans) > 0 || d.Design != nil {
			return p, ErrInvalid
		}
		if v.Direction == nil || v.Direction.Item != b.Item || v.Market != b.Market {
			v.ResearchReport = ""
		}
		direction := b.Direction
		v.Direction = &direction
		v.Market, v.Channel, v.Idea = b.Market, b.Channel, b.Summary
	}
	for _, e := range d.Evidence {
		for _, old := range v.Evidence {
			if e.Source == old.Source && e.SKU == old.SKU {
				return p, ErrInvalid
			}
		}
		v.Evidence = append(v.Evidence, e)
	}
	v.Plans = append(v.Plans, d.Plans...)
	if d.Design != nil {
		v.Designs = append(v.Designs, *d.Design)
	}
	if err := v.Validate(); err != nil {
		return p, err
	}
	p.Product = v
	p.Revision++
	return p, nil
}

// CanTransition centralizes the persisted state machine, including progress
// writes. Only an approval may carry a replacement product.
func (t Task) CanTransition(from State, p *Project) bool {
	switch from {
	case Running:
		switch t.State {
		case Running, Done, Failed, Cancelled, Interrupted:
			return p == nil
		case Pending:
			return p == nil && t.Result.Draft != nil && t.Result.Decision == string(Pending)
		}
	case Pending:
		switch t.State {
		case Approved:
			return p != nil && p.ID == t.Project && p.Revision == t.Revision+1
		case Rejected:
			return p == nil
		}
	}
	return false
}

type TaskEvent struct {
	Seq, ControlVersion int64
	State               State
	Paused              bool
	Detail              string
}

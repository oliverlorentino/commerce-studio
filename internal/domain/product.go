package domain

import (
	"errors"
	"math"
	"regexp"
	"strings"
)

var ErrInvalid = errors.New("invalid product")
var ErrConflict = errors.New("revision conflict")
var lettering = regexp.MustCompile("^[A-Za-z0-9 ]{0,16}$")
var ID = regexp.MustCompile("^[0-9a-f]{32}$")

type Evidence struct {
	Name, SKU, Source, Finding string
	Price                      int64
}

type Plan struct {
	Width                                        float64 `json:",omitempty"`
	Depth                                        float64 `json:",omitempty"`
	Floor                                        float64 `json:",omitempty"`
	Name, Material, Process, Customization, Spec string
	Height                                       float64
}

type Quote struct {
	Supplier, Process, Source, Plan, Design string
	MOQ, Days, Price                        int64
}

type Design struct {
	CAD                                   *CAD `json:",omitempty"`
	Name, Model, Image, Label, Plan, Note string
	Height, Base                          float64
}

type Review struct{ Design, Status, Comment string }

type SearchHit struct{ URL, Title, Excerpt string }

// ResearchInput is a server-owned checkpoint. Do not publish page excerpts
// as assistant output or feed them into subsequent conversation history.
type ResearchInput struct {
	Version  int `json:",omitempty"`
	Brief    Brief
	Question string
	Hits     []SearchHit
}

type Message struct {
	Retrieved        []string       `json:",omitempty"` // inspected links, without a published report
	NoMatches        bool           `json:",omitempty"`
	Research         *ResearchInput `json:"-"`
	Options          []string       `json:",omitempty"`
	Intake           *Brief         `json:",omitempty"`
	Question, Answer string
	Steps            []string
	Sources          []string
	Draft            *Proposal
	Decision         string
}

func (m Message) WorkingBrief() *Brief {
	if m.Decision == string(Pending) && m.Draft != nil {
		return m.Draft.Brief
	}
	return m.Intake
}

type Proposal struct {
	Report   bool   `json:",omitempty"`
	Brief    *Brief `json:",omitempty"`
	Evidence []Evidence
	Plans    []Plan
	Design   *Design
}

type Product struct {
	ResearchReport                      string     `json:",omitempty"`
	Direction                           *Direction `json:",omitempty"`
	Name, Market, Idea, Channel, Sample string
	Evidence                            []Evidence
	Plans                               []Plan
	Choice                              int
	Quotes                              []Quote
	Selected                            int
	Costs                               Costs
	Designs                             []Design
	Reviews                             []Review
	Archived                            bool
}

type Project struct {
	ID                string
	Revision, Updated int64
	Product           Product
}

type Summary struct {
	Reports                  int
	ID, Name, Market, Sample string
	Updated                  int64
	Archived                 bool
	Evidence, Plans, Designs int
}

func (p Product) Validate() error {
	if strings.TrimSpace(p.Name) == "" || len(p.Name) > 900 || !p.Costs.Valid() {
		return ErrInvalid
	}
	if p.Choice < -1 || p.Choice >= len(p.Plans) || p.Selected < -1 || p.Selected >= len(p.Quotes) {
		return ErrInvalid
	}
	if p.ResearchReport != "" && (!ID.MatchString(p.ResearchReport) || p.Direction == nil) {
		return ErrInvalid
	}
	if p.Direction != nil && !p.Brief().Ready() {
		return ErrInvalid
	}
	if !p.validReferences() {
		return ErrInvalid
	}
	switch p.Sample {
	case "", "puppy", "lamp", "vessel":
	default:
		return ErrInvalid
	}
	for _, e := range p.Evidence {
		if strings.TrimSpace(e.Name) == "" || strings.TrimSpace(e.Source) == "" || !money(e.Price) {
			return ErrInvalid
		}
	}
	for _, v := range p.Plans {
		if v.Name == "" || !v.ValidSize() {
			return ErrInvalid
		}
	}
	for _, q := range p.Quotes {
		if strings.TrimSpace(q.Supplier) == "" || q.Days > 1000000 || q.MOQ > 1000000000 || !money(q.Price) || q.MOQ < 0 || q.Days < 0 {
			return ErrInvalid
		}
	}
	for _, d := range p.Designs {
		if strings.TrimSpace(d.Name) == "" || !lettering.MatchString(d.Label) || !height(d.Height) || d.Base < 0 || d.Base > 500 || math.IsNaN(d.Base) {
			return ErrInvalid
		}
		for _, asset := range []string{d.Model, d.Image} {
			if asset != "" && !ID.MatchString(asset) {
				return ErrInvalid
			}
		}
	}
	return nil
}

func height(v float64) bool { return v > 0 && v <= 10000 }

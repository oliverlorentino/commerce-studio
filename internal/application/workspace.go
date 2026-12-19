package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"slices"
	"time"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

type Store interface {
	Task(context.Context, string, string) (domain.Task, error)
	List(context.Context) ([]domain.Summary, error)
	Load(context.Context, string) (domain.Project, error)
	Store(context.Context, domain.Project) error
	PutAsset(context.Context, string, string, string, []byte) error
	Asset(context.Context, string, string) (string, []byte, error)
	AssetType(context.Context, string, string) (string, error)
}

type Workspace struct{ Store }

func NewID() string {
	var bytes [16]byte
	rand.Read(bytes[:])
	return hex.EncodeToString(bytes[:])
}

func (w Workspace) Save(ctx context.Context, p domain.Project) (domain.Project, error) {
	if err := p.Product.Validate(); err != nil {
		return p, err
	}

	if p.ID == "" {
		if p.Product.ResearchReport != "" {
			return p, domain.ErrInvalid
		}
		p.ID = NewID()
		p.Revision = 0
	} else if !domain.ID.MatchString(p.ID) || p.Revision < 1 {
		return p, domain.ErrInvalid
	}
	first := 0
	if p.Revision > 0 {
		previous, err := w.Load(ctx, p.ID)
		if err != nil {
			return p, err
		}
		if previous.Revision != p.Revision {
			return p, domain.ErrConflict
		}
		// A report can be used as the basis for a direction without promoting
		// any of its unverified listings into the competitor database.
		if reportID := p.Product.ResearchReport; reportID != "" {
			t, err := w.Task(ctx, p.ID, reportID)
			if err != nil {
				return p, err
			}
			// Older versions allowed explicit selection from an unapproved report.
			// Preserve that selection on ordinary edits without authorizing a new one.
			retained := previous.Product.ResearchReport == reportID && previous.Product.Direction != nil && previous.Product.Direction.Item == p.Product.Direction.Item && previous.Product.Market == p.Product.Market
			if (!retained && !t.HasReport()) || !slices.Contains(t.Result.Options, p.Product.Direction.Item) {
				return p, domain.ErrInvalid
			}
		}
		first = len(previous.Product.Designs)
		if !p.Product.CanReplace(previous.Product) {
			return p, domain.ErrInvalid
		}
	}
	// Assets are immutable, so only newly appended versions need lookup.
	for _, d := range p.Product.Designs[first:] {
		// Solid model recipes are accepted only through server-validated proposals.
		if d.CAD != nil {
			return p, domain.ErrInvalid
		}
		for i, id := range []string{d.Image, d.Model} {
			if id == "" {
				continue
			}
			mime, err := w.AssetType(ctx, p.ID, id)
			if err != nil {
				return p, err
			}
			if i == 0 && mime != "image/png" && mime != "image/jpeg" || i == 1 && mime != "model/stl" && mime != "model/gltf-binary" {
				return p, domain.ErrInvalid
			}
		}
	}
	p.Revision++
	p.Updated = time.Now().UnixMilli()
	return p, w.Store.Store(ctx, p)
}

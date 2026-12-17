package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

type Store interface {
	List(context.Context) ([]domain.Summary, error)
	Load(context.Context, string) (domain.Project, error)
	Store(context.Context, domain.Project) error
	PutAsset(context.Context, string, string, string, []byte) error
	Asset(context.Context, string, string) (string, []byte, error)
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
		p.ID = NewID()
		p.Revision = 0
	} else if !domain.ID.MatchString(p.ID) || p.Revision < 1 {
		return p, domain.ErrInvalid
	}
	if p.Revision > 0 {
		previous, err := w.Load(ctx, p.ID)
		if err != nil {
			return p, err
		}
		if previous.Revision != p.Revision {
			return p, domain.ErrConflict
		}
		if !p.Product.CanReplace(previous.Product) {
			return p, domain.ErrInvalid
		}
	}
	p.Revision++
	p.Updated = time.Now().UnixMilli()
	return p, w.Store.Store(ctx, p)
}

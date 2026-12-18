package durable

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"time"

	"github.com/oliverlorentino/commerce-studio/internal/agent"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
	"github.com/oliverlorentino/commerce-studio/internal/storage"
)

var (
	errYield    = errors.New("advance in next activity")
	errUnknown  = errors.New("missing receipt")
	errMismatch = errors.New("operation replay mismatch")
)

type journal struct {
	db         storage.Store
	task       domain.Task
	model      agent.Model
	prior      []storage.Operation
	pos        int
	storageErr error
}

var knownErrors = map[string]error{
	"permission": agent.ErrPermission, "balance": agent.ErrBalance, "quota": agent.ErrQuota,
	"limit": agent.ErrLimit, "interpretation": agent.ErrInterpretation, "comparison": agent.ErrComparison,
	"sources": agent.ErrNoSources,
}

// Replay the bounded, deterministic local logic up to the next external
// operation. A single activity can dispatch at most one new operation.
// Uncertain outcomes stop execution even when Temporal retries the activity.
func record[T any](ctx context.Context, m *journal, kind string, in any, send func() (T, error)) (T, error) {
	var out T
	data, err := json.Marshal(in)
	if err != nil {
		return out, err
	}
	sum := sha256.Sum256(data)
	m.pos++
	if m.pos <= len(m.prior) {
		old := m.prior[m.pos-1]
		if old.Position != m.pos || old.Kind != kind || !bytes.Equal(old.Fingerprint, sum[:]) {
			return out, errMismatch
		}
		if old.State == "done" {
			if json.Unmarshal(old.Response, &out) != nil {
				return out, errMismatch
			}
			return out, nil
		}
		if e := knownErrors[old.State]; e != nil {
			return out, e
		}
		return out, errUnknown
	}
	if m.pos > len(m.prior)+1 {
		return out, errYield
	}
	op := storage.Operation{Kind: kind, Position: m.pos, Fingerprint: sum[:]}
	if err = m.db.Reserve(ctx, m.task, op); err != nil {
		m.storageErr = err
		return out, err
	}
	out, err = send()
	op.State = "done"
	if err != nil {
		op.State = "unknown"
		for code, known := range knownErrors {
			if errors.Is(err, known) {
				op.State = code
				break
			}
		}
		if op.State == "unknown" {
			err = errUnknown
		}
	} else {
		var encodeErr error
		op.Response, encodeErr = json.Marshal(out)
		if encodeErr != nil {
			op.State = "unknown"
			err = errUnknown
		}
	}
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
	defer cancel()
	m.storageErr = m.db.SaveReceipt(save, m.task.ID, op)
	if m.storageErr != nil {
		return out, m.storageErr
	}
	return out, err
}

func (m *journal) Next(ctx context.Context, in agent.Input) (agent.Turn, error) {
	return record(ctx, m, "model", in, func() (agent.Turn, error) { return m.model.Next(ctx, in) })
}
func (m *journal) Search(ctx context.Context, q string) ([]agent.SearchHit, error) {
	return record(ctx, m, "web_search", q, func() ([]agent.SearchHit, error) { return m.model.Search(ctx, q) })
}
func (m *journal) Compare(ctx context.Context, q string) (agent.Comparison, error) {
	return record(ctx, m, "compare", q, func() (agent.Comparison, error) { return m.model.Compare(ctx, q) })
}
func (m *journal) Interpret(ctx context.Context, q string) (agent.Interpretation, error) {
	return record(ctx, m, "interpret", q, func() (agent.Interpretation, error) { return m.model.Interpret(ctx, q) })
}

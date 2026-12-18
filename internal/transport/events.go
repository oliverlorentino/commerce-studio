package transport

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

func (a API) control(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Paused         *bool
		ControlVersion *int64
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Paused == nil || input.ControlVersion == nil || *input.ControlVersion < 0 {
		respond(w, nil, domain.ErrInvalid)
		return
	}
	t, err := a.Tasks.Control(r.Context(), r.PathValue("id"), r.PathValue("task"), *input.ControlVersion, *input.Paused)
	respond(w, t, err)
}

// Persisted task events support reconnects. Never stream provider payloads.
func (a API) events(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, id := r.PathValue("id"), r.PathValue("task")
	t, err := a.Tasks.Get(ctx, p, id)
	if err != nil {
		respond(w, nil, err)
		return
	}
	if !t.Durable {
		respond(w, nil, domain.ErrTransition)
		return
	}
	var after int64
	if raw := r.Header.Get("Last-Event-ID"); raw != "" {
		after, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || after < 0 {
			http.Error(w, "无效的事件序号", http.StatusBadRequest)
			return
		}
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	flush := http.NewResponseController(w)
	poll := time.NewTicker(650 * time.Millisecond)
	defer poll.Stop()
	heartbeat := time.NewTicker(12 * time.Second)
	defer heartbeat.Stop()
	deadline := time.NewTimer(90 * time.Second)
	defer deadline.Stop()
	fmt.Fprint(w, "retry: 1000\n\n")
	for {
		rows, err := a.Tasks.Events(ctx, p, id, after)
		if err != nil {
			return
		}
		finished := false
		for _, e := range rows {
			b, err := json.Marshal(e)
			if err != nil {
				return
			}
			if _, err = fmt.Fprintf(w, "id: %d\ndata: %s\n\n", e.Seq, b); err != nil {
				return
			}
			after = e.Seq
			finished = e.State != domain.Running
		}
		if flush.Flush() != nil || finished || len(rows) == 0 && t.State != domain.Running {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-deadline.C:
			return
		case <-poll.C:
		case <-heartbeat.C:
			fmt.Fprint(w, "event: heartbeat\ndata: {}\n\n")
		}
	}
}

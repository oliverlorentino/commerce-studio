package transport

import (
	"math"
	"net/http"
	"strconv"

	"github.com/oliverlorentino/commerce-studio/internal/cad"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

// Resolve the recipe only from the requested project's immutable version or
// its pending task. Clients cannot post code or arbitrary geometry for execution.
func (a API) solid(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	format := r.PathValue("format")
	if format != "step" && format != "stl" {
		http.NotFound(w, r)
		return
	}
	var d *domain.Design
	if task := r.PathValue("task"); task != "" {
		t, err := a.Tasks.Get(r.Context(), id, task)
		if err != nil {
			respond(w, nil, err)
			return
		}
		if t.State == domain.Pending && t.Result.Draft != nil {
			d = t.Result.Draft.Design
		}
	} else {
		p, err := a.Workspace.Load(r.Context(), id)
		if err != nil {
			respond(w, nil, err)
			return
		}
		i, err := strconv.Atoi(r.PathValue("version"))
		if err == nil && i >= 1 && i <= len(p.Product.Designs) {
			d = &p.Product.Designs[i-1]
		}
	}
	if d == nil || d.CAD == nil || d.CAD.Version != 1 {
		http.NotFound(w, r)
		return
	}
	body, err := cad.Build(r.Context(), d.CAD.Features)
	if err != nil {
		respond(w, nil, err)
		return
	}
	if math.Abs(body.Volume-d.CAD.Volume) > 1e-6*body.Volume {
		respond(w, nil, domain.ErrConflict)
		return
	}
	for i, v := range body.Size {
		if math.Abs(d.CAD.Size[i]-v) > 0.001 {
			respond(w, nil, domain.ErrConflict)
			return
		}
	}
	w.Header().Set("Content-Disposition", "attachment; filename=design."+format)
	w.Header().Set("Content-Type", "model/"+format)
	if format == "step" {
		w.Write(body.STEP)
	} else {
		w.Write(body.STL)
	}
}

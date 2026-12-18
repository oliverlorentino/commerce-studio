package transport

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/oliverlorentino/commerce-studio/internal/ai"
	"github.com/oliverlorentino/commerce-studio/internal/application"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

type API struct {
	uploads   chan struct{}
	Workspace application.Workspace
	AI        ai.Providers
	Tasks     *application.Tasks
}

func New(w application.Workspace, c ai.Providers, tasks *application.Tasks, dir string) http.Handler {
	a := API{Workspace: w, AI: c, Tasks: tasks, uploads: make(chan struct{}, 2)}
	m := http.NewServeMux()
	m.HandleFunc("GET /api/projects", func(w http.ResponseWriter, r *http.Request) {
		list, err := a.Workspace.List(r.Context())
		respond(w, map[string]any{"projects": list, "ai": c.Configured(c.Default), "defaultProvider": c.Default,
			"providers": map[string]bool{ai.DeepSeek: c.Configured(ai.DeepSeek), ai.OpenAI: c.Configured(ai.OpenAI)}}, err)
	})
	m.HandleFunc("GET /api/projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		p, err := a.Workspace.Load(r.Context(), r.PathValue("id"))
		respond(w, p, err)
	})
	m.HandleFunc("POST /api/projects", a.save)
	m.HandleFunc("PUT /api/projects/{id}", a.save)
	m.HandleFunc("POST /api/providers/deepseek/balance", a.balance)
	m.HandleFunc("POST /api/profit", func(w http.ResponseWriter, r *http.Request) {
		var v domain.Costs
		if decode(w, r, &v) {
			p, err := v.Calculate()
			respond(w, p, err)
		}
	})
	m.HandleFunc("POST /api/projects/{id}/assets", a.upload)
	m.HandleFunc("GET /api/projects/{id}/assets/{file}", a.download)
	m.HandleFunc("POST /api/projects/{id}/assistant", a.image)
	m.HandleFunc("POST /api/projects/{id}/tasks", a.start)
	m.HandleFunc("GET /api/projects/{id}/reports", a.history(a.Tasks.Reports))
	m.HandleFunc("GET /api/projects/{id}/tasks", a.history(a.Tasks.History))
	m.HandleFunc("GET /api/projects/{id}/tasks/{task}", a.task)
	m.HandleFunc("GET /api/projects/{id}/tasks/{task}/events", a.events)
	m.HandleFunc("GET /api/projects/{id}/tasks/{task}/cad/{format}", a.solid)
	m.HandleFunc("GET /api/projects/{id}/designs/{version}/cad/{format}", a.solid)
	m.HandleFunc("POST /api/projects/{id}/tasks/{task}/control", a.control)
	m.HandleFunc("POST /api/projects/{id}/tasks/{task}/cancel", a.cancel)
	m.HandleFunc("POST /api/projects/{id}/tasks/{task}/decision", a.decide)
	m.Handle("GET /", http.FileServer(http.Dir(dir)))
	protected := http.NewCrossOriginProtection().Handler(m)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob: data:; style-src 'self' 'unsafe-inline'; connect-src 'self' blob: data:; worker-src 'self' blob:; object-src 'none'; base-uri 'none'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
			if r.Method != "GET" && r.Header.Get("X-Studio") != "1" {
				http.Error(w, "禁止跨站请求", 403)
				return
			}
		}
		protected.ServeHTTP(w, r)
	})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		http.Error(w, "数据格式有误或超过 2 MB", 400)
		return false
	}
	return true
}

func respond(w http.ResponseWriter, v any, err error) {
	if err == nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
		return
	}
	switch {
	case errors.Is(err, sql.ErrNoRows), errors.Is(err, domain.ErrMissing):
		http.Error(w, "记录不存在", 404)
	case errors.Is(err, domain.ErrStale):
		http.Error(w, "项目已变更，草稿已过期，请重新生成。", 409)
	case errors.Is(err, domain.ErrBusy):
		http.Error(w, "生成任务繁忙，请稍后再试。", 429)
	case errors.Is(err, domain.ErrTransition):
		http.Error(w, "任务状态已变化，请重新查看。", 409)
	case errors.Is(err, domain.ErrInvalid):
		http.Error(w, "请检查名称、规格和费用范围", 422)
	case errors.Is(err, domain.ErrConflict):
		http.Error(w, "项目已有新版本，请刷新后重试", 409)
	default:
		http.Error(w, "服务暂时不可用", 500)
	}
}

func (a API) save(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Revision int64
		Product  domain.Product
	}
	if !decode(w, r, &input) {
		return
	}
	p, err := a.Workspace.Save(r.Context(), domain.Project{ID: r.PathValue("id"), Revision: input.Revision, Product: input.Product})
	respond(w, p, err)
}

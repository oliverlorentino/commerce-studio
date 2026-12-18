package transport

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/oliverlorentino/commerce-studio/internal/agent"
	"github.com/oliverlorentino/commerce-studio/internal/ai"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

func (a API) start(w http.ResponseWriter, r *http.Request) {
	var input struct {
		domain.Request
		Credential string
	}
	if !decode(w, r, &input) {
		return
	}
	if err := input.Validate(); err != nil {
		respond(w, nil, err)
		return
	}
	var client ai.Client
	if input.Local() {
		input.Provider = ""
	} else {
		var err error
		client, err = a.AI.For(input.Provider, input.Credential)
		if err != nil {
			http.Error(w, err.Error(), 422)
			return
		}
		input.Provider = client.Provider
	}
	t, err := a.Tasks.Start(r.Context(), r.PathValue("id"), input.Request, client)
	respond(w, t, err)
}

func (a API) history(list func(context.Context, string, int64) ([]domain.Task, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var before int64
		if raw := r.URL.Query().Get("before"); raw != "" {
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				respond(w, nil, domain.ErrInvalid)
				return
			}
			before = n
		}
		tasks, err := list(r.Context(), r.PathValue("id"), before)
		respond(w, tasks, err)
	}
}

func (a API) task(w http.ResponseWriter, r *http.Request) {
	t, err := a.Tasks.Get(r.Context(), r.PathValue("id"), r.PathValue("task"))
	respond(w, t, err)
}

func (a API) cancel(w http.ResponseWriter, r *http.Request) {
	t, err := a.Tasks.Cancel(r.Context(), r.PathValue("id"), r.PathValue("task"))
	respond(w, t, err)
}

func (a API) decide(w http.ResponseWriter, r *http.Request) {
	var input struct{ Decision domain.State }
	if !decode(w, r, &input) {
		return
	}
	p, err := a.Tasks.Decide(r.Context(), r.PathValue("id"), r.PathValue("task"), input.Decision)
	respond(w, p, err)
}

func (a API) image(w http.ResponseWriter, r *http.Request) {
	var input struct{ Question, Mode, Credential string }
	if !decode(w, r, &input) {
		return
	}
	if input.Mode != "image" || len(input.Question) > 12000 {
		respond(w, nil, domain.ErrInvalid)
		return
	}
	client, err := a.AI.For(ai.OpenAI, input.Credential)
	if err != nil {
		http.Error(w, err.Error(), 422)
		return
	}
	release, err := a.Tasks.Acquire()
	if err != nil {
		respond(w, nil, err)
		return
	}
	defer release()
	p, err := a.Workspace.Load(r.Context(), r.PathValue("id"))
	if err != nil {
		respond(w, nil, err)
		return
	}
	data, err := client.Image(r.Context(), "商品概念效果图，干净棚拍背景。"+p.Product.Name+" "+input.Question)
	if errors.Is(err, agent.ErrBalance) {
		http.Error(w, "OpenAI 图片生成额度不足，请检查账单。", 502)
		return
	}
	if err != nil {
		http.Error(w, "图片生成失败，请检查模型权限和额度", 502)
		return
	}
	a.storeAsset(w, r, "image/png", data)
}

func (a API) balance(w http.ResponseWriter, r *http.Request) {
	var input struct{ Credential string }
	if !decode(w, r, &input) {
		return
	}
	client, err := a.AI.For(ai.DeepSeek, input.Credential)
	if err != nil {
		http.Error(w, err.Error(), 422)
		return
	}
	release, err := a.Tasks.Acquire()
	if err != nil {
		respond(w, nil, err)
		return
	}
	defer release()
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	balance, err := client.Balance(ctx)
	switch {
	case errors.Is(err, agent.ErrPermission):
		http.Error(w, "DeepSeek 密钥无效或无权查询余额。", 422)
	case errors.Is(err, agent.ErrQuota):
		http.Error(w, "DeepSeek 请求受限，请稍后再试。", 429)
	case err != nil:
		http.Error(w, "暂时无法查询 DeepSeek 余额。", 502)
	default:
		respond(w, balance, nil)
	}
}

package transport

import (
	"net/http"
	"strconv"
	"strings"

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
	client := a.AI
	if !input.Local() {
		if client.Key == "" {
			client.Key = strings.TrimSpace(input.Credential)
		}
		if client.Key == "" || len(client.Key) > 1024 {
			http.Error(w, "请配置有效的 OpenAI 密钥", 422)
			return
		}
	}
	t, err := a.Tasks.Start(r.Context(), r.PathValue("id"), input.Request, client)
	respond(w, t, err)
}

func (a API) history(w http.ResponseWriter, r *http.Request) {
	var before int64
	if raw := r.URL.Query().Get("before"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			respond(w, nil, domain.ErrInvalid)
			return
		}
		before = n
	}
	tasks, err := a.Tasks.History(r.Context(), r.PathValue("id"), before)
	respond(w, tasks, err)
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
	client := a.AI
	if client.Key == "" {
		client.Key = strings.TrimSpace(input.Credential)
	}
	if client.Key == "" || len(client.Key) > 1024 {
		http.Error(w, "请配置有效的 OpenAI 密钥", 422)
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
	if err != nil {
		http.Error(w, "图片生成失败，请检查模型权限和额度", 502)
		return
	}
	a.storeAsset(w, r, "image/png", data)
}

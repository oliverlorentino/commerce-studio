package transport

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/oliverlorentino/commerce-studio/internal/agent"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

func (a API) assistant(w http.ResponseWriter, r *http.Request) {
	var input struct{ Question, Mode, Stage, Credential string }
	if !decode(w, r, &input) {
		return
	}
	client := a.AI
	if client.Key == "" {
		client.Key = strings.TrimSpace(input.Credential)
	}
	if client.Key == "" && input.Mode != "profit" && input.Mode != "quotes" && input.Mode != "budget" {
		http.Error(w, "云端尚未配置 OPENAI_API_KEY", 503)
		return
	}
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	default:
		http.Error(w, "生成任务繁忙", 429)
		return
	}
	p, err := a.Workspace.Load(r.Context(), r.PathValue("id"))
	if err != nil {
		respond(w, nil, err)
		return
	}
	v := p.Product
	if input.Mode == "image" {
		data, err := client.Image(r.Context(), "商品概念效果图，干净棚拍背景。"+v.Name+" "+input.Question)
		if err != nil {
			http.Error(w, "图片生成失败，请检查模型权限和额度", 502)
			return
		}
		a.storeAsset(w, r, "image/png", data)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 115*time.Second)
	defer cancel()
	msg, err := agent.Run(ctx, client, v, input.Question, input.Stage, input.Mode)
	switch {
	case errors.Is(err, agent.ErrLimit):
		http.Error(w, "已达执行上限，请缩小任务范围。", 422)
	case errors.Is(err, domain.ErrInvalid):
		http.Error(w, "请求为空或超出项目上下文限制", 422)
	case err != nil:
		http.Error(w, "任务失败，请检查密钥、网络、模型权限或额度后重试。", 502)
	default:
		respond(w, msg, nil)
	}
}

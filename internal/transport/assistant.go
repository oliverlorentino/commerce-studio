package transport

import (
	"encoding/json"
	"net/http"
	"strings"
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
	if client.Key == "" {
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
	if len(v.Messages) > 4 {
		v.Messages = v.Messages[len(v.Messages)-4:]
	}
	data, _ := json.Marshal(v)
	if len(data) > 90000 {
		http.Error(w, "项目资料超过助手上下文限制", 413)
		return
	}
	answer, err := client.Ask(r.Context(), "项目资料（金额为美分，费率为基点）"+string(data)+"\n当前页 "+input.Stage+"\n问题 "+input.Question, input.Mode == "search")
	if err != nil {
		http.Error(w, "助手连接失败，请检查凭据、模型权限或额度", 502)
		return
	}
	respond(w, answer, nil)
}

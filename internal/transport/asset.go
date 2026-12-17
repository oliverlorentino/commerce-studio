package transport

import (
	"io"
	"net/http"

	"github.com/oliverlorentino/commerce-studio/internal/application"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
)

func (a API) upload(w http.ResponseWriter, r *http.Request) {
	select {
	case a.uploads <- struct{}{}:
		defer func() { <-a.uploads }()
	default:
		respond(w, nil, domain.ErrBusy)
		return
	}
	if _, err := a.Workspace.Load(r.Context(), r.PathValue("id")); err != nil {
		respond(w, nil, err)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 24<<20))
	if err != nil || len(data) < 12 {
		http.Error(w, "文件无效或超过 24 MB", 400)
		return
	}
	mime := http.DetectContentType(data)
	switch {
	case validGLB(data):
		mime = "model/gltf-binary"
	case mime == "image/jpeg" || mime == "image/png":
	case r.Header.Get("Content-Type") == "model/stl" && validSTL(data):
		mime = "model/stl"
	default:
		http.Error(w, "请检查文件格式，仅支持内嵌资源的 GLB、STL、PNG 或 JPEG", 415)
		return
	}
	a.storeAsset(w, r, mime, data)
}

func (a API) storeAsset(w http.ResponseWriter, r *http.Request, mime string, data []byte) {
	if (mime == "image/png" || mime == "image/jpeg") && !validImage(data) {
		http.Error(w, "图片损坏或超过 1600 万像素", 422)
		return
	}
	id := application.NewID()
	err := a.Workspace.PutAsset(r.Context(), r.PathValue("id"), id, mime, data)
	respond(w, id, err)
}

func (a API) download(w http.ResponseWriter, r *http.Request) {
	mime, data, err := a.Workspace.Asset(r.Context(), r.PathValue("id"), r.PathValue("file"))
	if err != nil {
		respond(w, nil, err)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Write(data)
}

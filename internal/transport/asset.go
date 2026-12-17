package transport

import (
	"bytes"
	"encoding/binary"
	"io"
	"net/http"

	"github.com/oliverlorentino/commerce-studio/internal/application"
)

func validSTL(data []byte) bool {
	if len(data) >= 84 && 84+int64(binary.LittleEndian.Uint32(data[80:84]))*50 == int64(len(data)) {
		return true
	}
	return bytes.HasPrefix(data, []byte("solid")) && bytes.Contains(data, []byte("endsolid")) && bytes.IndexByte(data, 0) == -1
}

func (a API) upload(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 24<<20))
	if err != nil || len(data) < 12 {
		http.Error(w, "文件无效或超过 24 MB", 400)
		return
	}
	mime := http.DetectContentType(data)
	switch {
	case bytes.HasPrefix(data, []byte("glTF")) && binary.LittleEndian.Uint32(data[4:8]) == 2 && int(binary.LittleEndian.Uint32(data[8:12])) == len(data):
		mime = "model/gltf-binary"
	case mime == "image/jpeg" || mime == "image/png":
	case r.Header.Get("Content-Type") == "model/stl" && validSTL(data):
		mime = "model/stl"
	default:
		http.Error(w, "请选择 GLB、STL、PNG 或 JPEG", 415)
		return
	}
	a.storeAsset(w, r, mime, data)
}

func (a API) storeAsset(w http.ResponseWriter, r *http.Request, mime string, data []byte) {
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

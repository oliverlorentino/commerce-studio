package transport

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oliverlorentino/commerce-studio/internal/ai"
	"github.com/oliverlorentino/commerce-studio/internal/application"
	"github.com/oliverlorentino/commerce-studio/internal/domain"
	"github.com/oliverlorentino/commerce-studio/internal/storage"
)

func TestTaskAPI(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "studio.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tasks, err := application.NewTasks(t.Context(), db, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer tasks.Close()
	ws := application.Workspace{Store: db}
	p, err := ws.Save(t.Context(), domain.Project{Product: domain.Product{Name: "sample", Choice: -1, Selected: -1}})
	if err != nil {
		t.Fatal(err)
	}
	h := New(ws, ai.Providers{}, tasks, t.TempDir())
	base := "/api/projects/" + p.ID
	request := func(method, path, data string, code int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, base+path, strings.NewReader(data))
		r.Header.Set("X-Studio", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code || strings.Contains(w.Body.String(), "test-credential") {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	input := `{"ID":"` + application.NewID() + `","Revision":1,"Question":"budget","Mode":"budget","Credential":"test-credential"}`
	var task domain.Task
	if err = json.Unmarshal(request("POST", "/tasks", input, 200), &task); err != nil {
		t.Fatal(err)
	}
	tasks.Close()
	request("GET", "/tasks/"+task.ID, "", 200)
	request("GET", "/tasks", "", 200)
	request("GET", "/reports", "", 200)
	request("GET", "/reports?before=-1", "", 422)
	request("GET", "/reports?before=bad", "", 422)
	request("POST", "/tasks/"+task.ID+"/decision", `{"Decision":"approved","Draft":{}}`, 400)
	request("PUT", "", `{"Revision":1,"Product":{"Messages":[{"Decision":"approved"}]}}`, 400)
	request("GET", "/tasks?before=-1", "", 422)
	var body []byte
	if err = db.QueryRow("SELECT result FROM tasks WHERE id=?", task.ID).Scan(&body); err != nil || bytes.Contains(body, []byte("test-credential")) {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, base+"/tasks", strings.NewReader(input)))
	if w.Code != 403 {
		t.Fatal("missing cross-origin guard")
	}
}

func TestUploadFormats(t *testing.T) {
	data, err := os.ReadFile("../../web/public/samples/puppy.glb")
	if err != nil || !validGLB(data) || validGLB(data[:len(data)-1]) {
		t.Fatal("GLB validation", err)
	}
	pic, err := os.ReadFile("../../web/public/samples/puppy.jpg")
	if err != nil || !validImage(pic) || validImage(pic[:24]) {
		t.Fatal("JPEG validation", err)
	}
	const stl = "solid part\nfacet normal 0 0 1\nouter loop\nvertex 0 0 0\nvertex 1 0 0\nvertex 0 1 0\nendloop\nendfacet\nendsolid"
	if !validSTL([]byte(stl)) || validSTL([]byte("solid a\nendsolid")) || validSTL([]byte(strings.Replace(stl, "1", "NaN", 1))) {
		t.Fatal("STL validation")
	}
}

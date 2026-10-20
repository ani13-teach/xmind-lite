package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"xmindlite/internal/core"
)

func testApp() *app { return &app{host: "127.0.0.1:12345", token: "test-secret"} }
func perform(a *app, method, path string, body []byte, token string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+a.host+path, bytes.NewReader(body))
	r.Host = a.host
	if token != "" {
		r.Header.Set("X-XMind-Token", token)
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}
func jsonBody(v any) []byte { b, _ := json.Marshal(v); return b }
func data(t *testing.T, w *httptest.ResponseRecorder) session {
	t.Helper()
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var v struct {
		OK   bool
		Data session
	}
	if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	if !v.OK {
		t.Fatal(w.Body.String())
	}
	return v.Data
}
func TestSecurityAndAssets(t *testing.T) {
	a := testApp()
	for _, path := range []string{"/api/document", "/api/export", "/api/new", "/api/shutdown", "/api/files/open", "/api/files/recent", "/api/save", "/api/recovery/status", "/api/recovery/restore", "/api/recovery/discard"} {
		w := perform(a, http.MethodGet, path, nil, "", nil)
		if w.Code != 403 {
			t.Fatalf("%s lacks auth %d", path, w.Code)
		}
	}
	w := perform(a, http.MethodGet, "/", nil, "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), a.token) || strings.Contains(w.Body.String(), "__XMIND_TOKEN__") {
		t.Fatal("token injection")
	}
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatal("CSP")
	}
	for _, path := range []string{"/app.js", "/graph.js", "/style.css"} {
		w = perform(a, "GET", path, nil, "", nil)
		if w.Code != 200 {
			t.Fatal(path)
		}
	}
	w = perform(a, "GET", "/api/document", nil, a.token, map[string]string{"Origin": "https://evil.test"})
	if w.Code != 403 {
		t.Fatal("origin")
	}
	r := httptest.NewRequest("GET", "http://evil.test/", nil)
	r.Host = "evil.test"
	w = httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("host")
	}
	w = perform(a, "GET", "/../../go.mod", nil, "", nil)
	if w.Code != 404 {
		t.Fatal("path leak")
	}
	w = perform(a, "GET", "/api/document", nil, a.token, nil)
	if w.Code != 404 {
		t.Fatal("no doc")
	}
	w = perform(a, "POST", "/api/new", []byte(`{"title":"x","unknown":true}`), a.token, nil)
	if w.Code != 400 {
		t.Fatal("unknown")
	}
}
func TestEditingUndoExportAndConflict(t *testing.T) {
	a := testApp()
	s := data(t, perform(a, "POST", "/api/new", jsonBody(map[string]any{"title": "中文根"}), a.token, nil))
	if !s.Dirty || s.CanUndo || s.Revision != 1 {
		t.Fatal("new state")
	}
	root := s.Document.Sheets[0].Root.ID
	s = data(t, perform(a, "POST", "/api/apply", jsonBody(map[string]any{"expectedRevision": s.Revision, "operations": []map[string]any{{"op": "add", "id": "child", "parent": root, "title": "子节点"}}}), a.token, nil))
	if !s.CanUndo || s.Document.Sheets[0].Root.Children[0].Title != "子节点" {
		t.Fatal("add")
	}
	w := perform(a, "POST", "/api/apply", jsonBody(map[string]any{"expectedRevision": 1, "operations": []map[string]any{{"op": "update", "id": root, "title": "stale"}}}), a.token, nil)
	if w.Code != 409 {
		t.Fatal("revision")
	}
	w = perform(a, "POST", "/api/apply", jsonBody(map[string]any{"expectedRevision": s.Revision, "operations": []map[string]any{{"op": "update", "id": root, "title": "partial"}, {"op": "delete", "id": root}}}), a.token, nil)
	if w.Code != 422 || a.doc.View().Sheets[0].Root.Title != "中文根" || a.revision != 2 {
		t.Fatal("rollback")
	}
	s = data(t, perform(a, "POST", "/api/undo", jsonBody(map[string]any{"expectedRevision": s.Revision}), a.token, nil))
	if len(s.Document.Sheets[0].Root.Children) != 0 || !s.CanRedo {
		t.Fatal("undo")
	}
	s = data(t, perform(a, "POST", "/api/redo", jsonBody(map[string]any{"expectedRevision": s.Revision}), a.token, nil))
	if len(s.Document.Sheets[0].Root.Children) != 1 {
		t.Fatal("redo")
	}
	w = perform(a, "GET", "/api/export", nil, a.token, nil)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	b, e := io.ReadAll(w.Body)
	if e != nil {
		t.Fatal(e)
	}
	d, e := core.Load(b)
	if e != nil {
		t.Fatal(e)
	}
	if d.View().Sheets[0].Root.Children[0].ID != "child" {
		t.Fatal("export")
	}
	if !a.view().Dirty {
		t.Fatal("download must not fake disk save")
	}
	w = perform(a, "GET", "/api/export?format=json", nil, a.token, nil)
	if w.Code != 200 || !json.Valid(w.Body.Bytes()) {
		t.Fatal("json export")
	}
	w = perform(a, "GET", "/api/export?format=bad", nil, a.token, nil)
	if w.Code != 400 {
		t.Fatal("format")
	}
	s = data(t, perform(a, "POST", "/api/open", b, a.token, map[string]string{"X-Filename": "%E4%B8%AD%E6%96%87.xmind", "X-XMind-Revision": "4"}))
	if s.Dirty || s.CanUndo || s.Filename != "中文.xmind" {
		t.Fatal("open state")
	}
	old := a.doc
	w = perform(a, "POST", "/api/open", []byte("bad"), a.token, map[string]string{"X-XMind-Revision": "5"})
	if w.Code != 422 || a.doc != old {
		t.Fatal("bad import replaced session")
	}
	w = perform(a, "POST", "/api/open", b, a.token, map[string]string{"X-XMind-Revision": "0"})
	if w.Code != 409 || a.doc != old {
		t.Fatal("open revision")
	}
	w = perform(a, "POST", "/api/new", jsonBody(map[string]any{"title": "bad", "expectedRevision": 0}), a.token, nil)
	if w.Code != 409 || a.doc != old {
		t.Fatal("new revision")
	}
}
func TestHistoryBoundAndFilename(t *testing.T) {
	a := testApp()
	s := data(t, perform(a, "POST", "/api/new", jsonBody(map[string]string{"title": "initial"}), a.token, nil))
	root := s.Document.Sheets[0].Root.ID
	for i := 0; i < 35; i++ {
		s = data(t, perform(a, "POST", "/api/apply", jsonBody(map[string]any{"expectedRevision": s.Revision, "operations": []map[string]any{{"op": "update", "id": root, "title": "changed"}}}), a.token, nil))
	}
	if len(a.undo) != 30 {
		t.Fatalf("history len %d", len(a.undo))
	}
	if cleanFilename("../unsafe/name.xmind") != "name.xmind" {
		t.Fatal("filename path")
	}
	if strings.ContainsAny(cleanFilename("unsafe"+string(rune(13))+".xmind"), string([]rune{13, 10})) {
		t.Fatal("header newline")
	}
}

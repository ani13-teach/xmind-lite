package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestRecentEmptyAndCloseSessionRevision(t *testing.T) {
	a := profileApp(t, filepath.Join(t.TempDir(), "profile"))
	w := perform(a, http.MethodGet, "/api/recent", nil, a.token, nil)
	var e struct {
		Data struct {
			RecentFiles []recentFile `json:"recentFiles"`
			Revision    int          `json:"revision"`
		}
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &e) != nil || e.Data.RecentFiles == nil {
		t.Fatal("invalid empty recent", w.Body.String())
	}
	s := newSession(t, a)
	if err := a.flushRecovery(); err != nil {
		t.Fatal(err)
	}
	w = perform(a, "POST", "/api/close", call(a, "", nil), a.token, nil)
	if w.Code != 409 || a.doc == nil {
		t.Fatal("implicit discard", w.Code)
	}
	w = perform(a, "POST", "/api/close", call(a, "", map[string]any{"discard": true}), a.token, nil)
	if w.Code != 200 || a.doc != nil || a.revision != s.Revision+1 {
		t.Fatal("close failed", w.Body.String())
	}
	if _, err := os.Stat(filepath.Join(a.profileDir, recoveryName)); !os.IsNotExist(err) {
		t.Fatal("recovery survived explicit discard")
	}
	w = perform(a, "POST", "/api/new", jsonBody(map[string]any{"title": "stale", "expectedRevision": s.Revision}), a.token, nil)
	if w.Code != 409 {
		t.Fatal("stale replacement after close")
	}
	w = perform(a, "GET", "/api/recent", nil, a.token, nil)
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &e) != nil || e.Data.Revision != a.revision {
		t.Fatal("empty refresh revision lost")
	}
	newSession(t, a)
}
func TestCleanCloseKeepsRecent(t *testing.T) {
	dir := t.TempDir()
	a := profileApp(t, filepath.Join(dir, "profile"))
	p, _ := fixture(t, dir, "input.xmind", "root")
	if err := a.openLocal(p); err != nil {
		t.Fatal(err)
	}
	w := perform(a, "POST", "/api/close", call(a, "", nil), a.token, nil)
	if w.Code != 200 || len(a.recent) != 1 || a.closed {
		t.Fatal("clean close", w.Body.String())
	}
	w = perform(a, "POST", "/api/files/recent", call(a, "", map[string]any{"path": p}), a.token, nil)
	if w.Code != 200 || a.doc == nil {
		t.Fatal("recent reopen", w.Body.String())
	}
}

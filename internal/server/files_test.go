package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"xmindlite/internal/core"
)

type mockPicker struct {
	openPath, savePath string
	openErr, saveErr   error
	opens, saves       int
	entered, release   chan struct{}
}

func (p *mockPicker) Open() (string, error) { p.opens++; return p.openPath, p.openErr }
func (p *mockPicker) Save(string) (string, error) {
	p.saves++
	if p.entered != nil {
		close(p.entered)
		<-p.release
	}
	return p.savePath, p.saveErr
}
func profileApp(t *testing.T, dir string) *app {
	t.Helper()
	a := testApp()
	a.recoveryInterval = time.Hour
	if e := a.initProfile(dir); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if e := a.closeProfile(); e != nil {
			t.Log("cleanup:", e)
		}
	})
	return a
}
func call(a *app, endpoint string, extras map[string]any) []byte {
	v := map[string]any{"expectedRevision": a.revision}
	for k, x := range extras {
		v[k] = x
	}
	return jsonBody(v)
}
func newSession(t *testing.T, a *app) session {
	t.Helper()
	return data(t, perform(a, "POST", "/api/new", call(a, "", map[string]any{"title": "root"}), a.token, nil))
}
func editTitle(t *testing.T, a *app, title string) session {
	t.Helper()
	root := a.doc.View().Sheets[0].Root.ID
	return data(t, perform(a, "POST", "/api/apply", call(a, "", map[string]any{"operations": []map[string]any{{"op": "update", "id": root, "title": title}}}), a.token, nil))
}
func fixture(t *testing.T, dir, name, title string) (string, []byte) {
	t.Helper()
	d := core.New(title)
	b, e := d.Bytes()
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(dir, name)
	if e = os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
	return p, b
}
func assertCode(t *testing.T, body []byte, code string) {
	t.Helper()
	var v struct{ Error struct{ Code string } }
	if e := json.Unmarshal(body, &v); e != nil {
		t.Fatal(e)
	}
	if v.Error.Code != code {
		t.Fatalf("want %s got %s: %s", code, v.Error.Code, body)
	}
}
func savedSession(t *testing.T, a *app) session {
	t.Helper()
	return data(t, perform(a, "POST", "/api/save", call(a, "", nil), a.token, nil))
}
func TestNativePickerMockSaveUndoAndBackup(t *testing.T) {
	dir := t.TempDir()
	a := profileApp(t, filepath.Join(dir, "cache"))
	target := filepath.Join(dir, "saved.xmind")
	picker := &mockPicker{savePath: target}
	a.picker = picker
	s := newSession(t, a)
	if s.CanSave || s.Path != "" {
		t.Fatal("new authorized")
	}
	editTitle(t, a, "edit")
	if e := a.flushRecovery(); e != nil {
		t.Fatal(e)
	}
	s = savedSession(t, a)
	if s.Dirty || !s.CanSave || s.Path != target || s.SavedAt == "" || !s.CanUndo || s.RecoveryAvailable {
		t.Fatalf("save state: %+v", s)
	}
	disk, e := os.ReadFile(target)
	if e != nil {
		t.Fatal(e)
	}
	d, e := core.Load(disk)
	if e != nil || d.View().Sheets[0].Root.Title != "edit" {
		t.Fatal("disk save", e)
	}
	s = data(t, perform(a, "POST", "/api/undo", call(a, "", nil), a.token, nil))
	if !s.Dirty || !s.CanRedo || !s.CanSave {
		t.Fatal("undo must be dirty and authorized")
	}
	s = savedSession(t, a)
	if s.Dirty || picker.saves != 1 {
		t.Fatal("CtrlS asked dialog again")
	}
	backups, e := filepath.Glob(target + ".*.bak")
	if e != nil || len(backups) != 1 {
		t.Fatal("overwrite lacks backup", backups, e)
	}
	old, e := os.ReadFile(backups[0])
	if e != nil || !bytes.Equal(old, disk) {
		t.Fatal("backup not original")
	}
	s = data(t, perform(a, "POST", "/api/redo", call(a, "", nil), a.token, nil))
	if !s.Dirty || s.Document.Sheets[0].Root.Title != "edit" {
		t.Fatal("redo lost across save")
	}
}
func TestOpenLocalAuthorizationRecentAndOriginalSave(t *testing.T) {
	dir := t.TempDir()
	a := profileApp(t, filepath.Join(dir, "cache"))
	p, original := fixture(t, dir, "original.xmind", "original")
	picker := &mockPicker{openPath: p, savePath: p}
	a.picker = picker
	s := data(t, perform(a, "POST", "/api/files/open", call(a, "", nil), a.token, nil))
	if s.Dirty || s.CanSave || s.Path != "" || len(s.RecentFiles) != 1 {
		t.Fatal("opening authorized overwrite")
	}
	editTitle(t, a, "updated")
	s = savedSession(t, a)
	if s.Dirty || s.Path != p || picker.saves != 1 {
		t.Fatal("original save")
	}
	backups, _ := filepath.Glob(p + ".*.bak")
	if len(backups) != 1 {
		t.Fatal("original not backed up")
	}
	b, e := os.ReadFile(backups[0])
	if e != nil || !bytes.Equal(b, original) {
		t.Fatal("original backup mismatch")
	}
	s = data(t, perform(a, "POST", "/api/files/recent", call(a, "", map[string]any{"path": p}), a.token, nil))
	if s.CanSave || s.Path != "" || picker.opens != 1 {
		t.Fatal("recent must reset authorization without dialog")
	}
	w := perform(a, "POST", "/api/files/recent", call(a, "", map[string]any{"path": filepath.Join(dir, "not-listed.xmind")}), a.token, nil)
	if w.Code != 403 {
		t.Fatal("arbitrary path accepted")
	}
	assertCode(t, w.Body.Bytes(), "RECENT_NOT_ALLOWED")
	if e := a.closeProfile(); e != nil {
		t.Fatal(e)
	}
	next := profileApp(t, filepath.Join(dir, "cache"))
	if len(next.recent) != 1 || next.recent[0].Path != p {
		t.Fatal("recent not persisted")
	}
}
func TestSaveAsPreservesArchiveAndSourceConflict(t *testing.T) {
	dir := t.TempDir()
	a := profileApp(t, filepath.Join(dir, "cache"))
	source, original := fixture(t, dir, "source.xmind", "source")
	target, previous := fixture(t, dir, "target.xmind", "target")
	a.picker = &mockPicker{openPath: source, savePath: target}
	data(t, perform(a, "POST", "/api/files/open", call(a, "", nil), a.token, nil))
	editTitle(t, a, "changed")
	s := savedSession(t, a)
	if s.Dirty || s.Path != target {
		t.Fatal("save-as")
	}
	b, _ := os.ReadFile(source)
	if !bytes.Equal(b, original) {
		t.Fatal("save-as changed source")
	}
	backups, _ := filepath.Glob(target + ".*.bak")
	if len(backups) != 1 {
		t.Fatal("save-as overwrite not backed up")
	}
	b, _ = os.ReadFile(backups[0])
	if !bytes.Equal(b, previous) {
		t.Fatal("save-as backup")
	}
	editTitle(t, a, "more")
	if e := os.WriteFile(target, original, 0600); e != nil {
		t.Fatal(e)
	}
	revision := a.revision
	before := a.doc
	w := perform(a, "POST", "/api/save", call(a, "", nil), a.token, nil)
	if w.Code != 422 || a.doc != before || a.revision != revision || !a.view().Dirty {
		t.Fatal("target conflict changed session")
	}
	assertCode(t, w.Body.Bytes(), "HASH_CONFLICT")
	b, _ = os.ReadFile(target)
	if !bytes.Equal(b, original) {
		t.Fatal("conflict overwrote target")
	}
	// Reopening resets target authorization but retains source fingerprint.
	data(t, perform(a, "POST", "/api/files/open", call(a, "", nil), a.token, nil))
	editTitle(t, a, "dirty")
	if e := os.WriteFile(source, previous, 0600); e != nil {
		t.Fatal(e)
	}
	w = perform(a, "POST", "/api/save", call(a, "", map[string]any{"saveAs": true}), a.token, nil)
	if w.Code != 422 || !a.view().Dirty || a.targetPath != "" {
		t.Fatal("source conflict not protected")
	}
	assertCode(t, w.Body.Bytes(), "HASH_CONFLICT")
}
func TestDialogCancelErrorAndWriteFailuresPreserveSession(t *testing.T) {
	dir := t.TempDir()
	a := profileApp(t, filepath.Join(dir, "cache"))
	p := &mockPicker{}
	a.picker = p
	newSession(t, a)
	before, revision := a.doc, a.revision
	for _, endpoint := range []string{"/api/files/open", "/api/save"} {
		w := perform(a, "POST", endpoint, call(a, "", nil), a.token, nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"cancelled":true`) || a.doc != before || a.revision != revision {
			t.Fatal("cancel replaced session", w.Body.String())
		}
	}
	p.openErr = appError("DIALOG_ERROR", "mock")
	p.saveErr = p.openErr
	for _, endpoint := range []string{"/api/files/open", "/api/save"} {
		w := perform(a, "POST", endpoint, call(a, "", nil), a.token, nil)
		assertCode(t, w.Body.Bytes(), "DIALOG_ERROR")
		if a.doc != before || a.revision != revision {
			t.Fatal("dialog error replaced session")
		}
	}
	p.saveErr = nil
	for _, name := range []string{filepath.Join(dir, "missing", "file.xmind"), filepath.Join(dir, "bad.txt")} {
		p.savePath = name
		w := perform(a, "POST", "/api/save", call(a, "", nil), a.token, nil)
		if w.Code != 422 || a.doc != before || a.revision != revision || !a.view().Dirty || a.targetPath != "" {
			t.Fatal("IO failure changed session", w.Body.String())
		}
	}
	p.openErr = nil
	p.openPath = filepath.Join(dir, "invalid.xmind")
	os.WriteFile(p.openPath, []byte("bad"), 0600)
	w := perform(a, "POST", "/api/files/open", call(a, "", nil), a.token, nil)
	if w.Code != 422 || a.doc != before || a.revision != revision {
		t.Fatal("bad open replaced session")
	}
}
func TestDialogBlocksEditsAndInvalidatesQueuedRevision(t *testing.T) {
	dir := t.TempDir()
	a := profileApp(t, filepath.Join(dir, "cache"))
	newSession(t, a)
	p := &mockPicker{savePath: filepath.Join(dir, "blocked.xmind"), entered: make(chan struct{}), release: make(chan struct{})}
	a.picker = p
	revision := a.revision
	saveBody := call(a, "", nil)
	root := a.doc.View().Sheets[0].Root.ID
	var wg sync.WaitGroup
	wg.Add(2)
	saved := make(chan int, 1)
	edited := make(chan int, 1)
	go func() { defer wg.Done(); saved <- perform(a, "POST", "/api/save", saveBody, a.token, nil).Code }()
	<-p.entered
	body := jsonBody(map[string]any{"expectedRevision": revision, "operations": []map[string]any{{"op": "update", "id": root, "title": "stale"}}})
	go func() { defer wg.Done(); edited <- perform(a, "POST", "/api/apply", body, a.token, nil).Code }()
	select {
	case <-edited:
		t.Fatal("editing not blocked by dialog")
	case <-time.After(20 * time.Millisecond):
	}
	close(p.release)
	wg.Wait()
	if <-saved != 200 || <-edited != 409 || a.doc.View().Sheets[0].Root.Title != "root" {
		t.Fatal("dialog revision protection failed")
	}
}
func TestFileAPIRevisionAndWhitelist(t *testing.T) {
	a := testApp()
	p := &mockPicker{}
	a.picker = p
	for _, endpoint := range []string{"/api/files/open", "/api/files/recent", "/api/save", "/api/recovery/restore", "/api/recovery/discard"} {
		for _, body := range []string{`{}`, `{"expectedRevision":99}`} {
			w := perform(a, "POST", endpoint, []byte(body), a.token, nil)
			if w.Code != 409 {
				t.Fatal(endpoint, w.Code)
			}
		}
		w := perform(a, "POST", endpoint, jsonBody(map[string]any{"expectedRevision": 0, "unknown": 1}), a.token, nil)
		if w.Code != 400 {
			t.Fatal("whitelist", endpoint, w.Code)
		}
		w = perform(a, "GET", endpoint, nil, a.token, nil)
		if w.Code != 405 {
			t.Fatal("method", endpoint, w.Code)
		}
	}
	w := perform(a, "POST", "/api/save", jsonBody(map[string]any{"expectedRevision": 0, "path": "C:/user/file.xmind"}), a.token, nil)
	if w.Code != 400 {
		t.Fatal("save path accepted")
	}
	if p.opens != 0 || p.saves != 0 {
		t.Fatal("stale requests opened native UI")
	}
	newSession(t, a)
	w = perform(a, "POST", "/api/shutdown", []byte(`{}`), a.token, nil)
	if w.Code != 409 {
		t.Fatal("shutdown revision required")
	}
	w = perform(a, "POST", "/api/shutdown", call(a, "", nil), a.token, nil)
	if w.Code != 200 {
		t.Fatal("normal shutdown rejected")
	}
}
func TestRecentBoundAndUploadReset(t *testing.T) {
	dir := t.TempDir()
	a := profileApp(t, filepath.Join(dir, "cache"))
	var last []byte
	for i := 0; i < 12; i++ {
		p, b := fixture(t, dir, fmt.Sprintf("%d.xmind", i), "root")
		last = b
		a.picker = &mockPicker{openPath: p}
		data(t, perform(a, "POST", "/api/files/open", call(a, "", nil), a.token, nil))
	}
	if len(a.recent) != 10 || a.recent[0].Name != "11.xmind" {
		t.Fatal("recent cap/order")
	}
	p := &mockPicker{savePath: filepath.Join(dir, "saved.xmind")}
	a.picker = p
	savedSession(t, a)
	s := data(t, perform(a, "POST", "/api/open", last, a.token, map[string]string{"X-XMind-Revision": strconv.Itoa(a.revision), "X-Filename": "upload.xmind"}))
	if s.Path != "" || s.CanSave || a.sourcePath != "" {
		t.Fatal("upload retained disk authorization")
	}
	w := perform(a, "GET", "/api/export", nil, a.token, nil)
	if w.Code != 200 {
		t.Fatal("export fallback")
	}
}
func TestSafeAssetPaths(t *testing.T) {
	for _, name := range []string{"app.js", "modules/editor.js", "assets/style.css", "index.html"} {
		if !safeAsset(name) {
			t.Fatal(name)
		}
	}
	for _, name := range []string{"../app.js", "a/../app.js", "./app.js", "a//app.js", "/app.js", `a\app.js`, "C:app.js", "app.js/", "secret.go", ".env", "app.js\x00"} {
		if safeAsset(name) {
			t.Fatal("unsafe", name)
		}
	}
	a := testApp()
	for _, name := range []string{"/%2e%2e/app.js", "/a/%2e%2e/app.js", "/%5capp.js", "/server.go"} {
		if w := perform(a, "GET", name, nil, "", nil); w.Code != 404 {
			t.Fatal("traversal", name, w.Code)
		}
	}
}

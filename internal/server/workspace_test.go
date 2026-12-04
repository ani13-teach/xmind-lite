package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"xmindlite/internal/core"
)

func workspaceFile(t *testing.T, dir, name, title string) string {
	t.Helper()
	b, err := core.New(title).Bytes()
	if err != nil {
		t.Fatal(err)
	}
	name = filepath.Join(dir, name)
	if err = os.WriteFile(name, b, 0600); err != nil {
		t.Fatal(err)
	}
	return name
}
func editWorkspace(t *testing.T, w *Workspace, title string) {
	t.Helper()
	s := w.State()
	b, _ := json.Marshal(map[string]any{"expectedRevision": s.Revision, "operations": []map[string]any{{"op": "update", "id": s.Session.Document.Sheets[0].Root.ID, "title": title}}})
	raw, err := w.Dispatch("/api/apply", b)
	if err != nil {
		t.Fatal(err)
	}
	if err = responseError(raw); err != nil {
		t.Fatal(err)
	}
}
func TestWorkspacePathSaveAndSameFile(t *testing.T) {
	dir := t.TempDir()
	name := workspaceFile(t, dir, "中文 空格.xmind", "原件")
	w, err := NewWorkspace(filepath.Join(dir, "profile"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if err = w.OpenPath(name); err != nil {
		t.Fatal(err)
	}
	if s := w.State().Session; !s.CanSave || s.Path != name || s.Dirty {
		t.Fatalf("path not bound: %+v", s)
	}
	editWorkspace(t, w, "已修改")
	if !w.SameFile(filepath.Join(dir, ".", "中文 空格.xmind")) {
		t.Fatal("same file not recognised")
	}
	if ok, err := w.Save(); !ok || err != nil {
		t.Fatalf("save: %v %v", ok, err)
	}
	b, _ := os.ReadFile(name)
	d, err := core.Load(b)
	if err != nil || d.View().Sheets[0].Root.Title != "已修改" || w.Dirty() {
		t.Fatal("save did not persist")
	}
}
func TestWorkspaceMultipleRecoveryAndLegacyMigration(t *testing.T) {
	dir := t.TempDir()
	old := &app{}
	if err := old.initProfile(dir); err != nil {
		t.Fatal(err)
	}
	old.doc = core.New("旧缓存")
	old.filename = "旧文件.xmind"
	b, _ := old.doc.Bytes()
	old.currentHash = digest(b)
	if err := old.closeProfile(); err != nil {
		t.Fatal(err)
	}
	w, err := NewWorkspace(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, recoveryName)); !os.IsNotExist(err) {
		t.Fatal("legacy not migrated")
	}
	list := w.State().Recoveries
	if len(list) != 1 || list[0].Filename != "旧文件.xmind" {
		t.Fatalf("migration: %+v", list)
	}
	if err := w.NewDocument("新的工作"); err != nil {
		t.Fatal(err)
	}
	if err := w.Checkpoint(); err != nil {
		t.Fatal(err)
	}
	if len(w.State().Recoveries) != 1 {
		t.Fatal("old recovery blocked or overwritten")
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	w, err = NewWorkspace(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if len(w.State().Recoveries) != 2 {
		t.Fatal("separate snapshots not retained")
	}
	if err := w.Restore(list[0].ID); err != nil {
		t.Fatal(err)
	}
	if s := w.State().Session; s.CanSave || !s.Dirty || s.Document.Sheets[0].Root.Title != "旧缓存" {
		t.Fatalf("restore: %+v", s)
	}
	if len(w.State().Recoveries) != 1 {
		t.Fatal("unrelated recovery removed")
	}
	if err := w.DeleteRecovery("../recovery"); err == nil {
		t.Fatal("accepted traversal")
	}
}
func TestWorkspaceFailedOpenPreservesCurrentRecovery(t *testing.T) {
	w, err := NewWorkspace(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if err = w.NewDocument("保留内容"); err != nil {
		t.Fatal(err)
	}
	if err = w.Checkpoint(); err != nil {
		t.Fatal(err)
	}
	id, revision := w.a.recoveryFile, w.State().Revision
	if err = w.OpenPath(filepath.Join(t.TempDir(), "missing.xmind")); err == nil {
		t.Fatal("missing file accepted")
	}
	if w.a.recoveryFile != id || w.State().Revision != revision || !w.Dirty() {
		t.Fatal("failed open changed current session")
	}
	if _, err = os.Stat(w.a.recoveryPath()); err != nil {
		t.Fatal("checkpoint lost")
	}
}
func TestWorkspaceConflictCanSaveCopy(t *testing.T) {
	dir := t.TempDir()
	name := workspaceFile(t, dir, "source.xmind", "原件")
	w, err := NewWorkspace(filepath.Join(dir, "profile"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if err = w.OpenPath(name); err != nil {
		t.Fatal(err)
	}
	editWorkspace(t, w, "桌面修改")
	external, _ := core.New("CLI 修改").Bytes()
	if err = os.WriteFile(name, external, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = w.Save(); err == nil || !w.Dirty() {
		t.Fatal("external change overwritten")
	}
	copyName := filepath.Join(dir, "copy.xmind")
	w.a.mu.Lock()
	err = w.a.saveLocal(copyName)
	w.a.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	original, _ := os.ReadFile(name)
	if digest(original) != digest(external) || w.Dirty() {
		t.Fatal("copy save affected source")
	}
}
func TestWorkspaceBridgeRejectsLifecycleAndPaths(t *testing.T) {
	w, err := NewWorkspace(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	for _, endpoint := range []string{"/api/open", "/api/shutdown", "/api/new", "/api/files/recent", "/api/recovery/discard"} {
		if _, err := w.Dispatch(endpoint, json.RawMessage(`{}`)); err == nil {
			t.Fatalf("exposed %s", endpoint)
		}
	}
}

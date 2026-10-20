package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"xmindlite/internal/core"
)

func withResource(t *testing.T) []byte {
	t.Helper()
	b, e := core.New("resources").Bytes()
	if e != nil {
		t.Fatal(e)
	}
	reader, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		t.Fatal(e)
	}
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	for _, f := range reader.File {
		if e = writer.Copy(f); e != nil {
			t.Fatal(e)
		}
	}
	f, e := writer.Create("resources/sample.bin")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.Write([]byte{0, 1, 2, 255}); e != nil {
		t.Fatal(e)
	}
	if e = writer.Close(); e != nil {
		t.Fatal(e)
	}
	return output.Bytes()
}
func statusInfo(t *testing.T, a *app) recoveryInfo {
	t.Helper()
	w := perform(a, "POST", "/api/recovery/status", []byte(`{}`), a.token, nil)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var v struct{ Data recoveryInfo }
	if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	return v.Data
}
func TestRecoveryStartupRestoreFullArchiveSaveAndRelease(t *testing.T) {
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache")
	a := profileApp(t, cache)
	original := withResource(t)
	data(t, perform(a, "POST", "/api/open", original, a.token, map[string]string{"X-Filename": "resources.xmind"}))
	editTitle(t, a, "unsaved")
	before, e := a.doc.Bytes()
	if e != nil {
		t.Fatal(e)
	}
	// close flushes immediately even though the throttled timer has not run.
	if e = a.closeProfile(); e != nil {
		t.Fatal(e)
	}
	b := profileApp(t, cache)
	if b.doc != nil || b.revision != 0 || b.recoveryOwned {
		t.Fatal("startup created or authorized a document")
	}
	status := statusInfo(t, b)
	if !status.Available || status.Filename != "resources.xmind" || status.SavedAt == "" || status.Error != "" {
		t.Fatalf("startup status: %+v", status)
	}
	if w := perform(b, "GET", "/api/document", nil, b.token, nil); w.Code != 404 {
		t.Fatal("startup should have no document")
	}
	s := data(t, perform(b, "POST", "/api/recovery/restore", call(b, "", nil), b.token, nil))
	if !s.Dirty || s.CanSave || s.Path != "" || s.Document.Sheets[0].Root.Title != "unsaved" || !s.RecoveryAvailable {
		t.Fatal("restore authorization/state")
	}
	restored, e := b.doc.Bytes()
	if e != nil || !bytes.Equal(restored, before) {
		t.Fatal("recovery did not preserve complete archive")
	}
	reader, e := zip.NewReader(bytes.NewReader(restored), int64(len(restored)))
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, f := range reader.File {
		if f.Name == "resources/sample.bin" {
			r, e := f.Open()
			if e != nil {
				t.Fatal(e)
			}
			content, _ := io.ReadAll(r)
			r.Close()
			found = bytes.Equal(content, []byte{0, 1, 2, 255})
		}
	}
	if !found {
		t.Fatal("resource missing")
	}
	target := filepath.Join(dir, "restored.xmind")
	picker := &mockPicker{savePath: target}
	b.picker = picker
	s = savedSession(t, b)
	if s.Dirty || s.RecoveryAvailable || picker.saves != 1 {
		t.Fatal("restore did not require first save dialog / clear cache")
	}
	if _, e = os.Stat(filepath.Join(cache, recoveryName)); !os.IsNotExist(e) {
		t.Fatal("recovery retained after successful save")
	}
	disk, e := os.ReadFile(target)
	if e != nil || !bytes.Equal(disk, before) {
		t.Fatal("saved restored archive differs")
	}
}
func TestRecoveryProfileLockAndNoEmptyStartup(t *testing.T) {
	dir := t.TempDir()
	a := profileApp(t, dir)
	other := testApp()
	e := other.initProfile(dir)
	ce, ok := e.(*core.Error)
	if !ok || ce.Code != "PROFILE_BUSY" {
		t.Fatalf("second instance not rejected: %v", e)
	}
	if other.profileLock != nil {
		t.Fatal("failed second instance owns lock")
	}
	if statusInfo(t, a).Available || a.doc != nil {
		t.Fatal("empty startup invented a recovery document")
	}
	if _, e = os.Stat(filepath.Join(dir, recoveryName)); !os.IsNotExist(e) {
		t.Fatal("empty recovery created")
	}
	if e = a.closeProfile(); e != nil {
		t.Fatal(e)
	}
	next := profileApp(t, dir)
	if next.profileLock == nil {
		t.Fatal("lock not released on exit")
	}
	if runtime.GOOS == "windows" {
		t.Setenv("LOCALAPPDATA", t.TempDir())
		want := filepath.Join(os.Getenv("LOCALAPPDATA"), "XMindLite")
		got, e := defaultProfileDir()
		if e != nil || got != want {
			t.Fatal("wrong Windows cache directory", got, e)
		}
	}
}
func TestRecoveryTamperRestoreFailureAndExplicitDiscard(t *testing.T) {
	dir := t.TempDir()
	a := profileApp(t, dir)
	newSession(t, a)
	editTitle(t, a, "keep current")
	if e := a.flushRecovery(); e != nil {
		t.Fatal(e)
	}
	cacheFile := filepath.Join(dir, recoveryName)
	b, e := os.ReadFile(cacheFile)
	if e != nil {
		t.Fatal(e)
	}
	var record recoveryRecord
	if e = json.Unmarshal(b, &record); e != nil {
		t.Fatal(e)
	}
	record.Filename = "tampered.xmind"
	encoded, _ := json.Marshal(record)
	if e = os.WriteFile(cacheFile, encoded, 0600); e != nil {
		t.Fatal(e)
	}
	before, rev := a.doc, a.revision
	w := perform(a, "POST", "/api/recovery/restore", call(a, "", nil), a.token, nil)
	if w.Code != 422 || a.doc != before || a.revision != rev || a.recoveryError == "" {
		t.Fatal("failed restore damaged session")
	}
	assertCode(t, w.Body.Bytes(), "RECOVERY_INVALID")
	// Explicit discard removes only its reserved recovery file.
	keep := filepath.Join(dir, "user-note.txt")
	os.WriteFile(keep, []byte("keep"), 0600)
	w = perform(a, "POST", "/api/recovery/discard", call(a, "", nil), a.token, nil)
	if w.Code != 200 || a.recovery != nil || a.revision != rev || a.doc != before || !a.view().Dirty {
		t.Fatal("discard changed document or kept cache")
	}
	if _, e = os.Stat(keep); e != nil {
		t.Fatal("discard deleted unrelated file")
	}
	if _, e = os.Stat(cacheFile); !os.IsNotExist(e) {
		t.Fatal("discard did not remove recovery")
	}
	// Startup detects corruption before advertising availability.
	if e = os.WriteFile(cacheFile, encoded, 0600); e != nil {
		t.Fatal(e)
	}
	// Prevent current dirty app from overwriting the deliberate corrupt fixture.
	a.mu.Lock()
	a.doc = nil
	a.mu.Unlock()
	if e = a.closeProfile(); e != nil {
		t.Fatal(e)
	}
	next := profileApp(t, dir)
	status := statusInfo(t, next)
	if status.Available || status.Error == "" || next.doc != nil {
		t.Fatal("corrupt startup cache falsely available")
	}
}
func TestRecoveryIOFailureVisibleDoesNotRollbackEditing(t *testing.T) {
	dir := t.TempDir()
	a := profileApp(t, dir)
	newSession(t, a)
	if e := os.Mkdir(filepath.Join(dir, recoveryName), 0700); e != nil {
		t.Fatal(e)
	}
	s := editTitle(t, a, "successful edit")
	revision := s.Revision
	if e := a.flushRecovery(); e == nil {
		t.Fatal("recovery write falsely succeeded")
	}
	s = data(t, perform(a, "GET", "/api/document", nil, a.token, nil))
	if s.Revision != revision || s.Document.Sheets[0].Root.Title != "successful edit" || s.RecoveryError == "" || s.RecoveryAvailable || !s.Dirty {
		t.Fatal("recovery failure not surfaced or rolled back edit")
	}
	if status := statusInfo(t, a); status.Error == "" || status.Available {
		t.Fatal("status hides recovery failure")
	}
	w := perform(a, "POST", "/api/shutdown", call(a, "", nil), a.token, nil)
	if w.Code != 500 {
		t.Fatal("exit lied about failed flush", w.Code)
	}
	// Remove only test-created obstruction; next flush is able to recover.
	if e := os.Remove(filepath.Join(dir, recoveryName)); e != nil {
		t.Fatal(e)
	}
	if e := a.flushRecovery(); e != nil {
		t.Fatal(e)
	}
	if a.recoveryError != "" || a.recovery == nil {
		t.Fatal("recovery retry not reflected")
	}
}
func TestRecoveryThrottleLatestSessionAndCleanUndo(t *testing.T) {
	a := profileApp(t, t.TempDir())
	a.recoveryInterval = 10 * time.Millisecond
	newSession(t, a)
	editTitle(t, a, "latest")
	deadline := time.Now().Add(2 * time.Second)
	for {
		a.mu.Lock()
		available := a.recovery != nil
		a.mu.Unlock()
		if available {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("throttled checkpoint never ran")
		}
		time.Sleep(time.Millisecond)
	}
	a.mu.Lock()
	_, d, e := a.readRecovery()
	a.mu.Unlock()
	if e != nil || d.View().Sheets[0].Root.Title != "latest" {
		t.Fatal("throttle saved stale session", e)
	}
	p := &mockPicker{savePath: filepath.Join(t.TempDir(), "saved.xmind")}
	a.picker = p
	savedSession(t, a)
	editTitle(t, a, "dirty again")
	a.mu.Lock()
	e = a.flushRecovery()
	a.mu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	s := data(t, perform(a, "POST", "/api/undo", call(a, "", nil), a.token, nil))
	if s.Dirty || s.RecoveryAvailable {
		t.Fatal("undo to saved baseline should clean current recovery")
	}
}
func TestRecoverySavedCleanupFailureAndRecentIOError(t *testing.T) {
	dir := t.TempDir()
	a := profileApp(t, filepath.Join(dir, "cache"))
	newSession(t, a)
	if e := a.flushRecovery(); e != nil {
		t.Fatal(e)
	}
	recoveryFile := filepath.Join(a.profileDir, recoveryName)
	if e := os.Remove(recoveryFile); e != nil {
		t.Fatal(e)
	}
	os.Mkdir(recoveryFile, 0700)
	os.WriteFile(filepath.Join(recoveryFile, "obstruction"), []byte("x"), 0600)
	a.picker = &mockPicker{savePath: filepath.Join(dir, "saved.xmind")}
	s := savedSession(t, a)
	if s.Dirty || !s.CanSave || s.RecoveryError == "" || !s.RecoveryAvailable {
		t.Fatal("cleanup error hidden or durable save rolled back")
	}
	w := perform(a, "POST", "/api/recovery/discard", call(a, "", nil), a.token, nil)
	if w.Code != 422 {
		t.Fatal("failed discard reported success")
	}
	os.Remove(filepath.Join(recoveryFile, "obstruction"))
	os.Remove(recoveryFile)
	data(t, perform(a, "POST", "/api/recovery/discard", call(a, "", nil), a.token, nil))
	// Recent persistence error stays visible even when recovery cleanup succeeds.
	recentFile := filepath.Join(a.profileDir, "recent.json")
	os.Remove(recentFile)
	os.Mkdir(recentFile, 0700)
	s = savedSession(t, a)
	if s.RecoveryError == "" || s.Dirty {
		t.Fatal("recent write failure hidden")
	}
	os.Remove(recentFile)
}

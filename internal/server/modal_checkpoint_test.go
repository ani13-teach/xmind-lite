package server

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLatestRecoveryFlushedBeforeModalPicker(t *testing.T) {
	dir := t.TempDir()
	a := profileApp(t, dir)
	newSession(t, a)
	editTitle(t, a, "checkpoint-before-dialog")
	expected, err := a.doc.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	picker := &mockPicker{entered: make(chan struct{}), release: make(chan struct{})}
	a.picker = picker
	body := call(a, "", nil)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- perform(a, "POST", "/api/save", body, a.token, nil) }()
	released := false
	defer func() {
		if !released {
			close(picker.release)
		}
	}()
	select {
	case <-picker.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("picker not entered")
	}
	raw, err := os.ReadFile(filepath.Join(dir, recoveryName))
	if err != nil {
		t.Fatal("modal blocked latest checkpoint", err)
	}
	var record recoveryRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	if record.ArchiveHash != digest(expected) || !bytes.Equal(record.Archive, expected) {
		t.Fatal("checkpoint stale")
	}
	close(picker.release)
	released = true
	w := <-done
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
}

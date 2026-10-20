package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCorruptRecoveryHasExplicitPendingDiscard(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, recoveryName), []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	a := profileApp(t, dir)
	w := perform(a, "POST", "/api/recovery/status", jsonBody(map[string]any{}), a.token, nil)
	var result struct{ Data recoveryInfo }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || !result.Data.Pending || result.Data.Available || result.Data.Error == "" {
		t.Fatal("pending corrupt cache invisible", w.Body.String())
	}
	w = perform(a, "POST", "/api/new", call(a, "", map[string]any{"title": "do not discard"}), a.token, nil)
	if w.Code != 409 {
		t.Fatal("corrupt cache silently discarded")
	}
	w = perform(a, "POST", "/api/recovery/discard", call(a, "", nil), a.token, nil)
	if w.Code != 200 || a.recoveryPending {
		t.Fatal("explicit discard failed")
	}
	newSession(t, a)
}

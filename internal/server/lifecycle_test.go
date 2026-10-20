package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"
)

func TestPendingRecoveryRequiresExplicitRestoreOrDiscard(t *testing.T) {
	dir := t.TempDir()
	a := profileApp(t, dir)
	newSession(t, a)
	if e := a.closeProfile(); e != nil {
		t.Fatal(e)
	}
	next := profileApp(t, dir)
	next.picker = &mockPicker{}
	before, e := os.ReadFile(filepath.Join(dir, recoveryName))
	if e != nil {
		t.Fatal(e)
	}
	for _, endpoint := range []string{"/api/new", "/api/files/open", "/api/files/recent"} {
		w := perform(next, "POST", endpoint, call(next, "", nil), next.token, nil)
		if w.Code != 409 {
			t.Fatal("pending recovery not protected", endpoint, w.Code)
		}
		assertCode(t, w.Body.Bytes(), "RECOVERY_PENDING")
	}
	w := perform(next, "POST", "/api/open", []byte("bad"), next.token, map[string]string{"X-XMind-Revision": "0"})
	assertCode(t, w.Body.Bytes(), "RECOVERY_PENDING")
	after, e := os.ReadFile(filepath.Join(dir, recoveryName))
	if e != nil || !bytes.Equal(before, after) {
		t.Fatal("pending recovery changed")
	}
	w = perform(next, "POST", "/api/recovery/discard", call(next, "", nil), next.token, nil)
	if w.Code != 200 || next.recoveryPending {
		t.Fatal("explicit discard failed")
	}
	newSession(t, next)
	// Discard must remain discarded through normal exit, not be silently recreated.
	w = perform(next, "POST", "/api/recovery/discard", call(next, "", nil), next.token, nil)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if e = next.closeProfile(); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(filepath.Join(dir, recoveryName)); !os.IsNotExist(e) {
		t.Fatal("explicit discarded snapshot recreated on exit")
	}
	third := profileApp(t, dir)
	if statusInfo(t, third).Available {
		t.Fatal("discard not durable")
	}
}
func TestRecoveryInvalidArchiveEvenWithMatchingMetadata(t *testing.T) {
	dir := t.TempDir()
	a := profileApp(t, dir)
	newSession(t, a)
	if e := a.closeProfile(); e != nil {
		t.Fatal(e)
	}
	name := filepath.Join(dir, recoveryName)
	raw, e := os.ReadFile(name)
	if e != nil {
		t.Fatal(e)
	}
	var record recoveryRecord
	if e = json.Unmarshal(raw, &record); e != nil {
		t.Fatal(e)
	}
	record.Archive = []byte("not an XMind package")
	record.ArchiveHash = digest(record.Archive)
	record.Checksum = recordChecksum(record)
	b, _ := json.Marshal(record)
	if e = os.WriteFile(name, b, 0600); e != nil {
		t.Fatal(e)
	}
	next := profileApp(t, dir)
	status := statusInfo(t, next)
	if status.Available || status.Error == "" {
		t.Fatal("invalid archive advertised available")
	}
	w := perform(next, "POST", "/api/recovery/restore", call(next, "", nil), next.token, nil)
	if w.Code != 422 || next.doc != nil || next.revision != 0 {
		t.Fatal("invalid archive restored")
	}
	assertCode(t, w.Body.Bytes(), "RECOVERY_INVALID")
}
func TestRunShutdownFlushesAndReleasesProfile(t *testing.T) {
	dir := t.TempDir()
	probe, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	addr := probe.Addr().String()
	probe.Close()
	done := make(chan error, 1)
	go func() { done <- Run(Options{Addr: addr, ProfileDir: dir, RecoveryInterval: time.Hour}) }()
	client := &http.Client{Timeout: 2 * time.Second}
	base := "http://" + addr
	var token string
	deadline := time.Now().Add(3 * time.Second)
	for token == "" {
		select {
		case e := <-done:
			t.Fatal("Run returned early", e)
		default:
		}
		response, e := client.Get(base + "/")
		if e == nil {
			body, _ := io.ReadAll(response.Body)
			response.Body.Close()
			token = regexp.MustCompile(`[a-f0-9]{64}`).FindString(string(body))
		}
		if time.Now().After(deadline) {
			t.Fatal("service never became ready")
		}
		if token == "" {
			time.Sleep(10 * time.Millisecond)
		}
	}
	request := func(endpoint string, revision int) (*http.Response, error) {
		r, e := http.NewRequest("POST", base+endpoint, bytes.NewReader(jsonBody(map[string]any{"expectedRevision": revision})))
		if e != nil {
			return nil, e
		}
		r.Header.Set("X-XMind-Token", token)
		return client.Do(r)
	}
	response, e := request("/api/new", 0)
	if e != nil {
		t.Fatal(e)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	var v struct{ Data session }
	if e = json.Unmarshal(body, &v); e != nil || response.StatusCode != 200 {
		t.Fatal("new HTTP", string(body), e)
	}
	response, e = request("/api/shutdown", v.Data.Revision)
	if e != nil {
		t.Fatal(e)
	}
	io.Copy(io.Discard, response.Body)
	response.Body.Close()
	if response.StatusCode != 200 {
		t.Fatal("shutdown", response.StatusCode)
	}
	select {
	case e = <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run failed to exit")
	}
	next := profileApp(t, dir)
	if !statusInfo(t, next).Available || next.doc != nil {
		t.Fatal("Run failed to flush/release cache")
	}
	// Original upload revision header remains compatible after restart.
	data(t, perform(next, "POST", "/api/recovery/restore", call(next, "", nil), next.token, nil))
	archive, e := next.doc.Bytes()
	if e != nil {
		t.Fatal(e)
	}
	data(t, perform(next, "POST", "/api/open", archive, next.token, map[string]string{"X-XMind-Revision": strconv.Itoa(next.revision)}))
}
func TestAuthorizedSaveAsDialogAndIndependentDestination(t *testing.T) {
	dir := t.TempDir()
	a := profileApp(t, filepath.Join(dir, "cache"))
	picker := &mockPicker{savePath: filepath.Join(dir, "first.xmind")}
	a.picker = picker
	newSession(t, a)
	savedSession(t, a)
	first, e := os.ReadFile(picker.savePath)
	if e != nil {
		t.Fatal(e)
	}
	editTitle(t, a, "save as")
	picker.savePath = filepath.Join(dir, "second.xmind")
	s := data(t, perform(a, "POST", "/api/save", call(a, "", map[string]any{"saveAs": true}), a.token, nil))
	if s.Dirty || picker.saves != 2 || s.Path != picker.savePath {
		t.Fatal("Save As did not ask again")
	}
	original, e := os.ReadFile(filepath.Join(dir, "first.xmind"))
	if e != nil || !bytes.Equal(first, original) {
		t.Fatal("Save As overwrote original")
	}
	editTitle(t, a, "again")
	savedSession(t, a)
	if picker.saves != 2 {
		t.Fatal("new destination not authorized")
	}
}

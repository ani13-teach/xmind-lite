package server

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"xmindlite/internal/core"
)

func contentPNG(t *testing.T, width, height int, noise bool) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	rng := rand.New(rand.NewSource(42))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			c := color.RGBA{40, 112, 255, 255}
			if noise {
				c = color.RGBA{uint8(rng.Intn(256)), uint8(rng.Intn(256)), uint8(rng.Intn(256)), 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func applyContent(t *testing.T, a *app, operations []map[string]any) session {
	t.Helper()
	return data(t, perform(a, "POST", "/api/apply", call(a, "", map[string]any{"operations": operations}), a.token, nil))
}
func TestContentResourceAuthorizationAndUndo(t *testing.T) {
	a := profileApp(t, t.TempDir())
	s := newSession(t, a)
	root := s.Document.Sheets[0].Root.ID
	raw := contentPNG(t, 8, 6, false)
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)
	s = applyContent(t, a, []map[string]any{{"op": "content", "id": root, "content": map[string]any{"note": "中文备注", "href": "https://example.com/spec", "labels": []string{"研发", "评审"}, "image": map[string]any{"data": uri, "width": 80, "height": 60}}}})
	n := s.Document.Sheets[0].Root
	if n.Note != "中文备注" || len(n.Labels) != 2 || n.Image == nil {
		t.Fatalf("content missing: %#v", n)
	}
	resource := "/api/resource?name=" + url.QueryEscape(n.Image.Resource)
	w := perform(a, "GET", resource, nil, a.token, nil)
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), raw) || w.Header().Get("Content-Type") != "image/png" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("resource response %d %s", w.Code, w.Body.String())
	}
	for _, token := range []string{"", "wrong-token"} {
		if got := perform(a, "GET", resource, nil, token, nil).Code; got != http.StatusForbidden {
			t.Fatal("resource auth", got)
		}
	}
	if got := perform(a, "GET", resource, nil, a.token, map[string]string{"Origin": "https://evil.test"}).Code; got != 403 {
		t.Fatal("origin", got)
	}
	for _, q := range []string{"", "?name=x&name=y", "?name=x&path=C:/Windows/win.ini"} {
		if got := perform(a, "GET", "/api/resource"+q, nil, a.token, nil).Code; got != 400 {
			t.Fatal("query accepted", q, got)
		}
	}
	for _, name := range []string{"../../go.mod", "C:/Windows/win.ini", "content.json", "metadata.json", "https://example.com/image.png"} {
		if got := perform(a, "GET", "/api/resource?name="+url.QueryEscape(name), nil, a.token, nil).Code; got == 200 {
			t.Fatal("non-image resource served", name)
		}
	}
	if got := perform(a, "POST", resource, nil, a.token, nil).Code; got != 405 {
		t.Fatal("method", got)
	}
	export := perform(a, "GET", "/api/export", nil, a.token, nil)
	d, err := core.Load(export.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	got, mime, err := d.Resource(n.Image.Resource)
	if err != nil || mime != "image/png" || !bytes.Equal(got, raw) {
		t.Fatal("export lost image", err)
	}
	s = data(t, perform(a, "POST", "/api/undo", call(a, "", nil), a.token, nil))
	if s.Document.Sheets[0].Root.Image != nil || s.Document.Sheets[0].Root.Note != "" {
		t.Fatal("undo failed")
	}
	s = data(t, perform(a, "POST", "/api/redo", call(a, "", nil), a.token, nil))
	if s.Document.Sheets[0].Root.Image == nil {
		t.Fatal("redo lost image")
	}
	if got := perform(a, "GET", resource, nil, a.token, nil); got.Code != 200 || !bytes.Equal(got.Body.Bytes(), raw) {
		t.Fatal("redo resource", got.Code)
	}
}
func TestImageRequestBeyondOldLimit(t *testing.T) {
	a := profileApp(t, t.TempDir())
	s := newSession(t, a)
	raw := contentPNG(t, 900, 900, true)
	op := map[string]any{"op": "content", "id": s.Document.Sheets[0].Root.ID, "content": map[string]any{"image": map[string]any{"data": "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw), "width": 450, "height": 450}}}
	body := call(a, "", map[string]any{"operations": []any{op}})
	if len(body) <= 2<<20 || len(body) >= 16<<20 {
		t.Fatal("wrong request fixture size", len(body))
	}
	s = data(t, perform(a, "POST", "/api/apply", body, a.token, nil))
	if s.Document.Sheets[0].Root.Image == nil {
		t.Fatal("image missing")
	}
}
func TestContentFailuresKeepSessionAndRecovery(t *testing.T) {
	dir := t.TempDir()
	a := profileApp(t, dir)
	s := newSession(t, a)
	root := s.Document.Sheets[0].Root.ID
	before, err := a.doc.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	w := perform(a, "POST", "/api/apply", call(a, "", map[string]any{"operations": []map[string]any{{"op": "content", "id": root, "content": map[string]any{"note": "must roll back"}}, {"op": "content", "id": root, "content": map[string]any{"href": "javascript:alert(1)"}}}}), a.token, nil)
	if w.Code == 200 {
		t.Fatal("unsafe content accepted")
	}
	after, err := a.doc.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) || a.revision != s.Revision || len(a.undo) != 0 {
		t.Fatal("partial transaction published")
	}
	s = applyContent(t, a, []map[string]any{{"op": "content", "id": root, "content": map[string]any{"note": "恢复正文", "labels": []string{"恢复标签"}}}})
	a.mu.Lock()
	err = a.flushRecovery()
	a.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if a.recovery == nil {
		t.Fatal("no recovery")
	}
	_, recovered, err := a.readRecovery()
	if err != nil {
		t.Fatal(err)
	}
	if recovered.View().Sheets[0].Root.Note != "恢复正文" || len(recovered.View().Sheets[0].Root.Labels) != 1 {
		t.Fatal("recovery content mismatch")
	}
	if !s.Dirty {
		t.Fatal("content incorrectly saved")
	}
}
func TestRequestBodyLimit(t *testing.T) {
	a := testApp()
	large := []byte(`{"title":"` + strings.Repeat("x", (16<<20)+1) + `"}`)
	if w := perform(a, "POST", "/api/new", large, a.token, nil); w.Code != 400 {
		t.Fatal("oversized body", w.Code)
	}
}

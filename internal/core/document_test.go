package core

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func ptr(s string) *string { return &s }
func fixture(t *testing.T, content string, extra map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	f, e := z.Create("content.json")
	if e != nil {
		t.Fatal(e)
	}
	_, _ = f.Write([]byte(content))
	for n, s := range extra {
		f, e := z.Create(n)
		if e != nil {
			t.Fatal(e)
		}
		_, _ = f.Write([]byte(s))
	}
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func readZip(t *testing.T, b []byte) map[string][]byte {
	t.Helper()
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		t.Fatal(e)
	}
	out := map[string][]byte{}
	for _, f := range z.File {
		r, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		v, e := io.ReadAll(r)
		_ = r.Close()
		if e != nil {
			t.Fatal(e)
		}
		out[f.Name] = v
	}
	return out
}

const basicContent = `[{"id":"sheet","class":"sheet","title":"测试","rootTopic":{"id":"root","title":"中文主题","children":{"attached":[{"id":"a","title":"重复"},{"id":"b","title":"重复"}]}}}]`

func code(t *testing.T, e error, want string) {
	t.Helper()
	if e == nil {
		t.Fatalf("expected %s, got nil", want)
	}
	ce, ok := e.(*Error)
	if !ok || ce.Code != want {
		t.Fatalf("want %s got %v", want, e)
	}
}
func TestNewRoundtrip(t *testing.T) {
	d := New("项目计划")
	b, e := d.Bytes()
	if e != nil {
		t.Fatal(e)
	}
	x, e := Load(b)
	if e != nil {
		t.Fatal(e)
	}
	if x.View().Sheets[0].Root.Title != "项目计划" {
		t.Fatal("title")
	}
	if !bytes.Equal(b, x.raw) {
		t.Fatal("unmodified bytes changed")
	}
}
func TestPreserveUnknownAndResources(t *testing.T) {
	content := strings.Replace(basicContent, `"title":"中文主题"`, `"title":"中文主题","future":{"big":900719925474099312345,"style":{"color":"red"}}`, 1)
	raw := fixture(t, content, map[string]string{"resources/a.bin": string([]byte{0, 98, 105, 110, 97, 114, 121, 255}), "metadata.json": `{"dataStructureVersion":"2","custom":"keep"}`, "manifest.json": "keep manifest", "content.xml": "keep fallback"})
	d, e := Load(raw)
	if e != nil {
		t.Fatal(e)
	}
	_, e = d.Apply([]Operation{{Op: "update", ID: "root", Title: ptr("修改完成")}})
	if e != nil {
		t.Fatal(e)
	}
	b, e := d.Bytes()
	if e != nil {
		t.Fatal(e)
	}
	before, after := readZip(t, raw), readZip(t, b)
	for n, v := range before {
		if n != "content.json" && !bytes.Equal(v, after[n]) {
			t.Fatalf("resource changed: %s", n)
		}
	}
	if !bytes.Contains(after["content.json"], []byte("900719925474099312345")) {
		t.Fatal("number precision lost")
	}
	x, e := Load(b)
	if e != nil {
		t.Fatal(e)
	}
	if x.View().Sheets[0].Root.Title != "修改完成" {
		t.Fatal("not modified")
	}
}
func TestTransactionalEdits(t *testing.T) {
	d, e := Load(fixture(t, basicContent, nil))
	if e != nil {
		t.Fatal(e)
	}
	before, _ := d.ContentJSON()
	_, e = d.Apply([]Operation{{Op: "update", ID: "a", Title: ptr("should rollback")}, {Op: "delete", ID: "root"}})
	code(t, e, "ROOT_PROTECTED")
	after, _ := d.ContentJSON()
	if !bytes.Equal(before, after) {
		t.Fatal("partial transaction")
	}
	changes, e := d.Apply([]Operation{{Op: "add", Parent: "a", ID: "new", Title: ptr("new")}, {Op: "update", ID: "new", Title: ptr("updated")}, {Op: "move", ID: "new", Parent: "b"}})
	if e != nil {
		t.Fatal(e)
	}
	if len(changes) != 3 || d.index["new"].parent["id"] != "b" {
		t.Fatal("batch id/move")
	}
	_, e = d.Apply([]Operation{{Op: "move", ID: "b", Parent: "new"}})
	code(t, e, "CYCLE_DETECTED")
	_, e = d.Apply([]Operation{{Op: "add", Parent: "root", ID: "sheet", Title: ptr("x")}})
	code(t, e, "DUPLICATE_ID")
	index := 10
	_, e = d.Apply([]Operation{{Op: "move", ID: "a", Parent: "root", Index: &index}})
	code(t, e, "INVALID_INDEX")
	if d.index["a"].parent == nil {
		t.Fatal("failed move detached")
	}
	_, e = d.Apply([]Operation{{Op: "delete", ID: "b"}})
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := d.index["new"]; ok {
		t.Fatal("subtree not deleted")
	}
}
func TestComplexReferencesAndMultiSheet(t *testing.T) {
	raw := `[{"id":"s1","title":"关系","relationships":[{"id":"rel","end1Id":"a","end2Id":"b"}],"rootTopic":{"id":"root","title":"根","children":{"attached":[{"id":"a","title":"A"},{"id":"b","title":"B"}]}}},{"id":"s2","title":"其他","rootTopic":{"id":"r2","title":"other"}}]`
	d, e := Load(fixture(t, raw, nil))
	if e != nil {
		t.Fatal(e)
	}
	if !d.View().Sheets[0].StructuralReadOnly || d.View().Sheets[1].StructuralReadOnly {
		t.Fatal("read-only scope")
	}
	_, e = d.Apply([]Operation{{Op: "delete", ID: "a"}})
	code(t, e, "STRUCTURE_READ_ONLY")
	_, e = d.Apply([]Operation{{Op: "update", ID: "a", Title: ptr("allowed")}, {Op: "add", Parent: "r2", Title: ptr("allowed")}})
	if e != nil {
		t.Fatal(e)
	}
	before := d.sheets[0].(map[string]any)["relationships"]
	b, e := d.Bytes()
	if e != nil {
		t.Fatal(e)
	}
	x, e := Load(b)
	if e != nil {
		t.Fatal(e)
	}
	a, _ := json.Marshal(before)
	c, _ := json.Marshal(x.sheets[0].(map[string]any)["relationships"])
	if !bytes.Equal(a, c) {
		t.Fatal("relation dropped")
	}
}
func TestRejectInvalid(t *testing.T) {
	cases := []struct {
		name, content, want string
		extra               map[string]string
	}{
		{"duplicate JSON", `[{"id":"s","id":"s2"}]`, "INVALID_CONTENT", nil},
		{"duplicate IDs", strings.Replace(basicContent, `"id":"b"`, `"id":"a"`, 1), "INVALID_CONTENT", nil},
		{"trailing", basicContent + " null", "INVALID_CONTENT", nil},
		{"version", basicContent, "UNSUPPORTED_VERSION", map[string]string{"metadata.json": `{"dataStructureVersion":"999"}`}},
		{"path", basicContent, "INVALID_ARCHIVE", map[string]string{"../oops": "bad"}},
		{"backslash", basicContent, "INVALID_ARCHIVE", map[string]string{"resources" + string(rune(92)) + "bad": "bad"}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) { _, e := Load(fixture(t, tt.content, tt.extra)); code(t, e, tt.want) })
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	f, _ := z.Create("content.xml")
	_, _ = f.Write([]byte("<xml/>"))
	_ = z.Close()
	_, e := Load(b.Bytes())
	code(t, e, "LEGACY_FORMAT")
	_, e = Load([]byte("notzip"))
	code(t, e, "INVALID_ARCHIVE")
}
func TestSafeSaveAndConflicts(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "原件.xmind")
	d := New("safe")
	initial, e := d.Save(src, SaveOptions{})
	if e != nil {
		t.Fatal(e)
	}
	if initial.Hash == "" {
		t.Fatal("hash absent")
	}
	original, _ := os.ReadFile(src)
	opened, e := Open(src)
	if e != nil {
		t.Fatal(e)
	}
	root := opened.View().Sheets[0].Root.ID
	_, e = opened.Apply([]Operation{{Op: "update", ID: root, Title: ptr("changed")}})
	if e != nil {
		t.Fatal(e)
	}
	_, e = opened.Save(src, SaveOptions{})
	code(t, e, "IN_PLACE_REQUIRED")
	_, e = opened.Save(filepath.Join(dir, "copy.xmind"), SaveOptions{ExpectedHash: strings.Repeat("a", 64)})
	code(t, e, "HASH_CONFLICT")
	out := filepath.Join(dir, "copy.xmind")
	saved, e := opened.Save(out, SaveOptions{})
	if e != nil {
		t.Fatal(e)
	}
	if saved.Backup != "" {
		t.Fatal("unneeded backup")
	}
	_, e = opened.Save(out, SaveOptions{})
	code(t, e, "OUTPUT_EXISTS")
	saved, e = opened.Save(src, SaveOptions{InPlace: true, ExpectedHash: opened.Hash()})
	if e != nil {
		t.Fatal(e)
	}
	backup, e := os.ReadFile(saved.Backup)
	if e != nil || !bytes.Equal(backup, original) {
		t.Fatal("backup")
	}
	now, e := Open(src)
	if e != nil || now.View().Sheets[0].Root.Title != "changed" {
		t.Fatal("in-place")
	}
	_, e = opened.Save(filepath.Join(dir, "stale.xmind"), SaveOptions{})
	code(t, e, "HASH_CONFLICT")
	if _, e = os.Stat(filepath.Join(dir, "stale.xmind")); !os.IsNotExist(e) {
		t.Fatal("conflict created file")
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, "*.lock")); len(matches) != 0 {
		t.Fatal("locks leaked")
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, ".xmindlite-*.tmp")); len(matches) != 0 {
		t.Fatal("temps leaked")
	}
}
func TestSaveExplicitOverwriteAndLock(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "out.xmind")
	d := New("one")
	_, e := d.Save(p, SaveOptions{})
	if e != nil {
		t.Fatal(e)
	}
	old, _ := os.ReadFile(p)
	n := New("two")
	r, e := n.Save(p, SaveOptions{Overwrite: true})
	if e != nil {
		t.Fatal(e)
	}
	backup, _ := os.ReadFile(r.Backup)
	if !bytes.Equal(old, backup) {
		t.Fatal("overwrite backup mismatch")
	}
	lock := p + ".xmindlite.lock"
	_ = os.WriteFile(lock, []byte("busy"), 0600)
	defer os.Remove(lock)
	_, e = n.Save(p, SaveOptions{Overwrite: true})
	code(t, e, "FILE_BUSY")
	_, e = n.Save(filepath.Join(dir, "wrong.txt"), SaveOptions{})
	code(t, e, "INVALID_OUTPUT")
}
func TestLimits(t *testing.T) {
	d := New(strings.Repeat("x", maxTitleBytes+1))
	_, e := d.Bytes()
	code(t, e, "LIMIT_EXCEEDED")
	d = New("x")
	root := d.View().Sheets[0].Root.ID
	ops := make([]Operation, 2001)
	for i := range ops {
		ops[i] = Operation{Op: "update", ID: root, Title: ptr("x")}
	}
	_, e = d.Apply(ops)
	code(t, e, "LIMIT_EXCEEDED")
}

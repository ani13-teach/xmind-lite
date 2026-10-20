package core

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestReadonlyPreflightNoNewFiles(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "readonly.xmind")
	d := New("original")
	if _, e := d.Save(source, SaveOptions{}); e != nil {
		t.Fatal(e)
	}
	original, _ := os.ReadFile(source)
	opened, e := Open(source)
	if e != nil {
		t.Fatal(e)
	}
	root := opened.View().Sheets[0].Root.ID
	_, e = opened.Apply([]Operation{{Op: "update", ID: root, Title: ptr("changed")}})
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Chmod(source, 0444); e != nil {
		t.Fatal(e)
	}
	defer os.Chmod(source, 0600)
	code(t, opened.ValidateSave(source, SaveOptions{InPlace: true}), "TARGET_READ_ONLY")
	_, e = opened.Save(source, SaveOptions{InPlace: true})
	code(t, e, "TARGET_READ_ONLY")
	current, _ := os.ReadFile(source)
	if !bytes.Equal(original, current) {
		t.Fatal("readonly source changed")
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 1 {
		t.Fatal("readonly rejection created files")
	}
}

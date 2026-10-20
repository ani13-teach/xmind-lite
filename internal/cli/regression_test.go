package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xmindlite/internal/core"
)

func TestDryRunRejectsInvalidOutput(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.xmind")
	d := core.New("x")
	_, e := d.Save(source, core.SaveOptions{})
	if e != nil {
		t.Fatal(e)
	}
	root := d.View().Sheets[0].Root.ID
	for _, dry := range []bool{true, false} {
		args := []string{"update", source, "--id", root, "--title", "changed", "--output", filepath.Join(dir, "wrong.txt")}
		if dry {
			args = append(args, "--dry-run")
		}
		var out, errout bytes.Buffer
		exit := Run(args, strings.NewReader(""), &out, &errout)
		if exit == 0 || !strings.Contains(errout.String(), "INVALID_OUTPUT") {
			t.Fatalf("dry=%v exit=%d %s", dry, exit, errout.String())
		}
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "*.txt")); len(files) > 0 {
		t.Fatal("invalid output created")
	}
}
func TestPatchUnpairedSurrogate(t *testing.T) {
	slash := string(rune(92))
	_, err := decodeOperations([]byte("[{" + string(rune(34)) + "op" + string(rune(34)) + ":" + string(rune(34)) + "update" + string(rune(34)) + "," + string(rune(34)) + "id" + string(rune(34)) + ":" + string(rune(34)) + "root" + string(rune(34)) + "," + string(rune(34)) + "title" + string(rune(34)) + ":" + string(rune(34)) + slash + "ud800" + string(rune(34)) + "}]"))
	if err == nil {
		t.Fatal("unpaired surrogate accepted")
	}
}
func TestDryRunMakesNoFiles(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.xmind")
	d := core.New("x")
	_, e := d.Save(source, core.SaveOptions{})
	if e != nil {
		t.Fatal(e)
	}
	root := d.View().Sheets[0].Root.ID
	original, _ := os.ReadFile(source)
	target := filepath.Join(dir, "new.xmind")
	var out, errout bytes.Buffer
	exit := Run([]string{"update", source, "--id", root, "--title", "changed", "--output", target, "--dry-run"}, nil, &out, &errout)
	if exit != 0 {
		t.Fatal(errout.String())
	}
	current, _ := os.ReadFile(source)
	if !bytes.Equal(original, current) {
		t.Fatal("source changed")
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 1 {
		t.Fatal("dry-run created files")
	}
}

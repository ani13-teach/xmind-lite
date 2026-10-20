package core

import (
	"bytes"
	"strings"
	"testing"
)

func TestOpaqueExtensionsProtectAllSheets(t *testing.T) {
	opaque := strings.Replace(basicContent, `"id":"root"`, `"id":"root","futureTarget":{"customReference":"a"}`, 1)
	d, e := Load(fixture(t, opaque, nil))
	if e != nil {
		t.Fatal(e)
	}
	if !d.View().Sheets[0].StructuralReadOnly {
		t.Fatal("unknown reference unprotected")
	}
	_, e = d.Apply([]Operation{{Op: "delete", ID: "a"}})
	code(t, e, "STRUCTURE_READ_ONLY")
	_, e = d.Apply([]Operation{{Op: "update", ID: "a", Title: ptr("safe")}})
	if e != nil {
		t.Fatal(e)
	}
	b, e := d.Bytes()
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Contains(readZip(t, b)["content.json"], []byte("customReference")) {
		t.Fatal("opaque field lost")
	}
}
func TestCrossSheetReferencesProtectTarget(t *testing.T) {
	input := `[{"id":"s1","relationships":[{"id":"rel","end1Id":"r1","end2Id":"target"}],"rootTopic":{"id":"r1","title":"one"}},{"id":"s2","rootTopic":{"id":"r2","title":"two","children":{"attached":[{"id":"target","title":"target"}]}}}]`
	d, e := Load(fixture(t, input, nil))
	if e != nil {
		t.Fatal(e)
	}
	for _, s := range d.View().Sheets {
		if !s.StructuralReadOnly {
			t.Fatal("cross-sheet target not protected")
		}
	}
	_, e = d.Apply([]Operation{{Op: "delete", ID: "target"}})
	code(t, e, "STRUCTURE_READ_ONLY")
}
func TestStrictUnicodeEncoding(t *testing.T) {
	slash := string(rune(92))
	for _, escape := range []string{slash + "ud800", slash + "udfff", slash + "ud800x", slash + "ud800" + slash + "u0061"} {
		input := strings.Replace(basicContent, "中文主题", escape, 1)
		_, e := Load(fixture(t, input, nil))
		code(t, e, "INVALID_CONTENT")
	}
	input := strings.Replace(basicContent, "中文主题", slash+"ud83d"+slash+"ude80", 1)
	d, e := Load(fixture(t, input, nil))
	if e != nil || d.View().Sheets[0].Root.Title != "🚀" {
		t.Fatalf("valid pair %v", e)
	}
	invalid := append([]byte(`[{"id":"s","rootTopic":{"id":"r","title":"`), byte(255))
	invalid = append(invalid, []byte(`"}}]`)...)
	_, e = Load(fixture(t, string(invalid), nil))
	code(t, e, "INVALID_CONTENT")
	literal := []byte(`{"s":"` + slash + slash + `ud800"}`)
	if e = ValidateJSON(literal); e != nil {
		t.Fatal("escaped slash is not surrogate")
	}
}
func TestPreflightNoWrites(t *testing.T) {
	d := New("x")
	_, e := d.Save(t.TempDir()+"/initial.xmind", SaveOptions{})
	if e != nil {
		t.Fatal(e)
	}
	code(t, d.ValidateSave(t.TempDir()+"/wrong.txt", SaveOptions{}), "INVALID_OUTPUT")
	code(t, d.ValidateSave(t.TempDir()+"/missing/out.xmind", SaveOptions{}), "FILE_WRITE")
}

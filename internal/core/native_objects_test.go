package core

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const nativeTestTree = `[{"id":"s","rootTopic":{"id":"r","children":{"attached":[{"id":"p","children":{"attached":[{"id":"a"},{"id":"b"},{"id":"c"}]}},{"id":"q"}]}}},{"id":"s2","rootTopic":{"id":"r2"}}]`

func TestNativeObjectsRoundTripAndTransfer(t *testing.T) {
	d := nativeTestLoad(t, fixture(t, nativeTestTree, nil))
	nativeTestApply(t, d,
		Operation{Op: "relationship-add", ID: "rel", Parent: "s", Content: map[string]any{"from": "a", "to": "b", "title": "rel title"}},
		Operation{Op: "boundary-add", ID: "bound", Parent: "p", Content: map[string]any{"start": 0, "end": 1, "title": "bound title"}},
		Operation{Op: "summary-add", ID: "sum", Parent: "p", Content: map[string]any{"start": 0, "end": 1, "title": "sum title"}},
	)
	saved := nativeTestArchive(t, d)
	d = nativeTestLoad(t, saved)
	s := d.View().Sheets[0]
	if s.StructuralReadOnly || len(s.Relationships) != 1 || len(s.Boundaries) != 1 || len(s.Summaries) != 1 || s.Summaries[0].Title != "sum title" {
		t.Fatalf("wrong round trip: %+v", s)
	}
	o := d.objects["sum"]
	if o.raw["title"] != nil || o.raw["topicId"] != o.summary["id"] || o.raw["range"] != "(0,1)" {
		t.Fatal("summary is not represented natively")
	}
	originalSummaryTopic := stringOf(o.summary["id"])
	nativeTestApply(t, d,
		Operation{Op: "relationship-update", ID: "rel", Content: map[string]any{"title": "related", "to": "c"}},
		Operation{Op: "boundary-update", ID: "bound", Content: map[string]any{"title": "bounded", "end": 2}},
		Operation{Op: "summary-update", ID: "sum", Content: map[string]any{"title": "summarized", "start": 1, "end": 2}},
	)
	d = nativeTestLoad(t, nativeTestArchive(t, d))
	s = d.View().Sheets[0]
	if s.Relationships[0].To != "c" || s.Relationships[0].From != "a" || s.Relationships[0].Title != "related" || s.Boundaries[0].End != 2 || s.Boundaries[0].Title != "bounded" || s.Summaries[0].Title != "summarized" || s.Summaries[0].Start != 1 {
		t.Fatalf("object update lost fields: %+v", s)
	}
	// Obj/sheet/node ID collision, cross-sheet/dangling endpoints, bad closed range.
	before := nativeTestArchive(t, d)
	for _, test := range []struct {
		o    Operation
		code string
	}{
		{Operation{Op: "add", ID: "rel", Parent: "p", Title: ptr("x")}, "DUPLICATE_ID"},
		{Operation{Op: "sheet-add", ID: "sum"}, "DUPLICATE_ID"},
		{Operation{Op: "boundary-add", ID: "a", Parent: "p", Content: map[string]any{"start": 0, "end": 0, "title": ""}}, "DUPLICATE_ID"},
		{Operation{Op: "boundary-add", ID: "s2", Parent: "p", Content: map[string]any{"start": 0, "end": 0, "title": ""}}, "DUPLICATE_ID"},
		{Operation{Op: "relationship-update", ID: "rel", Content: map[string]any{"to": "r2"}}, "INVALID_REFERENCE"},
		{Operation{Op: "relationship-update", ID: "rel", Content: map[string]any{"to": "missing"}}, "INVALID_REFERENCE"},
		{Operation{Op: "boundary-update", ID: "bound", Content: map[string]any{"end": 3}}, "INVALID_RANGE"},
		{Operation{Op: "summary-update", ID: "sum", Content: map[string]any{"end": 0}}, "INVALID_RANGE"},
		{Operation{Op: "boundary-delete", ID: "rel"}, "OBJECT_NOT_FOUND"},
		{Operation{Op: "copy", ID: "a", Parent: "r2"}, "INVALID_RANGE"},
	} {
		_, e := d.Apply([]Operation{{Op: "summary-update", ID: "sum", Content: map[string]any{"title": "must rollback"}}, test.o})
		code(t, e, test.code)
	}
	if !bytes.Equal(before, nativeTestArchive(t, d)) {
		t.Fatal("bad object operation did not roll back")
	}
	copiedBranch := nativeTestApply(t, d, Operation{Op: "copy", ID: "p", Parent: "r2"})[0].ID
	copiedSheet := nativeTestApply(t, d, Operation{Op: "sheet-copy", ID: "s"})[0].ID
	s = d.View().Sheets[0]
	for _, v := range d.View().Sheets[1:] {
		if v.StructuralReadOnly || len(v.Relationships) != 1 || len(v.Boundaries) != 1 || len(v.Summaries) != 1 || v.Summaries[0].Title != s.Summaries[0].Title {
			t.Fatalf("copy lost objects: %+v", v)
		}
		br := v.Root.Children[0]
		if (v.ID == copiedSheet && br.ID == "p") || (v.ID == "s2" && br.ID != copiedBranch) || v.Boundaries[0].Parent != br.ID || v.Summaries[0].Parent != br.ID || v.Relationships[0].From != br.Children[0].ID || v.Relationships[0].To != br.Children[2].ID {
			t.Fatal("copy lost local reference")
		}
		if v.Relationships[0].ID == "rel" || v.Boundaries[0].ID == "bound" || v.Summaries[0].ID == "sum" || d.objects[v.Summaries[0].ID].summary["id"] == originalSummaryTopic {
			t.Fatal("reused object or summary-topic ID")
		}
	}
	nativeTestApply(t, d, Operation{Op: "relationship-delete", ID: "rel"}, Operation{Op: "boundary-delete", ID: "bound"}, Operation{Op: "summary-delete", ID: "sum"})
	d = nativeTestLoad(t, nativeTestArchive(t, d))
	s = d.View().Sheets[0]
	if len(s.Relationships)+len(s.Boundaries)+len(s.Summaries) != 0 || d.ids[originalSummaryTopic] {
		t.Fatal("delete left objects or summary topic")
	}
}

func TestTreeEditsProtectAndRepairKnownRanges(t *testing.T) {
	d := nativeTestLoad(t, fixture(t, nativeTestTree, nil))
	nativeTestApply(t, d,
		Operation{Op: "relationship-add", ID: "rel", Parent: "s", Content: map[string]any{"from": "b", "to": "c", "title": ""}},
		Operation{Op: "boundary-add", ID: "bound", Parent: "p", Content: map[string]any{"start": 1, "end": 2, "title": ""}},
		Operation{Op: "summary-add", ID: "sum", Parent: "p", Content: map[string]any{"start": 1, "end": 2, "title": ""}},
	)
	zero, one, two, three := 0, 1, 2, 3
	nativeTestApply(t, d, Operation{Op: "add", ID: "x", Parent: "p", Index: &zero, Title: ptr("x")})
	s := d.View().Sheets[0]
	if s.Boundaries[0].Start != 2 || s.Summaries[0].End != 3 {
		t.Fatal("insertion before range did not shift offsets")
	}
	for _, op := range []Operation{
		{Op: "add", ID: "bad", Parent: "p", Index: &three, Title: ptr("bad")},
		{Op: "move", ID: "b", Parent: "q"},
		{Op: "move", ID: "x", Parent: "p", Index: &two},
		{Op: "copy", ID: "q", Parent: "p", Index: &three},
		{Op: "copy", ID: "b", Parent: "q"},
	} {
		_, err := d.Apply([]Operation{op})
		code(t, err, "INVALID_RANGE")
	}
	// Swap covered members; same membership and a contiguous range.
	nativeTestApply(t, d, Operation{Op: "move", ID: "c", Parent: "p", Index: &two})
	nativeTestApply(t, d, Operation{Op: "move", ID: "x", Parent: "q", Index: &zero})
	s = d.View().Sheets[0]
	if s.Boundaries[0].Start != one || s.Boundaries[0].End != two {
		t.Fatal("moving unrelated sibling should shift range")
	}
	nativeTestApply(t, d, Operation{Op: "delete", ID: "c"})
	s = d.View().Sheets[0]
	if len(s.Relationships) != 0 || s.Boundaries[0].Start != one || s.Boundaries[0].End != one || s.Summaries[0].Start != one || s.Summaries[0].End != one {
		t.Fatalf("deletion did not repair objects: %+v", s)
	}
	sumTopic := stringOf(d.objects["sum"].summary["id"])
	nativeTestApply(t, d, Operation{Op: "delete", ID: "b"})
	s = d.View().Sheets[0]
	if s.StructuralReadOnly || len(s.Boundaries)+len(s.Summaries) != 0 || d.ids[sumTopic] {
		t.Fatalf("empty range left orphaned objects: %+v", s)
	}
}

func TestUnknownNativeObjectFieldsPreservedAndProtected(t *testing.T) {
	input := strings.Replace(nativeTestTree, `"id":"s","rootTopic"`, `"id":"s","relationships":[{"id":"rel","class":"relationship","title":"native","end1Id":"a","end2Id":"b","future":{"topicId":"r2","big":900719925474099312345},"style":{"properties":{"svg:stroke":"#abcdef"}}}],"rootTopic"`, 1)
	d := nativeTestLoad(t, fixture(t, input, nil))
	s := d.View().Sheets
	if !s[0].StructuralReadOnly || !s[1].StructuralReadOnly || len(s[0].Relationships) != 1 || s[0].Relationships[0].Style == nil {
		t.Fatal("opaque fields not projected/protected")
	}
	obj(s[0].Relationships[0].Style["properties"])["svg:stroke"] = "changed outside document"
	nativeTestApply(t, d, Operation{Op: "relationship-update", ID: "rel", Content: map[string]any{"title": "new"}})
	b := nativeTestArchive(t, d)
	d = nativeTestLoad(t, b)
	x := readZip(t, b)["content.json"]
	if !bytes.Contains(x, []byte("900719925474099312345")) || !bytes.Contains(x, []byte("#abcdef")) || !bytes.Contains(x, []byte(`"title":"new"`)) {
		t.Fatal(string(x))
	}
	_, e := d.Apply([]Operation{{Op: "relationship-delete", ID: "rel"}})
	code(t, e, "STRUCTURE_READ_ONLY")
	_, e = d.Apply([]Operation{{Op: "sheet-delete", ID: "s2"}})
	code(t, e, "STRUCTURE_READ_ONLY")
	dup := strings.Replace(input, `"id":"rel"`, `"id":"a"`, 1)
	_, e = Load(fixture(t, dup, nil))
	code(t, e, "INVALID_CONTENT")

	// View arrays must be present, even when empty, and image is explicitly null.
	v, e := json.Marshal(nativeTestLoad(t, fixture(t, nativeTestTree, nil)).View())
	if e != nil {
		t.Fatal(e)
	}
	for _, want := range []string{`"relationships":[]`, `"boundaries":[]`, `"summaries":[]`, `"note":""`, `"href":""`, `"labels":[]`, `"image":null`} {
		if !bytes.Contains(v, []byte(want)) {
			t.Fatalf("missing %s in %s", want, v)
		}
	}
}

func TestReadNativeObjectsAndProtectOpaqueObjectEndpoints(t *testing.T) {
	// Model an imported workbook rather than deriving the archive from our writer.
	input := `[{"id":"s","relationships":[{"id":"link","class":"relationship","end1Id":"a","end2Id":"b","controlPoints":{"0":{"x":4,"y":2}}}],"rootTopic":{"id":"root","boundaries":[{"id":"bound","range":"(0,1)","title":"original"}],"summaries":[{"id":"sum","class":"summary","range":"(0,1)","topicId":"st"}],"children":{"attached":[{"id":"a"},{"id":"b"}],"summary":[{"id":"st","class":"topic","title":"native summary","children":{"attached":[{"id":"hidden"}]}}]}}},{"id":"s2","rootTopic":{"id":"r2"}}]`
	d := nativeTestLoad(t, fixture(t, input, nil))
	s := d.View().Sheets[0]
	if s.StructuralReadOnly || s.Relationships[0].Title != "" || s.Boundaries[0].Title != "original" || s.Summaries[0].Title != "native summary" {
		t.Fatalf("native read: %+v", s)
	}
	nativeTestApply(t, d, Operation{Op: "relationship-add", ID: "partial", Parent: "s", Content: map[string]any{"from": "root", "to": "a", "title": ""}})
	nativeTestApply(t, d, Operation{Op: "boundary-delete", ID: "bound"}, Operation{Op: "summary-delete", ID: "sum"})
	if d.ids["hidden"] {
		t.Fatal("deleting summary left attached hidden topic behind")
	}
	_, e := d.Apply([]Operation{{Op: "copy", ID: "a", Parent: "r2"}})
	code(t, e, "INVALID_REFERENCE")

	// Boundaries can be endpoints in files from outside this editor. Retain and
	// protect both owning sheets even when the target object is indexed later.
	opaque := `[{"id":"s1","relationships":[{"id":"rel","class":"relationship","end1Id":"r1","end2Id":"later"}],"rootTopic":{"id":"r1"}},{"id":"s2","rootTopic":{"id":"r2","boundaries":[{"id":"later","range":"(0,0)"}],"children":{"attached":[{"id":"a"}]}}}]`
	d = nativeTestLoad(t, fixture(t, opaque, nil))
	if v := d.View().Sheets; !v[0].StructuralReadOnly || !v[1].StructuralReadOnly || len(v[0].Relationships) != 0 || len(v[1].Boundaries) != 1 {
		t.Fatalf("opaque ref protection: %+v", v)
	}
	_, e = d.Apply([]Operation{{Op: "boundary-delete", ID: "later"}})
	code(t, e, "STRUCTURE_READ_ONLY")
}

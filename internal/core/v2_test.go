package core

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func mustApply(t *testing.T, d *Document, ops ...Operation) []Change {
	t.Helper()
	changes, err := d.Apply(ops)
	if err != nil {
		t.Fatal(err)
	}
	return changes
}
func mustRoundtrip(t *testing.T, d *Document) *Document {
	t.Helper()
	data, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}
func supportedStyles() map[string]any {
	return map[string]any{
		"fontFamily": "微软雅黑", "fontSize": 24.5, "bold": true, "italic": true, "underline": true,
		"textColor": "#123456", "fillColor": "#abcdef", "borderColor": "#112233", "lineColor": "#445566",
		"borderWidth": 2.5, "lineWidth": 3.0, "shape": "diamond", "align": "right", "width": 220.0,
		"lineStyle": "dashed", "lineShape": "elbow",
	}
}
func TestFormatProjectionNativeAndPreservation(t *testing.T) {
	input := strings.Replace(basicContent, `"id":"a"`, `"id":"a","style":{"id":"old-style","futureMeta":{"keep":true},"properties":{"future:large":900719925474099312345,"future:object":{"style":{"id":"opaque"}},"fo:font-family":"old"}},"image":{"src":"resources/picture.png"}`, 1)
	raw := fixture(t, input, map[string]string{"resources/picture.png": "binary image", "metadata.json": `{"dataStructureVersion":"2","activeSheetId":"sheet","future":900719925474099312345}`, "manifest.json": "opaque manifest"})
	d, err := Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	style := supportedStyles()
	mustApply(t, d, Operation{Op: "format", ID: "a", Style: style})
	if !reflect.DeepEqual(d.index["a"].node["style"].(map[string]any)["id"], "old-style") {
		t.Fatal("style id overwritten")
	}
	x := mustRoundtrip(t, d)
	if !reflect.DeepEqual(x.View().Sheets[0].Root.Children[0].Style, style) {
		t.Fatalf("projection: %#v", x.View().Sheets[0].Root.Children[0].Style)
	}
	props := obj(obj(x.index["a"].node["style"])["properties"])
	if props["fo:font-size"] != "24.5pt" || props["line-pattern"] != "dash" || props["shape-class"] != shapeClasses["diamond"] {
		t.Fatal("non-native format")
	}
	if props["future:large"] != json.Number("900719925474099312345") || obj(obj(x.index["a"].node["style"])["futureMeta"])["keep"] != true {
		t.Fatal("unknown fields lost")
	}
	after, _ := d.Bytes()
	beforeEntries, afterEntries := readZip(t, raw), readZip(t, after)
	for name, data := range beforeEntries {
		if name != "content.json" && !bytes.Equal(data, afterEntries[name]) {
			t.Fatalf("archive entry modified: %s", name)
		}
	}
	if !bytes.Equal(d.raw, raw) || d.Hash() != hash(raw) {
		t.Fatal("snapshot fingerprint mutated")
	}
	// Null removes one override; reset removes only supported overrides and width.
	mustApply(t, d, Operation{Op: "format", ID: "a", Style: map[string]any{"fontSize": nil, "width": nil}})
	projected := d.View().Sheets[0].Root.Children[0].Style
	if _, ok := projected["fontSize"]; ok {
		t.Fatal("null retained fontSize")
	}
	if _, ok := d.index["a"].node["customWidth"]; ok {
		t.Fatal("null retained width")
	}
	if projected["bold"] != true {
		t.Fatal("null cleared unrelated override")
	}
	mustApply(t, d, Operation{Op: "format", ID: "a", Reset: true, Style: map[string]any{"bold": false}})
	if got := d.View().Sheets[0].Root.Children[0].Style; !reflect.DeepEqual(got, map[string]any{"bold": false}) {
		t.Fatalf("reset projection: %#v", got)
	}
	props = obj(obj(d.index["a"].node["style"])["properties"])
	if props["future:large"] != json.Number("900719925474099312345") || obj(obj(props["future:object"])["style"])["id"] != "opaque" {
		t.Fatal("reset lost opaque properties")
	}
	if len(mustRoundtrip(t, d).View().Sheets[0].Root.Style) != 0 {
		t.Fatal("missing style must project empty object")
	}
}

func TestStrictStylesAndAtomicFailure(t *testing.T) {
	d, err := Load(fixture(t, basicContent, nil))
	if err != nil {
		t.Fatal(err)
	}
	invalid := []map[string]any{
		{"unknown": true}, {"unknown": nil}, {"fontFamily": strings.Repeat("中", 201)}, {"fontFamily": 17}, {"fontFamily": string([]byte{255})},
		{"fontSize": "20"}, {"fontSize": 7.99}, {"fontSize": 72.01}, {"fontSize": math.NaN()}, {"fontSize": math.Inf(1)},
		{"bold": "true"}, {"italic": 1}, {"underline": nil, "align": "justify"},
		{"fillColor": "#fff"}, {"textColor": "red"}, {"borderColor": "#00000g"}, {"lineColor": 123},
		{"borderWidth": -1}, {"lineWidth": 12.01}, {"width": 59.99}, {"width": 600.01},
		{"shape": "circle"}, {"lineStyle": "dot"}, {"lineShape": "bezier"},
	}
	for _, style := range invalid {
		before, _ := d.ContentJSON()
		_, err := d.Apply([]Operation{{Op: "update", ID: "a", Title: ptr("must rollback")}, {Op: "format", ID: "b", Style: style}})
		code(t, err, "INVALID_STYLE")
		after, _ := d.ContentJSON()
		if !bytes.Equal(before, after) {
			t.Fatalf("invalid style published: %#v", style)
		}
	}
	// Inclusive limits and explicit false values survive native roundtrip.
	mustApply(t, d, Operation{Op: "format", ID: "a", Style: map[string]any{"fontSize": 8, "borderWidth": 0, "lineWidth": 12, "width": 60, "bold": false, "italic": false, "underline": false, "shape": "rect", "lineShape": "straight", "lineStyle": "solid"}})
	x := mustRoundtrip(t, d)
	if x.View().Sheets[0].Root.Children[0].Style["bold"] != false {
		t.Fatal("false override missing")
	}
	mustApply(t, d, Operation{Op: "format", ID: "b", Style: map[string]any{"fontSize": 72, "width": 600, "fontFamily": strings.Repeat("中", 200), "shape": "ellipse", "lineShape": "curve"}})
	mustRoundtrip(t, d)
}

func TestOperationFieldWhitelistInCore(t *testing.T) {
	d, err := Load(fixture(t, basicContent, nil))
	if err != nil {
		t.Fatal(err)
	}
	invalid := []Operation{
		{Op: "update", ID: "a", Title: ptr("x"), Style: map[string]any{}},
		{Op: "add", Parent: "root", Title: ptr("x"), Theme: "blue"},
		{Op: "delete", ID: "a", Reset: true}, {Op: "move", ID: "a", Parent: "b", Structure: "map"},
		{Op: "format", ID: "a", Title: ptr("x"), Reset: true}, {Op: "copy", ID: "a", Parent: "b", Title: ptr("x")},
		{Op: "sheet-add", Parent: "root"}, {Op: "sheet-update", ID: "sheet", Title: ptr("x"), Reset: true},
		{Op: "sheet-delete", ID: "sheet", Style: map[string]any{}}, {Op: "sheet-copy", ID: "sheet", Theme: "blue"},
		{Op: "sheet-move", ID: "sheet"}, {Op: "structure", ID: "sheet", Structure: "map", Theme: "blue"},
		{Op: "theme", ID: "sheet", Theme: "blue", Structure: "map"}, {Op: "format", ID: "a"},
	}
	for _, op := range invalid {
		_, err := d.Apply([]Operation{op})
		code(t, err, "INVALID_OPERATION")
	}
	badJSON := []string{
		`{"op":"update","id":"a","title":"x","reset":false}`,
		`{"op":"update","id":"a","title":"x","parent":""}`,
		`{"op":"delete","id":"a","extra":null}`,
		`{"op":"format","id":"a","style":null}`,
		`{"op":"format","id":"a","style":{},"reset":1}`,
		`{"op":"add","parent":"root","title":null}`,
		`{"op":"move","id":"a","parent":"b","index":0.5}`,
		`{"op":"update","id":"a","title":"x","title":"y"}`,
		`{"op":"sheet-add","id":null}`,
	}
	for _, raw := range badJSON {
		var op Operation
		code(t, json.Unmarshal([]byte(raw), &op), "INVALID_OPERATION")
	}
	// Empty apply remains a no-op (including the original package bytes).
	before, _ := d.Bytes()
	changes, err := d.Apply(nil)
	if err != nil || len(changes) != 0 || d.modified {
		t.Fatal("empty apply incompatible")
	}
	after, _ := d.Bytes()
	if !bytes.Equal(before, after) {
		t.Fatal("empty apply modified archive")
	}
	var op Operation
	if err := json.Unmarshal([]byte(`{"op":"format","id":"a","style":{"fontSize":20,"bold":false}}`), &op); err != nil {
		t.Fatal(err)
	}
	mustApply(t, d, op)
}

func collectNativeIDs(value any, out map[string]bool, t *testing.T) {
	t.Helper()
	switch x := value.(type) {
	case map[string]any:
		for key, value := range x {
			if key == "properties" {
				continue
			}
			if key == "id" || key == "styleId" {
				id := stringOf(value)
				if !validID(id) || out[id] {
					t.Fatalf("duplicate/invalid native id %q", id)
				}
				out[id] = true
			} else {
				collectNativeIDs(value, out, t)
			}
		}
	case []any:
		for _, value := range x {
			collectNativeIDs(value, out, t)
		}
	}
}
func TestCopyBranchSheetIDsAndResources(t *testing.T) {
	input := strings.Replace(basicContent, `"id":"a"`, `"id":"a","style":{"id":"a-style","properties":{"fo:color":"#abcdef","future":{"style":{"id":"opaque"}}}},"image":{"src":"resources/image.png"},"children":{"attached":[{"id":"aa","title":"子","style":{"styleId":"aa-style","properties":{"future:property":"keep"}}}]}`, 1)
	raw := fixture(t, input, map[string]string{"resources/image.png": "unchanged resource"})
	d, err := Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	mustApply(t, d, Operation{Op: "theme", ID: "sheet", Theme: "pastel"})
	sourceBefore, _ := json.Marshal(d.index["a"].node)
	copied := mustApply(t, d, Operation{Op: "copy", ID: "a", Parent: "b"})[0].ID
	if copied == "a" || copied == "" {
		t.Fatal("copy root ID")
	}
	sourceAfter, _ := json.Marshal(d.index["a"].node)
	if !bytes.Equal(sourceBefore, sourceAfter) {
		t.Fatal("copy changed source subtree")
	}
	branch := d.index[copied].node
	if obj(branch["style"])["id"] == "a-style" || childList(branch)[0].(map[string]any)["id"] == "aa" {
		t.Fatal("copy retained IDs")
	}
	if obj(obj(obj(branch["style"])["properties"])["future"])["style"].(map[string]any)["id"] != "opaque" {
		t.Fatal("unknown property rewritten")
	}
	if obj(branch["image"])["src"] != "resources/image.png" {
		t.Fatal("resource link changed")
	}
	sheetBefore, _ := json.Marshal(d.sheets[0])
	newSheet := mustApply(t, d, Operation{Op: "sheet-copy", ID: "sheet", Title: ptr("复制画布")})[0].ID
	sheetAfter, _ := json.Marshal(d.sheets[0])
	if !bytes.Equal(sheetBefore, sheetAfter) {
		t.Fatal("sheet copy changed source")
	}
	if newSheet == "sheet" || d.View().Sheets[1].Title != "复制画布" {
		t.Fatal("sheet copy result")
	}
	collectNativeIDs(d.sheets, map[string]bool{}, t)
	x := mustRoundtrip(t, d)
	if x.View().Sheets[1].Theme != "pastel" {
		t.Fatal("copied theme not readable")
	}
	data, _ := d.Bytes()
	if !bytes.Equal(readZip(t, raw)["resources/image.png"], readZip(t, data)["resources/image.png"]) {
		t.Fatal("copied resource bytes lost")
	}
	// Disk source remains unchanged during save-as, not just in-memory source.
	dir := t.TempDir()
	src := filepath.Join(dir, "source.xmind")
	dst := filepath.Join(dir, "copy.xmind")
	if err := os.WriteFile(src, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := d.BindSource(src, hash(raw)); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Save(dst, SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	original, _ := os.ReadFile(src)
	if !bytes.Equal(original, raw) {
		t.Fatal("save-as altered source file")
	}
	saved, err := Open(dst)
	if err != nil || len(saved.View().Sheets) != 2 {
		t.Fatalf("saved copy: %v", err)
	}
}

func TestSheetCRUDLimitsAndMetadata(t *testing.T) {
	d := New("root")
	originalID := d.View().Sheets[0].ID
	changes := mustApply(t, d, Operation{Op: "sheet-add", ID: "second", Title: ptr("第二张"), Structure: "left"}, Operation{Op: "sheet-add", ID: "third"})
	if changes[0].ID != "second" || len(d.View().Sheets) != 3 || d.View().Sheets[2].Structure != "map" {
		t.Fatal("sheet add")
	}
	one := 1
	mustApply(t, d, Operation{Op: "sheet-move", ID: originalID, Index: &one}, Operation{Op: "sheet-update", ID: "third", Title: ptr("第三张")})
	if d.View().Sheets[1].ID != originalID {
		t.Fatal("sheet move post-removal index")
	}
	bad := 3
	_, err := d.Apply([]Operation{{Op: "sheet-move", ID: originalID, Index: &bad}})
	code(t, err, "INVALID_INDEX")
	_, err = d.Apply([]Operation{{Op: "sheet-add", ID: d.View().Sheets[0].Root.ID}})
	code(t, err, "DUPLICATE_ID")
	mustApply(t, d, Operation{Op: "sheet-delete", ID: originalID})
	data, err := d.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	var metadata map[string]any
	if err := json.Unmarshal(readZip(t, data)["metadata.json"], &metadata); err != nil {
		t.Fatal(err)
	}
	if metadata["activeSheetId"] != "second" {
		t.Fatal("deleted active sheet reference not repaired")
	}
	mustApply(t, d, Operation{Op: "sheet-delete", ID: "third"})
	_, err = d.Apply([]Operation{{Op: "sheet-delete", ID: "second"}})
	code(t, err, "LAST_SHEET_PROTECTED")
	ops := make([]Operation, 127)
	for i := range ops {
		ops[i] = Operation{Op: "sheet-add"}
	}
	mustApply(t, d, ops...)
	if len(d.View().Sheets) != 128 {
		t.Fatal("128 sheet boundary")
	}
	before, _ := d.ContentJSON()
	_, err = d.Apply([]Operation{{Op: "sheet-add"}})
	code(t, err, "LIMIT_EXCEEDED")
	_, err = d.Apply([]Operation{{Op: "sheet-copy", ID: "second"}})
	code(t, err, "LIMIT_EXCEEDED")
	after, _ := d.ContentJSON()
	if !bytes.Equal(before, after) {
		t.Fatal("limit partially published")
	}
	mustRoundtrip(t, d)
}

func TestStructureAndThemeReadbackReset(t *testing.T) {
	d := New("root")
	sheet := d.View().Sheets[0]
	if sheet.Structure != "map" || sheet.Theme != "blue" {
		t.Fatal("new defaults")
	}
	root := sheet.Root.ID
	mustApply(t, d, Operation{Op: "add", ID: "child", Parent: root, Title: ptr("child")})
	mustApply(t, d, Operation{Op: "format", ID: root, Style: map[string]any{"fillColor": "#ff0000", "width": 200}}, Operation{Op: "format", ID: "child", Style: map[string]any{"bold": false}})
	for _, structure := range []string{"right", "left", "org", "map"} {
		mustApply(t, d, Operation{Op: "structure", ID: sheet.ID, Structure: structure})
		x := mustRoundtrip(t, d)
		if x.View().Sheets[0].Structure != structure || x.View().Sheets[0].StructuralReadOnly {
			t.Fatalf("layout became read-only: %s", structure)
		}
		if obj(obj(x.sheets[0])["rootTopic"])["structureClass"] != structureClasses[structure] {
			t.Fatal("non-native layout")
		}
	}
	theme := obj(obj(d.sheets[0])["theme"])
	theme["future"] = map[string]any{"number": json.Number("900719925474099312345")}
	obj(obj(obj(theme["topicStyles"])["mainTopic"])["properties"])["future:property"] = "keep"
	for _, name := range []string{"blue", "green", "mono", "pastel"} {
		mustApply(t, d, Operation{Op: "theme", ID: sheet.ID, Theme: name})
		x := mustRoundtrip(t, d)
		if x.View().Sheets[0].Theme != name || x.View().Sheets[0].Root.Style["fillColor"] != "#ff0000" {
			t.Fatal("theme/override readback")
		}
		styles := obj(obj(obj(x.sheets[0])["theme"])["topicStyles"])
		if len(styles) < 3 || obj(obj(styles["centralTopic"])["properties"])["svg:fill"] != palettes[name].root {
			t.Fatal("not a real native theme")
		}
		if obj(obj(styles["mainTopic"])["properties"])["future:property"] != "keep" {
			t.Fatal("unknown theme property lost")
		}
	}
	mustApply(t, d, Operation{Op: "theme", ID: sheet.ID, Theme: "green", Reset: true})
	x := mustRoundtrip(t, d)
	if len(x.View().Sheets[0].Root.Style) != 0 || len(x.View().Sheets[0].Root.Children[0].Style) != 0 {
		t.Fatal("theme reset failed")
	}
	if obj(obj(obj(x.sheets[0])["theme"])["future"])["number"] != json.Number("900719925474099312345") {
		t.Fatal("theme future data lost")
	}
}

func TestUnsupportedReferencesAndLayoutsStillProtected(t *testing.T) {
	fixtures := []string{
		strings.Replace(basicContent, `"id":"root"`, `"id":"root","structureClass":"future.layout"`, 1),
		strings.Replace(basicContent, `"id":"a"`, `"id":"a","futureTarget":{"customReference":"b"}`, 1),
		strings.Replace(basicContent, `"id":"sheet"`, `"id":"sheet","relationships":[{"id":"rel","end1Id":"a","end2Id":"b"}]`, 1),
	}
	for _, input := range fixtures {
		d, err := Load(fixture(t, input, nil))
		if err != nil {
			t.Fatal(err)
		}
		for _, op := range []Operation{{Op: "copy", ID: "a", Parent: "b"}, {Op: "sheet-copy", ID: "sheet"}, {Op: "structure", ID: "sheet", Structure: "map"}} {
			_, err := d.Apply([]Operation{op})
			code(t, err, "STRUCTURE_READ_ONLY")
		}
		mustApply(t, d, Operation{Op: "update", ID: "a", Title: ptr("safe")}, Operation{Op: "format", ID: "a", Style: map[string]any{"bold": true}})
		x := mustRoundtrip(t, d)
		if !x.View().Sheets[0].StructuralReadOnly {
			t.Fatal("restriction lost")
		}
	}
	cross := `[{"id":"s1","rootTopic":{"id":"r1","href":"xmind:#s2"}},{"id":"s2","rootTopic":{"id":"r2"}}]`
	d, err := Load(fixture(t, cross, nil))
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.Apply([]Operation{{Op: "sheet-delete", ID: "s2"}})
	code(t, err, "STRUCTURE_READ_ONLY")
	cross = `[{"id":"s1","relationships":[{"end1Id":"r1","end2Id":"r2"}],"rootTopic":{"id":"r1"}},{"id":"s2","rootTopic":{"id":"r2"}}]`
	d, err = Load(fixture(t, cross, nil))
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.Apply([]Operation{{Op: "sheet-delete", ID: "s2"}})
	code(t, err, "STRUCTURE_READ_ONLY")
}

func TestResetPreservesUnsupportedNativeStyleValues(t *testing.T) {
	input := strings.Replace(basicContent, `"id":"a"`, `"id":"a","customWidth":750,"style":{"id":"style-a","properties":{"shape-class":"future.shape","line-class":"future.line","fo:font-size":"90pt","fo:text-decoration":"underline line-through","fo:color":"#123456","future:property":"keep"}}`, 1)
	d, err := Load(fixture(t, input, nil))
	if err != nil {
		t.Fatal(err)
	}
	mustApply(t, d, Operation{Op: "format", ID: "a", Reset: true})
	props := obj(obj(d.index["a"].node["style"])["properties"])
	if props["shape-class"] != "future.shape" || props["line-class"] != "future.line" || props["fo:font-size"] != "90pt" || props["fo:text-decoration"] != "line-through" || props["future:property"] != "keep" {
		t.Fatal("reset removed unsupported native values")
	}
	if _, exists := props["fo:color"]; exists {
		t.Fatal("known override was not reset")
	}
	if d.index["a"].node["customWidth"] != json.Number("750") {
		t.Fatal("unsupported original width removed")
	}
	mustApply(t, d, Operation{Op: "format", ID: "a", Style: map[string]any{"underline": true}})
	props = obj(obj(d.index["a"].node["style"])["properties"])
	if props["fo:text-decoration"] != "line-through underline" {
		t.Fatal("underline removed strike-through")
	}
	mustApply(t, d, Operation{Op: "format", ID: "a", Style: map[string]any{"underline": nil, "fontSize": nil, "shape": nil, "width": nil}})
	props = obj(obj(d.index["a"].node["style"])["properties"])
	if props["fo:text-decoration"] != "line-through" {
		t.Fatal("null removed strike-through")
	}
	if _, exists := props["shape-class"]; exists {
		t.Fatal("explicit null did not clear selected override")
	}
	mustRoundtrip(t, d)
}

func TestCopyTopicAndDepthLimitsRollback(t *testing.T) {
	for _, mode := range []string{"topics", "depth"} {
		t.Run(mode, func(t *testing.T) {
			root := map[string]any{"id": "root", "title": "root"}
			if mode == "topics" {
				children := make([]any, 10000)
				for i := range children {
					children[i] = map[string]any{"id": "n" + strconv.Itoa(i), "title": "node"}
				}
				setChildren(root, children)
			} else {
				current := root
				for i := 0; i < MaxDepth; i++ {
					child := map[string]any{"id": "n" + strconv.Itoa(i), "title": "node"}
					setChildren(current, []any{child})
					current = child
				}
			}
			body, err := json.Marshal([]any{map[string]any{"id": "sheet", "rootTopic": root}})
			if err != nil {
				t.Fatal(err)
			}
			d, err := Load(fixture(t, string(body), nil))
			if err != nil {
				t.Fatal(err)
			}
			before, _ := d.ContentJSON()
			operation := Operation{Op: "copy", ID: "root", Parent: "n0"}
			if mode == "depth" {
				operation = Operation{Op: "copy", ID: "n0", Parent: "n127"}
			}
			_, err = d.Apply([]Operation{{Op: "update", ID: "root", Title: ptr("must rollback")}, operation})
			code(t, err, "LIMIT_EXCEEDED")
			after, _ := d.ContentJSON()
			if !bytes.Equal(before, after) {
				t.Fatal("over-limit copy partially published")
			}
		})
	}
}

func TestBindSourceRetainsSnapshotResourcesAndUnsavedEdits(t *testing.T) {
	raw := fixture(t, basicContent, map[string]string{"resources/only-snapshot.bin": "snapshot-only resource"})
	snapshot, err := Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	mustApply(t, snapshot, Operation{Op: "format", ID: "a", Style: map[string]any{"bold": true}}, Operation{Op: "update", ID: "a", Title: ptr("unsaved snapshot")})
	before, _ := snapshot.Bytes()
	foreign := New("different disk document")
	path := filepath.Join(t.TempDir(), "disk.xmind")
	saved, err := foreign.Save(path, SaveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := snapshot.BindSource(path, saved.Hash); err != nil {
		t.Fatal(err)
	}
	after, _ := snapshot.Bytes()
	if !bytes.Equal(before, after) || snapshot.Hash() != hash(raw) || snapshot.View().Sheets[0].Root.Children[0].Title != "unsaved snapshot" {
		t.Fatal("bind replaced snapshot state")
	}
	result, err := snapshot.Save(path, SaveOptions{InPlace: true, ExpectedHash: saved.Hash})
	if err != nil {
		t.Fatal(err)
	}
	opened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := opened.Bytes()
	if string(readZip(t, data)["resources/only-snapshot.bin"]) != "snapshot-only resource" {
		t.Fatal("bind/save dropped snapshot resource")
	}
	if result.Hash != hash(before) || opened.View().Sheets[0].Root.Children[0].Style["bold"] != true {
		t.Fatal("saved snapshot differs")
	}
}

func TestCopyAcrossSafeSheetsAndInvalidIndexRollback(t *testing.T) {
	d, err := Load(fixture(t, basicContent, nil))
	if err != nil {
		t.Fatal(err)
	}
	newSheet := mustApply(t, d, Operation{Op: "sheet-add", ID: "new-sheet"})[0].ID
	sheet, _, err := d.sheetByID(newSheet)
	if err != nil {
		t.Fatal(err)
	}
	parent := stringOf(obj(sheet["rootTopic"])["id"])
	before, _ := d.ContentJSON()
	negative := -1
	_, err = d.Apply([]Operation{{Op: "copy", ID: "a", Parent: parent, Index: &negative}})
	code(t, err, "INVALID_INDEX")
	after, _ := d.ContentJSON()
	if !bytes.Equal(before, after) {
		t.Fatal("invalid indexed copy changed source")
	}
	copied := mustApply(t, d, Operation{Op: "copy", ID: "a", Parent: parent})[0].ID
	if stringOf(d.index[copied].sheet["id"]) != newSheet || stringOf(d.index["a"].sheet["id"]) != "sheet" {
		t.Fatal("cross-sheet copy moved source")
	}
	mustRoundtrip(t, d)
}

func TestBindSourceSnapshotFingerprintAndConflict(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "disk.xmind")
	d := New("initial")
	raw, _ := d.Bytes()
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	root := d.View().Sheets[0].Root.ID
	mustApply(t, d, Operation{Op: "update", ID: root, Title: ptr("edited on disk")})
	saved, err := d.Save(path, SaveOptions{Overwrite: true})
	if err != nil {
		t.Fatal(err)
	}
	editedBytes, _ := d.Bytes()
	// Undo is a different snapshot from the saved disk version, with intact resources.
	undo, err := Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	snapshotHash := undo.Hash()
	snapshotArchive := undo.archive
	if snapshotHash == saved.Hash {
		t.Fatal("test did not produce differing disk/snapshot hashes")
	}
	if err := undo.BindSource(path, saved.Hash); err != nil {
		t.Fatal(err)
	}
	if undo.Hash() != snapshotHash || undo.archive != snapshotArchive || !bytes.Equal(undo.raw, raw) || undo.View().Sheets[0].Root.Title != "initial" {
		t.Fatal("binding replaced undo snapshot")
	}
	if err := undo.ValidateSave(path, SaveOptions{InPlace: true, ExpectedHash: saved.Hash}); err != nil {
		t.Fatal(err)
	}
	code(t, undo.ValidateSave(path, SaveOptions{InPlace: true, ExpectedHash: snapshotHash}), "HASH_CONFLICT")
	// Failed binding must not clear or replace the valid binding.
	oldPath, oldHash := undo.sourcePath, undo.sourceHash
	code(t, undo.BindSource(path, strings.Repeat("f", 64)), "HASH_CONFLICT")
	if undo.sourcePath != oldPath || undo.sourceHash != oldHash {
		t.Fatal("failed bind altered binding")
	}
	code(t, undo.BindSource(dir, saved.Hash), "SOURCE_CHANGED")
	if undo.sourcePath != oldPath || undo.sourceHash != oldHash {
		t.Fatal("unsafe bind altered binding")
	}
	result, err := undo.Save(path, SaveOptions{InPlace: true, ExpectedHash: saved.Hash})
	if err != nil {
		t.Fatal(err)
	}
	disk, _ := os.ReadFile(path)
	backup, _ := os.ReadFile(result.Backup)
	if !bytes.Equal(disk, raw) || !bytes.Equal(backup, editedBytes) {
		t.Fatal("bound save/backup mismatch")
	}
	if err := undo.BindSource(path, result.Hash); err != nil {
		t.Fatal(err)
	}
	mustApply(t, undo, Operation{Op: "update", ID: root, Title: ptr("new edit")})
	exported, _ := undo.Bytes()
	if err := undo.BindSource(path, result.Hash); err != nil {
		t.Fatal(err)
	}
	afterBind, _ := undo.Bytes()
	if !bytes.Equal(exported, afterBind) {
		t.Fatal("binding dropped unsaved changes")
	}
	if err := os.WriteFile(path, editedBytes, 0600); err != nil {
		t.Fatal(err)
	}
	_, err = undo.Save(filepath.Join(dir, "conflicted.xmind"), SaveOptions{})
	code(t, err, "HASH_CONFLICT")
	if _, err := os.Stat(filepath.Join(dir, "conflicted.xmind")); !os.IsNotExist(err) {
		t.Fatal("source conflict created output")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	_, err = undo.Save(filepath.Join(dir, "missing.xmind"), SaveOptions{})
	code(t, err, "SOURCE_CHANGED")
}

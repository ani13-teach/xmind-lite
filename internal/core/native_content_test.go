package core

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
	"testing"
)

func nativeTestRasterData(t *testing.T, mime string) []byte {
	t.Helper()
	im := image.NewPaletted(image.Rect(0, 0, 3, 2), color.Palette{color.White, color.Black})
	im.SetColorIndex(1, 1, 1)
	var b bytes.Buffer
	var err error
	switch mime {
	case "image/png":
		err = png.Encode(&b, im)
	case "image/jpeg":
		err = jpeg.Encode(&b, im, nil)
	case "image/gif":
		err = gif.EncodeAll(&b, &gif.GIF{Image: []*image.Paletted{im, im}, Delay: []int{1, 2}})
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func nativeTestImageContent(data []byte, mime string) map[string]any {
	return map[string]any{"data": "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), "width": 40, "height": 20.5}
}

func nativeTestApply(t *testing.T, d *Document, ops ...Operation) []Change {
	t.Helper()
	c, e := d.Apply(ops)
	if e != nil {
		t.Fatal(e)
	}
	return c
}

func nativeTestArchive(t *testing.T, d *Document) []byte {
	t.Helper()
	b, e := d.Bytes()
	if e != nil {
		t.Fatal(e)
	}
	return b
}

func nativeTestLoad(t *testing.T, data []byte) *Document {
	t.Helper()
	d, e := Load(data)
	if e != nil {
		t.Fatal(e)
	}
	return d
}

func nativeTestCompressedEntry(t *testing.T, b []byte, name string) []byte {
	t.Helper()
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		t.Fatal(e)
	}
	for _, f := range z.File {
		if f.Name == name {
			r, e := f.OpenRaw()
			if e != nil {
				t.Fatal(e)
			}
			v, e := io.ReadAll(r)
			if e != nil {
				t.Fatal(e)
			}
			return v
		}
	}
	t.Fatalf("missing %s", name)
	return nil
}

func TestNativeContentResourcesAndSnapshots(t *testing.T) {
	pngData := nativeTestRasterData(t, "image/png")
	name := "resources/original.png"
	in := strings.Replace(basicContent, `"id":"a"`, `"id":"a","notes":{"plain":{"content":"before","futurePlain":true},"html":{"content":"<b>stale</b>"},"realHTML":{"content":"stale"},"futureNote":77},"href":"https://example.com/old","labels":["old"],"image":{"src":"xap:resources/original.png","futureImage":[1,2]}`, 1)
	raw := fixture(t, in, map[string]string{name: string(pngData), "resources/other.bin": "keep", "manifest.json": `{"file-entries":{"resources/original.png":{"future":true}},"futureRoot":900719925474099312345}`})
	d := nativeTestLoad(t, raw)
	node := func(d *Document) *NodeView { return d.View().Sheets[0].Root.Children[0] }
	old := node(d)
	if old.Note != "before" || old.Href != "https://example.com/old" || old.Labels[0] != "old" || old.Image == nil || old.Image.Resource != name || old.Image.MIME != "image/png" || old.Image.Width != 3 || old.Image.Height != 2 {
		t.Fatalf("bad native projection: %+v %v", old, old.Image)
	}
	gifData := nativeTestRasterData(t, "image/gif")
	labels := []string{"one", "中文"}
	nativeTestApply(t, d, Operation{Op: "content", ID: "a", Content: map[string]any{"note": "<b>literal</b>\n第二行", "labels": labels, "image": nativeTestImageContent(gifData, "image/gif")}})
	labels[0] = "caller mutation"
	n := node(d)
	if n.Note != "<b>literal</b>\n第二行" || n.Href != old.Href || n.Labels[0] != "one" || n.Image == nil || n.Image.Resource == name || n.Image.MIME != "image/gif" || n.Image.Width != 40 || n.Image.Height != 20.5 {
		t.Fatalf("bad edited projection: %+v %v", n, n.Image)
	}
	resource := n.Image.Resource
	data, mime, e := d.Resource(resource)
	if e != nil || mime != "image/gif" || !bytes.Equal(data, gifData) {
		t.Fatalf("resource: %s %v", mime, e)
	}
	data[0] = 0
	data, _, e = d.Resource(resource)
	if e != nil || !bytes.Equal(data, gifData) {
		t.Fatal("mutable resource leaked")
	}
	edited := nativeTestArchive(t, d)
	entries := readZip(t, edited)
	manifest := entries["manifest.json"]
	if !bytes.Contains(manifest, []byte(resource)) || !bytes.Contains(manifest, []byte("900719925474099312345")) || !bytes.Contains(manifest, []byte(`"future":true`)) {
		t.Fatalf("manifest: %s", manifest)
	}
	for _, field := range []string{"futurePlain", "futureNote", "futureImage"} {
		if !bytes.Contains(entries["content.json"], []byte(field)) {
			t.Fatal(field + " lost")
		}
	}
	if bytes.Contains(entries["content.json"], []byte("stale")) || !bytes.Equal(nativeTestCompressedEntry(t, raw, name), nativeTestCompressedEntry(t, edited, name)) || !bytes.Equal(nativeTestCompressedEntry(t, raw, "resources/other.bin"), nativeTestCompressedEntry(t, edited, "resources/other.bin")) {
		t.Fatal("stale note or changed original compressed resource")
	}
	reopened := nativeTestLoad(t, edited)
	if !bytes.Equal(edited, nativeTestArchive(t, reopened)) || node(reopened).Image.Resource != resource {
		t.Fatal("archive did not round trip")
	}
	nativeTestApply(t, reopened, Operation{Op: "content", ID: "a", Content: map[string]any{"note": "", "href": "", "labels": []any{}, "image": nil}})
	n = node(nativeTestLoad(t, nativeTestArchive(t, reopened)))
	if n.Note != "" || n.Href != "" || len(n.Labels) != 0 || n.Labels == nil || n.Image != nil {
		t.Fatalf("bad clear: %+v", n)
	}
	// A restored pre-edit snapshot can still serve the prior image, not the inserted one.
	restored := nativeTestLoad(t, raw)
	_, _, e = restored.Resource(resource)
	code(t, e, "RESOURCE_NOT_FOUND")
	if _, _, e = restored.Resource(name); e != nil {
		t.Fatal(e)
	}
}

func TestResourceInputAndTransactionRejection(t *testing.T) {
	pngData := nativeTestRasterData(t, "image/png")
	huge := bytes.Clone(pngData)
	binary.BigEndian.PutUint32(huge[16:], 16384)
	binary.BigEndian.PutUint32(huge[29:], crc32.ChecksumIEEE(huge[12:29]))
	area := bytes.Clone(pngData)
	binary.BigEndian.PutUint32(area[16:], 8192)
	binary.BigEndian.PutUint32(area[20:], 8192)
	binary.BigEndian.PutUint32(area[29:], crc32.ChecksumIEEE(area[12:29]))
	raw := fixture(t, basicContent, map[string]string{"resources/fake.png": "<html>", "resources/huge.png": string(huge), "resources/area.png": string(area), "resources/truncated.png": string(pngData[:33]), "./resources/alias.png": string(pngData), "resources/too-large.png": string(make([]byte, maxImageBytes+1))})
	d := nativeTestLoad(t, raw)
	for _, n := range []string{"resources/fake.png", "resources/huge.png", "resources/area.png", "resources/truncated.png", "resources/too-large.png", "./resources/alias.png", "C:/one.png", "../image.png", "resources/%2e%2e/file.png", "https://example.com/a.png"} {
		_, _, e := d.Resource(n)
		code(t, e, "RESOURCE_NOT_FOUND")
	}
	for _, c := range []map[string]any{
		{"href": "javascript:alert(1)"}, {"href": "data:text/html,hi"}, {"href": "file:///C:/a"}, {"href": "https://"}, {"href": " https://example.com"}, {"href": "https://example.com\\a"}, {"href": nil},
		{"labels": []any{"ok", 1}}, {"labels": nil}, {"note": false}, {"future": true},
		{"image": map[string]any{"data": "data:image/svg+xml;base64,PHN2Zz4=", "width": 1, "height": 1}},
		{"image": map[string]any{"data": "file:///C:/a.png", "width": 1, "height": 1}},
		{"image": map[string]any{"data": "data:image/png;base64,!!", "width": 1, "height": 1}},
		{"image": nativeTestImageContent([]byte("<html>"), "image/png")}, {"image": nativeTestImageContent(pngData, "image/jpeg")}, {"image": nativeTestImageContent(area, "image/png")},
	} {
		_, e := d.Apply([]Operation{{Op: "content", ID: "a", Content: c}})
		if e == nil {
			t.Fatalf("accepted bad content: %v", c)
		}
	}
	if !bytes.Equal(raw, nativeTestArchive(t, d)) {
		t.Fatal("failed batch dirtied original archive")
	}
	jpegData := nativeTestRasterData(t, "image/jpeg")
	op := Operation{Op: "content", ID: "a", Content: map[string]any{"image": nativeTestImageContent(jpegData, "image/jpeg")}}
	_, e := d.Apply([]Operation{op, {Op: "content", ID: "missing", Content: map[string]any{"note": "bad"}}})
	code(t, e, "NODE_NOT_FOUND")
	_, _, e = d.Resource("resources/" + hash(jpegData) + ".jpg")
	code(t, e, "RESOURCE_NOT_FOUND")
	if !bytes.Equal(raw, nativeTestArchive(t, d)) || d.View().Sheets[0].Root.Children[0].Image != nil {
		t.Fatal("failed resource transaction leaked")
	}
	badManifest := nativeTestLoad(t, fixture(t, basicContent, map[string]string{"manifest.json": "opaque manifest"}))
	_, e = badManifest.Apply([]Operation{op})
	code(t, e, "INVALID_MANIFEST")
	if d := badManifest.View().Sheets[0].Root.Children[0]; d.Image != nil {
		t.Fatal("manifest failure did not roll back")
	}
	nativeTestApply(t, d, op)
	n := d.View().Sheets[0].Root.Children[0]
	if n.Image == nil || n.Image.MIME != "image/jpeg" {
		t.Fatal("JPEG not accepted")
	}

	for _, raw := range []string{
		`{"op":"content","id":"a","content":null}`, `{"op":"content","id":"a"}`, `{"op":"content","id":"a","content":{"note":"x","note":"y"}}`,
		`{"op":"content","id":"a","content":{},"reset":false}`, `{"op":"content","id":"a","content":{},"parent":""}`, `{"op":"summary-delete","id":"a","content":{}}`,
		`{"op":"boundary-add","id":"b","parent":"a","content":{"start":0.0,"end":1,"title":""}}`, `{"op":"summary-add","id":"b","parent":"a","content":{"start":0,"end":1}}`,
		`{"op":"relationship-add","id":"r","parent":"sheet","content":{"from":1,"to":"b","title":""}}`,
	} {
		var op Operation
		if e := json.Unmarshal([]byte(raw), &op); e == nil {
			t.Fatal("accepted " + raw)
		}
	}
	var opJSON Operation
	if e := json.Unmarshal([]byte(`{"op":"content","id":"a","content":{"image":null}}`), &opJSON); e != nil {
		t.Fatal(e)
	}
	nativeTestApply(t, d, opJSON)
	if d.View().Sheets[0].Root.Children[0].Image != nil {
		t.Fatal("nested null not preserved")
	}
	wire, e := json.Marshal(Operation{Op: "content", ID: "a", Content: map[string]any{}})
	if e != nil || !bytes.Contains(wire, []byte("\"content\":{}")) {
		t.Fatalf("empty content disappeared: %s (%v)", wire, e)
	}
	if e = json.Unmarshal(wire, &opJSON); e != nil {
		t.Fatal(e)
	}
	nativeTestApply(t, d, opJSON)

}

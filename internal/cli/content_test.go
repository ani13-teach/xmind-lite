package cli

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"xmindlite/internal/core"
)

func TestContentCLIApplyRoundTripAndDiscovery(t *testing.T) {
	source, root, hash := makeDocument(t)
	original := readFile(t, source)
	doc, err := core.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	sid := doc.View().Sheets[0].ID
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes.Bytes())
	patch := fmt.Sprintf(
		`[{"op":"add","id":"a","parent":%q,"title":"机械"},{"op":"add","id":"b","parent":%q,"title":"电气"},{"op":"content","id":"a","content":{"note":"开发备注","href":"https://example.com/spec","labels":["研发","评审"],"image":{"data":%q,"width":40,"height":40}}},{"op":"relationship-add","id":"rel-cli","parent":%q,"content":{"from":"a","to":"b","title":"联调"}},{"op":"boundary-add","id":"boundary-cli","parent":%q,"content":{"start":0,"end":1,"title":"研发范围"}},{"op":"summary-add","id":"summary-cli","parent":%q,"content":{"start":0,"end":1,"title":"方案汇总"}}]`,
		root, root, uri, sid, root, root)
	target := filepath.Join(filepath.Dir(source), "content-cli.xmind")
	for _, dry := range []bool{true, false} {
		args := []string{"apply", source, "--output", target, "--expected-hash", hash}
		if dry {
			args = append(args, "--dry-run")
		}
		code, _, _, stderr := invoke(t, args, patch)
		if code != 0 {
			t.Fatalf("apply failed %d: %s", code, stderr)
		}
		if dry {
			expectNoFile(t, target)
		}
	}
	if !bytes.Equal(original, readFile(t, source)) {
		t.Fatal("source changed")
	}
	result, err := core.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	v := result.View().Sheets[0]
	n := v.Root.Children[0]
	if n.Note != "开发备注" || n.Href != "https://example.com/spec" || len(n.Labels) != 2 || n.Image == nil {
		t.Fatalf("node content missing %#v", n)
	}
	if len(v.Relationships) != 1 || len(v.Boundaries) != 1 || len(v.Summaries) != 1 {
		t.Fatalf("objects missing %#v", v)
	}
	if data, mime, err := result.Resource(n.Image.Resource); err != nil || mime != "image/png" || !bytes.Equal(data, pngBytes.Bytes()) {
		t.Fatal("resource lost", err)
	}
	code, _, stdout, _ := invoke(t, []string{"get", target, "a"}, "")
	if code != 0 {
		t.Fatal("get failed")
	}
	if !strings.Contains(stdout, "开发备注") || !strings.Contains(stdout, "image") {
		t.Fatal("get omits content", stdout)
	}
	h, _ := json.Marshal(machineHelp("apply"))
	for _, name := range []string{"content", "relationship-add", "relationship-update", "relationship-delete", "boundary-add", "boundary-update", "boundary-delete", "summary-add", "summary-update", "summary-delete"} {
		if !bytes.Contains(h, []byte("\""+name+"\"")) {
			t.Fatal("undiscoverable operation", name)
		}
	}
}
func TestContentCLIDecodeRejectsUnrelatedFields(t *testing.T) {
	for _, patch := range []string{
		`[{"op":"content","id":"n","content":null}]`,
		`[{"op":"content","id":"n","content":{"note":"a"},"parent":"p"}]`,
		`[{"op":"content","id":"n","content":{"unknown":true}}]`,
		`[{"op":"relationship-add","id":"r","content":{"from":"a","to":"b","title":"r"}}]`,
		`[{"op":"boundary-add","id":"r","parent":"","content":{"start":0,"end":1,"title":"r"}}]`,
		`[{"op":"summary-delete","id":"s","content":{}}]`,
	} {
		if _, err := decodeOperations([]byte(patch)); err == nil {
			t.Fatal("accepted malformed patch", patch)
		}
	}
	if _, err := decodeOperations([]byte(`[{"op":"content","id":"n","content":{"image":null}}]`)); err != nil {
		t.Fatal("image clear rejected", err)
	}
}

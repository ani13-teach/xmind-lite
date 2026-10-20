package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"xmindlite/internal/core"
)

func TestV2ApplyAndMachineDiscovery(t *testing.T) {
	source, root, hash := makeDocument(t)
	original := readFile(t, source)
	doc, err := core.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	sid := doc.View().Sheets[0].ID
	patch := fmt.Sprintf(`[{"op":"add","id":"child","parent":%q,"title":"分支"},{"op":"format","id":"child","style":{"fontSize":22,"bold":true,"fillColor":"#abcdef","lineShape":"elbow","width":200}},{"op":"copy","id":"child","parent":%q},{"op":"sheet-add","id":"sheet-two","title":"第二画布","structure":"org"},{"op":"structure","id":%q,"structure":"left"},{"op":"theme","id":%q,"theme":"green"},{"op":"sheet-move","id":"sheet-two","index":0},{"op":"sheet-update","id":"sheet-two","title":"第二画布已改名"}]`, root, root, sid, sid)
	target := filepath.Join(filepath.Dir(source), "v2.xmind")
	for _, dry := range []bool{true, false} {
		args := []string{"apply", source, "--output", target, "--expected-hash", hash}
		if dry {
			args = append(args, "--dry-run")
		}
		code, _, _, _ := invoke(t, args, patch)
		if code != 0 {
			t.Fatal(code)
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
	v := result.View()
	if len(v.Sheets) != 2 || v.Sheets[0].Structure != "org" || v.Sheets[0].Title != "第二画布已改名" || v.Sheets[1].Theme != "green" || v.Sheets[1].Structure != "left" || len(v.Sheets[1].Root.Children) != 2 {
		t.Fatalf("bad view %#v", v)
	}
	raw, _ := json.Marshal(v.Sheets[1].Root.Children[0].Style)
	if !bytes.Contains(raw, []byte(`"fontSize":22`)) {
		t.Fatal("style lost", string(raw))
	}
	h, _ := json.Marshal(machineHelp("apply"))
	for _, name := range []string{`"format"`, `"sheet-add"`, `"theme"`, `"styleSchema"`} {
		if !bytes.Contains(h, []byte(name)) {
			t.Fatal("undiscoverable", name)
		}
	}
}
func TestV2DecodeRejectsUnrelatedFields(t *testing.T) {
	for _, p := range []string{`[{"op":"format","id":"n","parent":"p","style":{}}]`, `[{"op":"format","id":"n"}]`, `[{"op":"format","id":"n","style":null}]`, `[{"op":"sheet-add","structure":""}]`, `[{"op":"sheet-delete","id":"s","reset":false}]`, `[{"op":"structure","id":"s","structure":123}]`, `[{"op":"theme","id":"s","theme":"blue","reset":null}]`, `[{"op":"sheet-move","id":"s","index":1.5}]`} {
		if _, err := decodeOperations([]byte(p)); err == nil {
			t.Fatal("accepted", p)
		}
	}
	if _, err := decodeOperations([]byte(`[{"op":"format","id":"n","style":{"fontSize":null}}]`)); err != nil {
		t.Fatal("null style clear rejected", err)
	}
}

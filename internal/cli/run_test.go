package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xmindlite/internal/core"
)

type response struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func invoke(t *testing.T, args []string, input string) (int, response, string, string) {
	t.Helper()
	var out, errout bytes.Buffer
	code := Run(args, strings.NewReader(input), &out, &errout)
	var r response
	raw := out.Bytes()
	if code != 0 {
		raw = errout.Bytes()
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatalf("invalid response: code=%d stdout=%q stderr=%q: %v", code, out.String(), errout.String(), err)
	}
	if code == 0 && (!r.OK || errout.Len() != 0) {
		t.Fatalf("success streams/envelope: %q %q", out.String(), errout.String())
	}
	if code != 0 && (r.OK || r.Error.Code == "" || r.Error.Message == "" || out.Len() != 0) {
		t.Fatalf("failure streams/envelope: %q %q", out.String(), errout.String())
	}
	return code, r, out.String(), errout.String()
}
func makeDocument(t *testing.T) (string, string, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "中文 原始.xmind")
	_, err := core.New("中文根主题").Save(path, core.SaveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := core.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return path, doc.View().Sheets[0].Root.ID, doc.Hash()
}
func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func expectNoFile(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("unexpected file or error: %s %v", path, err)
	}
}

func TestFlagAndUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
		code string
	}{
		{"unknown command", []string{"oops"}, "UNKNOWN_COMMAND"},
		{"unknown flag", []string{"delete", "missing.xmind", "--id=x", "--output=new.xmind", "--force"}, "INVALID_ARGUMENT"},
		{"irrelevant destructive flag", []string{"update", "missing.xmind", "--id=x", "--title=y", "--parent=z", "--in-place"}, "INVALID_ARGUMENT"},
		{"irrelevant read flag", []string{"inspect", "missing.xmind", "--in-place"}, "INVALID_ARGUMENT"},
		{"short flag", []string{"tree", "missing.xmind", "-o", "new.xmind"}, "INVALID_ARGUMENT"},
		{"repeat flag", []string{"new", "--output=a", "--output=b"}, "INVALID_ARGUMENT"},
		{"missing value", []string{"new", "--output"}, "INVALID_ARGUMENT"},
		{"empty output", []string{"new", "--output="}, "INVALID_ARGUMENT"},
		{"new positional", []string{"new", "file.xmind", "--output=a"}, "INVALID_ARGUMENT"},
		{"missing edit destination", []string{"delete", "missing.xmind", "--id=x"}, "INVALID_ARGUMENT"},
		{"both destinations", []string{"delete", "missing.xmind", "--id=x", "--output=x", "--in-place"}, "INVALID_ARGUMENT"},
		{"inplace overwrite", []string{"delete", "missing.xmind", "--id=x", "--in-place", "--overwrite=false"}, "INVALID_ARGUMENT"},
		{"dryrun requires destination", []string{"delete", "missing.xmind", "--id=x", "--dry-run"}, "INVALID_ARGUMENT"},
		{"missing title", []string{"add", "missing.xmind", "--parent=root", "--output=x"}, "INVALID_ARGUMENT"},
		{"empty id", []string{"add", "missing.xmind", "--parent=root", "--id=", "--title=x", "--output=x"}, "INVALID_ARGUMENT"},
		{"bad index", []string{"move", "missing.xmind", "--id=a", "--parent=b", "--index=-1", "--output=x"}, "INVALID_ARGUMENT"},
		{"fraction index", []string{"move", "missing.xmind", "--id=a", "--parent=b", "--index=1.5", "--output=x"}, "INVALID_ARGUMENT"},
		{"bad boolean", []string{"gui", "--no-browser=maybe"}, "INVALID_ARGUMENT"},
		{"bare bool value", []string{"gui", "--no-browser", "false"}, "INVALID_ARGUMENT"},
		{"public addr", []string{"gui", "--addr=0.0.0.0:8000"}, "INVALID_ARGUMENT"},
		{"bad port", []string{"gui", "--addr=127.0.0.1:65536"}, "INVALID_ARGUMENT"},
		{"bad expected hash", []string{"delete", "missing.xmind", "--id=x", "--output=x", "--expected-hash=bad"}, "INVALID_ARGUMENT"},
		{"get duplicate id", []string{"get", "missing.xmind", "node", "--id=node"}, "INVALID_ARGUMENT"},
		{"search duplicate query", []string{"search", "missing.xmind", "中文", "--query=中文"}, "INVALID_ARGUMENT"},
		{"empty search", []string{"search", "missing.xmind", "--query="}, "INVALID_ARGUMENT"},
		{"export inplace", []string{"export", "missing.xmind", "--in-place"}, "INVALID_ARGUMENT"},
		{"unknown help", []string{"help", "oops", "--json"}, "UNKNOWN_COMMAND"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, r, _, _ := invoke(t, tc.args, "")
			if code != 2 || r.Error.Code != tc.code {
				t.Fatalf("got %d %s", code, r.Error.Code)
			}
		})
	}
}
func TestDecodePatchStrict(t *testing.T) {
	valid := []string{
		`[{"op":"add","parent":"root","id":"新节点","title":"中文 🧪"},{"op":"update","id":"新节点","title":""}]`,
		"\xef\xbb\xbf" + `{"operations":[{"op":"move","id":"a","parent":"b","index":0},{"op":"delete","id":"c"}]}`,
	}
	for _, input := range valid {
		if _, err := decodeOperations([]byte(input)); err != nil {
			t.Errorf("valid patch rejected: %v", err)
		}
	}
	invalid := []string{
		`null`, `[]`, `{}`, `{"operations":null}`, `{"operations":[],"other":true}`,
		`[{"op":"delete","id":"a","title":"ignore"}]`,
		`[{"op":"update","id":"a","title":null}]`,
		`[{"op":"add","parent":"root","title":"a","id":""}]`,
		`[{"op":"add","parent":"root","title":"a","index":null}]`,
		`[{"op":"move","id":"a","parent":"b","index":-1}]`,
		`[{"op":"move","id":"a","parent":"b","index":1.5}]`,
		`[{"op":"delete","id":12}]`, `[{"op":"delete","id":null}]`,
		`[{"op":"update","id":"a"}]`, `[{"op":"add","title":"a"}]`,
		`[{"op":"destroy","id":"a"}]`, `[null]`, `[true]`,
		`[{"op":"delete","id":"a","id":"b"}]`,
		`{"operations":[{"op":"delete","id":"a"}],"operations":[{"op":"delete","id":"b"}]}`,
		`[{"op":"delete","id":"a"}] []`,
		string([]byte{'[', 0xff, ']'}),
	}
	for _, input := range invalid {
		if _, err := decodeOperations([]byte(input)); err == nil {
			t.Errorf("invalid patch accepted: %q", input)
		}
	}
}
func TestStdinBatchReferencesAndChinese(t *testing.T) {
	source, root, hash := makeDocument(t)
	original := readFile(t, source)
	target := filepath.Join(filepath.Dir(source), "批处理 结果.xmind")
	patch := fmtPatch(t, []map[string]any{
		{"op": "add", "id": "ai-added", "parent": root, "title": "中文新主题"},
		{"op": "update", "id": "ai-added", "title": "无损中文：调试与验收"},
		{"op": "add", "id": "ai-child", "parent": "ai-added", "title": "子主题"},
	})
	code, r, stdout, _ := invoke(t, []string{"apply", source, "--output", target, "--expected-hash", hash}, patch)
	if code != 0 {
		t.Fatalf("batch: %+v", r)
	}
	if !strings.Contains(stdout, "ai-added") {
		t.Fatal("changes missing")
	}
	if !bytes.Equal(original, readFile(t, source)) {
		t.Fatal("source changed by output save")
	}
	doc, err := core.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, entry := range flatten(doc.View()) {
		if entry.Node.ID == "ai-added" {
			found = entry.Node.Title == "无损中文：调试与验收" && len(entry.Node.Children) == 1 && entry.Node.Children[0].ID == "ai-child"
		}
	}
	if !found {
		t.Fatal("batch ID reference or Chinese title not preserved")
	}
	code, r, stdout, _ = invoke(t, []string{"search", target, "--query=无损中文"}, "")
	if code != 0 || !strings.Contains(stdout, "无损中文：调试与验收") {
		t.Fatalf("search: %d %+v %s", code, r, stdout)
	}
}
func fmtPatch(t *testing.T, ops []map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"operations": ops})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
func TestApplyDryRunAndAtomicFailure(t *testing.T) {
	source, root, _ := makeDocument(t)
	original := readFile(t, source)
	target := filepath.Join(filepath.Dir(source), "未写入.xmind")
	patch := fmtPatch(t, []map[string]any{{"op": "add", "id": "preview", "parent": root, "title": "仅预览"}})
	code, r, stdout, _ := invoke(t, []string{"apply", source, "--output", target, "--dry-run"}, patch)
	if code != 0 || !strings.Contains(stdout, `"dryRun":true`) {
		t.Fatalf("dryrun: %d %+v", code, r)
	}
	expectNoFile(t, target)
	if !bytes.Equal(original, readFile(t, source)) {
		t.Fatal("dryrun changed input")
	}
	code, r, _, _ = invoke(t, []string{"apply", source, "--in-place", "--dry-run"}, patch)
	if code != 0 {
		t.Fatalf("inplace dryrun: %d %+v", code, r)
	}
	if !bytes.Equal(original, readFile(t, source)) {
		t.Fatal("inplace dryrun changed input")
	}
	patch = fmtPatch(t, []map[string]any{{"op": "add", "id": "not-saved", "parent": root, "title": "先新增"}, {"op": "delete", "id": "missing-id"}})
	code, r, _, _ = invoke(t, []string{"apply", source, "--output", target}, patch)
	if code != 5 {
		t.Fatalf("invalid operation expected exit5: %d %+v", code, r)
	}
	expectNoFile(t, target)
	if !bytes.Equal(original, readFile(t, source)) {
		t.Fatal("failed batch changed input")
	}
}
func TestSaveGuards(t *testing.T) {
	source, root, hash := makeDocument(t)
	original := readFile(t, source)
	target := filepath.Join(filepath.Dir(source), "结果.xmind")
	badHash := strings.Repeat("0", 64)
	if hash == badHash {
		badHash = strings.Repeat("1", 64)
	}
	code, r, _, _ := invoke(t, []string{"update", source, "--id", root, "--title=修改", "--output", target, "--expected-hash", badHash}, "")
	if code != 4 || r.Error.Code != "HASH_MISMATCH" {
		t.Fatalf("hash mismatch: %d %+v", code, r)
	}
	expectNoFile(t, target)
	code, r, _, _ = invoke(t, []string{"update", source, "--id", root, "--title=修改", "--output", source, "--overwrite"}, "")
	if code != 4 || r.Error.Code != "IN_PLACE_REQUIRED" {
		t.Fatalf("same path: %d %+v", code, r)
	}
	code, r, _, _ = invoke(t, []string{"new", "--output", source}, "")
	if code != 4 || r.Error.Code != "OUTPUT_EXISTS" {
		t.Fatalf("new overwrite: %d %+v", code, r)
	}
	code, r, _, _ = invoke(t, []string{"export", source, "--output", source, "--overwrite"}, "")
	if code != 4 || r.Error.Code != "IN_PLACE_REQUIRED" {
		t.Fatalf("export same path: %d %+v", code, r)
	}
	if !bytes.Equal(original, readFile(t, source)) {
		t.Fatal("guards modified input")
	}
}
func TestInPlaceAndOverwriteBackup(t *testing.T) {
	source, root, hash := makeDocument(t)
	original := readFile(t, source)
	code, r, _, _ := invoke(t, []string{"update", source, "--id", root, "--title=已修改", "--in-place", "--expected-hash", hash}, "")
	if code != 0 {
		t.Fatalf("inplace: %d %+v", code, r)
	}
	var result struct {
		Save core.SaveResult `json:"save"`
	}
	if err := json.Unmarshal(r.Data, &result); err != nil {
		t.Fatal(err)
	}
	if result.Save.Backup == "" || !bytes.Equal(original, readFile(t, result.Save.Backup)) {
		t.Fatal("original backup missing or wrong")
	}
	target := filepath.Join(filepath.Dir(source), "已存在.xmind")
	prior := []byte("existing unrelated target")
	if err := os.WriteFile(target, prior, 0600); err != nil {
		t.Fatal(err)
	}
	code, r, _, _ = invoke(t, []string{"export", source, "--output", target}, "")
	if code != 4 || r.Error.Code != "OUTPUT_EXISTS" {
		t.Fatalf("overwrite guard: %d %+v", code, r)
	}
	code, r, _, _ = invoke(t, []string{"export", source, "--output", target, "--overwrite"}, "")
	if code != 0 {
		t.Fatalf("explicit overwrite: %d %+v", code, r)
	}
	if err := json.Unmarshal(r.Data, &result); err != nil {
		t.Fatal(err)
	}
	if result.Save.Backup == "" || !bytes.Equal(prior, readFile(t, result.Save.Backup)) {
		t.Fatal("target backup missing or wrong")
	}
}
func TestPatchFileAndFormatFailure(t *testing.T) {
	source, root, _ := makeDocument(t)
	patch := filepath.Join(filepath.Dir(source), "补丁.json")
	if err := os.WriteFile(patch, []byte(fmtPatch(t, []map[string]any{{"op": "update", "id": root, "title": "文件中的中文"}})), 0600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(filepath.Dir(source), "patch-result.xmind")
	code, r, _, _ := invoke(t, []string{"apply", source, "--output", target, "--patch", patch}, "this stdin is ignored")
	if code != 0 {
		t.Fatalf("patch file: %d %+v", code, r)
	}
	invalidTarget := filepath.Join(filepath.Dir(source), "invalid.xmind")
	code, r, _, _ = invoke(t, []string{"apply", source, "--output", invalidTarget}, `[{"op":"delete","id":"a","parent":"ignored"}]`)
	if code != 2 || r.Error.Code != "INVALID_PATCH" {
		t.Fatalf("invalid patch: %d %+v", code, r)
	}
	expectNoFile(t, invalidTarget)
	code, r, _, _ = invoke(t, []string{"apply", source, "--output", invalidTarget, "--patch", patch + ".missing"}, "")
	if code != 3 || r.Error.Code != "PATCH_READ_FAILED" {
		t.Fatalf("missing patch: %d %+v", code, r)
	}
}
func TestReadFailuresNeverCreateDocument(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "missing.xmind")
	target := filepath.Join(dir, "should-not-exist.xmind")
	code, _, _, _ := invoke(t, []string{"inspect", path}, "")
	if code != 3 {
		t.Fatalf("read error exit=%d", code)
	}
	code, _, _, _ = invoke(t, []string{"export", path, "--output", target}, "")
	if code != 3 {
		t.Fatalf("export read error exit=%d", code)
	}
	expectNoFile(t, path)
	expectNoFile(t, target)
}
func TestHelpJSONDiscovery(t *testing.T) {
	code, r, _, _ := invoke(t, []string{"help", "--json"}, "")
	if code != 0 {
		t.Fatal(code)
	}
	var help struct {
		Commands        []CommandSpec     `json:"commands"`
		OperationSchema json.RawMessage   `json:"operationSchema"`
		ExitCodes       map[string]string `json:"exitCodes"`
	}
	if err := json.Unmarshal(r.Data, &help); err != nil {
		t.Fatal(err)
	}
	if len(help.Commands) != 14 || len(help.OperationSchema) == 0 || len(help.ExitCodes) != 7 {
		t.Fatalf("incomplete discovery: %+v", help)
	}
	for _, spec := range help.Commands {
		if spec.Description == "" || spec.Result == "" || len(spec.Examples) == 0 || spec.Arguments == nil || spec.Flags == nil {
			t.Errorf("incomplete spec for %s", spec.Name)
		}
	}
	code, r, _, _ = invoke(t, []string{"help", "apply", "--json"}, "")
	if code != 0 {
		t.Fatal(code)
	}
	if err := json.Unmarshal(r.Data, &help); err != nil {
		t.Fatal(err)
	}
	if len(help.Commands) != 1 || help.Commands[0].Name != "apply" {
		t.Fatal("scoped help not scoped")
	}
	code, r, _, _ = invoke(t, []string{"version"}, "")
	if code != 0 || !strings.Contains(string(r.Data), Version) {
		t.Fatalf("version: %d %+v", code, r)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("writer failure") }
func TestSingleEditCommandsAndReads(t *testing.T) {
	source, root, _ := makeDocument(t)
	original := readFile(t, source)
	dir := filepath.Dir(source)
	p1 := filepath.Join(dir, "step1.xmind")
	p2 := filepath.Join(dir, "step2.xmind")
	p3 := filepath.Join(dir, "step3.xmind")
	p4 := filepath.Join(dir, "step4.xmind")
	p5 := filepath.Join(dir, "step5.xmind")
	commands := [][]string{
		{"add", source, "--parent", root, "--id=branch", "--title=分支", "--output", p1},
		{"add", p1, "--parent", root, "--id=leaf", "--title=叶主题", "--index=0", "--output", p2},
		{"move", p2, "--id=leaf", "--parent=branch", "--index=0", "--output", p3},
		{"update", p3, "--id=leaf", "--title=", "--output", p4},
	}
	for _, args := range commands {
		code, r, _, _ := invoke(t, args, "")
		if code != 0 {
			t.Fatalf("%s: %d %+v", args[0], code, r)
		}
	}
	code, r, _, _ := invoke(t, []string{"get", p4, "leaf"}, "")
	if code != 0 {
		t.Fatalf("get: %d %+v", code, r)
	}
	var result struct {
		Parent string        `json:"parent"`
		Node   core.NodeView `json:"node"`
	}
	if err := json.Unmarshal(r.Data, &result); err != nil {
		t.Fatal(err)
	}
	if result.Parent != "branch" || result.Node.Title != "" {
		t.Fatalf("move or empty-title update lost: %+v", result)
	}
	for _, cmd := range []string{"inspect", "tree"} {
		code, r, _, _ := invoke(t, []string{cmd, p4}, "")
		if code != 0 {
			t.Fatalf("read %s: %d %+v", cmd, code, r)
		}
	}
	code, r, _, _ = invoke(t, []string{"delete", p4, "--id=branch", "--output", p5}, "")
	if code != 0 {
		t.Fatalf("delete: %d %+v", code, r)
	}
	code, r, _, _ = invoke(t, []string{"get", p5, "leaf"}, "")
	if code != 5 || r.Error.Code != "NODE_NOT_FOUND" {
		t.Fatalf("descendant deletion: %d %+v", code, r)
	}
	if !bytes.Equal(original, readFile(t, source)) {
		t.Fatal("single output operations changed initial source")
	}
	copyPath := filepath.Join(dir, "exported.xmind")
	code, r, _, _ = invoke(t, []string{"export", p4, "--output", copyPath}, "")
	if code != 0 {
		t.Fatalf("export: %d %+v", code, r)
	}
	if !bytes.Equal(readFile(t, p4), readFile(t, copyPath)) {
		t.Fatal("unedited export changed archive bytes")
	}
}
func TestNewExplicitEmptyTitle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty-title.xmind")
	code, r, _, _ := invoke(t, []string{"new", "--output", path, "--title="}, "")
	if code != 0 {
		t.Fatalf("new: %d %+v", code, r)
	}
	doc, err := core.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if doc.View().Sheets[0].Root.Title != "" {
		t.Fatal("explicit empty new title replaced by default")
	}
}

func TestBrokenOutput(t *testing.T) {
	var stderr bytes.Buffer
	code := Run([]string{"version"}, strings.NewReader(""), failingWriter{}, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "OUTPUT_FAILED") {
		t.Fatalf("broken stdout: %d %s", code, stderr.String())
	}
	if code = Run([]string{"unknown"}, nil, io.Discard, failingWriter{}); code != 1 {
		t.Fatalf("broken stderr: %d", code)
	}
}

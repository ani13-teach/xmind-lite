package cli

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf8"

	"xmindlite/internal/core"
	"xmindlite/internal/server"
)

type cliError struct {
	code, message string
	exit          int
}

func (e *cliError) Error() string { return e.message }
func failure(code string, exit int, format string, args ...any) error {
	return &cliError{code: code, message: fmt.Sprintf(format, args...), exit: exit}
}
func wrapError(err error, fallback string, exit int) error {
	var c *core.Error
	if errors.As(err, &c) {
		return &cliError{code: c.Code, message: c.Message, exit: exit}
	}
	return failure(fallback, exit, "%s", err)
}
func writeJSON(w io.Writer, v any) error {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(v)
}

// Run runs a complete command without terminating the process. It never writes
// diagnostics to out. The GUI server itself owns its stderr startup URL.
func Run(args []string, in io.Reader, out, errout io.Writer) int {
	data, quiet, err := execute(args, in)
	if err != nil {
		var e *cliError
		if !errors.As(err, &e) {
			e = &cliError{code: "INTERNAL_ERROR", message: err.Error(), exit: 1}
		}
		envelope := map[string]any{"ok": false, "error": map[string]string{"code": e.code, "message": e.message}}
		if writeJSON(errout, envelope) != nil {
			return 1
		}
		return e.exit
	}
	if !quiet {
		if err := writeJSON(out, map[string]any{"ok": true, "data": data}); err != nil {
			_ = writeJSON(errout, map[string]any{"ok": false, "error": map[string]string{"code": "OUTPUT_FAILED", "message": "无法写入命令结果：" + err.Error()}})
			return 1
		}
	}
	return 0
}
func execute(args []string, in io.Reader) (any, bool, error) {
	if len(args) == 0 {
		args = []string{"gui"}
	}
	for _, arg := range args {
		if !utf8.ValidString(arg) {
			return nil, false, failure("INVALID_ARGUMENT", 2, "参数必须是有效 UTF-8")
		}
	}
	command := args[0]
	spec, ok := lookupSpec(command)
	if !ok {
		return nil, false, failure("UNKNOWN_COMMAND", 2, "未知命令 %q；请运行 xmind-lite help --json", command)
	}
	p, err := parseArgs(args[1:], spec)
	if err != nil {
		return nil, false, failure("INVALID_ARGUMENT", 2, "%s", err)
	}
	maxArgs := len(spec.Arguments)
	if len(p.positionals) > maxArgs {
		return nil, false, failure("INVALID_ARGUMENT", 2, "%s 最多接受%d个位置参数", command, maxArgs)
	}
	switch command {
	case "help":
		selected := ""
		if len(p.positionals) == 1 {
			selected = p.positionals[0]
			if _, ok := lookupSpec(selected); !ok {
				return nil, false, failure("UNKNOWN_COMMAND", 2, "帮助中没有命令 %q", selected)
			}
		}
		if p.boolean("json") {
			return machineHelp(selected), false, nil
		}
		return map[string]string{"text": textHelp(selected)}, false, nil
	case "version":
		return map[string]string{"version": Version}, false, nil
	case "gui":
		addr := "127.0.0.1:0"
		if p.has("addr") {
			addr = p.value("addr")
		}
		if err := validateAddr(addr); err != nil {
			return nil, false, failure("INVALID_ARGUMENT", 2, "%s", err)
		}
		if err := server.Run(server.Options{Addr: addr, OpenBrowser: !p.boolean("no-browser"), ProfileDir: p.value("profile-dir")}); err != nil {
			return nil, true, wrapError(err, "GUI_FAILED", 6)
		}
		return nil, true, nil
	case "new":
		if err := requireValue(p, "output"); err != nil {
			return nil, false, failure("INVALID_ARGUMENT", 2, "%s", err)
		}
		if err := checkTarget("", p.value("output"), p.boolean("overwrite")); err != nil {
			return nil, false, err
		}
		title := "中心主题"
		if p.has("title") {
			title = p.value("title")
		}
		document := core.New(title)
		// New("") uses the core's default title. An explicitly empty CLI
		// title, unlike an omitted title, must still mean an empty string.
		if p.has("title") && title == "" {
			root := document.View().Sheets[0].Root.ID
			if _, err := document.Apply([]core.Operation{{Op: "update", ID: root, Title: &title}}); err != nil {
				return nil, false, wrapError(err, "APPLY_FAILED", 5)
			}
		}
		result, err := document.Save(p.value("output"), core.SaveOptions{Overwrite: p.boolean("overwrite")})
		if err != nil {
			return nil, false, wrapError(err, "SAVE_FAILED", 4)
		}
		return result, false, nil
	}
	if len(p.positionals) == 0 || p.positionals[0] == "" {
		return nil, false, failure("INVALID_ARGUMENT", 2, "必须指定输入 .xmind 文件")
	}
	source := p.positionals[0]
	var operations []core.Operation
	switch command {
	case "get":
		id, err := argument(p, 1, "id", "主题 ID")
		if err != nil {
			return nil, false, failure("INVALID_ARGUMENT", 2, "%s", err)
		}
		p.values["id"] = id
	case "search":
		query, err := argument(p, 1, "query", "搜索文字")
		if err != nil {
			return nil, false, failure("INVALID_ARGUMENT", 2, "%s", err)
		}
		p.values["query"] = query
	case "tree":
		if p.has("sheet") {
			if err := requireValue(p, "sheet"); err != nil {
				return nil, false, failure("INVALID_ARGUMENT", 2, "%s", err)
			}
		}
	case "add", "update", "move", "delete", "apply", "export":
		if err := validateSaveArgs(p, command == "export"); err != nil {
			return nil, false, err
		}
		if command != "apply" && command != "export" {
			op, err := flagOperation(command, p)
			if err != nil {
				return nil, false, failure("INVALID_ARGUMENT", 2, "%s", err)
			}
			operations = []core.Operation{op}
		}
		if command == "apply" {
			if p.has("patch") && p.value("patch") == "" {
				return nil, false, failure("INVALID_ARGUMENT", 2, "--patch 不可为空")
			}
			reader := in
			if p.has("patch") {
				file, err := os.Open(p.value("patch"))
				if err != nil {
					return nil, false, wrapError(err, "PATCH_READ_FAILED", 3)
				}
				defer file.Close()
				reader = file
			}
			if reader == nil {
				return nil, false, failure("INVALID_PATCH", 2, "缺少标准输入；可指定 --patch FILE")
			}
			patch, err := io.ReadAll(io.LimitReader(reader, maxPatchBytes+1))
			if err != nil {
				return nil, false, wrapError(err, "PATCH_READ_FAILED", 3)
			}
			operations, err = decodeOperations(patch)
			if err != nil {
				return nil, false, failure("INVALID_PATCH", 2, "%s", err)
			}
		}
	}
	doc, err := core.Open(source)
	if err != nil {
		return nil, false, wrapError(err, "READ_FAILED", 3)
	}
	hash := doc.Hash()
	switch command {
	case "inspect":
		return inspectView(hash, doc.View()), false, nil
	case "tree":
		view := doc.View()
		if p.has("sheet") {
			found := false
			for _, sheet := range view.Sheets {
				if sheet.ID == p.value("sheet") {
					view.Sheets = []core.SheetView{sheet}
					found = true
					break
				}
			}
			if !found {
				return nil, false, failure("SHEET_NOT_FOUND", 5, "找不到图 ID %q", p.value("sheet"))
			}
		}
		return map[string]any{"hash": hash, "document": view}, false, nil
	case "get":
		for _, entry := range flatten(doc.View()) {
			if entry.Node.ID == p.value("id") {
				return map[string]any{"hash": hash, "sheet": entry.Sheet, "parent": entry.Parent, "node": entry.Node}, false, nil
			}
		}
		return nil, false, failure("NODE_NOT_FOUND", 5, "找不到主题 ID %q", p.value("id"))
	case "search":
		matches := []map[string]any{}
		query := p.value("query")
		sensitive := p.boolean("case-sensitive")
		if !sensitive {
			query = strings.ToLower(query)
		}
		for _, entry := range flatten(doc.View()) {
			title := entry.Node.Title
			if !sensitive {
				title = strings.ToLower(title)
			}
			if strings.Contains(title, query) {
				matches = append(matches, map[string]any{"sheet": entry.Sheet, "parent": entry.Parent, "id": entry.Node.ID, "title": entry.Node.Title})
			}
		}
		return map[string]any{"hash": hash, "matches": matches, "count": len(matches)}, false, nil
	}
	if p.has("expected-hash") && !strings.EqualFold(p.value("expected-hash"), hash) {
		return nil, false, failure("HASH_MISMATCH", 4, "原始文件哈希与 --expected-hash 不匹配；请重新读取文件")
	}
	target := source
	if !p.boolean("in-place") {
		target = p.value("output")
		if err := checkTarget(source, target, p.boolean("overwrite")); err != nil {
			return nil, false, err
		}
	}
	result := map[string]any{"hash": hash, "dryRun": p.boolean("dry-run")}
	if command != "export" {
		changes, err := doc.Apply(operations)
		if err != nil {
			return nil, false, wrapError(err, "APPLY_FAILED", 5)
		}
		if changes == nil {
			changes = []core.Change{}
		}
		result["changes"] = changes
	}
	if p.boolean("dry-run") {
		if err := doc.ValidateSave(target, core.SaveOptions{InPlace: p.boolean("in-place"), Overwrite: p.boolean("overwrite"), ExpectedHash: hash}); err != nil {
			return nil, false, wrapError(err, "SAVE_FAILED", 4)
		}
		return result, false, nil
	}
	// Even when the caller omitted expected-hash, do not save over a source
	// changed since this command read it. Save rechecks the original source hash.
	saved, err := doc.Save(target, core.SaveOptions{InPlace: p.boolean("in-place"), Overwrite: p.boolean("overwrite"), ExpectedHash: hash})
	if err != nil {
		return nil, false, wrapError(err, "SAVE_FAILED", 4)
	}
	result["save"] = saved
	return result, false, nil
}
func validateSaveArgs(p parsedArgs, export bool) error {
	output := p.has("output")
	inplace := p.boolean("in-place")
	if output == inplace {
		return failure("INVALID_ARGUMENT", 2, "必须且只能指定 --output FILE 或 --in-place")
	}
	if output {
		if err := requireValue(p, "output"); err != nil {
			return failure("INVALID_ARGUMENT", 2, "%s", err)
		}
	}
	if inplace && p.has("overwrite") {
		return failure("INVALID_ARGUMENT", 2, "--overwrite 仅用于另存目标，不得与 --in-place 同用")
	}
	if export && inplace {
		return failure("INVALID_ARGUMENT", 2, "export 只允许另存")
	}
	if p.has("expected-hash") {
		value := p.value("expected-hash")
		decoded, err := hex.DecodeString(value)
		if err != nil || len(decoded) != 32 {
			return failure("INVALID_ARGUMENT", 2, "--expected-hash 必须是64位十六进制 SHA256")
		}
	}
	return nil
}
func flagOperation(command string, p parsedArgs) (core.Operation, error) {
	op := core.Operation{Op: command}
	required := []string{}
	switch command {
	case "add":
		required = []string{"parent"}
	case "update", "delete":
		required = []string{"id"}
	case "move":
		required = []string{"id", "parent"}
	}
	for _, name := range required {
		if err := requireValue(p, name); err != nil {
			return op, err
		}
	}
	if p.has("id") {
		if err := requireValue(p, "id"); err != nil {
			return op, err
		}
		op.ID = p.value("id")
	}
	op.Parent = p.value("parent")
	if command == "add" || command == "update" {
		if !p.has("title") {
			return op, fmt.Errorf("必须指定 --title，空标题请用 --title= 或 --title \"\"")
		}
		title := p.value("title")
		op.Title = &title
	}
	if p.has("index") {
		index, _ := strconv.Atoi(p.value("index"))
		op.Index = &index
	}
	return op, nil
}
func checkTarget(source, target string, overwrite bool) error {
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return wrapError(err, "INVALID_TARGET", 4)
	}
	var sourceInfo os.FileInfo
	if source != "" {
		sourceAbs, err := filepath.Abs(source)
		if err != nil {
			return wrapError(err, "INVALID_TARGET", 4)
		}
		same := sourceAbs == targetAbs
		if runtime.GOOS == "windows" {
			same = strings.EqualFold(sourceAbs, targetAbs)
		}
		if same {
			return failure("IN_PLACE_REQUIRED", 4, "另存目标不能是原文件；修改原文件必须显式使用 --in-place")
		}
		sourceInfo, err = os.Stat(source)
		if err != nil {
			return wrapError(err, "READ_FAILED", 3)
		}
	}
	targetInfo, err := os.Stat(target)
	if err == nil {
		if sourceInfo != nil && os.SameFile(sourceInfo, targetInfo) {
			return failure("IN_PLACE_REQUIRED", 4, "目标和输入指向同一文件；必须显式使用 --in-place")
		}
		if targetInfo.IsDir() {
			return failure("INVALID_TARGET", 4, "目标是文件夹，不是文件")
		}
		if !overwrite {
			return failure("OUTPUT_EXISTS", 4, "目标已存在；请选择新路径，或显式使用 --overwrite（先备份）")
		}
	} else if !os.IsNotExist(err) {
		return wrapError(err, "INVALID_TARGET", 4)
	}
	parent, err := os.Stat(filepath.Dir(targetAbs))
	if err != nil {
		return wrapError(err, "INVALID_TARGET", 4)
	}
	if !parent.IsDir() {
		return failure("INVALID_TARGET", 4, "目标的上级路径不是文件夹")
	}
	return nil
}
func validateAddr(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("--addr 必须为回环地址:端口，例如 127.0.0.1:0")
	}
	ip := net.ParseIP(host)
	if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return fmt.Errorf("--addr 仅允许本机回环地址，禁止向网络公开")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 0 || n > 65535 {
		return fmt.Errorf("--addr 端口必须在0到65535之间")
	}
	return nil
}

type nodeEntry struct {
	Sheet  string
	Parent *string
	Node   *core.NodeView
}

func flatten(view core.View) []nodeEntry {
	entries := []nodeEntry{}
	var walk func(string, *string, *core.NodeView)
	walk = func(sheet string, parent *string, node *core.NodeView) {
		if node == nil {
			return
		}
		entries = append(entries, nodeEntry{Sheet: sheet, Parent: parent, Node: node})
		for _, child := range node.Children {
			id := node.ID
			walk(sheet, &id, child)
		}
	}
	for _, sheet := range view.Sheets {
		walk(sheet.ID, nil, sheet.Root)
	}
	return entries
}
func inspectView(hash string, view core.View) any {
	sheets := []map[string]any{}
	for _, sheet := range view.Sheets {
		count := len(flatten(core.View{Sheets: []core.SheetView{sheet}}))
		rootID := ""
		if sheet.Root != nil {
			rootID = sheet.Root.ID
		}
		sheets = append(sheets, map[string]any{"id": sheet.ID, "title": sheet.Title, "rootID": rootID, "nodeCount": count, "structuralReadOnly": sheet.StructuralReadOnly})
	}
	warnings := view.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	return map[string]any{"hash": hash, "sheets": sheets, "warnings": warnings}
}

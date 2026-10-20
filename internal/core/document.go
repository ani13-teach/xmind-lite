package core

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const MaxArchiveSize = 64 << 20
const MaxExpandedSize = 128 << 20
const MaxContentSize = 16 << 20
const MaxTopics = 20000
const MaxDepth = 128
const maxTitleBytes = 65536

type Document struct {
	raw        []byte
	archive    *zip.Reader
	sheets     []any
	index      map[string]record
	blocked    map[string]bool
	warnings   []string
	sourcePath string
	sourceHash string
	modified   bool
}
type record struct {
	node   map[string]any
	parent map[string]any
	sheet  map[string]any
	group  string
}

func problem(code, message string) error { return &Error{Code: code, Message: message} }
func hash(data []byte) string            { x := sha256.Sum256(data); return hex.EncodeToString(x[:]) }
func newID() string {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func stringOf(v any) string    { s, _ := v.(string); return s }
func obj(v any) map[string]any { m, _ := v.(map[string]any); return m }
func array(v any) []any        { a, _ := v.([]any); return a }
func validID(s string) bool    { return s != "" && len(s) <= 256 && !strings.ContainsAny(s, "\x00\r\n") }

// New creates a minimal modern document. Archive generation is validated again at save.
func New(title string) *Document {
	if title == "" {
		title = "中心主题"
	}
	sid, rid := newID(), newID()
	root := map[string]any{"id": rid, "class": "topic", "title": title, "structureClass": "org.xmind.ui.map", "children": map[string]any{"attached": []any{}}}
	sheet := map[string]any{"id": sid, "class": "sheet", "title": "画布 1", "rootTopic": root, "extensions": []any{}, "topicPositioning": "fixed", "topicOverlapping": "overlap", "coreVersion": "2.100.0"}
	_ = applyTheme(sheet, "blue", false)
	d := &Document{sheets: []any{sheet}, warnings: []string{}}
	_ = d.reindex()
	data, _ := json.Marshal(d.sheets)
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	files := map[string][]byte{
		"content.json":  data,
		"metadata.json": []byte(fmt.Sprintf("{\"dataStructureVersion\":\"2\",\"layoutEngineVersion\":\"3\",\"creator\":{\"name\":\"XMind Lite\"},\"activeSheetId\":%q}", sid)),
		"manifest.json": []byte("{\"file-entries\":{\"content.json\":{},\"metadata.json\":{}}}"),
	}
	for _, n := range []string{"content.json", "metadata.json", "manifest.json"} {
		f, _ := w.Create(n)
		_, _ = f.Write(files[n])
	}
	_ = w.Close()
	d.raw = b.Bytes()
	d.archive, _ = zip.NewReader(bytes.NewReader(d.raw), int64(len(d.raw)))
	return d
}
func Open(path string) (*Document, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, problem("FILE_READ", e.Error())
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return nil, problem("FILE_READ", e.Error())
	}
	if !st.Mode().IsRegular() {
		return nil, problem("FILE_READ", "只能读取普通文件")
	}
	if st.Size() > MaxArchiveSize {
		return nil, problem("LIMIT_EXCEEDED", "文件超过 64 MiB 限制")
	}
	data, e := io.ReadAll(io.LimitReader(f, MaxArchiveSize+1))
	if e != nil {
		return nil, problem("FILE_READ", e.Error())
	}
	d, e := Load(data)
	if e != nil {
		return nil, e
	}
	d.sourcePath, e = filepath.Abs(path)
	if e != nil {
		return nil, problem("FILE_READ", e.Error())
	}
	return d, nil
}
func Load(data []byte) (*Document, error) {
	if len(data) > MaxArchiveSize {
		return nil, problem("LIMIT_EXCEEDED", "文件超过 64 MiB 限制")
	}
	if len(data) == 0 {
		return nil, problem("INVALID_ARCHIVE", "文件为空")
	}
	raw := bytes.Clone(data)
	z, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		return nil, problem("INVALID_ARCHIVE", "不是可读取的 XMind ZIP 文件")
	}
	if len(z.File) > 4096 {
		return nil, problem("LIMIT_EXCEEDED", "压缩包条目过多")
	}
	names := map[string]bool{}
	var total uint64
	var content *zip.File
	for _, f := range z.File {
		n := f.Name
		if n == "" || strings.Contains(n, "\\") || strings.HasPrefix(n, "/") || strings.Contains(n, ":") || strings.ContainsRune(n, 0) {
			return nil, problem("INVALID_ARCHIVE", "压缩包包含异常路径")
		}
		for _, part := range strings.Split(n, "/") {
			if part == ".." {
				return nil, problem("INVALID_ARCHIVE", "压缩包包含越界路径")
			}
		}
		if names[n] {
			return nil, problem("INVALID_ARCHIVE", "压缩包包含重复条目："+n)
		}
		names[n] = true
		if f.Flags&1 != 0 {
			return nil, problem("ENCRYPTED_FORMAT", "暂不支持加密文件")
		}
		if f.UncompressedSize64 > MaxArchiveSize {
			return nil, problem("LIMIT_EXCEEDED", "压缩包单项过大")
		}
		total += f.UncompressedSize64
		if total > MaxExpandedSize {
			return nil, problem("LIMIT_EXCEEDED", "文件展开后超过 128 MiB")
		}
		if n == "content.json" {
			content = f
		}
	}
	if content == nil {
		if names["content.xml"] {
			return nil, problem("LEGACY_FORMAT", "这是旧版 XMind XML 格式；本版仅编辑现代 JSON 格式，请先在 XMind 中另存为现代格式")
		}
		return nil, problem("UNSUPPORTED_FORMAT", "没有找到现代 XMind content.json")
	}
	if content.UncompressedSize64 > MaxContentSize {
		return nil, problem("LIMIT_EXCEEDED", "导图内容超过 16 MiB")
	}
	readEntry := func(f *zip.File, limit int64) ([]byte, error) {
		r, e := f.Open()
		if e != nil {
			return nil, e
		}
		defer r.Close()
		b, e := io.ReadAll(io.LimitReader(r, limit+1))
		if len(b) > int(limit) {
			return nil, problem("LIMIT_EXCEEDED", "展开内容超过限制")
		}
		return b, e
	}
	body, e := readEntry(content, MaxContentSize)
	if e != nil {
		return nil, problem("INVALID_ARCHIVE", "无法读取导图内容："+e.Error())
	}
	value, e := decodeJSON(body)
	if e != nil {
		return nil, problem("INVALID_CONTENT", e.Error())
	}
	sheets, ok := value.([]any)
	if !ok || len(sheets) == 0 || len(sheets) > 128 {
		return nil, problem("INVALID_CONTENT", "content.json 必须包含 1–128 个画布")
	}
	if names["metadata.json"] {
		var mf *zip.File
		for _, f := range z.File {
			if f.Name == "metadata.json" {
				mf = f
				break
			}
		}
		mb, e := readEntry(mf, 1<<20)
		if e != nil {
			return nil, problem("INVALID_CONTENT", "无法读取文件版本")
		}
		mv, e := decodeJSON(mb)
		if e != nil {
			return nil, problem("INVALID_CONTENT", "metadata.json 不合法")
		}
		m, ok := mv.(map[string]any)
		if !ok {
			return nil, problem("INVALID_CONTENT", "metadata.json 必须是对象")
		}
		if v, exists := m["dataStructureVersion"]; exists && stringOf(v) != "2" && fmt.Sprint(v) != "2" {
			return nil, problem("UNSUPPORTED_VERSION", "尚未验证的数据格式版本："+fmt.Sprint(v))
		}
	}
	// Verify resource CRC and declared sizes by streaming, never extracting files
	// or loading all resources into memory. Do not propagate corrupted archives.
	for _, f := range z.File {
		if f.Name == "content.json" || f.Name == "metadata.json" || f.FileInfo().IsDir() {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, problem("INVALID_ARCHIVE", "资源无法读取："+f.Name)
		}
		n, err := io.Copy(io.Discard, io.LimitReader(r, int64(f.UncompressedSize64)+1))
		closeErr := r.Close()
		if err != nil || closeErr != nil || uint64(n) != f.UncompressedSize64 {
			return nil, problem("INVALID_ARCHIVE", "资源校验失败："+f.Name)
		}
	}
	d := &Document{raw: raw, archive: z, sheets: sheets}
	if e = d.reindex(); e != nil {
		return nil, e
	}
	return d, nil
}

// Token scanning rejects duplicate keys rather than silently discarding data.
func decodeJSON(b []byte) (any, error) {
	if e := ValidateJSONEncoding(b); e != nil {
		return nil, e
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var scan func(int) error
	scan = func(depth int) error {
		if depth > 512 {
			return fmt.Errorf("JSON 嵌套过深")
		}
		token, e := dec.Token()
		if e != nil {
			return e
		}
		delim, yes := token.(json.Delim)
		if !yes {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for dec.More() {
				t, e := dec.Token()
				if e != nil {
					return e
				}
				k, ok := t.(string)
				if !ok {
					return fmt.Errorf("无效对象键")
				}
				if seen[k] {
					return fmt.Errorf("重复 JSON 字段：%s", k)
				}
				seen[k] = true
				if e = scan(depth + 1); e != nil {
					return e
				}
			}
		case '[':
			for dec.More() {
				if e = scan(depth + 1); e != nil {
					return e
				}
			}
		default:
			return fmt.Errorf("无效 JSON")
		}
		_, e = dec.Token()
		return e
	}
	if e := scan(0); e != nil {
		return nil, e
	}
	if _, e := dec.Token(); e != io.EOF {
		return nil, fmt.Errorf("JSON 尾部包含额外数据")
	}
	dec = json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var out any
	e := dec.Decode(&out)
	return out, e
}
func (d *Document) reindex() error {
	if len(d.sheets) == 0 || len(d.sheets) > 128 {
		return problem("LIMIT_EXCEEDED", "必须保留 1–128 个画布")
	}
	d.index = map[string]record{}
	d.blocked = map[string]bool{}
	d.warnings = []string{}
	ids := map[string]bool{}
	count := 0
	globalStructuralBlock := false
	for _, s := range d.sheets {
		sheet := obj(s)
		if sheet == nil {
			return problem("INVALID_CONTENT", "画布不是对象")
		}
		sid := stringOf(sheet["id"])
		if !validID(sid) || ids[sid] {
			return problem("INVALID_CONTENT", "画布编号缺失、重复或不合法")
		}
		ids[sid] = true
		if title, exists := sheet["title"]; exists {
			text, ok := title.(string)
			if !ok {
				return problem("INVALID_CONTENT", "画布标题必须是文字")
			}
			if len(text) > maxTitleBytes {
				return problem("LIMIT_EXCEEDED", "画布标题过长")
			}
		}
		root := obj(sheet["rootTopic"])
		if root == nil {
			return problem("INVALID_CONTENT", "画布缺少 rootTopic")
		}
		if native := stringOf(root["structureClass"]); native != "" {
			if _, known := reverseClass(structureClasses, native); !known {
				d.warnings = append(d.warnings, "画布「"+stringOf(sheet["title"])+"」的原始布局暂不支持；仅按向右结构显示，不转换原始结构。")
			}
		}
		if c := stringOf(sheet["class"]); c != "" && c != "sheet" {
			return problem("UNSUPPORTED_FORMAT", "不支持的画布类型")
		}
		if hasUnknownFields(sheet, sheetFields) {
			globalStructuralBlock = true
		}
		// Hidden references and nonstandard topics make structural changes unsafe.
		var inspect func(any)
		inspect = func(v any) {
			switch x := v.(type) {
			case map[string]any:
				for k, item := range x {
					if (k == "relationships" || k == "summaries" || k == "boundaries" || k == "topicId" || k == "topic-id" || k == "end1Id" || k == "end2Id" || k == "range" || k == "extensions") && nonempty(item) {
						d.blocked[sid] = true
					}
					if k == "extensions" && nonempty(item) {
						globalStructuralBlock = true
					}
					if k == "href" && nonempty(item) && !strings.HasPrefix(stringOf(item), "https://") && !strings.HasPrefix(stringOf(item), "http://") {
						globalStructuralBlock = true
					}
					if k == "structureClass" && item != nil {
						switch stringOf(item) {
						case "", "org.xmind.ui.logic.right", "org.xmind.ui.logic.left", "org.xmind.ui.map", "org.xmind.ui.org-chart.down":
						default:
							d.blocked[sid] = true
						}
					}
					inspect(item)
				}
			case []any:
				for _, item := range x {
					inspect(item)
				}
			}
		}
		inspect(sheet)
		var visit func(map[string]any, map[string]any, string, int) error
		visit = func(n, parent map[string]any, group string, depth int) error {
			if depth > MaxDepth {
				return problem("LIMIT_EXCEEDED", "节点层级超过 128")
			}
			count++
			if count > MaxTopics {
				return problem("LIMIT_EXCEEDED", "节点数超过 20,000")
			}
			if hasUnknownFields(n, topicFields) {
				globalStructuralBlock = true
			}
			id := stringOf(n["id"])
			if !validID(id) || ids[id] {
				return problem("INVALID_CONTENT", "节点编号缺失、重复或不合法")
			}
			ids[id] = true
			if title, exists := n["title"]; exists {
				s, ok := title.(string)
				if !ok {
					return problem("INVALID_CONTENT", "节点标题必须是文字")
				}
				if len(s) > maxTitleBytes {
					return problem("LIMIT_EXCEEDED", "节点标题过长")
				}
			}
			if c := stringOf(n["class"]); c != "" && c != "topic" {
				return problem("UNSUPPORTED_FORMAT", "不支持的节点类型")
			}
			d.index[id] = record{node: n, parent: parent, sheet: sheet, group: group}
			if ch, exists := n["children"]; exists {
				groups, ok := ch.(map[string]any)
				if !ok {
					return problem("INVALID_CONTENT", "children 必须是对象")
				}
				for g, v := range groups {
					a, ok := v.([]any)
					if !ok {
						return problem("INVALID_CONTENT", "children 中的分组必须是数组")
					}
					if g != "attached" && len(a) > 0 {
						d.blocked[sid] = true
					}
					for _, child := range a {
						m := obj(child)
						if m == nil {
							return problem("INVALID_CONTENT", "节点不是对象")
						}
						if e := visit(m, n, g, depth+1); e != nil {
							return e
						}
					}
				}
			}
			return nil
		}
		if e := visit(root, nil, "", 0); e != nil {
			return e
		}
	}
	// References may target a node in another sheet. Resolve after all IDs exist.
	for _, s := range d.sheets {
		sheet := obj(s)
		sid := stringOf(sheet["id"])
		var refs func(any)
		refs = func(v any) {
			switch x := v.(type) {
			case map[string]any:
				for k, value := range x {
					if k == "end1Id" || k == "end2Id" || k == "topicId" || k == "topic-id" {
						d.blocked[sid] = true
						if target, ok := d.index[stringOf(value)]; ok {
							d.blocked[stringOf(target.sheet["id"])] = true
						}
						for _, target := range d.sheets {
							if stringOf(obj(target)["id"]) == stringOf(value) {
								d.blocked[stringOf(value)] = true
							}
						}
					}
					refs(value)
				}
			case []any:
				for _, value := range x {
					refs(value)
				}
			}
		}
		refs(sheet)
	}
	for _, s := range d.sheets {
		m := obj(s)
		sid := stringOf(m["id"])
		if globalStructuralBlock {
			d.blocked[sid] = true
		}
		if d.blocked[sid] {
			d.warnings = append(d.warnings, "画布「"+stringOf(m["title"])+"」含复杂结构、未知扩展或关联引用：可改标题和已支持格式，暂不允许结构变更。")
		}
	}
	d.warnings = append(d.warnings, "界面为简化树形视图，不复刻全部 XMind 排版；未编辑字段与资源会保留，仍建议用副本核对导出文件。")
	return nil
}
func nonempty(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	case string:
		return x != ""
	default:
		return true
	}
}
func (d *Document) Hash() string { return hash(d.raw) }
func (d *Document) View() View {
	view := View{Sheets: []SheetView{}, Warnings: append([]string{}, d.warnings...)}
	var walk func(map[string]any) *NodeView
	walk = func(m map[string]any) *NodeView {
		n := &NodeView{ID: stringOf(m["id"]), Title: stringOf(m["title"]), Children: []*NodeView{}, Style: projectStyle(m)}
		for _, v := range array(obj(m["children"])["attached"]) {
			n.Children = append(n.Children, walk(obj(v)))
		}
		return n
	}
	for _, s := range d.sheets {
		m := obj(s)
		sid := stringOf(m["id"])
		view.Sheets = append(view.Sheets, SheetView{ID: sid, Title: stringOf(m["title"]), Root: walk(obj(m["rootTopic"])), StructuralReadOnly: d.blocked[sid], Structure: projectStructure(m), Theme: projectTheme(m)})
	}
	return view
}

// Apply validates an isolated clone, publishing it only after every operation succeeds.
func (d *Document) Apply(ops []Operation) ([]Change, error) {
	if len(ops) > 2000 {
		return nil, problem("LIMIT_EXCEEDED", "单批操作超过 2,000")
	}
	b, e := json.Marshal(d.sheets)
	if e != nil {
		return nil, e
	}
	v, e := decodeJSON(b)
	if e != nil {
		return nil, e
	}
	copyDoc := &Document{sheets: v.([]any)}
	if e = copyDoc.reindex(); e != nil {
		return nil, e
	}
	changes := []Change{}
	for i, o := range ops {
		if e := validateOperation(o); e != nil {
			return nil, problem("INVALID_OPERATION", fmt.Sprintf("第 %d 项操作：%s", i+1, e.Error()))
		}
		c, e := copyDoc.applyOne(o)
		if e != nil {
			if ce, ok := e.(*Error); ok {
				return nil, problem(ce.Code, fmt.Sprintf("第 %d 项操作：%s", i+1, ce.Message))
			}
			return nil, e
		}
		changes = append(changes, c)
		if e = copyDoc.reindex(); e != nil {
			return nil, e
		}
	}
	if len(ops) > 0 {
		body, err := json.Marshal(copyDoc.sheets)
		if err != nil {
			return nil, err
		}
		if len(body) > MaxContentSize {
			return nil, problem("LIMIT_EXCEEDED", "修改后的内容超过 16 MiB")
		}
		d.sheets = copyDoc.sheets
		d.index = copyDoc.index
		d.blocked = copyDoc.blocked
		d.warnings = copyDoc.warnings
		d.modified = true
	}
	return changes, nil
}
func childList(n map[string]any) []any { return array(obj(n["children"])["attached"]) }
func setChildren(n map[string]any, a []any) {
	ch := obj(n["children"])
	if ch == nil {
		ch = map[string]any{}
		n["children"] = ch
	}
	ch["attached"] = a
}
func detach(parent, node map[string]any) {
	a := childList(parent)
	for i, n := range a {
		if stringOf(obj(n)["id"]) == stringOf(node["id"]) {
			a = append(a[:i:i], a[i+1:]...)
			setChildren(parent, a)
			return
		}
	}
}
func insert(parent, node map[string]any, pos *int) error {
	a := childList(parent)
	i := len(a)
	if pos != nil {
		i = *pos
	}
	if i < 0 || i > len(a) {
		return problem("INVALID_INDEX", "插入位置超出范围；编号从 0 开始")
	}
	a = append(a, nil)
	copy(a[i+1:], a[i:])
	a[i] = node
	setChildren(parent, a)
	return nil
}
func (d *Document) applyOne(o Operation) (Change, error) {
	if o.Title != nil && !utf8.ValidString(*o.Title) {
		return Change{}, problem("INVALID_OPERATION", "标题必须使用有效 UTF-8 编码")
	}
	if o.Title != nil && len(*o.Title) > maxTitleBytes {
		return Change{}, problem("LIMIT_EXCEEDED", "节点标题过长")
	}
	if o.Op != "add" && o.Op != "update" && o.Op != "move" && o.Op != "delete" {
		return d.applyExtended(o)
	}
	lookup := func(id string) (record, error) {
		r, ok := d.index[id]
		if !ok {
			return record{}, problem("NODE_NOT_FOUND", "找不到节点："+id)
		}
		return r, nil
	}
	structural := func(r record) error {
		if d.blocked[stringOf(r.sheet["id"])] {
			return problem("STRUCTURE_READ_ONLY", "此画布包含复杂引用或不支持的结构；暂不允许结构变更")
		}
		return nil
	}
	change := Change{Op: o.Op, ID: o.ID}
	switch o.Op {
	case "update":
		if o.Parent != "" || o.Index != nil {
			return change, problem("INVALID_OPERATION", "update 不接受 parent/index")
		}
		r, e := lookup(o.ID)
		if e != nil {
			return change, e
		}
		if o.Title == nil {
			return change, problem("INVALID_OPERATION", "update 必须提供 title")
		}
		r.node["title"] = *o.Title
	case "add":
		p, e := lookup(o.Parent)
		if e != nil {
			return change, e
		}
		if e = structural(p); e != nil {
			return change, e
		}
		if o.Title == nil {
			return change, problem("INVALID_OPERATION", "add 必须提供 title")
		}
		id := o.ID
		if id == "" {
			id = newID()
		}
		if !validID(id) {
			return change, problem("INVALID_OPERATION", "新节点编号不合法")
		}
		if _, exists := d.index[id]; exists {
			return change, problem("DUPLICATE_ID", "节点编号已存在："+id)
		}
		for _, s := range d.sheets {
			if stringOf(obj(s)["id"]) == id {
				return change, problem("DUPLICATE_ID", "编号与画布编号重复")
			}
		}
		n := map[string]any{"id": id, "class": "topic", "title": *o.Title, "children": map[string]any{"attached": []any{}}}
		if e = insert(p.node, n, o.Index); e != nil {
			return change, e
		}
		change.ID = id
	case "delete":
		if o.Parent != "" || o.Title != nil || o.Index != nil {
			return change, problem("INVALID_OPERATION", "delete 只接受 id")
		}
		r, e := lookup(o.ID)
		if e != nil {
			return change, e
		}
		if r.parent == nil {
			return change, problem("ROOT_PROTECTED", "不能删除根节点")
		}
		if e = structural(r); e != nil {
			return change, e
		}
		detach(r.parent, r.node)
	case "move":
		if o.Title != nil {
			return change, problem("INVALID_OPERATION", "move 不接受 title")
		}
		r, e := lookup(o.ID)
		if e != nil {
			return change, e
		}
		p, e := lookup(o.Parent)
		if e != nil {
			return change, e
		}
		if r.parent == nil {
			return change, problem("ROOT_PROTECTED", "不能移动根节点")
		}
		if e = structural(r); e != nil {
			return change, e
		}
		if e = structural(p); e != nil {
			return change, e
		}
		if r.sheet != nil && stringOf(r.sheet["id"]) != stringOf(p.sheet["id"]) {
			return change, problem("INVALID_OPERATION", "首版不支持跨画布移动")
		}
		for cur := p; cur.node != nil; {
			if stringOf(cur.node["id"]) == o.ID {
				return change, problem("CYCLE_DETECTED", "不能移动到自身或后代节点下面")
			}
			if cur.parent == nil {
				break
			}
			cur = d.index[stringOf(cur.parent["id"])]
		}
		detach(r.parent, r.node)
		if e = insert(p.node, r.node, o.Index); e != nil {
			return change, e
		}
	default:
		return change, problem("INVALID_OPERATION", "未知操作："+o.Op)
	}
	return change, nil
}

// Bytes copies original compressed resources and only replaces content.json.
func (d *Document) Bytes() ([]byte, error) {
	if e := d.reindex(); e != nil {
		return nil, e
	}
	if !d.modified {
		return bytes.Clone(d.raw), nil
	}
	body, e := json.Marshal(d.sheets)
	if e != nil {
		return nil, e
	}
	if len(body) > MaxContentSize {
		return nil, problem("LIMIT_EXCEEDED", "修改后的内容超过 16 MiB")
	}
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, f := range d.archive.File {
		replacement := body
		replace := f.Name == "content.json"
		if f.Name == "metadata.json" {
			var err error
			replacement, replace, err = d.repairedMetadata(f)
			if err != nil {
				return nil, problem("ARCHIVE_WRITE", err.Error())
			}
		}
		if replace {
			hdr := f.FileHeader
			hdr.Method = zip.Deflate
			hdr.CRC32 = 0
			hdr.CompressedSize = 0
			hdr.CompressedSize64 = 0
			hdr.UncompressedSize = 0
			hdr.UncompressedSize64 = 0
			dst, e := w.CreateHeader(&hdr)
			if e != nil {
				return nil, e
			}
			if _, e = dst.Write(replacement); e != nil {
				return nil, e
			}
		} else if e = w.Copy(f); e != nil {
			return nil, problem("ARCHIVE_WRITE", e.Error())
		}
	}
	if e = w.Close(); e != nil {
		return nil, e
	}
	data := b.Bytes()
	if len(data) > MaxArchiveSize {
		return nil, problem("LIMIT_EXCEEDED", "保存文件超过 64 MiB")
	}
	// Re-open and validate the produced archive before any output is committed.
	if _, e = Load(data); e != nil {
		return nil, e
	}
	return data, nil
}
func (d *Document) ContentJSON() ([]byte, error) { return json.MarshalIndent(d.sheets, "", "  ") }

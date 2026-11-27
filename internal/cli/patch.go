package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"unicode/utf8"

	"xmindlite/internal/core"
)

const maxPatchBytes = 16 << 20

// checkJSON rejects duplicate object keys rather than silently accepting the
// last value. This matters for destructive operation and ID fields.
func checkJSON(data []byte) error {
	if err := core.ValidateJSONEncoding(data); err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var value func(int) error
	value = func(depth int) error {
		if depth > 256 {
			return fmt.Errorf("JSON 嵌套过深")
		}
		t, err := d.Token()
		if err != nil {
			return err
		}
		delimiter, ok := t.(json.Delim)
		if !ok {
			return nil
		}
		switch delimiter {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				key, err := d.Token()
				if err != nil {
					return err
				}
				name, ok := key.(string)
				if !ok {
					return fmt.Errorf("JSON 对象字段名无效")
				}
				if seen[name] {
					return fmt.Errorf("JSON 字段 %q 重复", name)
				}
				seen[name] = true
				if err := value(depth + 1); err != nil {
					return err
				}
			}
			end, err := d.Token()
			if err != nil {
				return err
			}
			if end != json.Delim('}') {
				return fmt.Errorf("JSON 对象未结束")
			}
		case '[':
			for d.More() {
				if err := value(depth + 1); err != nil {
					return err
				}
			}
			end, err := d.Token()
			if err != nil {
				return err
			}
			if end != json.Delim(']') {
				return fmt.Errorf("JSON 数组未结束")
			}
		default:
			return fmt.Errorf("JSON 结构无效")
		}
		return nil
	}
	if err := value(0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("JSON 后存在多余内容")
	}
	return nil
}
func decodeOperations(data []byte) ([]core.Operation, error) {
	if len(data) > maxPatchBytes {
		return nil, fmt.Errorf("补丁超过16 MiB")
	}
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("补丁必须是 UTF-8；请勿使用本地 ANSI 编码")
	}
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}))
	if err := checkJSON(data); err != nil {
		return nil, err
	}
	var items []json.RawMessage
	if len(data) > 0 && data[0] == '{' {
		var object map[string]json.RawMessage
		if err := json.Unmarshal(data, &object); err != nil {
			return nil, err
		}
		if len(object) != 1 || object["operations"] == nil {
			return nil, fmt.Errorf("对象必须且只能包含 operations 数组")
		}
		data = bytes.TrimSpace(object["operations"])
	}
	if len(data) == 0 || data[0] != '[' {
		return nil, fmt.Errorf("补丁必须是操作数组或 {operations:[...]} 对象")
	}
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("至少需要一个操作")
	}
	if len(items) > 2000 {
		return nil, fmt.Errorf("单批最多2000个操作")
	}
	ops := make([]core.Operation, 0, len(items))
	for i, item := range items {
		op, err := decodeOperation(item)
		if err != nil {
			return nil, fmt.Errorf("第%d个操作：%w", i+1, err)
		}
		ops = append(ops, op)
	}
	return ops, nil
}
func decodeOperation(data []byte) (core.Operation, error) {
	var op core.Operation
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return op, fmt.Errorf("操作必须是对象：%w", err)
	}
	if fields == nil {
		return op, fmt.Errorf("操作不可为 null")
	}
	var name string
	if raw, ok := fields["op"]; !ok || json.Unmarshal(raw, &name) != nil || name == "" {
		return op, fmt.Errorf("缺少字符串 op")
	}
	required := []string{"op"}
	optional := []string{}
	switch name {
	case "add":
		required = append(required, "parent", "title")
		optional = []string{"id", "index"}
	case "update":
		required = append(required, "id", "title")
	case "move":
		required = append(required, "id", "parent")
		optional = []string{"index"}
	case "delete", "sheet-delete", "relationship-delete", "boundary-delete", "summary-delete":
		required = append(required, "id")
	case "copy":
		required = append(required, "id", "parent")
		optional = []string{"index"}
	case "content", "relationship-update", "boundary-update", "summary-update":
		required = append(required, "id", "content")
	case "relationship-add", "boundary-add", "summary-add":
		required = append(required, "id", "parent", "content")
	case "format":
		required = append(required, "id")
		optional = []string{"style", "reset"}
	case "sheet-add":
		optional = []string{"id", "title", "structure"}
	case "sheet-update":
		required = append(required, "id", "title")
	case "sheet-copy":
		required = append(required, "id")
		optional = []string{"title"}
	case "sheet-move":
		required = append(required, "id", "index")
	case "structure":
		required = append(required, "id", "structure")
	case "theme":
		required = append(required, "id", "theme")
		optional = []string{"reset"}
	default:
		return op, fmt.Errorf("未知操作 %q", name)
	}
	allowed := map[string]bool{}
	for _, key := range append(append([]string{}, required...), optional...) {
		allowed[key] = true
	}
	for key, raw := range fields {
		if !allowed[key] {
			return op, fmt.Errorf("%s 操作不接受字段 %q", name, key)
		}
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return op, fmt.Errorf("字段 %s 不可为 null", key)
		}
	}
	for _, key := range required {
		if _, ok := fields[key]; !ok {
			return op, fmt.Errorf("缺少字段 %s", key)
		}
	}
	if err := json.Unmarshal(data, &op); err != nil {
		return op, fmt.Errorf("字段类型错误：%w", err)
	}
	if (name == "add" || name == "move" || name == "copy" || name == "relationship-add" || name == "boundary-add" || name == "summary-add") && op.Parent == "" {
		return op, fmt.Errorf("parent 不可为空")
	}
	if raw, ok := fields["id"]; ok && (len(raw) == 0 || op.ID == "") {
		return op, fmt.Errorf("id 不可为空")
	}
	for _, key := range []string{"structure", "theme"} {
		if raw, exists := fields[key]; exists {
			var v string
			if json.Unmarshal(raw, &v) != nil || v == "" {
				return op, fmt.Errorf("%s 必须是非空字符串", key)
			}
		}
	}
	if raw, exists := fields["style"]; exists {
		var m map[string]json.RawMessage
		if json.Unmarshal(raw, &m) != nil || m == nil {
			return op, fmt.Errorf("style 必须是对象")
		}
	}
	if name == "format" && op.Style == nil && !op.Reset {
		return op, fmt.Errorf("format 必须提供 style 或 reset:true")
	}
	if op.Index != nil && *op.Index < 0 {
		return op, fmt.Errorf("index 必须是非负整数")
	}
	return op, nil
}

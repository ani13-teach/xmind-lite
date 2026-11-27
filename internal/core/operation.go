package core

import (
	"bytes"
	"encoding/json"
	"fmt"
)

var operationFields = map[string]map[string]bool{
	"add":                 fieldSet("op id parent title index"),
	"update":              fieldSet("op id title"),
	"move":                fieldSet("op id parent index"),
	"delete":              fieldSet("op id"),
	"format":              fieldSet("op id style reset"),
	"copy":                fieldSet("op id parent index"),
	"sheet-add":           fieldSet("op id title structure"),
	"sheet-update":        fieldSet("op id title"),
	"sheet-delete":        fieldSet("op id"),
	"sheet-copy":          fieldSet("op id title"),
	"sheet-move":          fieldSet("op id index"),
	"structure":           fieldSet("op id structure"),
	"theme":               fieldSet("op id theme reset"),
	"content":             fieldSet("op id content"),
	"relationship-add":    fieldSet("op id parent content"),
	"relationship-update": fieldSet("op id content"),
	"relationship-delete": fieldSet("op id"),
	"boundary-add":        fieldSet("op id parent content"),
	"boundary-update":     fieldSet("op id content"),
	"boundary-delete":     fieldSet("op id"),
	"summary-add":         fieldSet("op id parent content"),
	"summary-update":      fieldSet("op id content"),
	"summary-delete":      fieldSet("op id"),
}

// Preserve a supplied empty content object; unlike nil it is a valid no-op.
func (o Operation) MarshalJSON() ([]byte, error) {
	type plain Operation
	var content *map[string]any
	if o.Content != nil {
		content = &o.Content
	}
	return json.Marshal(struct {
		plain
		Content *map[string]any `json:"content,omitempty"`
	}{plain(o), content})
}

// UnmarshalJSON enforces the same field whitelist at every core JSON entry point,
// not only in CLI decoders. Presence matters: even reset:false is an argument.
func (o *Operation) UnmarshalJSON(data []byte) error {
	v, err := decodeJSON(data)
	if err != nil {
		return problem("INVALID_OPERATION", err.Error())
	}
	m := obj(v)
	if m == nil {
		return problem("INVALID_OPERATION", "操作必须是对象")
	}
	allowed, ok := operationFields[stringOf(m["op"])]
	if !ok {
		return problem("INVALID_OPERATION", "未知操作："+stringOf(m["op"]))
	}
	for k, v := range m {
		if !allowed[k] {
			return problem("INVALID_OPERATION", fmt.Sprintf("%s 不接受 %s", stringOf(m["op"]), k))
		}
		switch k {
		case "op", "id", "parent", "title", "structure", "theme":
			if _, ok := v.(string); !ok {
				return problem("INVALID_OPERATION", k+" 必须是文字")
			}
		case "style", "content":
			if obj(v) == nil {
				return problem("INVALID_OPERATION", k+" 必须是对象")
			}
		case "reset":
			if _, ok := v.(bool); !ok {
				return problem("INVALID_OPERATION", "reset 必须是布尔值")
			}
		case "index":
			if _, ok := v.(json.Number); !ok {
				return problem("INVALID_OPERATION", "index 必须是整数")
			}
		}
	}
	type plain Operation
	var decoded plain
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	dec.DisallowUnknownFields()
	if err := dec.Decode(&decoded); err != nil {
		return problem("INVALID_OPERATION", err.Error())
	}
	decoded.supplied = map[string]bool{}
	for k := range m {
		decoded.supplied[k] = true
	}
	candidate := Operation(decoded)
	if err := validateOperation(candidate); err != nil {
		return err
	}
	*o = candidate
	return nil
}

func validateOperation(o Operation) error {
	allowed, ok := operationFields[o.Op]
	if !ok {
		return problem("INVALID_OPERATION", "未知操作："+o.Op)
	}
	present := map[string]bool{"op": true}
	for k := range o.supplied {
		present[k] = true
	}
	if o.ID != "" {
		present["id"] = true
	}
	if o.Parent != "" {
		present["parent"] = true
	}
	if o.Title != nil {
		present["title"] = true
	}
	if o.Index != nil {
		present["index"] = true
	}
	if o.Style != nil {
		present["style"] = true
	}
	if o.Content != nil {
		present["content"] = true
	}
	if o.Structure != "" {
		present["structure"] = true
	}
	if o.Theme != "" {
		present["theme"] = true
	}
	if o.Reset {
		present["reset"] = true
	}
	for k := range present {
		if !allowed[k] {
			return problem("INVALID_OPERATION", fmt.Sprintf("%s 不接受 %s", o.Op, k))
		}
	}
	if o.Op != "add" && o.Op != "sheet-add" && !validID(o.ID) {
		return problem("INVALID_OPERATION", "必须提供合法 id")
	}
	if (o.Op == "add" || o.Op == "move" || o.Op == "copy" || o.Op == "relationship-add" || o.Op == "boundary-add" || o.Op == "summary-add") && !validID(o.Parent) {
		return problem("INVALID_OPERATION", "必须提供合法 parent")
	}
	switch o.Op {
	case "add", "update", "sheet-update":
		if o.Title == nil {
			return problem("INVALID_OPERATION", o.Op+" 必须提供 title")
		}
	case "sheet-move":
		if o.Index == nil {
			return problem("INVALID_OPERATION", "sheet-move 必须提供 index")
		}
	case "format":
		if o.Style == nil && !o.Reset {
			return problem("INVALID_OPERATION", "format 必须提供 style 或 reset:true")
		}
	case "structure":
		if _, ok := structureClasses[o.Structure]; !ok {
			return problem("INVALID_OPERATION", "不支持的 structure")
		}
	case "theme":
		if _, ok := palettes[o.Theme]; !ok {
			return problem("INVALID_OPERATION", "不支持的 theme")
		}
	}
	if allowed["content"] {
		return validateContent(o)
	}
	if o.Op == "sheet-add" && o.Structure != "" {
		if _, ok := structureClasses[o.Structure]; !ok {
			return problem("INVALID_OPERATION", "不支持的 structure")
		}
	}
	return nil
}

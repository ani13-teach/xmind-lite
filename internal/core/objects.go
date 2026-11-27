package core

import (
	"sort"
	"strconv"
	"strings"
)

var nativeObjectFields = map[string]map[string]bool{
	"relationship": fieldSet("id class title end1Id end2Id style controlPoints"),
	"boundary":     fieldSet("id class title range style"),
	"summary":      fieldSet("id class range topicId style"),
}

func collection(kind string) string {
	if kind == "boundary" {
		return "boundaries"
	}
	if kind == "summary" {
		return "summaries"
	}
	return "relationships"
}

type nativeObject struct {
	id, kind, sid string
	raw, owner    map[string]any // owner is sheet for relationships, otherwise the parent topic
	summary       map[string]any // native title lives on this topic, not on the summary descriptor
	start, end    int
	known         bool
}

func nativeRange(v any) (int, int, bool) {
	s := stringOf(v)
	if len(s) < 5 || !((s[0] == '(' && s[len(s)-1] == ')') || (s[0] == '[' && s[len(s)-1] == ']')) {
		return 0, 0, false
	}
	a, b, ok := strings.Cut(s[1:len(s)-1], ",")
	if !ok {
		return 0, 0, false
	}
	start, e1 := strconv.Atoi(strings.TrimSpace(a))
	end, e2 := strconv.Atoi(strings.TrimSpace(b))
	return start, end, e1 == nil && e2 == nil && start >= 0 && start <= end && end < MaxTopics
}

func makeRange(start, end int) string {
	return "(" + strconv.Itoa(start) + "," + strconv.Itoa(end) + ")"
}

func (d *Document) localNode(id, sid string) bool {
	r, ok := d.index[id]
	return ok && r.visible && stringOf(r.sheet["id"]) == sid
}

// Index only objects in their native containers. A recognized object can still
// have opaque fields: project what is understood, but keep the structural guard.
func (d *Document) indexObjects(ids map[string]bool, globalBlock *bool) error {
	d.ids = ids
	d.objects = map[string]nativeObject{}
	d.sheetObjects = map[string][]nativeObject{}
	opaqueTargets := map[string]bool{}
	for _, v := range d.sheets {
		sheet := obj(v)
		sid := stringOf(sheet["id"])
		var scan func(any)
		scan = func(v any) {
			switch x := v.(type) {
			case map[string]any:
				for k, item := range x {
					switch k {
					case "relationships", "boundaries", "summaries", "range":
						if nonempty(item) {
							d.blocked[sid] = true
						}
					case "topicId", "topic-id", "end1Id", "end2Id":
						d.blocked[sid] = true
						if id := stringOf(item); id != "" {
							opaqueTargets[id] = true
						}
					case "extensions":
						if nonempty(item) {
							*globalBlock = true
						}
					case "href":
						if nonempty(item) && !httpHref(stringOf(item)) {
							*globalBlock = true
						}
					case "structureClass":
						if nonempty(item) {
							if _, known := reverseClass(structureClasses, stringOf(item)); !known {
								d.blocked[sid] = true
							}
						}
					}
					scan(item)
				}
			case []any:
				for _, item := range x {
					scan(item)
				}
			}
		}
		indexCollection := func(owner map[string]any, kind string, summaries map[string]int, matched map[string]bool) error {
			payload := owner[collection(kind)]
			if !nonempty(payload) {
				return nil
			}
			items := array(payload)
			if items == nil {
				d.blocked[sid] = true
				scan(payload)
				return nil
			}
			for _, item := range items {
				o := nativeObject{id: stringOf(obj(item)["id"]), kind: kind, sid: sid, raw: obj(item), owner: owner}
				if !validID(o.id) {
					d.blocked[sid] = true
					scan(item)
					continue
				}
				if ids[o.id] {
					return problem("INVALID_CONTENT", "对象编号重复："+o.id)
				}
				ids[o.id] = true
				class, hasClass := o.raw["class"]
				classOK := !hasClass || class == kind
				title, hasTitle := o.raw["title"]
				_, titleOK := contentText(title)
				_, hasStyle := o.raw["style"]
				controls, hasControls := o.raw["controlPoints"]
				styleOK := !hasStyle || obj(o.raw["style"]) != nil
				switch kind {
				case "relationship":
					// Bare endpoint records without native/class, title or presentation
					// metadata are legacy opaque references, not fully recognized objects.
					o.known = classOK && (hasClass || hasTitle || hasStyle || hasControls) && (!hasTitle || titleOK) && styleOK && (!hasControls || obj(controls) != nil) &&
						d.localNode(stringOf(o.raw["end1Id"]), sid) && d.localNode(stringOf(o.raw["end2Id"]), sid)
				case "boundary", "summary":
					var ok bool
					o.start, o.end, ok = nativeRange(o.raw["range"])
					o.known = classOK && styleOK && ok && o.end < len(childList(owner)) && (kind == "summary" || !hasTitle || titleOK)
					if kind == "summary" {
						id := stringOf(o.raw["topicId"])
						r, exists := d.index[id]
						o.known = o.known && exists && r.group == "summary" && r.parent != nil && r.parent["id"] == owner["id"] && summaries[id] == 1
						if o.known {
							o.summary = r.node
							matched[id] = true
						}
					}
				}
				d.objects[o.id] = o
				if !o.known {
					d.blocked[sid] = true
					scan(item)
					continue
				}
				d.sheetObjects[sid] = append(d.sheetObjects[sid], o)
				if hasUnknownFields(o.raw, nativeObjectFields[kind]) {
					*globalBlock = true
				}
				// Suppress only the recognized outer reference fields. Nested references
				// (including unexpected fields in style/controlPoints) remain protected.
				for k, v := range o.raw {
					if k == "range" || k == "topicId" || k == "end1Id" || k == "end2Id" {
						continue
					}
					scan(map[string]any{k: v})
				}
			}
			return nil
		}
		for k, item := range sheet {
			if k != "rootTopic" && k != "relationships" {
				scan(map[string]any{k: item})
			}
		}
		if err := indexCollection(sheet, "relationship", nil, nil); err != nil {
			return err
		}
		var visit func(map[string]any) error
		visit = func(n map[string]any) error {
			for k, item := range n {
				if k != "children" && k != "boundaries" && k != "summaries" {
					scan(map[string]any{k: item})
				}
			}
			counts, matched := map[string]int{}, map[string]bool{}
			for _, raw := range array(n["summaries"]) {
				counts[stringOf(obj(raw)["topicId"])]++
			}
			if err := indexCollection(n, "boundary", nil, nil); err != nil {
				return err
			}
			if err := indexCollection(n, "summary", counts, matched); err != nil {
				return err
			}
			groups := obj(n["children"])
			names := make([]string, 0, len(groups))
			for g := range groups {
				names = append(names, g)
			}
			sort.Strings(names)
			for _, g := range names {
				raw := groups[g]
				for _, v := range array(raw) {
					child := obj(v)
					if g != "attached" && (g != "summary" || !matched[stringOf(child["id"])]) {
						d.blocked[sid] = true
					}
					if err := visit(child); err != nil {
						return err
					}
				}
			}
			return nil
		}
		if err := visit(obj(sheet["rootTopic"])); err != nil {
			return err
		}
	}
	for id := range opaqueTargets {
		if target, ok := d.index[id]; ok {
			d.blocked[stringOf(target.sheet["id"])] = true
		} else if target, ok := d.objects[id]; ok {
			d.blocked[target.sid] = true
		} else if ids[id] {
			d.blocked[id] = true
		}
	}
	return nil
}

func (d *Document) projectObjects(view *SheetView) {
	view.Relationships = []RelationshipView{}
	view.Boundaries = []BoundaryView{}
	view.Summaries = []SummaryView{}
	for _, o := range d.sheetObjects[view.ID] {
		if o.kind != "relationship" && !d.localNode(stringOf(o.owner["id"]), view.ID) {
			continue
		}
		var style map[string]any
		if raw := obj(o.raw["style"]); raw != nil {
			style, _ = cloneObject(raw)
		}
		title := stringOf(o.raw["title"])
		if o.kind == "relationship" {
			view.Relationships = append(view.Relationships, RelationshipView{ID: o.id, From: stringOf(o.raw["end1Id"]), To: stringOf(o.raw["end2Id"]), Title: title, Style: style})
		} else {
			if o.kind == "summary" {
				title = stringOf(o.summary["title"])
			}
			r := BoundaryView{ID: o.id, Parent: stringOf(o.owner["id"]), Start: o.start, End: o.end, Title: title, Style: style}
			if o.kind == "summary" {
				view.Summaries = append(view.Summaries, SummaryView(r))
			} else {
				view.Boundaries = append(view.Boundaries, r)
			}
		}
	}
}

func (d *Document) unusedID() string {
	for {
		id := newID()
		if !d.ids[id] {
			return id
		}
	}
}

func appendObject(owner map[string]any, key string, raw map[string]any) error {
	items := array(owner[key])
	if _, exists := owner[key]; exists && items == nil && owner[key] != nil {
		return problem("STRUCTURE_READ_ONLY", "原生对象集合不受支持："+key)
	}
	owner[key] = append(items, raw)
	return nil
}

func removeID(owner map[string]any, key, id string) {
	items := array(owner[key])
	for i, v := range items {
		if obj(v)["id"] == id {
			owner[key] = append(items[:i:i], items[i+1:]...)
			return
		}
	}
}

func (o nativeObject) remove() {
	removeID(o.owner, collection(o.kind), o.id)
	if o.kind == "summary" {
		removeID(obj(o.owner["children"]), "summary", stringOf(o.summary["id"]))
	}
}

func (d *Document) editObject(kind, action string, op Operation) error {
	c := op.Content
	var o nativeObject
	if action == "add" {
		if d.ids[op.ID] {
			return problem("DUPLICATE_ID", "编号已存在："+op.ID)
		}
		o = nativeObject{id: op.ID, kind: kind, raw: map[string]any{"id": op.ID, "class": kind}}
		if kind == "relationship" {
			sheet, _, err := d.sheetByID(op.Parent)
			if err != nil {
				return err
			}
			o.owner, o.sid = sheet, op.Parent
		} else {
			p, ok := d.index[op.Parent]
			if !ok || !p.visible {
				return problem("NODE_NOT_FOUND", "找不到可用的父节点："+op.Parent)
			}
			o.owner, o.sid = p.node, stringOf(p.sheet["id"])
		}
	} else {
		var ok bool
		o, ok = d.objects[op.ID]
		if !ok || o.kind != kind {
			return problem("OBJECT_NOT_FOUND", "找不到对象："+op.ID)
		}
		if !o.known {
			return problem("STRUCTURE_READ_ONLY", "该原生对象有未识别的引用或数据")
		}
	}
	if action == "delete" {
		if d.blocked[o.sid] {
			return problem("STRUCTURE_READ_ONLY", "删除对象可能破坏未识别的引用")
		}
		o.remove()
		return nil
	}
	if kind == "relationship" {
		from, to := stringOf(o.raw["end1Id"]), stringOf(o.raw["end2Id"])
		if v, ok := c["from"]; ok {
			from = stringOf(v)
		}
		if v, ok := c["to"]; ok {
			to = stringOf(v)
		}
		if !d.localNode(from, o.sid) || !d.localNode(to, o.sid) {
			return problem("INVALID_REFERENCE", "关系的端点必须是同画布中存在的可见节点")
		}
		o.raw["end1Id"], o.raw["end2Id"] = from, to
	} else {
		start, end := o.start, o.end
		_, changeStart := c["start"]
		_, changeEnd := c["end"]
		if changeStart {
			start, _ = rangeIndex(c["start"])
		}
		if changeEnd {
			end, _ = rangeIndex(c["end"])
		}
		if start > end || end >= len(childList(o.owner)) {
			return problem("INVALID_RANGE", "对象范围必须是 attached 子节点内的有效闭区间")
		}
		if changeStart || changeEnd {
			o.raw["range"] = makeRange(start, end)
		}
		if kind == "summary" && action == "add" {
			id := d.unusedID()
			for id == op.ID {
				id = d.unusedID()
			}
			o.summary = map[string]any{"id": id, "class": "topic", "title": ""}
			o.raw["topicId"] = id
			children := obj(o.owner["children"])
			if err := appendObject(children, "summary", o.summary); err != nil {
				return err
			}
		}
	}
	if title, ok := c["title"]; ok {
		if kind == "summary" {
			o.summary["title"] = title
		} else {
			o.raw["title"] = title
		}
	}
	if action == "add" {
		return appendObject(o.owner, collection(kind), o.raw)
	}
	return nil
}

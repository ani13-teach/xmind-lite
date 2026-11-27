package core

import (
	"encoding/json"
	"strings"
)

var structureClasses = map[string]string{
	"map": "org.xmind.ui.map", "right": "org.xmind.ui.logic.right", "left": "org.xmind.ui.logic.left", "org": "org.xmind.ui.org-chart.down",
}

func projectStructure(sheet map[string]any) string {
	native := stringOf(obj(sheet["rootTopic"])["structureClass"])
	if key, ok := reverseClass(structureClasses, native); ok {
		return key
	}
	return "right"
}

type palette struct{ root, main string }

var palettes = map[string]palette{
	"blue": {"#2870ff", "#eff4ff"}, "green": {"#17846b", "#edf8f4"}, "mono": {"#252525", "#f2f2f2"}, "pastel": {"#8166be", "#f3effa"},
}
var themeTopicClasses = fieldSet("centralTopic mainTopic subTopic floatingTopic calloutTopic summaryTopic importantTopic minorTopic expiredTopic")

func themeStyle(theme map[string]any, name string) map[string]any {
	if style := obj(obj(theme["topicStyles"])[name]); style != nil {
		return style
	}
	return obj(theme[name])
}
func projectTheme(sheet map[string]any) string {
	theme := obj(sheet["theme"])
	if theme == nil {
		return "blue"
	}
	fill := stringOf(obj(themeStyle(theme, "centralTopic")["properties"])["svg:fill"])
	for name, p := range palettes {
		if equalColor(fill, p.root) {
			return name
		}
	}
	return ""
}
func equalColor(a, b string) bool {
	// Colors are case-insensitive; other style values are not.
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x >= 'A' && x <= 'F' {
			x += 'a' - 'A'
		}
		if y >= 'A' && y <= 'F' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}
func applyTheme(sheet map[string]any, name string, reset bool) error {
	p, ok := palettes[name]
	if !ok {
		return problem("INVALID_OPERATION", "不支持的 theme")
	}
	theme := obj(sheet["theme"])
	if raw, exists := sheet["theme"]; exists && raw != nil && theme == nil {
		return problem("INVALID_STYLE", "原始 theme 不是对象，无法安全修改")
	}
	if theme == nil {
		theme = map[string]any{"id": newID()}
		sheet["theme"] = theme
	}
	topics := obj(theme["topicStyles"])
	if raw, exists := theme["topicStyles"]; exists && raw != nil && topics == nil {
		return problem("INVALID_STYLE", "原始 topicStyles 不是对象，无法安全修改")
	}
	if topics == nil {
		topics = map[string]any{}
		theme["topicStyles"] = topics
	}
	theme["title"] = name
	for _, class := range []string{"centralTopic", "mainTopic", "subTopic"} {
		changes := map[string]any{
			"fontFamily": "Microsoft YaHei", "fontSize": 15.0, "bold": false, "italic": false, "underline": false,
			"textColor": "#252525", "fillColor": "#ffffff", "borderColor": "#d8dee8", "borderWidth": 1.0,
			"lineColor": "#c8d2e0", "lineWidth": 1.0, "lineStyle": "solid", "lineShape": "curve", "shape": "rounded", "align": "center",
		}
		if class == "centralTopic" {
			changes["fontSize"], changes["bold"], changes["textColor"], changes["fillColor"] = 28.0, true, "#ffffff", p.root
		}
		if class == "mainTopic" {
			changes["fontSize"], changes["bold"], changes["fillColor"] = 18.0, true, p.main
		}
		// Write the contract's topicStyles collection alongside the SDK's native
		// direct class slots. Preserve unknown fields in both representations;
		// original-application interoperability still needs external validation.
		for _, container := range []map[string]any{topics, theme} {
			style := obj(container[class])
			if raw, exists := container[class]; exists && raw != nil && style == nil {
				return problem("INVALID_STYLE", "原始主题样式不是对象："+class)
			}
			if style == nil {
				style = map[string]any{"id": newID(), "type": "topic"}
				container[class] = style
			}
			wrapper := map[string]any{"style": style}
			if err := editStyle(wrapper, changes, false); err != nil {
				return err
			}
		}
	}
	if reset {
		var walk func(map[string]any) error
		walk = func(n map[string]any) error {
			if err := editStyle(n, nil, true); err != nil {
				return err
			}
			for _, group := range obj(n["children"]) {
				for _, child := range array(group) {
					if err := walk(obj(child)); err != nil {
						return err
					}
				}
			}
			return nil
		}
		return walk(obj(sheet["rootTopic"]))
	}
	return nil
}

func (d *Document) sheetByID(id string) (map[string]any, int, error) {
	for i, value := range d.sheets {
		if stringOf(obj(value)["id"]) == id {
			return obj(value), i, nil
		}
	}
	return nil, 0, problem("SHEET_NOT_FOUND", "找不到画布："+id)
}
func (d *Document) requireSafe(sheet map[string]any) error {
	if d.blocked[stringOf(sheet["id"])] {
		return problem("STRUCTURE_READ_ONLY", "此画布包含复杂引用或不支持的结构；暂不允许结构变更或复制")
	}
	return nil
}
func cloneObject(value map[string]any) (map[string]any, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	v, err := decodeJSON(raw)
	if err != nil {
		return nil, err
	}
	return obj(v), nil
}
func refreshStyleIDs(style map[string]any) {
	if style == nil {
		return
	}
	if _, exists := style["id"]; exists {
		style["id"] = newID()
	}
	if _, exists := style["styleId"]; exists {
		style["styleId"] = newID()
	}
}
func refreshEmbeddedStyles(value any) {
	switch x := value.(type) {
	case map[string]any:
		for key, value := range x {
			// Property payloads are opaque; a property named style is not a style.
			if key == "properties" {
				continue
			}
			if key == "style" {
				refreshStyleIDs(obj(value))
			}
			refreshEmbeddedStyles(value)
		}
	case []any:
		for _, value := range x {
			refreshEmbeddedStyles(value)
		}
	}
}
func (d *Document) refreshSheetIDs(sheet map[string]any) {
	c := d.copyIDs()
	c.renew(sheet)
	c.renewTopics(obj(sheet["rootTopic"]))
	for _, v := range array(sheet["relationships"]) {
		c.renewRelationship(obj(v))
	}
	refreshEmbeddedStyles(sheet)
	theme := obj(sheet["theme"])
	if theme == nil {
		return
	}
	if _, exists := theme["id"]; exists {
		theme["id"] = newID()
	}
	for key, value := range theme {
		if themeTopicClasses[key] || key == "map" || key == "boundary" || key == "summary" || key == "relationship" {
			refreshStyleIDs(obj(value))
		}
	}
	for _, collection := range []string{"topicStyles", "boundaryStyles", "relationshipStyles", "summaryStyles", "mapStyles"} {
		for _, value := range obj(theme[collection]) {
			refreshStyleIDs(obj(value))
		}
	}
}

func (d *Document) applyExtended(o Operation) (Change, error) {
	change := Change{Op: o.Op, ID: o.ID}
	kind, action, _ := strings.Cut(o.Op, "-")
	if kind == "relationship" || kind == "boundary" || kind == "summary" {
		return change, d.editObject(kind, action, o)
	}
	switch o.Op {
	case "content":
		return change, d.editContent(o.ID, o.Content)
	case "format":
		r, ok := d.index[o.ID]
		if !ok {
			return change, problem("NODE_NOT_FOUND", "找不到节点："+o.ID)
		}
		return change, editStyle(r.node, o.Style, o.Reset)
	case "copy":
		source, ok := d.index[o.ID]
		if !ok || !source.visible {
			return change, problem("NODE_NOT_FOUND", "找不到节点："+o.ID)
		}
		parent, ok := d.index[o.Parent]
		if !ok || !parent.visible {
			return change, problem("NODE_NOT_FOUND", "找不到节点："+o.Parent)
		}
		if err := d.requireSafe(source.sheet); err != nil {
			return change, err
		}
		if err := d.requireSafe(parent.sheet); err != nil {
			return change, err
		}
		if err := d.requireCompleteRangeCopy(source); err != nil {
			return change, err
		}
		clone, err := cloneObject(source.node)
		if err != nil {
			return change, err
		}
		c := d.copyIDs()
		c.renewTopics(clone)
		refreshEmbeddedStyles(clone)
		if err := d.copyBranchRelationships(source.sheet, parent.sheet, c); err != nil {
			return change, err
		}
		if err := insert(parent.node, clone, o.Index); err != nil {
			return change, err
		}
		if err := d.repairRanges(stringOf(parent.sheet["id"]), childEdit{to: o.Parent, inserted: topicPosition(parent.node, clone)}); err != nil {
			return change, err
		}
		change.ID = stringOf(clone["id"])
	case "sheet-add":
		if len(d.sheets) >= 128 {
			return change, problem("LIMIT_EXCEEDED", "画布数超过 128")
		}
		id := o.ID
		if id == "" {
			id = d.unusedID()
		}
		if !validID(id) {
			return change, problem("INVALID_OPERATION", "新画布编号不合法")
		}
		if d.ids[id] {
			return change, problem("DUPLICATE_ID", "编号已存在："+id)
		}
		title := "新画布"
		if o.Title != nil {
			title = *o.Title
		}
		structure := o.Structure
		if structure == "" {
			structure = "map"
		}
		rootID := d.unusedID()
		for rootID == id {
			rootID = d.unusedID()
		}
		root := map[string]any{"id": rootID, "class": "topic", "title": title, "structureClass": structureClasses[structure], "children": map[string]any{"attached": []any{}}}
		sheet := map[string]any{"id": id, "class": "sheet", "title": title, "rootTopic": root, "extensions": []any{}, "coreVersion": "2.100.0"}
		if err := applyTheme(sheet, "blue", false); err != nil {
			return change, err
		}
		d.sheets = append(d.sheets, sheet)
		change.ID = id
	case "sheet-update", "sheet-delete", "sheet-copy", "sheet-move", "structure", "theme":
		sheet, index, err := d.sheetByID(o.ID)
		if err != nil {
			return change, err
		}
		switch o.Op {
		case "sheet-update":
			sheet["title"] = *o.Title
		case "sheet-delete":
			if len(d.sheets) == 1 {
				return change, problem("LAST_SHEET_PROTECTED", "不能删除最后一个画布")
			}
			if err := d.requireSafe(sheet); err != nil {
				return change, err
			}
			d.sheets = append(d.sheets[:index:index], d.sheets[index+1:]...)
		case "sheet-copy":
			if len(d.sheets) >= 128 {
				return change, problem("LIMIT_EXCEEDED", "画布数超过 128")
			}
			if err := d.requireSafe(sheet); err != nil {
				return change, err
			}
			clone, err := cloneObject(sheet)
			if err != nil {
				return change, err
			}
			d.refreshSheetIDs(clone)
			if o.Title != nil {
				clone["title"] = *o.Title
			} else {
				clone["title"] = stringOf(sheet["title"]) + " 副本"
			}
			d.sheets = append(d.sheets, nil)
			copy(d.sheets[index+2:], d.sheets[index+1:])
			d.sheets[index+1] = clone
			change.ID = stringOf(clone["id"])
		case "sheet-move":
			pos := *o.Index
			if pos < 0 || pos >= len(d.sheets) {
				return change, problem("INVALID_INDEX", "画布位置超出范围；移出后从 0 开始")
			}
			rest := append(d.sheets[:index:index], d.sheets[index+1:]...)
			rest = append(rest, nil)
			copy(rest[pos+1:], rest[pos:])
			rest[pos] = sheet
			d.sheets = rest
		case "structure":
			if err := d.requireSafe(sheet); err != nil {
				return change, err
			}
			obj(sheet["rootTopic"])["structureClass"] = structureClasses[o.Structure]
		case "theme":
			return change, applyTheme(sheet, o.Theme, o.Reset)
		}
	default:
		return change, problem("INVALID_OPERATION", "未知操作："+o.Op)
	}
	return change, nil
}

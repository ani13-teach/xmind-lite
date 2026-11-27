package cli

func extendedOperationSchemas() []any {
	return append([]any{
		map[string]any{"op": "format", "required": map[string]string{"op": "format", "id": "节点ID"}, "optional": map[string]string{"style": "受支持属性对象；属性null清理覆盖", "reset": "布尔值；true清理受支持覆盖"}, "constraints": []string{"style或reset:true至少一项"}},
		map[string]any{"op": "copy", "required": map[string]string{"op": "copy", "id": "源分支节点ID", "parent": "目标父节点ID"}, "optional": map[string]string{"index": "0起位置"}, "result": "Change.ID为新根ID"},
		map[string]any{"op": "sheet-add", "required": map[string]string{"op": "sheet-add"}, "optional": map[string]string{"id": "新画布唯一ID", "title": "画布标题", "structure": "map/right/left/org"}, "result": "Change.ID为新画布ID"},
		map[string]any{"op": "sheet-update", "required": map[string]string{"op": "sheet-update", "id": "画布ID", "title": "新标题"}},
		map[string]any{"op": "sheet-copy", "required": map[string]string{"op": "sheet-copy", "id": "源画布ID"}, "optional": map[string]string{"title": "新标题"}, "result": "Change.ID为新画布ID"},
		map[string]any{"op": "sheet-delete", "required": map[string]string{"op": "sheet-delete", "id": "画布ID"}, "constraints": []string{"最后一张不能删；未知引用保护"}},
		map[string]any{"op": "sheet-move", "required": map[string]string{"op": "sheet-move", "id": "画布ID", "index": "移出后0起位置"}},
		map[string]any{"op": "structure", "required": map[string]string{"op": "structure", "id": "画布ID", "structure": "map/right/left/org"}},
		map[string]any{"op": "theme", "required": map[string]string{"op": "theme", "id": "画布ID", "theme": "blue/green/mono/pastel"}, "optional": map[string]string{"reset": "true清理已支持手工格式，默认保留"}},
	}, contentOperationSchemas()...)
}
func styleSchema() map[string]any {
	out := map[string]any{"nullMeaning": "清理单个属性覆盖，恢复主题继承", "fontFamily": map[string]any{"type": "string", "maxBytes": 200}}
	for _, k := range []string{"bold", "italic", "underline"} {
		out[k] = map[string]string{"type": "boolean"}
	}
	for _, k := range []string{"textColor", "fillColor", "borderColor", "lineColor"} {
		out[k] = map[string]string{"type": "string", "format": "#RRGGBB"}
	}
	for k, b := range map[string][2]int{"fontSize": {8, 72}, "width": {60, 600}, "borderWidth": {0, 12}, "lineWidth": {0, 12}} {
		out[k] = map[string]any{"type": "number", "min": b[0], "max": b[1]}
	}
	for k, v := range map[string][]string{"shape": {"rounded", "rect", "ellipse", "diamond"}, "align": {"left", "center", "right"}, "lineStyle": {"solid", "dashed"}, "lineShape": {"curve", "straight", "elbow"}} {
		out[k] = map[string]any{"type": "string", "enum": v}
	}
	return out
}

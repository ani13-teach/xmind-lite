package cli

func contentOperationSchemas() []any {
	out := []any{map[string]any{
		"op":       "content",
		"required": map[string]string{"op": "content", "id": "节点ID", "content": "需要修改的内容对象；空对象保持原样"},
		"fields": map[string]any{
			"note":   "纯文本备注；空字符串清除",
			"href":   "http/https链接；空字符串清除，不自动访问",
			"labels": "字符串数组；空数组清除",
			"image":  map[string]string{"data": "PNG/JPEG/GIF 的 base64 data URL，最多8 MiB", "width": "显示宽度", "height": "显示高度"},
		},
		"constraints": []string{"缺省字段保持原样；image:null清除图片", "拒绝SVG、HTML、网络图片和本机文件路径；解码与尺寸由核心校验"},
	}}
	for _, kind := range []string{"relationship", "boundary", "summary"} {
		fields := map[string]string{"title": "显示文字；新增时必填，可为空字符串"}
		parent := "父节点ID；start/end为其attached子节点的0起闭区间"
		if kind == "relationship" {
			parent = "画布ID"
			fields["from"] = "起点节点ID"
			fields["to"] = "终点节点ID"
		} else {
			fields["start"] = "范围起始索引，整数"
			fields["end"] = "范围结束索引，整数"
		}
		out = append(out,
			map[string]any{"op": kind + "-add", "required": map[string]string{"id": "新对象唯一ID", "parent": parent, "content": "对象字段"}, "contentFields": fields},
			map[string]any{"op": kind + "-update", "required": map[string]string{"id": "对象ID", "content": "需要修改的对象字段"}, "contentFields": fields},
			map[string]any{"op": kind + "-delete", "required": map[string]string{"id": "对象ID"}},
		)
	}
	return out
}

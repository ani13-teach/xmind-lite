package cli

import "strings"

// Version can be replaced at packaging time with -ldflags -X xmindlite/internal/cli.Version=... .
var Version = "0.2.0"

func strFlag(name, description string) FlagSpec {
	return FlagSpec{Name: name, Type: "string", Description: description}
}
func boolFlag(name, description string) FlagSpec {
	return FlagSpec{Name: name, Type: "boolean", Description: description, Default: false}
}
func indexFlag() FlagSpec {
	return FlagSpec{Name: "index", Type: "integer", Description: "从0开始的位置；省略则追加到末尾"}
}
func fileArgument() []ArgumentSpec {
	return []ArgumentSpec{{Name: "file", Description: "现有现代 JSON 格式 .xmind 文件路径", Required: true}}
}
func editFlags() []FlagSpec {
	return []FlagSpec{
		strFlag("output", "另存目标；与 --in-place 必须且只能选择一个"),
		boolFlag("in-place", "明确同意修改原文件；核心保存器先创建备份"),
		boolFlag("overwrite", "明确同意替换已存在的另存目标；先创建备份，不可与 --in-place 同用"),
		strFlag("expected-hash", "读取时原始文件的 SHA256；不匹配则拒绝操作，保存时再次核验"),
		boolFlag("dry-run", "执行和验证操作，但不写文件；仍必须指定 output 或 in-place"),
	}
}
func commandSpecs() []CommandSpec {
	specs := []CommandSpec{
		{Name: "new", Description: "创建一个新导图，默认拒绝覆盖现有文件", Flags: []FlagSpec{strFlag("output", "必填：新 .xmind 文件路径"), strFlag("title", "根主题标题；省略为 中心主题"), boolFlag("overwrite", "替换现有目标，保存前备份")}, Result: "保存结果 path、hash、backup（如有）", Examples: []string{`xmind-lite new --title "项目计划" --output "计划.xmind"`}},
		{Name: "inspect", Description: "查看文件哈希、每张图的主题数量和兼容性警告", Arguments: fileArgument(), Result: "hash、sheets[{id,title,rootID,nodeCount,structuralReadOnly}]、warnings", Examples: []string{`xmind-lite inspect "计划.xmind"`}},
		{Name: "tree", Description: "获取完整主题树；不丢弃源文档中的未展示数据", Arguments: fileArgument(), Flags: []FlagSpec{strFlag("sheet", "可选：只返回这张图的 ID")}, Result: "hash、document:{sheets,warnings}；画布含structure/theme；主题含 id、title、children、style、note、href、labels、image；画布含 relationships、boundaries、summaries", Examples: []string{`xmind-lite tree "计划.xmind"`}},
		{Name: "get", Description: "按稳定主题 ID 查找一个主题（含子树）", Arguments: append(fileArgument(), ArgumentSpec{Name: "id", Description: "主题 ID", Required: true, Alternative: "--id"}), Flags: []FlagSpec{strFlag("id", "主题 ID；可替代第二个位置参数")}, Result: "hash、sheet、parent（根为 null）、node", Examples: []string{`xmind-lite get "计划.xmind" "node-id"`}},
		{Name: "search", Description: "按标题中的文字查找主题，不使用正则表达式", Arguments: append(fileArgument(), ArgumentSpec{Name: "query", Description: "非空搜索文字", Required: true, Alternative: "--query"}), Flags: []FlagSpec{strFlag("query", "搜索文字；可替代第二个位置参数"), boolFlag("case-sensitive", "区分英文字母大小写；默认不区分")}, Result: "hash、matches[{sheet,parent,id,title}]、count", Examples: []string{`xmind-lite search "计划.xmind" "测试"`}},
		{Name: "add", Description: "增加子主题；指定 ID 后可在同批后续操作中引用", Arguments: fileArgument(), Flags: append([]FlagSpec{strFlag("parent", "必填：父主题 ID"), strFlag("title", "必填：新主题标题，可以为空字符串"), strFlag("id", "可选：新主题唯一 ID；省略由核心生成"), indexFlag()}, editFlags()...), Result: "hash（原始文件）、changes、dryRun；实际写入还有 save", Examples: []string{`xmind-lite add "计划.xmind" --parent root-id --id task-1 --title "调试" --output "计划-修改.xmind"`}},
		{Name: "update", Description: "只修改指定主题标题", Arguments: fileArgument(), Flags: append([]FlagSpec{strFlag("id", "必填：主题 ID"), strFlag("title", "必填：新标题，可以为空字符串")}, editFlags()...), Result: "hash、changes、dryRun、save（写入时）", Examples: []string{`xmind-lite update "计划.xmind" --id task-1 --title "已完成" --in-place --expected-hash HASH`}},
		{Name: "move", Description: "移动主题到新父主题下，根主题不可移动", Arguments: fileArgument(), Flags: append([]FlagSpec{strFlag("id", "必填：主题 ID"), strFlag("parent", "必填：新的父主题 ID"), indexFlag()}, editFlags()...), Result: "hash、changes、dryRun、save（写入时）", Examples: []string{`xmind-lite move "计划.xmind" --id task-1 --parent other-id --index 0 --output "调整.xmind"`}},
		{Name: "delete", Description: "删除主题及其全部子主题，根主题不可删除", Arguments: fileArgument(), Flags: append([]FlagSpec{strFlag("id", "必填：主题 ID")}, editFlags()...), Result: "hash、changes、dryRun、save（写入时）", Examples: []string{`xmind-lite delete "计划.xmind" --id task-1 --output "删除预览.xmind" --dry-run`}},
		{Name: "apply", Description: "一次性执行 JSON 操作；任一步失败均不保存", Arguments: fileArgument(), Flags: append([]FlagSpec{strFlag("patch", "UTF-8 JSON 文件；省略则读取标准输入，最多16 MiB")}, editFlags()...), Result: "hash、changes、dryRun、save（写入时）", Examples: []string{`xmind-lite apply "计划.xmind" --patch "操作.json" --output "计划-修改.xmind"`, `xmind-lite apply "计划.xmind" --output "计划-修改.xmind" < "操作.json"`}},
		{Name: "export", Description: "将现有导图安全另存为原生 .xmind，不进行树投影转换", Arguments: fileArgument(), Flags: []FlagSpec{strFlag("output", "必填：另存目标；不能与原文件相同"), boolFlag("overwrite", "替换现有目标前备份"), strFlag("expected-hash", "原始文件 SHA256；不匹配则拒绝"), boolFlag("dry-run", "验证输入和目标，不写文件")}, Result: "hash、dryRun、save（写入时）", Examples: []string{`xmind-lite export "计划.xmind" --output "计划-副本.xmind"`}},
		{Name: "gui", Description: "启动仅限本机访问的图形界面；不输出 JSON 成功信息", Flags: []FlagSpec{strFlag("addr", "监听地址，默认 127.0.0.1:0；仅允许本机回环地址"), boolFlag("no-browser", "只启动服务，不自动打开浏览器"), strFlag("profile-dir", "可选：本机恢复/最近记录目录，默认用户缓存目录；隔离验收时使用独立临时目录")}, Result: "地址写入标准错误；服务停止后退出", Examples: []string{`xmind-lite gui`, `xmind-lite gui --no-browser --addr 127.0.0.1:8787`}},
		{Name: "help", Description: "参数和操作格式说明；--json 返回完整机器可读帮助", Arguments: []ArgumentSpec{{Name: "command", Description: "可选：指定命令", Required: false}}, Flags: []FlagSpec{boolFlag("json", "返回结构化的完整帮助；默认返回中文文字")}, Result: "机器帮助或 text", Examples: []string{`xmind-lite help --json`, `xmind-lite help apply --json`}},
		{Name: "version", Description: "查看程序版本", Flags: []FlagSpec{boolFlag("json", "结构化版本输出（版本本来就使用 JSON）")}, Result: "version", Examples: []string{`xmind-lite version`}},
	}
	for i := range specs {
		if specs[i].Arguments == nil {
			specs[i].Arguments = []ArgumentSpec{}
		}
		if specs[i].Flags == nil {
			specs[i].Flags = []FlagSpec{}
		}
		if specs[i].Constraints == nil {
			specs[i].Constraints = []string{}
		}
		for j := range specs[i].Flags {
			f := &specs[i].Flags[j]
			if (specs[i].Name == "new" || specs[i].Name == "export") && f.Name == "output" {
				f.Required = true
			}
			if (specs[i].Name == "add" || specs[i].Name == "update" || specs[i].Name == "move" || specs[i].Name == "delete") && strings.HasPrefix(f.Description, "必填") {
				f.Required = true
			}
		}
		switch specs[i].Name {
		case "add", "update", "move", "delete", "apply":
			specs[i].Constraints = []string{"必须且只能指定 --output 或 --in-place，即使 --dry-run 也不例外", "--overwrite 不得与 --in-place 同用", "省略 --overwrite 不会覆盖另存目标；原地保存和覆盖保存均创建备份", "--output 不得指向输入文件（同一文件的别名也拒绝）", "未知结构或引用按核心保护规则限制结构修改；内容和格式可单独编辑；根主题不能移动或删除"}
		}
	}
	return specs
}
func lookupSpec(name string) (CommandSpec, bool) {
	for _, s := range commandSpecs() {
		if s.Name == name {
			return s, true
		}
	}
	return CommandSpec{}, false
}
func machineHelp(selected string) any {
	specs := commandSpecs()
	if selected != "" {
		s, _ := lookupSpec(selected)
		specs = []CommandSpec{s}
	}
	return map[string]any{
		"program": "xmind-lite", "version": Version, "commands": specs,
		"syntax":    []string{"xmind-lite COMMAND [位置参数] [--参数 值]", "参数可以放在位置参数前后；也支持 --name=value", "布尔参数省略值表示 true；指定 false 必须用 --name=false", "-- 后全部视为位置参数，可用于以短横线开头的路径", "未知、重复和不属于当前命令的参数一律报错；不支持短参数或命令别名", "无参数启动等同 gui；help 必须显式指定"},
		"output":    map[string]any{"success": map[string]any{"ok": true, "data": "命令结果"}, "error": map[string]any{"ok": false, "error": map[string]string{"code": "稳定错误代码", "message": "中文说明"}}, "streams": "成功 JSON 写 stdout；错误 JSON 写 stderr；GUI 的启动地址由服务写 stderr，无成功 JSON"},
		"exitCodes": map[string]string{"0": "成功", "1": "输出失败或内部错误", "2": "命令、参数或操作 JSON 格式错误", "3": "输入文件读取/解析失败，或补丁读取失败", "4": "哈希/目标冲突、安全保存失败", "5": "主题操作失败（事务不保存）", "6": "GUI 启动或运行失败"},
		"limits":    map[string]int{"archiveBytes": 64 << 20, "expandedBytes": 128 << 20, "contentBytes": 16 << 20, "patchBytes": 16 << 20, "operationsPerBatch": 2000, "topics": 20000, "depth": 128},
		"operationSchema": map[string]any{
			"inputForms":   []string{`{"operations":[OPERATION,...]}`, `[OPERATION,...]`},
			"encoding":     "UTF-8（支持 BOM），中文原样保留；至少1个、最多2000个操作；禁止尾随内容、未知字段、null 操作、错误类型、无关字段；format.style属性值null清理该覆盖，content.image:null清除图片",
			"styleSchema":  styleSchema(),
			"contentRules": []string{"content修改备注、链接、标签和图片；缺省字段保持原样", "图片为PNG/JPEG/GIF的base64 data URL，最多8 MiB，image:null删除", "relationship/boundary/summary使用显式唯一ID，先tree查询节点和对象", "boundary/summary的start/end为父节点attached子节点的0起闭区间"},
			"operations": append([]any{
				map[string]any{"op": "add", "required": map[string]string{"op": "add", "parent": "非空父主题ID", "title": "字符串，允许空"}, "optional": map[string]string{"id": "非空且唯一的新ID", "index": "非负整数，省略追加"}},
				map[string]any{"op": "update", "required": map[string]string{"op": "update", "id": "非空主题ID", "title": "字符串，允许空"}},
				map[string]any{"op": "move", "required": map[string]string{"op": "move", "id": "非空主题ID", "parent": "非空新父主题ID"}, "optional": map[string]string{"index": "非负整数，省略追加"}},
				map[string]any{"op": "delete", "required": map[string]string{"op": "delete", "id": "非空主题ID"}},
			}, extendedOperationSchemas()...),
			"rules":   []string{"所有操作按顺序执行，一次提交；任一步失败均不保存", "add 指定的 id 可在同批后续 parent/id 中引用", "主题 ID 从 tree/get/search 查询；不是标题或路径", "画布 ID 从 inspect/tree 查询；sheet-add 可指定ID供同批结构/主题操作使用", "format仅修改style中给出的属性；null清理该属性，reset:true清理已支持覆盖而保留未知属性", "布局map/right/left/org；主题blue/green/mono/pastel；theme.reset:true清理已支持手工格式", "index 从0开始，合法范围由核心检查", "原始未知资源和字段由核心保留；投影不代表原生文件全部内容"},
			"example": `{"operations":[{"op":"add","id":"task-1","parent":"ROOT_ID","title":"中文任务"},{"op":"update","id":"task-1","title":"修改后的中文"}]}`,
		},
		"compatibility": "支持现代 JSON XMind；旧版 XML-only 拒绝。复杂结构可读、标题可编辑，部分图禁用结构修改；不承诺所有 XMind 功能完全无损。读失败不会自动生成新文档。",
	}
}
func textHelp(selected string) string {
	specs := commandSpecs()
	if selected != "" {
		s, _ := lookupSpec(selected)
		specs = []CommandSpec{s}
	}
	var b strings.Builder
	b.WriteString("XMind Lite：离线查看和安全修改现代 .xmind 文件。\n无参数启动图形界面。AI 请先运行 xmind-lite help --json。\n")
	for _, s := range specs {
		b.WriteString("\n" + s.Name + " — " + s.Description + "\n")
		for _, a := range s.Arguments {
			b.WriteString("  " + a.Name + "：" + a.Description + "\n")
		}
		for _, f := range s.Flags {
			b.WriteString("  --" + f.Name + "：" + f.Description + "\n")
		}
		for _, c := range s.Constraints {
			b.WriteString("  规则：" + c + "\n")
		}
		for _, e := range s.Examples {
			b.WriteString("  示例：" + e + "\n")
		}
	}
	return b.String()
}

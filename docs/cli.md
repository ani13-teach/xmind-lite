# XMind Lite 命令行使用说明

XMind Lite 是单个离线程序。Windows 双击程序，或运行不带参数的 `xmind-lite`，会打开图形界面。这里的命令行用于自动查看、搜索和修改导图，尤其适合由 AI 工具调用。

支持现代、内部使用 JSON 保存内容的 `.xmind` 文件。旧版仅含 XML 的 XMind 文件会明确拒绝，不会擅自转换。复杂结构可以读取、修改标题与受支持的格式，但部分画布不能增加、移动、复制或删除主题。未展示的原始字段、图片等资源由核心保存器保留；不承诺所有 XMind 功能完全兼容。重要文件请先用副本，并在原版 XMind 中核对结果。

## 先查看帮助

```text
xmind-lite help
xmind-lite help --json
xmind-lite help apply --json
xmind-lite version
```

`help --json` 完整列出所有命令的位置参数、允许的选项、必填条件、示例、输出字段、操作格式、退出码和大小限制。AI 不需要阅读源码即可发现接口。`help COMMAND --json` 只列出该命令，但保留公共约定和批量操作格式。

## 输入和输出约定

路径、标题含空格时加双引号。允许在路径等位置参数**之后**写选项，也允许 `--name=value`。

```text
xmind-lite tree "我的计划.xmind" --sheet SHEET_ID
xmind-lite update "我的计划.xmind" --id NODE_ID --title "中文新标题" --output "我的计划-修改.xmind"
```

- 不接受未知选项、重复选项或不属于当前命令的选项。例如 `delete --title ...`、`inspect --in-place` 会报错，而不是忽略。
- 不支持短选项或命令别名。以 `--` 开始的值可用 `--title=--特殊标题`；以短横线开头的输入路径可放在参数终止符 `--` 后。终止符后所有内容均作为位置参数。
- 布尔选项直接出现表示开启，例如 `--dry-run`。关闭必须使用 `--dry-run=false`；不能写 `--dry-run false`。
- 标题可以是空字符串，使用 `--title=""` 或 `--title=`。主题 ID、父主题 ID、文件路径和搜索文字不能空。
- 所有普通命令的成功结果以 JSON 写入标准输出（stdout，即供下一步程序读取的结果通道）：

```json
{"ok":true,"data":{"version":"0.1.0"}}
```

- 失败时标准输出为空，错误 JSON 写入标准错误（stderr，即错误信息通道），同时返回非零退出码：

```json
{"ok":false,"error":{"code":"INVALID_ARGUMENT","message":"必须且只能指定 --output FILE 或 --in-place"}}
```

- `help` 默认的文字说明也装在 `data.text` 中；加 `--json` 则返回结构化说明。
- `gui` 不写成功 JSON。服务器把访问地址写到标准错误，关闭服务后命令才结束。不能把 GUI 的地址当成错误 JSON 解析。

## 查看导图和定位主题

```text
xmind-lite inspect "计划.xmind"
xmind-lite tree "计划.xmind"
xmind-lite get "计划.xmind" NODE_ID
xmind-lite get "计划.xmind" --id NODE_ID
xmind-lite search "计划.xmind" "测试"
xmind-lite search "计划.xmind" --query "测试" --case-sensitive
```

| 命令 | 返回内容 |
| --- | --- |
| `inspect FILE` | 文件 `hash`、各画布 ID/标题/根主题 ID/主题数量、是否禁止结构调整、兼容性警告 |
| `tree FILE [--sheet ID]` | 文件 `hash` 和主题树 `document`；子主题数组按原顺序返回 |
| `get FILE ID` | 文件 `hash`、所在画布 `sheet`、父主题 `parent`（根主题为 `null`）、主题 `node`（含子树） |
| `search FILE QUERY` | 文件 `hash`、所有标题匹配结果 `matches`、数量 `count` |

ID 是文件中的稳定编号，不是标题或层级路径。先用 `tree`、`get`、`search` 查询，再按 ID 修改。搜索默认不区分英文大小写，使用包含关系，不使用正则表达式。文件读取失败时**不会**自动创建新导图。

## 新建和安全另存

```text
xmind-lite new --title "项目计划" --output "项目计划.xmind"
xmind-lite export "项目计划.xmind" --output "项目计划-副本.xmind"
```

`new` 必须给出 `--output`，省略标题时根主题为“中心主题”。目标已存在时默认拒绝；明确提供 `--overwrite` 才允许替换，而且保存器必须先创建备份。

`export` 基于已有文件进行原生 `.xmind` 另存，不会把界面里的简化主题树重新拼成一个默认文件。必填 `--output`，另存目标不得与输入文件相同（同一文件的其它路径也会拒绝）。可使用 `--overwrite`、`--expected-hash`、`--dry-run`；不接受 `--in-place`。

## 修改前必须选择保存方式

`add / update / move / delete / apply` 均必须且只能选择以下一种：

1. `--output FILE`：生成另一个文件。默认不覆盖已有目标；需要替换时再加 `--overwrite`，保存器先备份目标。
2. `--in-place`：明确同意修改原文件，保存器先备份原文件。不允许再加 `--output` 或 `--overwrite`。

所有修改均支持：

- `--expected-hash HASH`：指定之前读取到的原文件 SHA256（64位十六进制文件指纹），不一致则拒绝。这可以防止 AI 根据旧内容覆盖他人的新修改。可从 `inspect` 等读取命令的 `data.hash` 获取。
- `--dry-run`：预演操作并返回变化，不写文件，也不创建备份。**仍需指定 `--output` 或 `--in-place`**，以明确预期保存位置。预演会校验哈希、输出扩展名、目标冲突与链接路径、主题操作以及生成文件的结构和大小，但不能证明稍后实际写盘一定成功，例如磁盘空间、权限和运行期间其它程序改动仍可能影响保存。

即使没有提供 `--expected-hash`，真正保存时也会把本次读到的原文件哈希传给保存器再核对，避免“读取后到保存前”文件变化造成误覆盖。输入哈希不匹配报 `HASH_MISMATCH`；保存过程中的具体错误代码由核心提供。目标为只读文件时，在创建临时文件或备份前拒绝，返回 `TARGET_READ_ONLY`。其他提交阶段失败可能留下准确的安全备份，原件不会被预先删除。

成功修改的 `data` 含：`hash`（修改前原文件指纹）、`changes`（实际操作和主题 ID）、`dryRun`。真实保存还含 `save.path`、`save.hash`（保存文件指纹）、`save.backup`（创建备份时的路径）。下一次针对已保存文件操作，应使用新的 `save.hash` 或重新 `inspect`，不要重复使用旧哈希。

## 单项修改

把下面的 `ROOT_ID / NODE_ID / PARENT_ID / HASH` 替换为实际查询结果。

```text
xmind-lite add "计划.xmind" --parent ROOT_ID --id ai-task-1 --title "中文任务" --index 0 --output "计划-修改.xmind"
xmind-lite update "计划.xmind" --id NODE_ID --title "新的中文标题" --output "计划-修改.xmind" --expected-hash HASH
xmind-lite move "计划.xmind" --id NODE_ID --parent PARENT_ID --index 0 --output "计划-调整.xmind"
xmind-lite delete "计划.xmind" --id NODE_ID --output "计划-删除.xmind" --dry-run
xmind-lite update "计划.xmind" --id NODE_ID --title "已完成" --in-place --expected-hash HASH
```

- `add` 必须给父主题和标题；新 ID 可选，省略时自动生成。
- `update` 只修改标题，必须给 ID 和标题。
- `move` 必须给 ID 和新父主题，不能移动根主题、移到自身/后代之下或跨画布移动。
- `delete` 删除该主题及其全部子主题，不能删除根主题。
- `index` 是从 **0** 开始的位置，只用于 `add`、`move`；省略追加到末尾。移动时的位置按移出旧位置后的新父主题子列表计算。

## 批量操作：一次成功，或完全不保存

`apply FILE` 接受 UTF-8 JSON，可从标准输入读取，也可指定 `--patch FILE`。指定补丁文件后不读取标准输入。支持 UTF-8 BOM，禁止本地 ANSI 编码，禁止尾随内容和重复字段。

两种输入格式等价：

```json
{"operations":[{"op":"update","id":"NODE_ID","title":"中文标题"}]}
```

```json
[{"op":"update","id":"NODE_ID","title":"中文标题"}]
```

| 操作 | 必填字段 | 可选字段 |
| --- | --- | --- |
| 增加 | `op:"add"`、`parent`、`title` | `id`、`index` |
| 改标题 | `op:"update"`、`id`、`title` | 无 |
| 移动 | `op:"move"`、`id`、`parent` | `index` |
| 删除 | `op:"delete"`、`id` | 无 |
| 修改格式 | `op:"format"`、`id` | `style`、`reset`，至少style或reset:true |
| 复制分支 | `op:"copy"`、`id`、`parent` | `index` |
| 新增画布 | `op:"sheet-add"` | `id`、`title`、`structure` |
| 重命名画布 | `op:"sheet-update"`、`id`、`title` | 无 |
| 删除画布 | `op:"sheet-delete"`、`id` | 无 |
| 复制画布 | `op:"sheet-copy"`、`id` | `title` |
| 画布排序 | `op:"sheet-move"`、`id`、`index` | 无 |
| 修改结构 | `op:"structure"`、`id`、`structure` | 无 |
| 修改主题 | `op:"theme"`、`id`、`theme` | `reset` |

字符串字段必须是字符串。`title` 允许空字符串，其它必填字符串及显式给出的新 `id` 不允许空；`index` 必须是非负整数；操作顶层不接受 `null`、未知字段或与该操作无关的字段；format.style内的属性值可为null，表示清除此属性覆盖。一次至少1项、最多2000项操作；输入补丁最多16 MiB。

在 `操作.json` 中保存以下内容，把 `ROOT_ID` 换成真实根主题 ID。先新增指定 ID 的主题，后面可以立刻引用它，不必中途保存或再查询：

```json
{
  "operations": [
    {"op":"add","id":"ai-task-1","parent":"ROOT_ID","title":"中文任务"},
    {"op":"update","id":"ai-task-1","title":"中文任务：已校验"},
    {"op":"add","id":"ai-task-1-child","parent":"ai-task-1","title":"验收子项"}
  ]
}
```

```text
xmind-lite apply "计划.xmind" --patch "操作.json" --output "计划-修改.xmind" --expected-hash HASH --dry-run
xmind-lite apply "计划.xmind" --patch "操作.json" --output "计划-修改.xmind" --expected-hash HASH
```

在 Windows CMD 中，标准输入示例：

```text
xmind-lite apply "计划.xmind" --output "计划-修改.xmind" < "操作.json"
```

AI 程序可直接把 UTF-8 JSON 字节传入子进程标准输入。旧版 Windows PowerShell 的管道可能把中文转成其它编码；不确定编码时优先使用 `--patch` 读取 UTF-8 文件，不要把乱码补丁交给程序。普通读取工具显示中文，不代表其输出管道也是 UTF-8。

整个批次在内存中校验，任何一步失败，均不会保存之前的步骤。保存由核心安全保存器完成，目标存在性、哈希和备份仍会在真正提交时重新核验。

## 内容、关联线、外框和概要

这些能力通过 apply 提交，与界面使用相同的文档核心及保存器。完整字段可用 help apply --json 查询。

| 操作 | 必填字段 | content 字段 |
| --- | --- | --- |
| content | id、content | note、href、labels、image；空对象保持原样 |
| relationship-add | id、parent（画布 ID）、content | from、to、title（可为空字符串） |
| relationship-update | id、content | from、to、title |
| relationship-delete | id | 无 |
| boundary-add / summary-add | id、parent（父主题 ID）、content | start、end、title（可为空字符串） |
| boundary-update / summary-update | id、content | start、end、title |
| boundary-delete / summary-delete | id | 无 |

对象新增的 id 必须唯一；更新和删除使用已有对象 ID。from/to 必须是同画布内可见主题。start/end 是父主题 attached 子主题中从 0 开始的闭区间。结构编辑会维护已识别引用；会拆散范围、留下悬空引用或影响未知引用的操作将被拒绝，整批回滚。

```json
[
  {"op":"content","id":"NODE_ID","content":{"note":"联调前确认接线","href":"https://example.com/spec","labels":["研发","评审"]}},
  {"op":"relationship-add","id":"rel-1","parent":"SHEET_ID","content":{"from":"NODE_A","to":"NODE_B","title":"依赖"}},
  {"op":"boundary-add","id":"boundary-1","parent":"PARENT_ID","content":{"start":0,"end":2,"title":"验证阶段"}},
  {"op":"summary-add","id":"summary-1","parent":"PARENT_ID","content":{"start":0,"end":1,"title":"阶段结论"}}
]
```

note/href 用空字符串清除，labels 用空数组清除。未提供的内容字段保持原样。note 为纯文本；主动修改已有富文本备注时替换为纯文本。href 仅支持 HTTP/HTTPS，程序不自动访问。

image 使用 {"data":"data:image/png;base64,...","width":160,"height":90}；data 也支持 image/jpeg、image/gif，单张最多 8 MiB，核心验证实际格式、像素和解码结果。image:null 清除主题图片；不接受 SVG、HTML、网络 URL、本机文件路径。tree/get 返回资源名和尺寸，资源字节保留在原生 .xmind 中。

GUI 支持 SVG/PNG 当前画布、全部画布和选中分支导出。CLI export 继续只生成原生 .xmind。

## 图形界面

```text
xmind-lite
xmind-lite gui
xmind-lite gui --no-browser --addr 127.0.0.1:8787
```

默认地址 `127.0.0.1:0`，由系统分配空闲端口，并自动打开浏览器。`--no-browser` 禁止自动打开浏览器。只允许本机回环地址，不接受 `0.0.0.0` 或向局域网公开的地址。浏览器窗口关闭不等于程序服务停止；使用界面里的“退出程序”结束服务。0.2版保存/另存为由Windows本机对话框授权并真实写盘，导出副本仍只下载。支持完整本机恢复与最近文件；可用 `--profile-dir DIR` 指定独立缓存目录，默认用户本机缓存。关闭文档不停止服务，缓存目录只允许一个实例。

## 稳定退出码

退出码表示失败阶段；`error.code` 提供更具体原因，不要根据中文错误句子判断业务逻辑。

| 退出码 | 意义 |
| --- | --- |
| 0 | 成功 |
| 1 | 结果写出失败或内部错误 |
| 2 | 未知命令、错误参数、错误操作 JSON 格式 |
| 3 | 导图读取/解析失败，或补丁读取失败 |
| 4 | 哈希不匹配、目标冲突、备份或安全保存失败 |
| 5 | 主题/画布不存在，或主题操作被核心拒绝 |
| 6 | GUI 启动或运行失败 |

常见 CLI 错误代码：`UNKNOWN_COMMAND`、`INVALID_ARGUMENT`、`INVALID_PATCH`、`PATCH_READ_FAILED`、`HASH_MISMATCH`、`OUTPUT_EXISTS`、`IN_PLACE_REQUIRED`、`INVALID_TARGET`、`OUTPUT_FAILED`。核心已提供的稳定错误代码原样传递，例如 `LEGACY_FORMAT`、`NODE_NOT_FOUND`、`ROOT_PROTECTED`、`STRUCTURE_READ_ONLY`。失败结果不包含一个假造的新导图。

## 0.2 扩展操作

新增能力通过apply操作调用，不另造与GUI不一致的数据格式。style支持字体/字号/粗斜体/下划线/文本和背景颜色/边框/形状/宽度/连线，完整键、类型、范围、枚举通过help --json中的styleSchema发现。颜色为#RRGGBB；置null清理单项覆盖，reset:true清理已支持覆盖，不删除未知属性。

structure是map/right/left/org，theme是blue/green/mono/pastel。theme默认保留手工格式；reset:true清理已支持的手工覆盖。sheet-*的id为画布ID，不是根主题ID；copy的id是源节点ID。copy与sheet-copy返回changes中的新ID，全套节点ID重建。复杂引用不允许的复制会拒绝，不强行删字段。

```json
{"operations":[
  {"op":"format","id":"NODE_ID","style":{"fontSize":22,"bold":true,"fillColor":"#dbeafe","lineShape":"elbow"}},
  {"op":"sheet-add","id":"ai-sheet-2","title":"AI画布","structure":"org"},
  {"op":"theme","id":"ai-sheet-2","theme":"green"},
  {"op":"structure","id":"SHEET_ID","structure":"map"}
]}
```

## 工程验证说明

CLI 测试位于 `internal/cli/args_test.go` 和 `internal/cli/run_test.go`。覆盖参数位置、未知/无关/重复参数、错误输出通道和退出码、UTF-8 批处理、批内新 ID 引用、预演不写文件、错误批次不保存、原地/覆盖备份与读取失败。

核心与服务器现已整合。复验可运行 `go test ./internal/cli ./cmd/xmind-lite`。单独的参数解析和帮助发现测试不依赖核心/服务器，可在项目目录中运行 `go test internal/cli/args.go internal/cli/help.go internal/cli/args_test.go`。最终已执行的验证结果见 verification.md；测试代码不等于所有 XMind 版本兼容。

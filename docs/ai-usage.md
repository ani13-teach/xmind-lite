# 给 AI 代理的调用约定

使用此工具编辑本地 XMind 文件，不要模拟鼠标操作，也不要用简化文字重新生成整份文件。

## 最小工作流程

1. 使用程序的绝对路径启动子进程，执行 help --json 发现参数和操作格式。
2. inspect 或 tree 读取文件指纹、画布和节点编号。
3. 用稳定节点 ID 定位；标题可能重复，不可用标题代替编号。
4. apply 提交 UTF-8 JSON 批量操作，优先保存到新的 .xmind 路径。
5. 带上读取时获得的 --expected-hash。
6. 先 --dry-run，再使用相同补丁正式保存。
7. 检查退出码和返回的 ok；成功后使用 save.path、save.hash 或重新读取新文件核实。
8. 不要自动降级去除图片、关联线、概要或未知字段，也不要在失败后改成另一个空文档覆盖原件。

正常 CLI stdout 是 JSON；失败 JSON 走 stderr。gui 命令例外，其 stderr 是本机服务地址与说明，不应作为编辑命令调用。

## 调用方式

优先使用子进程参数数组，不拼接 shell 命令字符串。中文标题和路径按 UTF-8 处理；补丁通过子进程 stdin 写入 UTF-8 字节，或保存 UTF-8 文件后使用 --patch。

编辑命令必须给 --output 新文件路径或显式 --in-place。--in-place 会创建备份；替换已有另存目标需显式 --overwrite，也会备份。默认不覆盖。

apply 操作字段：

| 操作 | 必填 | 可选 |
|---|---|---|
| add | op、parent、title | id、index |
| update | op、id、title | 无 |
| move | op、id、parent | index |
| delete | op、id | 无 |

index 从 0 开始，省略表示末尾。移动索引按照节点移出后的目标列表计算。
指定 add.id 后，后续同一批操作可引用这个新 ID；ID 不可与现有节点或画布重复。
一批失败时不提交任何文件修改；不要把 dry-run 成功描述为真实保存成功。

示例操作对象（ROOT_ID 要替换为真实编号）：

```json
{"operations":[
  {"op":"add","id":"ai-task-1","parent":"ROOT_ID","title":"验证任务"},
  {"op":"add","parent":"ai-task-1","title":"测试导出文件"},
  {"op":"update","id":"ai-task-1","title":"验证任务：进行中"}
]}
```

## 不能忽略的拒绝结果

- LEGACY_FORMAT / UNSUPPORTED_VERSION：格式尚未支持，停止修改并告诉用户。
- STRUCTURE_READ_ONLY：含复杂结构或未知引用。允许改标题，不要绕过结构保护。
- HASH_MISMATCH / HASH_CONFLICT / SOURCE_CHANGED：重新读取当前文件，重新确认修改范围，不要直接重试旧补丁。
- OUTPUT_EXISTS / IN_PLACE_REQUIRED：需要换输出路径或获得明确覆盖意图。
- FILE_BUSY：可能有其他编辑任务，不能擅自删除锁文件。
- INVALID_ARCHIVE / INVALID_CONTENT：文件或编码不合法，原件不应被修改。
- TARGET_READ_ONLY：目标文件只读，另存为新文件，不要自行更改用户文件权限。
- COMMIT_FAILED / BACKUP_FAILED：保存失败，检查备份和原文件状态；不要当作成功。

0.2还支持格式、主题、结构和画布操作：通过apply里的format/copy/sheet-add/update/delete/copy/move/structure/theme调用，先用help --json发现具体字段与styleSchema；画布操作的id是画布ID。format的style只覆盖给出的属性，属性null清除单项覆盖，reset:true清理已支持覆盖。theme默认保留手工格式，reset:true清理已支持手工覆盖。布局map/right/left/org，主题blue/green/mono/pastel。copy返回新根ID，sheet-copy返回新画布ID，不会复用旧ID。

内容通过 content 操作修改，字段为 note（纯文本备注）、href（HTTP/HTTPS）、labels（字符串数组）、image（data URL、显示 width/height）。未提供的字段保留原样，image:null 清除图片。图片只接受经过解码验证的 PNG/JPEG/GIF，单张最多 8 MiB，不读取网络或本机文件路径。

关联线、外框、概要分别使用 relationship/boundary/summary-add、-update、-delete。关联线新增的 parent 是画布 ID，content.from/to 是同画布节点 ID；外框和概要新增的 parent 是父主题 ID，content.start/end 是从 0 起的连续同级子主题闭区间。新对象必须提供唯一 id；更新和删除用对象 id。先用 help --json 查看当前 schema。

tree/get 返回节点的 note、href、labels、image；tree 还返回画布的 relationships、boundaries、summaries。空字段可省略。图片资源仍在原生压缩包中，JSON 输出不附带图片字节。图标、通用附件、自由主题及未知字段继续保留，不得擅自删除。SVG/PNG 在图形界面导出，CLI export 保持导出原生 .xmind。

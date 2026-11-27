# XMind Lite

离线查看和编辑现代 `.xmind` 文件的本机工具，提供浏览器界面和命令行。独立开发，与 XMind 官方无隶属关系。

## 使用

Windows 便携包解压后运行 `xmind-lite.exe`。程序在本机启动服务并打开浏览器；终端窗口需要保持运行，退出时使用页面内的“退出程序”。运行成品无需安装 Go、Node.js 或 Python。

- 新建、打开文件，编辑主题、大纲和多个画布。
- 添加、移动、复制和删除分支，支持撤销／重做。
- 左侧大纲与搜索、中央导图、右侧属性、底部画布与缩放；两侧面板可收起。
- 编辑纯文本备注、HTTP／HTTPS 链接、标签和 PNG／JPEG／GIF 图片。
- 创建、修改和删除关联线、概要与外框，支持撤销。
- 调整主题结构、文字、颜色、边框和连线。
- 搜索和替换，平移、缩放与缩略图导航。
- 导出 SVG／PNG，支持当前画布、全部画布和选中分支。
- 保存、另存为、导出副本和异常退出恢复。

## 保存与恢复

`Ctrl+S` 保存到本人选定的文件；第一次保存需选择位置。覆盖已有文件前会确认并创建 `.bak` 备份。浏览器上传的文件需要重新选择保存位置。

自动恢复包与最近文件记录保存在 `%LOCALAPPDATA%\XMindLite`。异常退出后可恢复编辑内容，恢复后首次保存需重新选择目标。数据留在本机，不使用账号或云端服务。

## 命令行

~~~powershell
.\xmind-lite.exe help --json
.\xmind-lite.exe new --title "项目计划" --output "计划.xmind"
.\xmind-lite.exe inspect "计划.xmind"
.\xmind-lite.exe tree "计划.xmind"
~~~

修改命令需明确指定另存目标或原地保存；批量操作支持 `--dry-run` 预演和文件哈希检查。`apply` 支持主题格式、分支复制、画布管理、结构与主题设置，以及 `content` 和关联线／外框／概要操作。参数见[命令行说明](docs/cli.md)，助手调用见[AI 使用约定](docs/ai-usage.md)。

## 格式支持

支持内部使用 `content.json` 的现代 XMind ZIP 文件。旧版 XML-only、加密文件和未知格式版本会被拒绝。

备注以纯文本编辑，修改已有富文本备注时转为纯文本。图片支持 PNG／JPEG／GIF，单张最多 8 MiB；不支持 SVG、HTML、网络图片和本机路径引用。通用附件、图标和自由主题的原始数据保留，当前未提供编辑入口。复杂引用与未知扩展会限制部分结构编辑。

PNG 导出上限为单边 16384 像素、总计 4200 万像素，超出时可改用 SVG 或缩小选区。暂未提供 PDF 导出。

单文件压缩体积上限 64 MiB、展开总量 128 MiB，最多 128 张画布、20000 个主题和 128 层。首次编辑重要文件时使用副本；原版 XMind 的打开与回存兼容验收尚未完成。

## 构建

需要 Go 1.26 及以上版本，以及 Node.js／npm。Go 生产代码仅使用标准库；前端依赖版本固定在 `package-lock.json`，构建后离线运行，无需 CDN。

~~~bat
git clone https://github.com/ani13-teach/xmind-lite.git
cd xmind-lite
build.cmd
~~~

`build.cmd` 安装所需前端依赖，运行 `npm run build`、Go 测试与检查，再生成 `dist/xmind-lite.exe`。手动安装依赖可使用 `npm ci --ignore-scripts`。Windows PowerShell 中运行 `.\package.ps1` 整理便携包。

~~~sh
go test ./...
go vet ./...
~~~

浏览器、文件对话框和 SDK 的测试入口见[验证记录](docs/verification.md)。

## 许可证

项目代码采用 [MIT](LICENSE)。画布基于 [simple-mind-map](https://github.com/wanglin2/mind-map)（MIT），依赖清单见 [package.json](package.json)。第三方许可证见 [THIRD_PARTY_LICENSES.txt](internal/server/web/THIRD_PARTY_LICENSES.txt)，便携包附同名文件。XMind 名称和文件格式相关权利归其各自权利人所有。

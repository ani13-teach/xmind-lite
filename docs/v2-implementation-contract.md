# V2 实施契约（覆盖旧契约的界面/扩展部分）

## 范围
实现 gui-feature-plan.md 第一轮A+B：完整工具栏、直接文字编辑、节点＋、右键、拖拽、框选/多选、剪切复制粘贴、大纲独占模式、搜索替换、画布CRUD/复制排序、真实保存/另存、本机恢复、格式/格式刷、四种布局/四种主题、缩放导航。备注/图片/关联/边界/概要等第二轮不放假按钮。保持无框架、离线、单Go程序。

## 文件所有权
核心代理：internal/core（可修改 document.go/types.go/save.go 等）。服务代理：internal/server/*.go（不改 web），本机文件对话框、恢复、保存测试。界面代理：internal/server/web（不改Go）。父代理：internal/cli、docs、端到端测试与打包。禁止跨区修改，发现接口问题向父代理报告。

## 共用核心冻结接口
原来的 add/update/move/delete 不变。Operation 新增：Style map[string]any `style`、Structure string `structure`、Theme string `theme`、Reset bool `reset`。
新增操作（通过同一个Apply事务提交）：
- format: id节点，style仅给要变的属性；reset:true重置工具支持的节点覆盖，不删除未知属性；style允许属性置null表示清除此覆盖。
- copy: id源分支，parent目的节点，index可选，复制全分支并重建ID；Change.ID返回复制后的根ID。仅安全结构允许，不破坏资源、未知字段；保守拒绝复杂引用/受限画布。
- sheet-add: title可选、id可指定新画布ID、structure可选；Change.ID返回新画布ID。
- sheet-update: id画布、title必填。
- sheet-delete: id画布，最后一张不可删；未知跨画布引用时拒绝。
- sheet-copy: id源画布、title可选；Change.ID返回新ID，重建全套节点ID，受限引用拒绝。
- sheet-move: id画布、index必填，移出后位置从0算。
- structure: id画布、structure=map/right/left/org；写入原生structureClass（org为org.xmind.ui.org-chart.down），未知结构不直接清除。
- theme: id画布、theme=blue/green/mono/pastel；reset:true可清理已支持手工覆盖；reset:false保留手工覆盖。建立真实原生theme/topicStyles，不加私有顶层字段。
新建默认map（左右思维导图），原导入默认按已知structureClass解析，不认识时保守right并报告限制。
SheetView新增 Structure string、Theme string；NodeView新增 Style map[string]any（受支持属性的节点覆盖，不是解析完整未知对象；缺省用{}）。界面需要从sheet主题默认样式与节点Style合并计算样式。
Style键：fontFamily(string<=200), fontSize(number 8..72), bold/italic/underline(bool), textColor/fillColor/borderColor/lineColor(#RRGGBB), borderWidth/lineWidth(number 0..12), shape(rounded/rect/ellipse/diamond), align(left/center/right), width(number 60..600), lineStyle(solid/dashed), lineShape(curve/straight/elbow)。严格拒绝未知属性/错误类型/不合法范围；映射原生XMind样式字段。未知原始属性保留。
核心新增 BindSource(path string, expectedHash string) error：仅把内存快照绑定到已经验证指纹的普通源文件；保留快照自身raw/archive/sheets及资源，不用源文件覆盖当前编辑。需要单独sourceHash记录，使恢复/撤销后的快照Hash和磁盘指纹可不同。checkSource在绑定后用sourceHash，未绑定时兼容原CLI Hash行为。每次保存后服务重新BindSource到新Hash；CLI原用法不能改变。验证失败不改变绑定。原有稳定Hash仍是快照raw的指纹。
核心所有新增字段/操作严格白名单，修改全部在clone上校验。未知引用保护不得一刀切移除；新增支持org后解除仅因org布局导致的限制。

## 服务HTTP冻结协议
保留现有 GET /api/document、POST /api/new /api/open /api/apply /api/undo /api/redo /api/shutdown、GET /api/export。token/Host/Origin检查不变。所有写入/替换请求expectedRevision必填（首次new/open无doc仍可兼容旧逻辑）。apply用核心Operation，无UI专用数据格式。
Session新增：path(string，仅已授权的磁盘目标，否则空)、savedAt(string ISO或空)、canSave(bool，已有目标)、recoveryAvailable(bool)、recoveryError(string可选)、recentFiles(array {name,path})。dirty仍绑定真实持久保存，不因下载清除。新建/open上传清空path。
新增接口（POST JSON，凭证/版本检查）：
- /api/files/open {expectedRevision}: Windows原生选择文件；取消返回 {cancelled:true}，成功返回Session。打开不直接授权自动覆盖原件；canSave=false/path空，服务保存来源的指纹/路径以便冲突检查。filename正常显示。
- /api/files/recent {expectedRevision,path}: 只可打开服务自己记录的最近路径，不能接受任意路径；成功同open。
- /api/save {expectedRevision,saveAs?:bool}: 首次/另存弹原生保存对话框，明确选择覆盖有系统提示；已有已授权目标CtrlS直接安全保存。没有任意path参数。成功返回Session；失败保持dirty；取消 {cancelled:true}。保存保持undo/redo，baseline应为已保存的当前包指纹；服务锁期间不接受其他编辑，savedAt真实成功后更新。
- /api/recovery/status {} -> {available:boolean,filename:string,savedAt:string,error?:string}（不含任意文件读权限）
- /api/recovery/restore {expectedRevision} -> Session，恢复为dirty，首次保存须另存/重新确认，不自动覆盖过期源。
- /api/recovery/discard {expectedRevision} -> {available:false}，仅删除本程序自己的恢复文件。
恢复：完整xmind+元信息存到LOCALAPPDATA/XMindLite（非WindowsUserCacheDir），同目录原子更新、权限0600，节流但退出前可落盘。恢复文件写失败不回滚成功编辑，但显式recoveryError，不能假称可恢复。保持最多一个当前未保存恢复包，替换/退出前UI确认；独立服务实例用锁/隔离会话防止相互覆盖，测试禁用系统恢复目录、用t.TempDir注入。最近最多10条，持久仅本机。正常已保存后清当前恢复，无doc启动时不要制造空文档。
本机文件对话框应封装可注入函数用于测试；Windows实现标准库Win32 common dialog，非Windows明确UNSUPPORTED_DIALOG，保留浏览器上传/下载兜底。浏览器下载仍叫“导出副本”，不伪装已保存。
无后台静默覆盖原件。自动覆盖开关可后续；本轮默认自动恢复而不自动覆盖源。

## 界面设计/行为
白底浅灰分隔+统一蓝色（参考图），系统中文字体，统一SVG细线图标，无CDN；沿用8px间距。单排主工具栏含文件、大纲模式、undo/redo、格式刷、插入（本轮仅基本主题操作）、格式、结构/主题、搜索、更多。文件名/dirty可小型第二行或顶栏左部；底部画布tabs＋和缩放，中央画布最大。不要常驻两排编辑文字按钮。左右可折叠面板，窄屏覆盖式；1360/900/560验收。
样式主题默认：blue根#2870ff白字，一级#eff4ff黑字；green根#17846b；mono根#252525；pastel根#8166be。根fontSize28 bold，一级18 bold，其他15；节点默认rounded，边框/连线浅灰。节点Style覆盖优先。格式面板与format操作一致，混合多选显示mixed。格式刷只复制样式，Esc退出。
直接编辑在画布定位的textarea，Enter确认，Shift+Enter换行，Esc取消，中文输入法composition期间Enter不提交；失焦提交需可靠等待，快捷键不抢文字输入。节点＋与折叠按钮分开。
交互：Ctrl多选/框选，去重祖先-后代操作；拖拽目标提示、同级插入位置、不允许环/root；复制分支保留样式。内部剪切粘贴在同文档版本有效，不把旧剪切状态当作最新节点。纯文本粘贴可解析缩进成主题但有大小/节点限制（可后续不先宣称）。
大纲模式可独占编辑区，不是只显示左目录；选中/搜索/拖拽与导图同步。搜索CtrlF，当前/全部画布，替换整批Apply、保留折叠恢复状态。所有状态操作需实际API完成后更新；错误显示中文且保持用户编辑。
每个画布独立折叠/viewport/选中；sheet tabs增改复制删除排序均用核心操作。支持四布局：左右map、right、left、org；左右基于根孩子交错分配视觉方向，原生位置语义以后验证前不承诺完全一样；org上下排布。拖动自动布局改变结构，不保存随意坐标。
画布缩放以光标为锚、平移、适合、100%、百分比输入、定位中心、展开/折叠全部，全屏（浏览器支持），缩略图可在实现可用后显示。无150主题商业限制。
已有功能必须留：打开/拖入、导出、错误保护、结构受限的说明、帮助与退出。退出前保存/放弃/取消；刷新/关闭网页beforeunload加提示，服务端恢复兜底。
可拆assets多个module，服务按安全静态资源白名单/扩展名支持，不伪造假图标/按钮。未实现第二轮不放可点击入口。

## 联调补充（实际实现）
GET /api/recent 返回 {recentFiles,revision,recoveryError}，无文档也可读取版本与最近记录。POST /api/close {expectedRevision,discard?:bool} 返回 {closed:true,revision}，dirty没有显式discard拒绝；关闭不停止服务，版本递增不归零。恢复status新增pending，损坏且需处理的包仍可见并明确确认放弃，不伪造available:true。模态文件对话框之前同步当前完整恢复包，避免锁阻塞定时器。核心theme同时维护已核对SDK直接class槽与topicStyles映射，真实原版解释仍待验收。
本轮未提供完整设置中心/深色模式、系统分支剪贴板、缩进文本粘贴；内部剪贴板版本保护，修改后须重新复制；第二轮内容入口不显示假按钮。实际范围以README/verification为准。

## 验证
核心/服务/CLI必须真实测试。父代理真实Chrome操作+三视口截图，发现三项主要视觉问题并精修一轮。原版XMind未安装，不虚称已原生打开验证。SDK模型对部分字段过旧，不为迎合错误schema把原生合法字段改坏。最终报告准确区分第一轮范围与第二轮未实现功能。

# Veda × MyGo 重构方案

- 重构分支：`refactor/mygo`
- 目标框架：`github.com/egoist/mygo v1.0.0-beta.14`
- 本文基于对 `main`（`742f69d`）全部 Go、前端与构建代码的静态扫描整理。
- 结论先行：**整体重写 UI 层为 MyGo 原生 UI；Markdown 与文本编辑统一使用 `ui/richtext`；HTML 预览使用 `mygo.WebView`，按需懒创建、关闭时显式 `Destroy()`，不保留隐藏 WebView。持久化只保留全局 `~/.veda/settings.json`，除它之外的 `~/.veda` 数据存储全部移除，工作区私有设置一并移除。**

---

## 1. 目标与边界

### 1.1 目标

1. 去掉 Wails v3、React、Vite、Tailwind、Vditor 及前端构建链，应用变成单一 Go 二进制。
2. 用 MyGo 原生 UI（`github.com/egoist/mygo/ui` + `style`）重写窗口、侧边栏、标签页、编辑器外框、弹窗、设置、搜索、拖拽提示等界面。
3. Markdown 编辑器与文本编辑器全部改为 `ui/richtext`：
   - `.md` / `.markdown` / `.mdown` / `.mdx`：WYSIWYG 富文本编辑，读写标准 Markdown。
   - `.txt` / 其他文本 / HTML 源码：纯文本编辑，使用 `richtext.Editor` + `NoMarkdown: true`。
4. HTML 预览改用 `mygo.WebView`：
   - **懒加载**：只有实际显示 HTML 预览时才创建 WebView。
   - **生命周期**：HTML 文档关闭、退出预览、进入编辑态或窗口关闭时销毁 WebView；不保留隐藏的 WebView 实例，最后一个 WebView 销毁后系统 WebView 引擎随之退出。
5. **精简持久化**：删除除 `~/.veda/settings.json` 之外的所有 `~/.veda` 数据存储与启动迁移；删除工作区私有设置及“全局/工作区作用域”机制。`settings.json` 只保存一份全局设置。
6. 保持核心产品行为：多窗口、单实例、文件关联、拖拽导入、文件树操作、标签页、自动保存、只读模式、工作区搜索、当前文件查找、主题/多语言/快捷键、资源目录与图片导入、自动更新。

### 1.2 非目标（本次重构不做）

- 不改 Markdown 文档存储格式，不引入私有 Markdown 扩展。
- 不做会话恢复（`session.json`）、窗口/布局/标签页恢复（`layout.json`）、每文件只读状态持久化（`locks.json`）、文件 UUID 索引与配置路径重写（`file-index.json` 等）、旧数据迁移、工作区注册表（`workspace.json`）、更新检查缓存与 `~/.veda/updates` 下载目录。
- 不读取、不生成、不迁移上述已废弃数据文件；旧版本遗留文件不主动删除（只不再使用），应用只写 `~/.veda/settings.json`。
- 不新增云同步、账号、协作等在线能力。
- 不调整主要产品交互（除因去除上述持久化/工作区设置及 MyGo 能力边界必须变化的细节）。
- 不引入移动端（iOS/Android）目标。
- 单文件窗口的资源目录不再落在 `~/.veda/assets`（避免在 `~/.veda` 产生第二个数据目录），改为相对文件所在目录解析（见 5.9）。

> 注：README 目前声明仅支持 macOS 12+ / Windows；MyGo 的 macOS 最低版本为 **13.0**，且 Go 版本要求提升到 **1.27.3+**（当前 `go.mod` 为 1.25）。这是明确的平台基线变化，需要在发布说明中注明。

---

## 2. 现状完整扫描

### 2.1 代码规模与结构

- Go 代码约 13.7k 行（含测试），130 个 `Test*`。
- 前端 React/TS/TSX/CSS 约 10.5k 行，另有 Vditor 静态资源 `frontend/dist/vditor`、字体、`md-themes`、Wails 绑定。
- 入口 `main.go`：嵌入 `frontend/dist` 与 `build/config.yml`，创建 Wails 应用、注册 `AppService`、中间件（`/__media/`、`/__preview/`）、单实例、文件关联、启动目标/外部打开协调、菜单。
- 后端包：
  - `internal/app`：Wails 服务层与窗口/预览/资源/拖拽/外部打开。
  - `internal/model`：跨层 JSON 数据结构。
  - `internal/store`：`~/.veda` 持久化、UUID 文件索引、迁移、设置覆盖层、布局、锁、工作区映射、路径重写。
  - `internal/files`：文件分类、文本读写、目录树 CRUD、系统回收站/剪贴板/Finder 定位、拖拽导入。
  - `internal/search`：当前文件与工作区搜索。
  - `internal/update`：GitHub Release 检查、下载、安装助手。
  - `internal/version`：从 `build/config.yml` / ldflags 解析 semver。
  - `internal/platform`、`internal/jsonutil`：平台进程属性与原子 JSON 写入。

### 2.2 后端能力与关键行为

> 本节记录的是重构前旧实现的行为；其中与 `~/.veda` 持久化、工作区设置、会话/布局/锁/索引/迁移相关的部分属于**本次要删除的能力**，目标设计见第 5、7、8 节。

#### 入口 / 生命周期（`main.go`、`internal/app/external_open.go`、`window.go`）

- 启动迁移：`store.StartDataMigration()` 必须早于任何工作区/会话读取；`file-index.json` 不存在时后台扫描并重建索引，同时把旧配置中的绝对路径改写为 UUID。迁移期间前端整屏遮罩锁定，Go 侧 `persist` 跳过写 session。
- 启动目标：命令行参数解析出文件/目录（扩展名限定 `.md/.markdown/.txt/.text`，目录自动识别），每个目标单独开窗；首个目标可能复用初始窗口。
- 外部打开协调：处理 macOS `ApplicationOpenedWithFile`、Windows/Linux 二次启动参数、`SuppressFrameworkOpen`（避免框架重复打开）、`ClaimInitialWindow`（冷启动时 macOS open 文档事件占用初始窗口）。
- 单实例：Wails `UniqueID: com.jiangling.veda`，二次启动把 `args/workingDir` 转给已有实例。
- 窗口：
  - 默认 1200×800，最小 720×480；背景 `#fafaf9`。
  - 工作区窗口恢复上次窗口几何（`layout.json.window`）；匹配显示器优先 `ScreenID`，其次 `ScreenName`，找不到回退主屏并 clamp 到工作区。
  - 从其他窗口打开的新窗口：尺寸为工作区 75%，相对父窗口中心向右下偏移 32，并保证落在工作区内。
  - 关闭/退出时把最后窗口的目标写入全局 `session.json`；目录窗口同时保存窗口几何与打开标签到该工作区 `layout.json`。
  - macOS 隐藏式标题栏（`MacTitleBarHiddenInset`），页面自绘标题栏/标签栏拖拽；非 macOS 自带窗口菜单需去掉 `CmdOrCtrl+W` 以免抢前端“关闭标签页”快捷键。
- 菜单：应用/文件/编辑/视图/窗口/帮助；文件菜单含新建窗口、打开文件、打开文件夹、保存（派发 `veda:save` 事件）、关闭窗口；编辑/视图等用 Wails 角色。

#### 服务层（`internal/app/appservice.go`，约 1200 行）

暴露给前端的方法覆盖：

- 会话/设置/布局/锁：
  `GetSession`、`SaveSession`、`GetSettings`、`SaveSettings`、`GetLayout`、`SaveSidebarWidth`、`SaveHeadingPanelWidth`、`SaveOpenTabs`、`GetFileLock`、`SaveFileLock`。
- 迁移：
  `GetDataMigrationState`、`RetryDataMigration`。
- 搜索：
  `SearchContent`（内存草稿）、`SearchWorkspace`（磁盘遍历，`context` 可取消）。
- 窗口/外部：
  `NewWindow`、`CloseWindow`、`PickFile`、`PickDirectory`、`OpenURL`。
- 文件系统：
  `Stat`、`ReadDir`、`ReadText`、`WriteText`、`CreateFolder`、`CreateDocument`、`Rename`、`Move`、`Delete`、`MoveToTrash`、`RevealInFileManager`、`CopyFile`。
- 图片/资源：
  `ImportImageData`（base64 入参，最大 32 MB，按扩展名/MIME/内容嗅探限制为图片，规范化名称并生成 `name(1)` 唯一名；写入工作区/全局配置的资源目录内，返回可插入 Markdown 的相对路径）。
  `ResolveImagePath`（相对路径解析；单文件模式按资源目录向上回退查找）、`MediaURL`（base64 绝对路径 URL）、`/__media/` 路由（仅允许 image/svg/video，需已授权路径，`Cache-Control private, max-age=60`）。
- 预览：
  `PreviewURL`、`/__preview/` 路由。根目录为工作区（文件在工作区内）或文件所在目录；路径形如 `/__preview/<base64(root)>/<rel>`，带路径逃逸防护、扩展名白名单（HTML/CSS/JS/JSON/字体/图片/音视频/PDF 等约 40 种）、`no-cache`、HTML 注入快捷键桥接脚本（捕获带修饰键的 keydown 并用 `top.postMessage` 转发给应用页面）。
- 路径重写/授权：
  内部维护 `roots`/`files` 允许集合；重命名/移动后重写授权集合、`file-index.json`、工作区布局/锁/会话里的路径，并调用 `store.RewritePaths` 重写 `~/.veda/**/*.json` 中的路径字符串。
- 拖拽导入：
  - 单文件窗口/启动页拖入：每个文件/目录新开窗口，不改动原文件。
  - 目录窗口：读取落点 `data-drop-dir`，收敛到工作区内真实目录（越界回退根目录）；根据全局/工作区 `dragDropMode`（`ask`/`copy`/`move`）直接导入或记录 `pendingDrop` 并发 `veda:file-drop` 事件，由前端弹框调用 `ResolveFileDrop`。
  - 导入结果通过 `veda:file-drop-done` 仅发给发起窗口；来源/目标索引迁移（`TransferFileIndex`），失败项逐条收集；移动后从允许集合移除源路径。
- 授权：
  `allow/isAllowed` 限制媒体与预览路由只能访问通过打开/对话框/拖拽授权的路径；`WriteText` 会补授权（保留原行为）。

#### 窗口与菜单（`internal/app/window.go`）

- 窗口事件挂载：运行时/显示后应用启动布局（`force` 时强制覆盖系统最大化）、移动/缩放记录 normal bounds（最大化/全屏时记住还原尺寸）、关闭前持久化窗口目标与几何、`WindowFilesDropped` 处理拖拽。
- 菜单项：新建窗口 `CmdOrCtrl+Shift+N`、打开文件 `CmdOrCtrl+O`、打开文件夹 `CmdOrCtrl+Shift+O`、保存 `CmdOrCtrl+S`、关闭窗口（无快捷键）。

#### 文件层（`internal/files`）

- 分类 `Classify`：
  - Markdown：`md/markdown/mdown/mdx`。
  - 文本：`txt/text` 及大量代码/配置扩展名、无后缀文件（嗅探 UTF-8 且无 NUL）；未知扩展名嗅探后按文本处理，二进制返回 unknown。
  - 图片/SVG/视频/目录。
- 目录树隐藏：以 `.` 开头、`node_modules`、`dist`、`vendor`，但配置的资源目录可在开启显示时例外。
- 文本限制：`MaxTextBytes = 8MB`，含 NUL 拒绝；只读文件检查（尝试 `O_WRONLY`）；写入不改变已有文件权限。
- 新建/重命名/移动：
  - `SanitizeChildName` 拒绝空名、路径分隔符、NUL。
  - 新建重名追加 ` 2`、` 3`…；拖拽导入/移动重名追加 `(1)`、`(2)`…。
  - 非文本文件重命名不允许改扩展名；文本文件只能改成文本扩展名或去扩展名；文本文件不能改成非文本扩展名。
  - 移动文件夹进自身/子目录返回 `[move-into-self]`；拖回原目录是 no-op。
  - 删除当前工作区根目录被禁止；回收站保留 `file-index.json` 编号（还原后身份不丢），永久删除移除索引。
- 系统集成（`files_os.go`）：Finder `open -R` / Windows `explorer /select` / Linux dbus `ShowItems` 或 `xdg-open`；回收站（macOS Finder 脚本回退 `~/.Trash`、Windows PowerShell `Microsoft.VisualBasic.FileIO`、Linux `gio trash`/`gvfs-trash`）；复制文件到剪贴板（macOS AppleScript POSIX file、Windows `Set-Clipboard -LiteralPath`、Linux `wl-copy`/`xclip` text/uri-list）。
- 错误码：`[unsupported-doc-type]`、`[non-text-extension]`、`[move-into-self]`，前端按语言映射提示。

#### 存储层（`internal/store`）

- 数据目录：`~/.veda`，首次运行从旧版 `~/.marknote` 合并迁移；工作区内遗留的 `.veda`/`.marknote` 目录合并到全局工作区数据目录。
- 全局文件 `~/.veda/`：
  - `settings.json`：全局设置（含 24 项 Markdown 样式、7 组字体预设）。
  - `workspace.json`：`{workspaces: {absPath: uuid}}`。
  - `file-index.json`：`{absPath: uuid}`，所有被记录文件/目录的稳定编号。
  - `session.json`：`{last: {kind, path, file?}}`；目录的 `path` 存工作区 UUID，单文件的 `path` 存文件 UUID，`file` 也可能存文件 UUID。
  - `locks.json`：单文件窗口的锁定状态。
  - `update-check.json`：GitHub Release 请求缓存（ETag/payload/限流窗口）。
  - `updates/`：更新下载与安装助手临时目录。
- 工作区目录 `~/.veda/<workspace-uuid>/`：
  - `settings.json`：只存相对全局的差异覆盖层（`settingsDiff`）；`startup`、`autoCheckUpdates` 永远只跟全局。
  - `layout.json`：`sidebarWidth`、`headingPanelWidth`、`openTabs`（文件 UUID 数组）、`activeTab`（文件 UUID）、`window` 几何。
  - `locks.json`：`{files: {fileUUID: "edit" | "readonly"}}`，兼容旧版相对路径/绝对路径键。
- 迁移（`migration.go`）：
  - 首次启动扫描 `~/.veda/**/*.json`，为 session/layout/locks 中出现的路径分配 UUID、写 `file-index.json`，再把配置改写为 UUID；失败可重试，已写索引作为 seed 防止编号悬空。
  - 启动时 `file-index.json` 存在即跳过。
- 路径重写（`config_rewrite.go`）：重命名/移动时把各工作区/全局 JSON 中的旧路径（含锁键路径形式）替换为新路径，跳过 `file-index.json` 本身（由 `MoveFileIndex` 处理）。
- 文件索引（`fileindex.go`）：`EnsureFileID(s)`、`fileIDForPath`、`pathForFileID`、`RemoveFileIndex`、`MoveFileIndex`、`TransferFileIndex`、`EnsureFileTree`；所有读取都先等待迁移完成。
- 布局约束：侧边栏默认 256（180–480）；大纲面板默认 224（160–560）；读布局时过滤已不存在的标签、去重、校验窗口尺寸。
- 设置默认值：
  - 主题 `system`，语言 `zh-CN`，启动 `last`，`autoReadonly: true`，资源目录 `assets`，默认隐藏资源目录，最多 10 个标签（1–100），标签单行 `single`，自动检查更新开，拖拽模式 `ask`。
  - 快捷键：查找当前 `Mod+F`、工作区搜索 `Mod+Shift+F`、关闭标签 macOS `Mod+W` 其余 `Alt+W`。
  - HTML 默认 `preview`；编辑器宽度 `750px`；显示大纲面板。
  - Markdown 样式 24 项：`paragraph/heading1..6/strong/emphasis/strikethrough/link/inlineCode/codeBlock/blockquote/unorderedList/orderedList/listItem/taskList/taskChecked/table/tableHeader/tableCell/hr/image`，每项含浅/深色文字、背景、字号、字体、粗体、斜体。
- 设置 JSON 兼容旧数据：解析时叠在默认值上，缺失字段保持默认；工作区写差异；`Save` 后返回重新加载的 bundle。

#### 搜索（`internal/search`）

- 支持大小写敏感/不敏感（Unicode 简单折叠）、全词、正则（自动加 `(?i)`；零宽匹配前进防死循环）。
- 查询上限 10,000 runes；默认每文件 200、总 2000、上下各 1 行上下文（0–5）。
- 返回字节偏移（UTF-8）、行/列（列按 rune）、匹配文本、整行文本、前后上下文。
- 工作区搜索：跳过 `.`/`node_modules`/`dist`/`vendor`；跳过 >8MB 文本与不可读项；符号链接逃逸防护；可响应 `ctx.Done()`；达到上限标记 `Truncated`。

#### 更新与版本（`internal/update`、`internal/version`）

- 版本来源：`main.appVersion` ldflags 覆盖，否则解析嵌入的 `build/config.yml` 的 `info.version`；默认 `0.0.0`。
- 更新检查：
  - 默认 GitHub API `/repos/JiangL1011/Veda/releases/latest`；带 ETag 条件请求和本地缓存；处理 403/429 限流并记录退避窗口；失败或限流时抓取 `github.com/.../releases/latest` 与 `expanded_assets` 页面作为兜底。
  - 资产选择按 OS/ARCH 匹配后缀；比较 semver 决定是否更新。
  - 后台自动检查：启动后 10 秒首次，之后每 6 小时（仅全局设置开启时）。
- 下载：缓存到 `~/.veda/updates`（`.part` 临时文件，完成后改名）；最大 1 GB；进度节流 120ms；清理旧下载与超过 1 小时未动的助手临时目录。
- 安装：
  - macOS：生成 shell 助手等待旧 PID 退出，挂载 dmg 或解压 zip，替换 `.app`，去 quarantine，`open` 新应用；拒绝从 `/Volumes` 运行或目录不可写。
  - Windows：生成批处理助手等待 PID，运行安装程序；`internal/platform` 提供脱离进程属性。
- 启动后自动清理上次残留；界面轮询状态（空闲 10s / 活动中 500ms）。

### 2.3 前端能力与行为清单

> 下表中与工作区设置/作用域切换、跟随全局、迁移遮罩、布局/标签恢复相关的条目属于旧行为，本次重构删除或简化；全局设置页保留通用/Markdown/HTML/快捷键/关于中的其余功能。

| 区域 | 文件 | 关键行为 |
| --- | --- | --- |
| 启动与全局壳 | `App.tsx` | 迁移遮罩轮询（280ms）；启动页（打开文件/文件夹、拖拽打开）；文件/目录工作区；全局快捷键（搜索当前/工作区/关闭标签，关闭最后一个标签后再按关闭窗口）；HTML 预览 iframe 的 `postMessage` 快捷键转发；模态/搜索/拖拽状态 |
| 目录树 | `Sidebar.tsx` | 懒加载子目录、目录优先排序、资源目录可隐藏、内联新建/重命名、右键菜单（重命名/定位/复制名称/相对路径/绝对路径/复制文件/删除）、删除确认（回收站/永久）、树内拖拽移动、系统文件拖拽落点高亮、宽度 180–480 持久化、拖入条目闪烁 |
| 标签页 | `EditorPane.tsx` + `lib/docTabs.ts` | 标签最多 1–100；恢复打开标签并跳过不存在文件；单行滚动/多行换行；拖拽排序；左右滚动按钮；关闭前保存；路径重写/删除同步；面板按首次打开顺序保持挂载；标签栏即标题栏（拖动/双击最大化）；关闭全部标签后触发关窗 |
| 文档容器 | `DocumentTab.tsx` | 加载元信息与文本；700ms 防抖自动保存；只读锁（`autoReadonly` 为真时默认只读；否则按文件持久化）；HTML 默认源码/预览且仅锁定时可预览；查找栏（120ms 防抖、搜索内存草稿、最多 2000、跳到命中）；标题栏文件名/保存状态；大纲面板（宽度 160–560 持久化、关闭/重开）；错误/缺失/加载/不支持状态；媒体查看 |
| Markdown 编辑器 | `MarkdownEditor.tsx` + `lib/vditor.ts` | Vditor WYSIWYG；工具栏（标题、粗体、斜体、删除线、链接、本地/远程图片、无序/有序/任务列表、缩进/反缩进、引用、分割线、代码块、行内代码、表格、撤销/重做）；本地图片选择/粘贴/拖放 → 导入资源目录；远程图片 URL 弹窗；图片对齐（左/中/右）与拖拽缩放，元数据写入 URL query（`with`/`width`/`height`/`align`，保留其它参数与 hash）；本地图片经后端解析并用 `/__media/` 显示，保存时恢复原始相对路径；只读模式禁用编辑、任务框与工具栏；标题收集；链接点击（只读或修饰键）用系统浏览器打开；表格编辑时固定横向滚动位置 |
| 纯文本/HTML 源码 | `TextViewer.tsx` | 等宽 textarea；只读切换；按字节偏移定位并选中；滚动估算 |
| HTML 预览 | `HtmlPreview.tsx` + `preview.go` | iframe sandbox（允许脚本/表单/弹窗/下载，不给应用源权限）；`PreviewURL` 由后端提供静态资源和快捷键桥 |
| 媒体 | `MediaViewer.tsx` | 图片/SVG/视频经 `/__media/` 加载显示 |
| 当前文件查找 | `FindBar.tsx`、`FindModes.tsx` | 大小写/全词/正则；命中计数；上下跳转；Escape 关闭；错误提示 |
| 工作区搜索 | `WorkspaceSearchModal.tsx` | 220ms 防抖、可取消请求、上下文 1 行、最多 800 总/50 每文件；键盘上下/Enter/Escape；高亮片段；跳转打开文件并定位命中 |
| 设置 | `SettingsModal.tsx` + `lib/SettingsContext.tsx` + `lib/settings.ts` | 全局/工作区作用域及“跟随全局”；分类：通用（主题、语言、启动方式、最大标签数、标签布局、拖拽模式、资源目录、显示资源目录、自动只读）、Markdown（大纲面板、编辑宽度 px/%、24 项样式卡片与预览）、HTML（默认视图）、快捷键（录制/冲突/清空/恢复默认）、关于（版本/平台/发布页/检查更新/下载/重启安装/自动检查）；280ms 防抖保存、卸载 flush；主题与 Markdown CSS 变量实时应用 |
| 拖拽/弹窗 | `lib/dragdrop.ts`、`FileDropModal.tsx`、`ConfirmDeleteModal.tsx`、`RemoteImageModal.tsx`、`DataMigrationOverlay.tsx`、`LaunchPage.tsx` | 系统文件拖入提示层与落点；复制/移动/取消选择框及失败详情；删除确认；远程图片输入校验；迁移进度/失败重试；启动页 |
| 更新 | `lib/UpdateContext.tsx`、`UpdateButton.tsx` | 轮询状态；下载完成显示左下角入口，打开设置“关于” |
| i18n/主题/样式 | `lib/i18n.ts`、`index.css`、`public/md-themes/veda.css` | zh-CN/en 约 200+ key；浅/深 CSS 变量；模态与拖拽动画；Vditor 主题定制；24 项 Markdown 样式映射为 CSS 变量 |

### 2.4 目标验收不变量（重构后）

1. **持久化仅限 `~/.veda/settings.json`**：应用不创建/读取/写入其它 `~/.veda` 文件或子目录；不启动数据迁移，不做旧数据迁移或 `~/.marknote` 迁移。
2. `settings.json` 只有一份全局设置，不存在工作区覆盖层、全局/工作区作用域或“跟随全局”逻辑；加载旧全局 `settings.json` 时兼容已有字段，缺失字段用默认值补齐。
3. 不恢复上次会话、不恢复标签页/侧边栏宽度/大纲宽度/窗口几何；每次启动显示启动页，除非命令行/文件关联/二次启动指定了目标。
4. 不持久化只读状态；`autoReadonly` 仅决定打开文档时的初始只读状态，用户切换只读仅在当前窗口/标签运行期间有效；只读 HTML 才可预览，进入编辑态回到源码。
5. 编辑自动保存 700ms；重命名/移动/删除涉及已打开文档前先保存；关闭标签前保存。
6. 查找当前文件用内存草稿（含未保存变更），工作区搜索读磁盘。
7. 资源目录必须在配置根目录内；目录窗口相对工作区根目录，单文件窗口相对该文件所在目录；图片导入限制 32MB。
8. 预览只提供白名单资源，不可越出允许根目录；工作区预览根为工作区，单文件为文件所在目录。
9. 单实例与外部打开参数/初始窗口占用/防重复打开语义不变。
10. 重命名/移动/删除只做磁盘操作与当前内存状态更新，不再维护/重写 `file-index.json` 或任何 `~/.veda/**/*.json` 路径。
11. 现有 Go 测试中与 `store/files/search/version/update/settings` 相关的保留测试应通过（删除已废弃的索引/迁移/布局/锁/会话/工作区设置测试），并新增原生 UI/WebView 生命周期测试。

---

## 3. MyGo 能力评估与映射

### 3.1 框架事实（基于本地缓存模块源码与文档）

- `github.com/egoist/mygo v1.0.0-beta.14`，`go.mod` 要求 **Go 1.27.3**。
- 原生 UI 入口：`mygo.NewWindow(mygo.WindowOptions{Content: ui.View(fn), ...})`，`mygo.App.WhenReady` + `mygo.App.Run()`。
- 视图只运行一次；状态用 `ui.NewSignal` / `ui.NewMemo` / `ui.Effect` / `ui.Watch`；动态结构用 `ui.Show`、`ui.For`、`ui.Dynamic`；样式用 `s "github.com/egoist/mygo/style"` 属性与 `s.Palette`。
- 无 cgo；macOS 13+（当前 Veda 声明 macOS 12+，需确认是否接受基线提升）。
- 原生 UI 窗口没有页面、不需要前端构建；只有调用 `Window.NewWebView` 时才按需加载系统 WebView 引擎（WKWebView / WebView2 / WebKitGTK）。
- `ui/richtext`：
  - `Text` 不可变富文本，支持标题、列表/任务列表、嵌套引用、代码块（`CodeInfo` 语言信息）、表格（`ParagraphStyle.Row`/`Columns`）、对齐、链接、粗斜体/删除线/下划线、行内代码、附件（图片/自定义绘制/独立块元素）、段落 ID。
  - 编解码：`ParseMarkdown` / `Text.Markdown()`、`HTML` / `ParseHTML`、RTF、JSON。
  - `Document` 持有文本、选区、撤销栈，主线程使用（跨线程需 `c.Post`/`win.Update`）；读方法响应式绑定。
  - `Editor(doc, EditorOptions{...})` 提供虚拟化段落列表、IME、Markdown 快捷输入（可关）、工具栏命令/菜单角色、`ReadOnly`、`OnChange`、`OnLink`、`OnLinkCommand`、`OnCommand`/`OnKey`、`Spans`（用于代码高亮/查找高亮/拼写标记）、`SpansVersion`、`Space`、`Theme`、`NoScrollbar` 等。
  - 导航：`doc.Selection/SetSelection`、`ScrollToParagraph(i, align)`、`CaretRect`、`ContentHeight`。
  - 主题：`richtext.Theme` 可定制文本/弱化/链接/光标/选区、代码字体字号颜色背景、行内代码、代码块背景/圆角/内边距、表格边框/表头背景/单元格间距/表格间距、6 级标题字号字重颜色行高、首行缩进、段落间距、列表缩进/标记/任务框颜色、引用条/引用文字、内边距。
- `mygo.WebView`：
  - 仅用于 `WindowOptions.Content` 的原生 UI 窗口；`win.NewWebView(mygo.WebViewOptions{URL, Page, BackgroundColor, Transparent, ScrollToContainer})` 创建；`ui.WebView(v)` 放置到视图中。
  - `Page()` 返回 `*mygo.Page`，支持 `LoadURL`、`LoadHTML`、`Eval`、导航回调等；`Destroy()`/`Close()` 销毁原生 WebView；窗口关闭自动销毁其所有 WebView。
  - `WebViewOptions.Page.Untrusted` 可将用户 HTML 标记为不受信任页面：禁止调用绑定方法、限制消息/权限/新窗口/下载/导航；但页面脚本仍可运行，仍会请求自定义协议处理器。
  - `mygo.Protocol.Handle(scheme, http.Handler)` / `HandleFunc` 可注册自定义协议资源服务器；处理器在独立 goroutine 运行，支持 `mygo.CallerPage(ctx)`；文档明确警告：**不要用受信任协议/不受信任来源展示用户 HTML**，应使用 `Untrusted` 或不可信来源。
- 应用/系统：
  - `mygo.App`：`WhenReady`、`Run`、`Quit`、`Relaunch`、`OnBeforeQuit`/`OnWillQuit`、`OnWindowCreated`、`OnActivate` 等。
  - 单实例：`App.RequestSingleInstanceLock()`、`App.OnSecondInstance(func(args []string, workingDir string))`。
  - 文件关联：`mygo.config.ts` / `mygo.json` 的 `fileAssociations`（`ext` 不含点，含 `name`、`mimeType`、`role`），`App.OnOpenFile(func(path string))`，运行时 `App.SetOpenFileExtensions(...)`（便于 `go run`）。
  - 自定义协议、剪贴板（文本/文件列表/PNG 等 `transfer` 格式）、菜单（`mygo.NewMenu`、角色、加速键）、对话框、托盘、主题、i18n 包、原生 UI 拖放（`Element.OnFileDrop`、`OnFileDragOver`、`Element.Drag`/`OnDrop[T]`）、窗口 `StateKey`、菜单角色与富文本编辑器的联动。
  - 打包 CLI `mygo`（`go tool mygo dev`/`build`），配置为 `mygo.json`（无前端项目）或 `mygo.config.ts`；自带 macOS `.app`/`.dmg`、Windows exe/NSIS、Linux 包；更新插件 `plugins/updater` 基于签名的 `mygo.Updater`（与现有直接下载安装包的更新机制不同）。

### 3.2 旧能力 → 新实现映射

| 旧实现 | 新实现 | 说明 |
| --- | --- | --- |
| `main.go` Wails 初始化 | `main.go` + `mygo.App` | `WhenReady` 创建窗口；菜单、更新调度、单实例、文件打开；无启动迁移 |
| `application.App` / 窗口 | `mygo.Window` + `WindowOptions{Content: ...}` | 所有窗口用原生 UI；标题栏可继续自绘（`TitleBarStyle: TitleBarHiddenInset` 或 `TitleBarHidden` + `c.TitleBar()`） |
| Wails `AppService` 绑定 API | Go 内部控制器/服务包直接调用 | 无 IPC、无 TS 绑定；后台任务结束后通过信号更新 UI（主线程约束） |
| React 壳/侧边栏/标签 | `internal/ui/*` 原生视图 | 使用信号/`Show`/`For`/`Dynamic`/`List`/`Tree` 等 |
| Vditor Markdown | `richtext.Editor` + `richtext.ParseMarkdown`/`Text.Markdown()` | WYSIWYG 编辑，保存标准 Markdown；差异与缺口见第 5 节 |
| textarea 文本查看器 | `richtext.Editor` + `NewText` + `NoMarkdown: true` | 等宽字体、只读/可编辑、查找定位 |
| HTML iframe + `/__preview/` 中间件 | `mygo.WebView` + `mygo.Protocol`（或本地回环服务）+ `Untrusted` | 懒创建、显式销毁；路径白名单与根目录校验沿用 |
| `/__media/` 路由 | 本地文件解码 / 受控协议 / 直接读取 | 图片用 `ui.DecodeImage`；视频用 `ui/video` 或协议/回环流；不再需要给前端暴露媒体 URL |
| 前端设置/样式 CSS 变量 | 原生设置视图 + `richtext.Theme` + `s.Palette` | 仅保留全局 `settings.json`；去掉工作区作用域/覆盖层；样式映射见 5.5 |
| 前端 i18n map | Go `i18n` 消息目录或兼容 map | 建议 `locales/` + `mygo generate`；语言切换同步 `App.SetLocale` |
| 前端快捷键监听 | `ui.Shortcut`/`OnKey` + 可配置匹配 + 菜单加速键 | 记录快捷键、冲突检测保留；HTML 预览内快捷键通过桥接回传 |
| Wails 拖拽事件/JS 钩子 | `Element.OnFileDrop`/`OnFileDragOver`/`OnDataDrop` + `Element.Drag`/`OnDrop` | 保留拖入目标目录与复制/移动/询问流程 |
| 前端窗口拖拽/双击最大化 | `Element.DragWindow()`/`OnWindowDoubleClick` 或系统标题栏 | 标签栏区域处理方式需按平台验证 |
| 前端 `fetch`/`ExecJS` 持久化 | 直接调用 `store` | 后台写盘避免阻塞主线程 |
| Wails `Dialog` | `mygo.App.Dialog` / `window` 文件对话框 | 标题/过滤器保留 |
| `store` 其它持久化（session/layout/locks/file-index/workspace/migration） | 删除 | 仅保留 `store` 中的全局 Settings 读写 |
| Wails `UniqueID` 单实例 | `RequestSingleInstanceLock`/`OnSecondInstance` | 标识保持 `com.jiangling.veda` |
| Wails 浏览器打开 URL | `mygo.Shell.OpenExternal` 或系统能力 | 校验 http/https/mailto |
| 自定义更新 | 第一阶段保留 `internal/update`（去掉框架依赖，改用 `App.Relaunch`/Quit） | 第二阶段评估迁移到 mygo 签名更新（见风险） |

---

## 4. 目标代码结构

```text
main.go                        // 入口：版本初始化、单实例、文件/参数打开、mygo.App 启动
mygo.json                      // 应用名/标识/版本/图标/文件关联/macOS 平台等（无前端构建）
locales/                       // 可选：Go i18n 消息目录（zh-CN、en）
resources/icon.png             // 应用图标（1024×1024）
internal/
  app/                         // 应用控制器与系统集成（不再依赖 Wails）
    app.go                     // App 状态、依赖装配、启动/退出、更新调度
    window.go                  // 窗口创建/布局/焦点/关闭/多窗口协调（不持久化几何）
    external_open.go           // 文件关联/命令行/单实例/二次启动协调
    drops.go                   // 系统文件拖拽、导入决策与结果
    assets.go                  // 图片/资源保存（复用现有逻辑，去掉 base64 IPC）
    preview.go                 // 预览资源协议、根目录/白名单/HTML 注入、快捷键桥
    preview_bridge.go          // 预览页 → 原生快捷键/菜单桥
    update.go                  // 版本/关于/自动更新调度/状态快照
    media.go                   // 本地媒体解析与读取
  model/                       // 运行期/JSON 类型（移除 Session/Layout/Lock/DataMigration/Workspace 持久化类型）
  store/                       // 极简：只保留全局 settings.json 读写（~/.veda/settings.json）
    settings.go                // 全局设置默认值/解析/归一化/保存
    path.go                    // 解析 ~/.veda/settings.json 路径（不创建其它文件）
  files/                       // 原样保留（去掉对文件索引的调用）
  search/                      // 原样保留
  update/                      // 保留检查/下载/安装逻辑；无磁盘检查缓存；下载使用系统临时目录
  version/                     // 保留 semver；版本默认来源改为 mygo 构建信息或保留嵌入
  jsonutil/                    // 原样保留（仅 settings 等极少量写入）
  platform/                    // 原样保留（若移除 Linux 则保留无妨）
  ui/                          // 原生 UI 视图层（建议按下面拆分）
    app_view.go                // 窗口根视图、启动页、壳布局、全局快捷键/错误提示
    sidebar.go                 // 目录树、懒加载、右键菜单、重命名/新建/删除、拖拽
    tabs.go                    // 标签条、排序、滚动/换行、关闭（不持久化/不恢复）
    document.go                // 单个文档状态机（加载/运行期只读/保存/自动保存/查找/媒体/HTML 切换）
    markdown_editor.go         // Markdown richtext 集成、工具栏、图片、标题、查找高亮
    text_editor.go             // 纯文本/HTML 源码 richtext 集成
    html_preview.go            // WebView 懒加载宿主与销毁生命周期
    find.go                    // FindBar + 查找引擎桥接
    workspace_search.go        // 工作区搜索对话框
    settings.go                // 设置对话框（仅全局作用域）
    dialogs.go                 // 删除确认、拖拽复制/移动、远程图片
    theme.go                   // 设置 → Palette/richtext.Theme 映射
    i18n.go                    // 文案查找
    media_view.go              // 图片/视频查看
```

**依赖方向**：`ui` 依赖 `app` 的控制器接口与 `store/files/search` 的只读/命令结果；`app` 不依赖 `ui` 具体组件，只通过接口或回调通知窗口刷新。所有磁盘/网络长任务放 goroutine，完成后通过 `win.Update`/`ui.Context.Post` 回到主线程更新信号。

**持久化约束**：`store` 只暴露全局 `SettingsStore.Load/Save`，路径固定为 `~/.veda/settings.json`；禁止在 `~/.veda` 创建其它文件/目录。旧 `internal/store` 中的 `appdata.go`（旧目录迁移）、`fileindex.go`、`session.go`、`layout.go`、`locks.go`、`workspace.go`、`migration.go`、`config_rewrite.go` 全部删除。

**线程规则**（MyGo 硬约束）：

- `richtext.Document`、视图创建、信号写入、弹窗/菜单等只在主线程进行。
- `richtext.Document` 读方法本身是响应式的；跨 goroutine 不要直接改动。
- 文件写入、搜索、更新检查、图片解码在 goroutine 完成，结果用 `c.Post`/`win.Update` 投递。
- 避免在主线程同步等待磁盘/网络。

---

## 5. 详细迁移设计

### 5.1 入口、单实例与外部打开

- `main.go`：
  1. **不再调用** `store.StartDataMigration()`；不读取任何旧数据文件。
  2. 初始化版本（`mygo.App.SetVersion` / 保留 `internal/version`；发布流水线版本写入方案见 5.11）。
  3. `if !mygo.App.RequestSingleInstanceLock() { return }`。
  4. 注册 `App.OnSecondInstance`、`App.OnOpenFile`、`SetOpenFileExtensions(".md", ".markdown", ".txt", ".text")`，在 `Run` 之前注册以便接收启动文件。
  5. `App.WhenReady`：设置菜单、启动更新调度、创建初始窗口（有启动目标则打开目标，否则直接显示启动页；不恢复上次会话）。
  6. `App.Run()`。
- 外部打开协调器保留现有语义：
  - 记录初始窗口及是否可被冷启动文件事件占用；运行时就绪后清除占用标记。
  - 处理 `SuppressFrameworkOpen`（若框架在部分平台重复触发 `OnOpenFile`）。
  - 目标已打开时：当前行为是新建窗口（Wails 实现）；如要保持一致，新窗口按父窗口偏移规则布局。
- 菜单改为 `mygo.NewMenu`：
  - macOS 保留 `RoleAppMenu`、`RoleEditMenu`、`RoleFormatMenu`、`RoleWindowMenu`、`RoleHelp` 等；Windows/Linux 避免窗口菜单自带 `CmdOrCtrl+W` 抢占标签关闭快捷键（可用自定义“窗口”子菜单放最小化/缩放）。
  - 文件菜单“保存”直接调用当前窗口控制器保存当前文档，不再靠派发 JS 事件；`CmdOrCtrl+S` 由菜单加速键或窗口 `OnKey` 处理，注意与 richtext 编辑快捷键不冲突。
  - 打开文件/文件夹对话框在 Go 中完成后直接在当前应用打开窗口。
- 窗口尺寸与位置：
  - **不恢复**历史窗口几何，不写 `layout.json`，也不设置 MyGo `WindowOptions.StateKey`（避免 MyGo 生成 `window-state.json` 等额外状态文件）。
  - 普通窗口使用固定默认值 1200×800（最小 720×480）并居中；从父窗口打开的子目标窗口沿用现有 `spawnWindowLayout` 规则：取屏幕工作区 75%、相对父窗口中心向右下偏移 32，并 clamp 到工作区。
  - 关闭窗口不再保存任何布局/会话；窗口只作为运行期对象存在。
- 拖拽文件到启动页/单文件窗口：用根元素 `OnFileDrop`，逐项 `OpenTarget` 新窗口，保持“不改原文件”。

### 5.2 窗口壳与启动页

- 根视图 `ui.Column`/`ui.Row`，背景/文字/边框/选中色使用 `s.Palette` 或自定义主题色。
- 启动页：品牌、副标题、打开文件/打开文件夹两个大按钮，左下角设置/更新入口；保留拖拽打开。
- 有工作区时布局：
  - 文件夹工作区：左侧边栏 + 右侧编辑区（标签栏 + 文档头部 + 内容区） + 左下角设置/更新入口（在侧边栏底部或隐藏侧边栏时悬浮）。
  - 单文件工作区：无侧边栏，直接编辑区；顶部保留标题栏拖拽区。
- 标题栏：
  - 继续使用隐藏式标题栏（macOS `TitleBarStyle: TitleBarHiddenInset` / 跨平台 `TitleBarHidden` + `c.TitleBar()` 安全区）。
  - 标签栏空白区域用 `DragWindow()`；标签本身为可点击/可拖动元素；双击标签栏空白可最大化的行为用 `OnWindowDoubleClick`（需确认不会与标签拖拽冲突）。
  - `c.TitleBar()` 给出窗口控件占位，避免内容被红绿灯/Windows 控件遮挡；全屏时自动为 0。
- 窗口尺寸/最小尺寸/关闭：`CloseWindow` 直接 `win.Close()`；关闭前执行保存（同步或等待保存完成再关，需避免丢草稿）。

### 5.3 侧边栏文件树

- 数据模型：每个打开过的目录节点维护子项列表（懒加载 `ReadDir`），根目录展开；目录优先 + 不区分大小写名称排序。
- 使用 `ui.Tree` 或自定义递归列：考虑虚拟化、保持展开状态、目录懒加载。推荐自定义递归行元素配合 `ui.ScrollView`（节点数量适中时）；若目录很大可改成扁平化虚拟列表（`ui.List`）。
- 行布局：缩进、折叠箭头、按类型图标（用内嵌 SVG 资源或简单字母/图标，替代 React Tabler 图标）、名称截断、选中态；悬停显示资源管理器操作按钮（新建文件夹/文档）。
- 右键菜单用 `Element.ContextMenu`：重命名、在文件管理器中显示、复制名称、复制相对路径、复制绝对路径、复制文件、分隔线、删除（危险样式）。复制文本用 `c.Clipboard().SetText`（或 Go 剪贴板），复制文件用 `c.Clipboard().WriteFiles(path)`（需验证平台支持；否则保留现有 OS 命令实现）。
- 新建/重命名：行内切换为 `ui.TextInput`，Enter 提交、Escape 取消、失焦提交；错误通过错误码映射文案并显示在行下方。
- 删除：`ui.Dialog`/`AlertDialog` 确认，回收站/永久两个按钮；删除前若涉及已打开文档先保存；删除后更新标签页与工作区根检查。
- 树内拖拽：`Element.Drag(entryPath)` + 目标行 `OnDragOver`/`OnDrop[string]`，禁止拖入自身/子目录/原目录；移动完成后刷新源/目标目录并短暂高亮。
- 系统文件拖入：每个目录行与编辑区、根容器都挂 `OnFileDrop`/`OnFileDragOver`；保留“落点目录”语义与拖拽提示层。拖入的文件复制/移动/询问流程在 Go 中完成，弹窗用原生 `ui.Dialog` 显示文件列表、目标与结果/错误。
- 宽度：拖动分隔条（`OnDragging` 或 pointer handler）实时改宽度，释放时写入 `LayoutStore.SaveSidebarWidth`；范围 180–480。

### 5.4 标签页与文档容器

- 每窗口一个运行期 `WindowState`：工作区（file/directory）、打开标签顺序、最近使用顺序、当前文档、每文档状态（`*richtext.Document`、内容、元信息、只读、dirty、保存状态、查找状态、HTML 预览状态、WebView 引用、加载错误）。所有状态仅在内存中存在，不持久化。
- 标签栏：
  - 单行模式：`ScrollView` 横向滚动 + 左右箭头（按是否可滚动显示）；多行模式：自动换行。
  - 拖拽排序：标签 `Element.Drag(pathKey)` + `OnDrop` 计算插入槽位；或使用 `ui.TabsBase` 自定义；拖拽结束关闭可能触发 click 需同步验证。
  - 标签栏空白处可拖拽窗口/双击最大化；标签与按钮区域不参与。
  - 启动：默认没有打开标签（启动页）；启动目标/文件关联打开后，仅打开该目标对应的文件；**不恢复**上次打开的标签页。
  - 标签上限：仍按全局设置 `maxDocTabs` 用最近使用顺序淘汰（保持当前文档不被淘汰），仅作用于内存标签列表。
  - 关闭标签：先触发该文档保存（等待完成），若是 HTML 且持有 WebView 则 `Destroy()`；从顺序/最近列表移除并释放文档状态；若关闭的是当前标签，切到最近可用标签；无标签时显示空态；用户再次按“关闭标签”快捷键/无标签时关闭窗口。
  - 路径重写：重命名/移动目录树条目后，已保存文档先落盘，再改写当前内存中的标签路径、文档状态、当前路径、工作区根路径、最近列表；重新加载受影响的文档。**仅内存更新**，不写任何索引或配置文件。
- 文档头部：
  - 左侧文件名 + 保存状态（保存中/已保存短暂提示）；右侧 HTML 预览/源码切换按钮、只读锁按钮。
  - 大纲面板开关按钮（面板被关闭后显示左侧悬浮把手）。
  - 标题栏拖拽安全区适配。
- 文档加载/保存：
  - `Stat` 决定类型/可写/缺失；`ReadText` 读内容；错误/缺失/加载/不支持状态用原生文本展示。
  - 只读模式（仅运行期，无持久化）：
    - `autoReadonly`（全局设置）为真：打开文档默认只读；关闭窗口/标签后不记忆。
    - `autoReadonly` 为假：打开文档默认可编辑；用户切换只读只影响当前文档对象，不写磁盘。
    - 文件不可写时锁按钮禁用。不再有 `GetFileLock`/`SaveFileLock`、`locks.json`。
  - 自动保存：编辑 `OnChange` 更新内存值并设置 700ms 防抖保存；保存仅当 `editing && writable`；写入失败显示错误（不静默失败）；重命名/移动/删除前 `Save` 所有受影响文档；关闭标签/退出前保存。
  - 外部文件变化当前未监听；保持现状或列为后续增强。
- 媒体文件：
  - 图片/SVG：`ui.Image(func() ui.ImageSource { ... })`，从本地文件读取并 `ui.DecodeImage`（支持位图与 SVG），错误显示占位；大图可考虑异步加载/缓存。
  - 视频：若 `ui/video` 可用且平台支持，使用视频播放器；否则用 WebView/回环流媒体（Linux 自定义协议媒体限制见风险）。第一阶段保证 macOS/Windows 可播放。

### 5.5 Markdown 编辑器（`ui/richtext`）

#### 数据流

- 打开：`files.ReadText` 取原始 Markdown → `richtext.ParseMarkdown(content)` → `richtext.NewDocument(text)`，每个标签独立持有 doc。
- 编辑：`richtext.Editor(doc, EditorOptions{...})`；工具栏操作 `doc.ToggleBold()` 等；菜单 `RoleFormatMenu`/`RoleBold` 等自动作用于聚焦编辑器，保持可用。
- 保存：`doc.Text().Markdown()` 写回磁盘（沿用 `files.WriteText`）。**只有发生用户编辑后才保存，避免打开即改写格式。**
- 只读：`ReadOnly: editing && writable` 的反义，即锁定/不可写时 `ReadOnly: true`；隐藏或禁用工具栏；任务框不可切换（richtext 的 ReadOnly 已支持可选择/复制/点链接）。
- 快捷键：richtext 内置 ⌘B/I/U、⌘K、列表、缩进、标题等；Markdown 快捷输入默认保留（`# `、`- `、`> `、``` 等）；如需完全等价于 Vditor 可保留默认并验证。
- 编辑器宽度/居中：外层容器用 `ui.Column` 居中，宽度解析 `editorWidth`（px 或百分比，限制 200–10000px / 10–100%），`richtext.Editor(...).Style(s.Width(w).AlignSelf(s.Center))` 或 max-width 容器；编辑器自身 `s.Grow(1)` 占满剩余高度。
- 字体/字号/行高：把 `general`/`markdown.styles.paragraph` 及代码样式映射到 `EditorOptions.Font/FontSize/LineHeight` 与 `richtext.Theme`；主题跟随 `s.Palette`。
- 工具栏（原生 UI）：
  - 标题级别选择（Body/H1–H6，对应 `doc.SetHeading(level)`，状态来自 `doc.Formatting()` 的 `Memo`）。
  - 粗体/斜体/删除线/下划线/行内代码/链接（`Toggle*`；`OnLinkCommand` 打开原生的链接输入 Popover，`doc.SetLink`；链接点击用 `OnLink` 调系统浏览器，只读或修饰键时保持原行为）。
  - 列表（无序/有序/任务）、缩进/反缩进、引用、代码块、分割线（目前 richtext 可用代码块/段落；分割线在 richtext 中无独立类型，见缺口）。
  - 本地图片、远程图片；撤销/重做（可绑定 `doc.CanUndo/CanRedo` 状态）。
- 大纲面板：
  - 从 `doc.Text().Paragraphs()` 收集 `Heading > 0` 的段落及索引（用 `Memo` 跟随 `doc.Version()`）。
  - 点击调用 `doc.ScrollToParagraph(index, s.Start)`。
  - 宽度默认 224（拖动范围 160–560），**不持久化**；可关闭/重新打开；全局设置项 `showHeadingPanel` 控制新打开 Markdown 文档的初始显示状态。
- 当前文件查找：
  - `ui.FindBar(finding, query, count, current)` 提供 UI；查询变化 120ms 防抖后调用 `internal/search.Content` 对当前 Markdown 文本（`doc.Text().Markdown()` 或纯文本）计算匹配。
  - 命中定位：将字节偏移转为 rune 偏移（`utf8.RuneCountInString` 前缀），在 `doc.Text().Paragraphs()` 中找到包含该偏移的段落及段内偏移；`doc.SetSelection(start, end)` + `doc.ScrollToParagraph(p, s.Center)`。
  - 高亮：用 `EditorOptions.Spans` 按当前命中范围给 spans 加 `Background`/`TextColor`，`SpansVersion` 跟随查询/当前命中信号；当前命中用更强调色。
  - 注意：Markdown 源文本与富文本可见文本存在语法符号差异，现有 Vditor 实现是模糊匹配；新实现可先基于 `PlainText` + 段落定位，配合 golden 测试覆盖常见情形；跨语法匹配需在 Phase 3 验证。
- 标题/状态栏：字数等不强制迁移；保存状态保留。
- 图片：
  - 资源目录保存逻辑复用 `internal/app/assets.go`，入参从 base64 改为 `[]byte`（文件选择/剪贴板读取直接得到字节）：
    - 本地图片：`App.Dialog.OpenFile` 只选图片（或原生文件对话框带图片过滤器），读取文件，校验大小/类型，写入资源目录，返回相对 Markdown 路径。
    - 粘贴图片：`c.Clipboard().ReadFormat(transfer.PNG)`（或检查 `Formats()` 是否含 PNG/文件列表）；导入并插入；无图片格式时交回 richtext 默认粘贴（返回 false，不吞掉）。
    - 拖入图片：编辑器 `OnFileDrop` / `OnDataDrop`；导入后插入到当前选区（比 Vditor 的落点插入略有简化，可后续支持按指针位置定位）。
  - 显示：读取本地图片字节，`ui.DecodeImage(data)` 得到 `ImageSource`（位图或 SVG）；创建 `richtext.Attachment{Name, URL, Image, Width, Height}` 并 `doc.InsertAttachment`。`URL` 保存 Markdown 中的原始路径（含原有 query/hash 元数据），保证导出不丢信息。
  - 尺寸/对齐元数据：解析/保留 URL query `with`/`width`/`height`/`align`，兼容现有格式；宽度/高度映射到 `Attachment.Width/Height`（0 用图片原始尺寸）；`align` 可通过图片所在段落 `ParagraphStyle.Align` 实现左/中/右（仅图片独占段落时）。
  - 缩放交互：`richtext` 没有内置图片选中拖拽手柄。方案：
    - Phase 3：提供图片上下文菜单/工具栏“调整大小/对齐”对话框，或对独占段落的图片使用 `Attachment.Element(width)` 自定义块元素绘制图片 + 拖拽手柄（会失去与正文同行的编辑语义，需单独验证）。
    - Phase 5：如需拖拽手柄完整还原，评估扩展 `richtext`（给 MyGo 提 PR 或本地 patch，但会带来维护成本）。
  - 远程图片：`https/http` URL 只保留链接，不同步到资源目录；用 `ui/netimage.Load(url)` 异步加载为图像，加载中/失败显示占位（可用 `Attachment.Draw` 绘制占位与尺寸）；图片 URL 仍写入 Markdown。
  - 保存时保持相对路径：目录窗口使用相对工作区根的 Markdown 路径；单文件窗口使用相对该文件所在目录的 Markdown 路径（不再使用 `~/.veda/assets`）；渲染时再解析本地绝对路径，不回写绝对路径。
- 代码块语法高亮：
  - `richtext` 不会自动做语法高亮；用 `EditorOptions.Spans` 对 `ParagraphStyle.CodeBlock` 段落调用 `ui/syntax`（`syntax.LanguageNamed(st.CodeInfo)` / `Tokenizer`）按行/状态分词并返回带颜色 `ui.Span`；`SpansVersion` 在主题/设置变化时递增。需在 Phase 0 验证 `Spans` 输入 spans 的文本/段落拆分与性能（大代码块）。
  - 若不满足性能/效果，退化方案为无高亮/主题色纯文本代码块，并记录差异。
- 分割线（`---`）：`richtext.ParseMarkdown` 可能将其作为普通文本/段落；需在 Phase 0 跑样例确认。缺失时可在文档解析层将 `---` 映射为特殊段落/Tag 并用 `Spans`/`Space`/自绘呈现，或接受源码文本显示（不能静默丢内容）。
- 其他 Markdown 语法：
  - 引用/嵌套引用、任务列表、表格、行内代码、粗斜体删除线、链接、图片均原生支持；GFM 表格与任务列表往返有测试覆盖。
  - 脚注：`ParseMarkdown` 支持解析但编辑器显示为普通文本/引用，往返需验证。
  - 数学公式、Mermaid/PlantUML/流程图、callout、自定义 HTML 块：`richtext` 不支持渲染；`ParseMarkdown` 将 math 与未知 HTML 当文本保留，但不会渲染。见风险与决策。
- 样式设置映射到 `richtext.Theme`：
  - 可映射：Text/Muted/Link/Caret/Selection、CodeFont/CodeSize/Code/CodeBackground、CodeBlockBackground/CodeBlockRadius/CodeBlockPadding、TableBorder/TableHeaderBackground/TableCellPadding/TableSpacing、Headings[6]（Size/Weight/Color/LineHeight）、ParagraphSpacing、Indent/Marker/Checkbox/Checkmark、QuoteBar/QuoteText/QuoteBarWidth、Padding。
  - 部分映射：paragraph 字号/字体/颜色；strong/emphasis/strikethrough/link/inlineCode 只能影响文档属性/Spans/全局主题，无法在 `Theme` 中逐项设置字体族/粗斜体开关；有序/无序/任务列表颜色可部分映射到 Marker/Text/QuoteText。
  - 现有 JSON 的 24 项样式字段在 `settings.json` 中继续保留读写（向后兼容）；不支持的字段在设置 UI 中标注“当前渲染器不支持”或禁用，避免用户设置无效却不自知。是否扩展 MyGo 接口留作开放决策。

### 5.6 纯文本与 HTML 源码编辑器（`ui/richtext`）

- 统一使用 `richtext.Editor`，文档为 `richtext.NewDocument(richtext.NewText(content))`，`EditorOptions{NoMarkdown: true, Font: mono, FontSize: 13, ReadOnly: !editable, OnChange: ...}`。
- 优点：与 Markdown 共用只读、选区、撤消、复制、查找、字体、缩放、IME 能力；`NoMarkdown` 防止 `#`/`*` 等触发格式。
- 保存：`doc.Text().String()`（需验证换行/CRLF 保留；如 `NewText` 归一化 `\r\n` 导致原样保存变化，应在读取/保存层做行尾策略：检测原文件 CRLF 并统一转换，或对纯文本保留原始换行—Phase 3 专项测试）。
- HTML 源码：同样走纯文本路径；可选用 `Spans` + `ui/syntax` 提供 HTML 源码着色（非必须，优先保证编辑/保存/查找正确）。
- 查找定位：搜索命中字节偏移 → rune 偏移 → `doc.SetSelection(start,end)` + 滚动（按段落索引或 `ScrollToParagraph`）；纯文本每行一段，偏移定位更直接。
- 大文件：现有 8MB 限制保留；`richtext` 虚拟化段落，若单一大段落（如压缩的 HTML/JSON）可能有布局压力，Phase 0 用 8MB/长行基准测试；必要时分块/降级只读提示。

### 5.7 HTML 预览：WebView 懒加载与生命周期

#### 状态机（每个窗口/HTML 文档）

```text
closed ──(用户首次显示预览)──> creating ──成功──> live
   ^                              │ 失败              │
   │                              v                   ├─(切源码/进入编辑/切到非HTML/标签关闭/窗口关闭)
   └──────────────────────────────┴── destroy <───────┘
```

- **懒加载条件**：仅当文档是 HTML、`editing == false`（只读）、`previewMode == true`、标签处于 active、且视图即将显示时创建。
- **不预先创建**：打开 HTML 默认源码模式、切换到隐藏标签、仅加载文档元信息时，不调用 `win.NewWebView`。
- **销毁条件**（全部执行 `v.Destroy()`）：
  - HTML 标签关闭（`EditorPane` 关闭标签/从 workspace 删除/路径改写为其他类型）。
  - 切换到“源码”视图（`previewMode=false`）。
  - 解锁进入编辑态（`editing=true`）。
  - 文档加载出错/路径变为非 HTML。
  - 窗口关闭：MyGo 自动销毁窗口内 WebView，但应用应显式清理引用并避免回调访问已销毁对象。
  - `ui.OnCleanup` 兜底再次 `Destroy()`（幂等）。
- **销毁后**：清空窗口/文档上的 `*mygo.WebView` 指针，取消相关回调/监听；验证 `v.IsDestroyed()`。
- **引擎退出**：MyGo 只在首个页面/WebView 需要时加载系统 WebView 引擎；所有 WebView 销毁后原生控件释放，Windows WebView2 进程随最后一个控制器关闭退出，macOS WKWebView 进程随实例释放。需在 Phase 4 做进程级验证（见测试）。
- **避免隐形 WebView**：
  - 不使用 `mygo.Cookies`、`App.ClearBrowsingData` 等可能在 Windows 创建隐藏 WebView2 的 API。
  - 不使用任何带页面的辅助窗口。
  - 不为预览之外的用途创建 WebView。
- **多个 HTML 标签**：推荐每个 HTML 标签各自持有预览 WebView，标签隐藏时是否保留？
  - 满足“懒加载 + 关闭退出”的最小实现：仅在 active 且预览可见时持有；切到其他标签时销毁（切回重新加载），引擎始终只保留最多一个预览实例。
  - 若需保留滚动/表单状态，可在标签隐藏时保留 WebView、关闭标签时销毁；但多个 WebView 会保持引擎进程存活。**本方案选择：默认 inactive 标签也销毁预览，关闭最后一个 HTML 文件后引擎必然退出**；如产品需要后台保留状态再单独评估。此点需实现前确认（记为开放决策）。

#### 预览资源服务

- 保留现有 URL 语义：根目录 = 工作区内则工作区根，否则 HTML 文件所在目录；相对资源（CSS/JS/图片/字体等）在同一根下解析。
- 实现方式二选一（推荐 A）：
  - **A. 自定义协议 + 不受信任页面**：注册 `veda-preview://`（或类似）处理器；URL 中包含根目录 token/编码与相对路径；处理器做现有 `withinDir`、白名单扩展名、路径授权、`Content-Type`、`Cache-Control: no-cache`；HTML 注入快捷键桥脚本。WebView `PageOptions{Untrusted: true}`，阻止页面调用 Go 绑定。注意 MyGo 文档：自定义协议默认为受信任源；必须显式 `Untrusted`，且协议处理器自身负责安全校验。
  - **B. 本地回环 HTTP 服务**：每窗口/应用起 `127.0.0.1:0` HTTP 服务，随机 token/路径隔离，根目录校验与白名单同上；页面处于不可信 origin（非应用前端源），同时可用于媒体流（规避自定义协议在 Linux/WebView2 的媒体/大响应限制）。需要防止本机其他进程猜测访问（token、只暴露白名单、仅监听回环）。
- 迁移时可先实现 A 并在 Phase 0 验证 Windows/macOS 的自定义协议响应、XHR/fetch、相对路径与视频；若遇到限制改用 B。
- 快捷键桥（复刻 `previewBridge` 能力）：
  - 当前实现是把 iframe 内的修饰键事件 `postMessage` 给应用页面，由前端统一走快捷键逻辑。
  - 新实现：HTML 注入脚本（或 `PageOptions.PreloadScript`）捕获带修饰键的 `keydown`，通过 `fetch` 请求同一预览协议下的桥接端点（或回环服务端点）携带按键信息；协议处理器在独立 goroutine 收到后，通过应用主线程调度函数触发当前窗口的快捷键逻辑（搜索当前/工作区/关闭标签）。
  - 不受信任页面不能调用 `mygo.call`，因此需要协议/HTTP 桥接，而不是绑定方法；桥端点要绑定到“预览所属窗口/标签 token”，只触发快捷键，不返回敏感数据。
  - 另外 MyGo 文档说明：WebView 页面未处理的按键会冒泡到原生 UI，因此普通滚动/快捷键（未页面拦截时）可直接由原生 `ui.Shortcut`/`OnKey` 处理；桥接用于页面 `preventDefault` 或不冒泡的情况。
- 安全与导航：
  - `Untrusted: true`；按需配置权限处理器（无相机/麦克风/定位/通知权限）。
  - `OnWillNavigate` 限制仅允许同预览根/页面内导航；`SetWindowOpenHandler` 与下载策略对应现有 sandbox：允许脚本、表单、modals、popups、downloads 的语义要逐项评估；外部链接可交给系统浏览器或阻止。
  - 不暴露工作区外文件；不返回目录列表；不缓存敏感内容；预览 HTML 注入脚本保持幂等。
- 与 UI 叠放：
  - `ui.WebView(v).Style(s.Grow(1))` 放在内容区；原生弹窗/菜单/Toast 由 MyGo 绘制在 WebView 之上。
  - 预览失败/加载中显示原生占位文本；销毁后显示源码或加载态。

### 5.8 查找与工作区搜索

- 当前文件查找：
  - `ui.FindBar` 负责输入/计数/上一项/下一项/Escape；模式切换（大小写/全词/正则）用自定义按钮组或 `ui.Checkbox`/toggle。
  - 计算复用 `internal/search.Content`，对内存草稿；120ms 防抖；最多 2000 命中。
  - 高亮/定位：Markdown 用 `Spans` + `doc.SetSelection` + `ScrollToParagraph`；纯文本同样；文本渲染差异需测试。
  - 快捷键 `searchCurrentFile` 聚焦 FindBar；查找框内输入时不抢工作区搜索快捷键（保留现有判断）。
- 工作区搜索：
  - 原生 `ui.Dialog`（宽约 760、高约 78vh）：搜索输入 + 模式切换 + 结果列表（`ui.List` 虚拟化，按文件分组或扁平项）+ 底部截断提示/错误/空态。
  - 220ms 防抖；在 goroutine 调用 `search.Workspace(ctx, ...)`，用 `context.WithCancel` 取消旧请求；结果经 `c.Post`/`win.Update` 回到 UI 信号。
  - 键盘：上下移动当前项、Enter 跳转、Escape 关闭；鼠标悬停选中。
  - 跳转：切换/打开目标文件标签，设置 reveal target（路径+匹配信息+nonce），文档视图加载后定位并高亮。
  - 搜索 `maxMatches=800`、`maxPerFile=50`、`contextLines=1` 保持。

### 5.9 拖拽、图片导入与文件操作

- 资源目录：全局设置 `resourceDirectory` 对所有工作区生效；目录窗口写入 `<workspace>/<resourceDirectory>`，单文件窗口写入 `<fileDir>/<resourceDirectory>`；资源目录必须位于对应根目录内。不再有工作区覆盖设置，也不再向 `~/.veda/assets` 写入。

- 系统拖入：
  - 每个可落点元素（启动页、目录树行、编辑区、根容器）注册 `OnFileDragOver`（显示/隐藏提示层，可读取 `transfer.Offer.Files` 名称）与 `OnFileDrop`（得到路径列表）。
  - 目录窗口按落点目录 + 全局拖拽模式执行复制/移动/询问；单文件窗口逐个新开窗口。
  - 不再需要 `data-drop-dir` HTML 属性；落点目录由元素回调闭包直接传入。
  - 拖拽提示层用原生 `ui.Box` 叠加（绝对定位/overlay），显示目标目录名。
- 树内拖拽用 MyGo 类型化拖放，不复用系统文件拖拽 MIME。
- 复制文件到系统剪贴板：优先 `c.Clipboard().WriteFiles(paths...)`；验证平台行为与现有 `files.CopyFileToClipboard` 的 Finder/Explorer 粘贴效果；若不一致保留 OS 命令实现。
- 回收站/定位：继续复用 `internal/files/files_os.go`。

### 5.10 设置、主题、i18n

- **只保留全局 `~/.veda/settings.json`**：
  - 删除工作区设置文件、工作区覆盖层、`SettingsBundle{Global, Workspace, WorkspaceExists}`、全局/工作区作用域切换、“跟随全局”重置操作、`settingsDiff`/overlay 写入逻辑。
  - `settings.json` 即一份完整的 `model.AppSettings` JSON；加载时按现有默认值逐字段归一化/补齐缺失字段；保存时整体写回该文件。
  - 已有旧全局 `settings.json` 可直接兼容读取；旧 `~/.veda/<uuid>/settings.json` 与其它旧数据文件不再读取。
- 设置对话框（`ui.Dialog` 或独立模态窗口）：
  - 页面：通用、Markdown、HTML、快捷键（录制/冲突/清空/恢复默认）、关于。
  - 移除通用页中的“启动方式”（`startup`）设置项（没有 session 可恢复，启动固定显示启动页或命令行/文件关联目标）；`autoReadonly` 保留为“打开文档默认只读”的全局设置（不再持久化每文件状态）；其余全局字段保留：主题、语言、最大标签数、标签布局、拖拽模式、资源目录、显示资源目录、自动检查更新。
  - 控件映射：`ui.Segmented`/`ui.Select`/`ui.Switch`/`ui.TextInput`/`ui.Slider`/数字输入、颜色输入（若 MyGo 无原生取色器则用十六进制文本框 + 预览色块 + 支持 transparent）、字体预设下拉。
  - 保存：280ms 防抖写 `store.Settings.Save`；切换/关闭前 flush；保存失败提示。重置分类默认值只作用于全局设置。
  - 主题：`Theme.SetSource`/应用主题状态 + 自定义 `s.Palette`/`richtext.Theme` 映射；浅/深/跟随系统，设置变化即时生效。
- i18n：
  - 现有 zh-CN/en 文案迁到 Go 消息目录（建议 `locales/zh-CN.json`、`locales/en.json` + `mygo generate`）或保留简单 Go map 实现；需要覆盖约 200+ 文案。
  - 语言只存在于全局设置；语言设置变化时更新应用语言并调用 `mygo.App.SetLocale`（让 MyGo 内置控件文案同步），不再存在工作区级语言的冲突问题。
- 快捷键：
  - 保留 3 个可配置命令与默认值/冲突检测/录制 UI。
  - 实现：根元素 `OnKey`（或动态安装的 window `ui.Shortcut`）按当前配置匹配；弹窗打开/录制中禁用；关闭标签快捷键在无标签时关闭窗口；HTML 预览通过桥接触发同一调度。
- 关于/更新：
  - 版本、平台（`mygo.App.Version()` + `runtime`）、发布页按钮（系统浏览器）、检查更新、下载进度、重启更新、自动检查开关。
  - 状态继续由 `internal/update` 提供；UI 用信号绑定状态快照，前台轮询改为定时器/更新完成事件回调（避免高频轮询）。
  - 更新安装：调用现有 `updates.Install()` 后 `win.Close()`/`mygo.App.Quit()`；安装助手重启应用。需确认 `App.Relaunch` 与现有脚本的配合，以及打包产物名称/路径变化。

### 5.11 版本、打包与 CI

- `mygo.json`（无前端）示例字段：
  - `name: "Veda"`, `slug: "veda"`, `identifier: "com.jiangling.veda"`（与现有单实例/应用 ID 对齐），`version`，`copyright`，`icon: "resources/icon.png"`。
  - `fileAssociations`: md/markdown (`Markdown Document`, `text/markdown`), txt/text (`Plain Text Document`, `text/plain`)；`role: "Editor"`。
  - `macos.minimumSystemVersion`: 需接受 13.0（MyGo 要求）；`linux` 可保留但 README 声明 mac/win。
- 版本号：
  - 发布流水线 tag 构建时若保留现有 `internal/version`：可继续由 ldflags/嵌入文件注入；但 `mygo build` 自身会把配置版本编入 `App.Version()`。建议统一为 `mygo.json.version`：CI 在构建前把 tag 版本写回 `mygo.json`，应用调用 `mygo.App.Version()`；`internal/version.Compare` 继续用于更新比较。
  - 若保留 `internal/version` 的 `Init` 读取嵌入配置，需要更新嵌入目标为 `mygo.json` 或改为直接用 `mygo.App.Version()`，避免两套版本源不一致。
- 构建/发布：
  - 用 `go tool mygo dev` / `go tool mygo build`；CI 去掉 Node/Wails 安装，固定 Go 1.27.3+，安装/固定 mygo CLI（通过 `go get -tool` 或 go.mod tool）。
  - macOS 产物 `Veda.app` + `.dmg`；Windows `Veda.exe` + NSIS 安装包。产物命名/路径与现有 `internal/update` 的资产匹配规则（`Veda-<version>-macos-x64/arm64.dmg`、`.app.zip`、`-windows-x64-setup.exe`）对齐，或同步更新 `pickUpdateAsset`/发布工作流。
  - 图标、文件关联、签名/公证：迁移到 mygo 配置；Windows WebView2 运行时由 MyGo 安装包处理（需验证）。
  - 更新缓存与下载：删除 `~/.veda/update-check.json` 与 `~/.veda/updates`。检查限流状态只保存在内存；安装包下载到系统临时目录（`os.MkdirTemp`，应用退出/安装完成后清理），不写入 `~/.veda`。
  - 删除构建资产 `build/` 中 Wails 专用 Taskfile/NSIS/dmg 脚本（保留需要的图标/签名/证书配置）；保留 LICENSE、README 更新。

### 5.12 需要删除/停用的旧代码

- `frontend/`（React、Vite、Vditor、Tailwind、bindings、静态资源、字体）；`main.go` 的 `//go:embed frontend/dist`。
- `go.mod` 中 `github.com/wailsapp/wails/v3`；`wails3` CLI/Taskfile 构建链。
- `internal/app` 中 `application`/`events` 引用、`ExecJS`、中间件挂载方式；重写为控制器。
- `internal/store` 中除全局 `settings.json` 读写外的全部文件/逻辑：`appdata.go`（旧目录迁移）、`fileindex.go`、`session.go`、`layout.go`、`locks.go`、`workspace.go`、`migration.go`、`config_rewrite.go`、`store.go` 中 `RewritePaths`。
- `internal/app` 中会话/布局/锁/迁移/文件索引/配置重写相关逻辑：`GetSession`/`SaveSession`、`GetLayout`/`SaveSidebarWidth`/`SaveHeadingPanelWidth`/`SaveOpenTabs`、`GetFileLock`/`SaveFileLock`、`GetDataMigrationState`/`RetryDataMigration`、`store.EnsureFileID(s)`/`MoveFileIndex`/`TransferFileIndex`/`RemoveFileIndex`/`EnsureFileTree`/`RewritePaths` 调用、`saveSessionTarget`/`persistWindow` 持久化部分。
- `internal/model` 中已不再持久化的类型：`Session`/`Session` 相关文件、`WindowLayout`/`WorkspaceLayout`、`FileLockState`、`DataMigrationState`、`SettingsBundle`（可保留运行期 `OpenTarget` 结构）。
- `internal/update` 中 `update-check.json` 缓存读写与 `~/.veda/updates` 目录清理逻辑（改为内存限流 + 系统临时目录）。
- 前端迁移遮罩、设置作用域切换、跟随全局等 UI；前端测试/绑定测试 `TestBindingIDsMatchGeneratedFrontend` 改为控制器接口/行为测试。
- `build/config.yml`、`build/darwin`/`windows`/`linux`/`ios`/`android` 中 Wails 专用构建脚本（按需保留图标/签名资源）。

---

## 6. 测试与验证策略

### 6.1 可复用测试

- `internal/store`：只保留 `settings_test.go` 中与全局设置默认值/解析/归一化/保存相关的用例，删除工作区覆盖层、`SettingsBundle`、启动恢复、旧数据迁移、文件索引、会话、布局、锁、路径重写测试；新增“只写 `~/.veda/settings.json`，不产生其它文件”的测试。
- `internal/files`、`internal/search`、`internal/version` 测试基本原样保留（删除与文件索引联动相关的 app 层测试）；确保 Go 1.27 通过。
- `internal/app` 中纯逻辑测试保留并去 Wails 依赖：
  - 窗口尺寸/clamp/spawn 计算（删除布局恢复/`matchSavedScreen` 持久化相关用例，保留工作区 spawn/clamp 算法测试）。
  - 资源目录/图片导入/路径解析/`NormalizeResourceDirectory`（`assets_test.go`，单文件资源目录改为相对文件目录）。
  - 拖拽落点解析/模式回退/结果记录（`drops_test.go`，改为新控制器 API）。
  - 预览 URL/路由/注入/逃逸（`preview_test.go`，保留 HTTP handler 单元测试 + 新增协议/WebView 生命周期）。
  - 删除文件索引/移动重写配置/会话/layout/锁/迁移测试。
- `internal/update` 测试保留（网络 mock、ETag/内存限流、资产选择、临时目录清理、安装脚本），删除磁盘检查缓存与 `~/.veda/updates` 相关用例并改为临时目录。

### 6.2 新增测试

- **视图测试**（`ui.NewTester`，无需真实窗口）：
  - 启动页/设置切换/标签关闭/搜索弹窗/删除确认等交互。
  - 断言 `tt.Untracked()`、`tt.StaticEffects()` 为空；热路径 check `tt.Stats()`。
- **Markdown 往返 golden**：
  - 语料：标题、粗斜体/删除线/下划线、行内代码、链接、图片（相对路径、远程、带 query/hash/尺寸/对齐）、列表/嵌套/任务、引用/嵌套引用、代码块（各语言 info）、表格（对齐/转义）、空行/软硬换行、脚注、HTML 内联/块、`---`、数学、Mermaid、frontmatter、CRLF、中文/emoji。
  - 断言 `ParseMarkdown → Markdown()` 语义不丢内容；与现有 Vditor 保存结果对比，列出可接受格式差异 vs 必须修复的丢失项。
  - 验证 `PlainText`/纯文本往返与行尾。
- **WYSIWYG 操作测试**（`ui.Tester` / `richtext` Document 命令）：格式切换、撤销重做、只读、任务框、表格、图片附件插入/序列化、查找定位与高亮。
- **HTML 预览**：
  - handler 单测：根目录、逃逸、白名单、注入、CSP/headers、桥端点鉴权与 token 绑定。
  - `ui.Tester` 使用 `ui.TestWebView` 验证懒加载前无 WebView、显示后存在、关闭标签/切源码/解锁后销毁；`OnCleanup` 幂等。
  - 真实 GUI 手工/集成测试（macOS/Windows）：启动无 HTML 时不加载引擎；打开 HTML 预览才创建；关闭 HTML 后检查进程（`ps`/任务管理器/Activity Monitor）WebView 引擎进程退出；多个 HTML 标签开关；窗口关闭清理；快捷键从预览页转发。
- **文件系统/拖拽集成**：临时目录测试导入复制/移动/冲突命名、树内移动、只读文件、资源目录边界（目录窗口与单文件窗口）、重命名/移动只改磁盘与内存状态且不写任何 `~/.veda` 其它文件。
- **平台回归清单**：macOS（arm64/x64）、Windows x64：单实例/文件关联/双击打开、启动页/无会话恢复、默认/子窗口定位与显示器 clamp、回收站/重启安装、拖拽复制/移动、剪贴板文件、标题栏/标签拖拽、输入法（中文 IME）、图片粘贴、查找/搜索、全局设置持久化（重启后保留）、不存在工作区覆盖设置、更新下载安装与临时文件清理、检查 `~/.veda` 只有 `settings.json`。

### 6.3 性能与资源验收

- 空白/普通文档启动不加载 WebView 引擎；仅原生 UI 窗口。
- Markdown 文档：打开 1MB/数千段落文档、输入延迟、滚动帧率；代码块高亮使用 `Spans` 时验证大代码块不卡顿。
- 纯文本 8MB 限制下打开/查找/定位表现。
- 目录树万级文件懒加载/搜索取消响应。
- 关闭全部 HTML 标签后确认 WebView 引擎进程退出与常驻内存回落。

---

## 7. 分阶段实施计划

| 阶段 | 内容 | 主要产出 | 完成标准 |
| --- | --- | --- | --- |
| 0. 技术验证 Spike | MyGo 原生窗口跑通；`richtext` Markdown 往返/表格/图片/代码高亮/查找定位试验；`WebView` 懒创建/Destroy/进程退出验证；自定义协议 vs 回环方案验证；Go 1.27.3 + mygo CLI 打包验证 | `docs/spike-notes.md`（可附在 PR）+ 关键决策结论 | 已知缺口有明确方案；macOS 本机可运行与打包 |
| 1. 基础骨架与数据层 | 替换 go.mod/入口/配置；精简 store 为全局 `settings.json`；迁移 files/search/version/update；外部打开/单实例；窗口创建 | 可启动空白原生窗口，能打开文件/目录；仅写 `~/.veda/settings.json` | 设置测试与 files/search/version/update 测试通过；单实例/文件关联可用；`~/.veda` 只产生 settings.json |
| 2. 原生壳 UI | 启动页、侧边栏树、标签栏、文档容器、删除/拖拽弹窗、主题/i18n 基础、全局快捷键 | 可浏览文件树、打开多个标签、新建/重命名/移动/删除、拖拽导入 | 文件管理与导航行为对齐现有前端；`ui.Tester` 覆盖核心交互 |
| 3. 编辑器 | Markdown `richtext`（工具栏/快捷输入/样式主题/图片/标题/查找/只读/自动保存）；纯文本与 HTML 源码；嵌入图片; 查找/大纲 | `.md`/`.txt`/HTML 源码可完整编辑保存 | golden 往返测试通过；关键编辑流程手工验证 |
| 4. HTML 预览 | 协议/回环资源服务、安全策略、WebView 懒加载/销毁状态机、快捷键桥、加载失败态 | HTML 预览可用且按生命周期释放引擎 | 关闭 HTML 后进程验证通过；安全用例通过 |
| 5. 功能补齐 | 工作区搜索、设置完整页（仅全局作用域，含样式/快捷键/更新）、关于/更新、媒体查看、图片缩放/对齐、拖拽与剪贴板 parity、窗口默认/子窗口定位 | 功能 parity | 平台回归清单（macOS/Windows）通过 |
| 6. 清理与发布 | 删除 frontend/Wails 构建资产；更新 mygo.json/CI/发布资产命名；README/维护文档；签名打包；性能检查 | 新版本构建产物 | CI 三平台构建通过（按支持范围）；可发布 |

建议每阶段合并前运行：`go test ./...`、`go vet ./...`、`mygo vet ./...`（若适用）以及针对真实窗口的启动冒烟（至少 macOS）。

---

## 8. 风险、缺口与待确认决策

### 8.1 高风险

1. **移除既有持久化后的体验变化**：不再恢复上次工作区/标签页/窗口位置、侧边栏与大纲宽度、每文件只读状态，也不再迁移旧版本数据；启动固定进入启动页。需确认产品接受这些行为；旧 `~/.veda` 文件保留不动但不再使用，应用只写 `settings.json`。单文件窗口资源目录落到文件所在目录（而非原 `~/.veda/assets`），需确认该路径变更。
2. **Markdown 往返保真度**：`richtext.ParseMarkdown` 与 `Text.Markdown()` 会规范化语法（列表缩进、围栏、转义、软换行等）；Veda 承诺“标准 Markdown、无私有格式”，但用户文件可能被重排格式。必须用 golden 语料验收，明确“语义保真即可”还是“格式尽量不变”；对无法表达的语法不能静默丢失（至少原文保留）。若保存后语义变化，应阻止自动保存或提示转换。
3. **`richtext` 能力缺口**：
   - 数学公式、Mermaid/PlantUML/流程图/callout、HTML 块等 Vditor 可渲染内容在 `richtext` 中无渲染支持（保留文本但不可视化）。需要产品决策：接受不渲染 / 用附件+渲染器（如 WebView/后续扩展） / 保留只读源码块。
   - 图片拖拽缩放与对齐手柄无内置实现；需要自定义控件/对话框或扩展 richtext。
   - 语法高亮需用 `Spans` + `ui/syntax` 自行实现，可能存在大代码块性能/语言覆盖差异。
   - 分割线、脚注、frontmatter 等需逐一验证往返与显示。
   - 自定义 24 项 Markdown 样式无法完整映射到 `richtext.Theme`；需要接受子集/扩展上游/本地 fork 的决策。
4. **WebView 引擎生命周期与平台差异**：
   - 必须确保创建入口唯一且销毁完整；任何额外 WebView/隐藏 WebView2（如 cookie API）都会让引擎常驻。
   - `Untrusted` 页面中快捷键桥需通过协议/回环端点触发应用逻辑，安全边界必须严谨（token 绑定、只读、不暴露文件）。
   - 自定义协议在 Windows WebView2 有响应缓冲/流式限制（大文件、`<video>` Range 最多 4MB/次）；Linux 自定义协议不支持媒体（若保留 Linux）。若预览需要音视频/大资源，优先本地回环 HTTP。
   - 现有 iframe sandbox 允许脚本/表单/弹窗/下载；WebView 的权限/导航/下载策略需逐项配置并对齐，避免放宽或收紧过度。
   - 多个 HTML 标签的预览状态保留 vs 销毁策略需确认（影响引擎常驻数量）。
5. **平台基线与打包变化**：Go 1.27.3+、MyGo macOS 13+（当前 12+）；`mygo build` 产物名称/安装器/签名流程与 Wails 不同；CI 与更新资产匹配需同步修改，否则自动更新失效。
6. **更新机制**：现有自研 GitHub 直链下载 + 安装脚本基于 dmg/zip/NSIS 资产名；MyGo 自带更新是签名 manifest/增量/安装窗口（`mygo.Updater`）。短期保留现有逻辑可减少范围，但需适配 `App.Version()`/退出重启/资产名/签名；长期迁移到 mygo 签名更新会改变发布流水线（需密钥/清单/构建上传），需单独决策。
7. **Wails 行为 parity**：
   - 多窗口/多显示器定位（仅默认/子窗口 spawn，不恢复历史几何）、窗口菜单加速键与自定义快捷键冲突。
   - 拖拽从系统进入时 MyGo `OnFileDrop` 的坐标/落点语义与现有 `DropTargetDetails` 不同，需要重新实现目标目录解析与提示层。
   - 文件剪贴板（Finder/Explorer 可粘贴）与回收站等平台行为需验证 MyGo Clipboard/保留 OS 实现。
   - 标题栏拖拽与标签拖拽手势冲突（当前 Wails 专门用 `InvisibleTitleBarHeight: 0` 规避）；MyGo 下需验证 `DragWindow` 区域与标签元素点击/拖拽。
   - 已移除工作区设置后语言统一为全局，MyGo 应用级 locale 可直接对应，不再存在覆盖冲突。

### 8.2 待确认决策（实现前拍板）

1. 是否接受 macOS 最低版本从 12 提升到 13、构建 Go 版本提升到 1.27.3？是否继续维护 Linux 构建（README 目前声明不支持）？
2. HTML 预览资源服务采用自定义协议 + `Untrusted` 还是本地回环 HTTP？（涉及多平台媒体/安全/复杂度）
3. HTML 预览 WebView 在切换到非活动标签时是否立即销毁，还是保留到标签关闭？
4. 数学/Mermaid/自定义 HTML/脚注/分割线等 Vditor 能力缺失时的产品策略（保留文本、只做源码块、引入渲染扩展或延期）。
5. 24 项 Markdown 自定义样式是接受可映射子集、修改设置 UI，还是扩展 MyGo `richtext.Theme`（提 PR/本地 patch）？
6. 图片缩放/对齐是否必须保留拖拽手柄（决定是否使用自定义 Attachment.Element 或扩展 richtext）。
7. 更新方案：Phase 1 保留现有自研更新并适配，还是直接切换到 mygo 签名更新插件？
8. 是否允许为 HTML 预览启动本地回环 HTTP 服务（部分企业环境/防火墙可能敏感）。
9. 旧版本 `~/.veda` 中遗留的 session/layout/locks/file-index/workspace/update 等文件：保持原地不删（应用忽略），还是启动时提供一次性清理？
10. 单文件窗口的资源目录改为相对文件所在目录是否可接受？（原实现位于 `~/.veda/assets`）

---

## 9. 参考（MyGo 文档与源码位置）

- 本地模块：`~/go/pkg/mod/github.com/egoist/mygo@v1.0.0-beta.14`
- 关键文档：
  - `docs/ui/rich-text-editor.md`、`docs-zh/ui/rich-text-editor.md`
  - `docs/ui/web-view.md`、`docs-zh/ui/web-view.md`
  - `docs/frontend.md#custom-protocols`、`docs/frontend.md#trust`
  - `docs/app.md`、`docs/windows.md`、`docs/documents.md`、`docs/configuration.md`
  - `docs/ui/README.md`、`docs/ui/windows.md`、`docs/ui/drag-and-drop.md`、`docs/ui/find-bar.md`、`docs/ui/testing.md`
  - `examples/notes`（richtext 编辑器完整示例）、`examples/embed-webview`（WebView 标签示例）
- 源码接口：
  - `ui/richtext/{document,editor,text,markdown,markdown_parse,theme,commands}.go`
  - `webview.go`、`protocol.go`、`window.go`、`app.go`、`menu.go`、`clipboard.go`

---

## 10. 附：现状代码文件速查表

| 路径 | 作用 | 处理方式 |
| --- | --- | --- |
| `main.go` | Wails 入口/资源嵌入/单实例/启动目标 | 重写为 MyGo 入口 |
| `internal/app/appservice.go` | 40+ 前端 API | 拆分为控制器/服务；去 IPC |
| `internal/app/window.go` | 窗口几何/创建/菜单/事件 | 重写为 MyGo 窗口控制器，保留算法测试 |
| `internal/app/preview.go` | `/__preview/`、注入桥 | 改为协议/回环 handler + 新桥接 |
| `internal/app/assets.go` | 图片导入/资源目录 | 复用逻辑，去掉 base64 入口 |
| `internal/app/external_open.go` | 文件/命令行/二次启动协调 | 适配 MyGo 文件打开/单实例 |
| `internal/app/migration.go` | 迁移状态 API | 删除 |
| `internal/model/*.go` | 持久化/前端模型 | 移除已废弃持久化类型（Session/Layout/Lock/DataMigration/SettingsBundle）；settings 模型保留全局字段 |
| `internal/store/*.go` | 数据目录/索引/迁移/设置/布局/锁/路径重写 | 仅保留全局 `settings.json` 读写；其余全部删除 |
| `internal/files/*.go` | 文件操作/系统集成/拖拽导入 | 保留，按需接 MyGo 剪贴板/对话框；去掉索引调用 |
| `internal/search/search.go` | 查找/工作区搜索 | 保留，接原生取消/并发 |
| `internal/update/*.go` | 更新检查/下载/安装 | 保留检查下载；去掉磁盘检查缓存/`~/.veda/updates`，下载用系统临时目录；适配退出/重启与资产名 |
| `internal/version/version.go` | semver/版本解析 | 保留比较；版本源对接 MyGo |
| `internal/jsonutil` / `internal/platform` | 原子 JSON/平台属性 | 保留 |
| `frontend/src/**` | React UI/编辑器/设置/i18n/CSS | 逐功能迁移到 `internal/ui`，随后删除 |
| `frontend/public/vditor` / `md-themes` / 字体 | Vditor 静态资源与样式 | 不再需要；样式映射到 richtext.Theme/主题 |
| `frontend/bindings/**` | Wails TS 绑定 | 删除 |
| `build/**`、`Taskfile.yml`、`go.mod`、CI workflow | Wails 构建/打包/发布 | 迁移到 `mygo.json` + `go tool mygo build` + 新 CI |

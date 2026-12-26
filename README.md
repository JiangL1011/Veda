# Veda

Veda 是一款所见即所得（WYSIWYG）的桌面文档编辑器。你在编辑器里看到的样子，就是文档最终保存和呈现的样子，无需在「源码」与「预览」之间来回切换。

- **通用 Markdown 格式**：文档以标准 Markdown 保存，不引入私有格式或专有标记。
- **文件本地存储**：所有文档都存放在你自己的磁盘上，Veda 只是打开和编辑它们，不接管、不上传、不加密你的文件。
- **没有云端服务**：不需要注册账号、不需要登录、不依赖任何在线服务，断网也能完整使用。
- **单一 Go 二进制 / 原生界面**：界面由 [MyGo](https://github.com/egoist/mygo) 原生 UI 绘制，不依赖 Web 前端构建链；Markdown、纯文本与 HTML 源码统一使用 `ui/richtext` 编辑。

> **平台支持**：Veda 仅支持 **macOS 13.0 及以上**与 **Windows**，不提供 Linux、iOS 或 Android 构建。

## 项目结构

| 目录 | 职责 |
| --- | --- |
| `main.go` | 入口：单实例、文件关联/二次启动、注册预览协议、创建初始窗口 |
| `mygo.json` | MyGo 应用配置：名称、标识、版本、图标、文件关联、签名更新 |
| `resources/icon.png` | 应用图标（1024×1024） |
| `internal/app` | 应用控制器：文件/工作区操作、资源保存、预览自定义协议、拖拽导入、外部打开协调 |
| `internal/ui` | MyGo 原生界面：启动页、文件树、标签页、文档容器、Markdown/文本编辑器、HTML 预览、查找、工作区搜索、设置、主题与 i18n |
| `internal/model` | 共享数据结构 |
| `internal/store` | 持久化：仅 `~/.veda/settings.json` 与 `~/.veda/workspace.json` |
| `internal/files` | 本地文件操作、回收站/剪贴板/文件管理器集成、拖拽文件导入 |
| `internal/search` | 当前文件与工作区搜索 |
| `internal/jsonutil` | JSON 原子写入 |

## 环境要求

| 依赖 | 版本 / 说明 |
| --- | --- |
| [Go](https://go.dev/dl/) | **1.27.3 或更高**（`go.mod` 已固定 MyGo CLI 为 tool） |
| macOS | 13.0 及以上 |
| Windows | Windows 10/11 x64（WebView2 由安装包处理；仅 HTML 预览需要） |

无需 Node.js、npm、Wails 或 Task。

## 开发与构建

```bash
# 开发运行（自动重建并重启）
go tool mygo dev

# 运行测试与检查
go test ./...
go vet ./...
go tool mygo vet

# 构建当前平台
go tool mygo build

# 指定平台（macOS arm64 + amd64，Windows amd64）
go tool mygo build -platform "darwin/arm64,darwin/amd64"
go tool mygo build -platform windows/amd64
```

产物输出到 `dist/`。

## 本地数据

应用只需要两项持久化，均位于 `~/.veda/`（Windows 为 `%USERPROFILE%\.veda\`）：

- `settings.json`：全局设置（主题、语言、只读默认、最大标签数、标签布局、拖拽模式、自动检查更新、快捷键、Markdown 编辑宽度与大纲开关、HTML 默认视图）。
- `workspace.json`：已知工作区路径列表，用于启动页的「打开项目」选择。

不会再生成本地索引、会话、窗口位置、布局、文件锁、工作区私有设置或数据迁移文件；窗口几何、打开的标签页、只读状态、侧边栏与大纲宽度都只在运行期有效。

图片等资源固定保存到：

- 工作区窗口：`<workspace>/.assets/`
- 非工作区窗口：文档同目录下 `<文档名>.assets/`（如 `note.md` → `note.assets/`）

## 自动更新

自动更新使用 MyGo 签名更新（`mygo.Updater` + `plugins/updater`）。`mygo.json` 的 `updates.publicKey` 是更新签名公钥；私钥应由维护者保管并配置为 GitHub Secrets 中的 `MYGO_UPDATER_PRIVATE_KEY`，发布时执行：

```bash
MYGO_UPDATER_PRIVATE_KEY="$(cat path/to/mygo-update.key)" \
  go tool mygo build -platform "darwin/arm64,darwin/amd64" -upload
```

`mygo.json` 中没有私钥路径，私钥不应提交到仓库。发布流程只需推送 `v*` tag，GitHub Actions 会创建 draft release、构建并上传各平台安装包、归档、增量与更新清单。更新说明来自 `CHANGELOG.md` 中对应的 `## <version>` 段落。

> 从旧版本（Wails/自研更新器）升级到首个 MyGo 签名更新版本时，需要用户手动安装一次新版本；之后的更新由 MyGo 更新器接管。

## 许可证

本项目采用 [MIT 许可证](LICENSE) 开源，Copyright (c) 2026 JiangL1011。

# 更新日志

## 0.3.1

- 修复 Markdown 设置中编辑区宽度说明文字重复显示的问题。
- 完善编辑区宽度提示文案，明确支持 px 与百分比（如 750px、60%）。

## 0.3.0

- 重构为单一 Go 二进制与 MyGo 原生 UI，移除 Wails 与 React/Vite/Vditor 前端构建链。
- Markdown 与纯文本/HTML 源码统一使用 `ui/richtext` 编辑，支持工具栏、代码块高亮、当前文件查找与大纲面板。
- HTML 预览改用 `mygo.WebView` 与自定义协议 `veda-preview://`，懒创建并保留到标签页关闭时销毁，不再使用本地回环 HTTP。
- 持久化精简为全局 `~/.veda/settings.json` 与工作区列表 `~/.veda/workspace.json`；移除文件索引、会话、布局、锁、工作区设置覆盖层、迁移与路径重写。
- 图片资源固定保存到工作区 `.assets/` 或单文件 `<文档名>.assets/`。
- 自动更新切换到 MyGo 签名更新（`mygo.Updater` + `plugins/updater`）。
- 启动页新增工作区列表、搜索、新建工作区与临时文档。
- 单文件窗口支持多标签页，从系统打开文件时复用已有单文件窗口，关闭最后一个标签页时自动关闭窗口。
- 仅支持 macOS 13+ 与 Windows，要求 Go 1.27.3+。

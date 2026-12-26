package model

// GeneralSettings 是应用级别的界面偏好设置（仅全局）。
type GeneralSettings struct {
	Theme    string `json:"theme"`
	Language string `json:"language"`
	// AutoReadonly 为 true 时文档默认以锁定状态打开；只读状态不持久化。
	AutoReadonly bool `json:"autoReadonly"`
	// MaxDocTabs 是每个工作区窗口最多保留的文档标签页数量；非工作区窗口不限。
	MaxDocTabs int `json:"maxDocTabs"`
	// DocTabsLayout 控制标签页单行滚动或多行换行显示。
	DocTabsLayout string `json:"docTabsLayout"`
	// AutoCheckUpdates 控制是否自动检查更新。
	AutoCheckUpdates bool `json:"autoCheckUpdates"`
	// DragDropMode 决定拖拽进来的文件如何进入工作区："ask" / "copy" / "move"。
	DragDropMode string `json:"dragDropMode"`
}

// MarkdownSettings 控制编辑区画布与大纲面板。
type MarkdownSettings struct {
	EditorWidth      string `json:"editorWidth"`
	ShowHeadingPanel bool   `json:"showHeadingPanel"`
}

// HtmlSettings 控制 HTML 文件的打开方式。
type HtmlSettings struct {
	// DefaultView 是 HTML 文件默认的打开方式："source" 显示源码，"preview" 渲染预览。
	DefaultView string `json:"defaultView"`
}

// ShortcutSettings 保存可配置的命令快捷键。
// 空字符串表示该命令未绑定快捷键；JSON 中缺失的字段则沿用默认值。
type ShortcutSettings struct {
	SearchCurrentFile string `json:"searchCurrentFile"`
	SearchWorkspace   string `json:"searchWorkspace"`
	CloseTab          string `json:"closeTab"`
}

// AppSettings 是 ~/.veda/settings.json 的内容。
type AppSettings struct {
	General   GeneralSettings  `json:"general"`
	Markdown  MarkdownSettings `json:"markdown"`
	Shortcuts ShortcutSettings `json:"shortcuts"`
	Html      HtmlSettings     `json:"html"`
}

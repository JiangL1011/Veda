package ui

import (
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"veda/internal/app"
	"veda/internal/model"
	"veda/internal/store"
)

// UI 是原生界面层：持有一个应用控制器、共享设置信号与窗口注册表。
type UI struct {
	App         *app.App
	settings    *ui.Signal[model.AppSettings]
	available   *ui.Signal[string]
	updaterTick *ui.Signal[int]

	mu      sync.Mutex
	byWin   map[*mygo.Window]*WindowState
	byID    map[int]*WindowState
	fakeID  int
	nextSeq int

	pickFile   func(parent *mygo.Window) (*model.OpenTarget, error)
	pickFolder func(parent *mygo.Window) (*model.OpenTarget, error)
	pickSave   func(parent *mygo.Window, defaultName string) (string, error)
}

// New 创建界面管理器并挂到应用控制器上。
func New(a *app.App) *UI {
	settings, err := a.Settings()
	if err != nil {
		settings = store.DefaultSettings()
	}
	u := &UI{
		App:         a,
		settings:    ui.NewSignal(settings),
		available:   ui.NewSignal(""),
		updaterTick: ui.NewSignal(0),
		byWin:       map[*mygo.Window]*WindowState{},
		byID:        map[int]*WindowState{},
		pickFile:    defaultPickFile,
		pickFolder:  defaultPickFolder,
		pickSave:    defaultPickSave,
	}
	a.SetWindowOpener(u.openTargetWindow)
	a.SetExternalFileOpener(u.openExternalFile)
	a.SetInitialWindowClaimer(u.claimInitialWindow)
	a.SetPreviewKeyHandler(u.handlePreviewKey)
	u.applyTheme(settings)
	return u
}

// Settings 返回共享设置信号（只读）。
func (u *UI) Settings() *ui.Signal[model.AppSettings] { return u.settings }

// SaveSettings 保存全局设置并立即更新所有读取设置的地方。
func (u *UI) SaveSettings(settings model.AppSettings) error {
	saved, err := u.App.SaveSettings(settings)
	if err != nil {
		return err
	}
	u.settings.Set(saved)
	u.applyTheme(saved)
	applyMyGoLocale(saved.General.Language)
	return nil
}

func themeSource(settings model.AppSettings) mygo.ThemeSource {
	switch settings.General.Theme {
	case "light":
		return mygo.ThemeLight
	case "dark":
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

func (u *UI) applyTheme(settings model.AppSettings) {
	if !mygo.App.IsReady() {
		return
	}
	mygo.Theme.SetSource(themeSource(settings))
}

// ApplyStartupTheme 在主线程启动前应用保存的主题偏好。
func ApplyStartupTheme(settings model.AppSettings) {
	mygo.Theme.SetSource(themeSource(settings))
}

// ApplyStartupLocale 在主线程启动前应用保存的语言，让 MyGo 自带菜单、更新窗口、
// 查找栏与文本编辑命令等内置文案跟随 Veda 的语言设置。
func ApplyStartupLocale(settings model.AppSettings) {
	applyMyGoLocale(settings.General.Language)
}

func applyMyGoLocale(lang string) {
	setUILanguage(lang)
	defer func() { _ = recover() }()
	mygo.App.SetLanguages("zh-Hans", "en")
	mygo.App.SetLocale(myGoLocaleTag(lang))
}

func myGoLocaleTag(lang string) string {
	if lang == "en" {
		return "en"
	}
	return "zh-Hans"
}

// EnableUpdater 订阅更新器变化，让更新入口能实时反映可用版本。
func (u *UI) EnableUpdater() {
	u.setAvailable(availableVersion())
	off := onUpdaterChange(func() {
		u.setAvailable(availableVersion())
	})
	_ = off
}

func (u *UI) setAvailable(v string) {
	u.available.Set(v)
	u.updaterTick.Update(func(n int) int { return n + 1 })
}

// FocusAnyWindow 在二次启动没有文件参数时把已有窗口带到前台。
func (u *UI) FocusAnyWindow() {
	u.mu.Lock()
	var latest *WindowState
	for _, ws := range u.byWin {
		if latest == nil || ws.seq > latest.seq {
			latest = ws
		}
	}
	u.mu.Unlock()
	if latest != nil && latest.win != nil {
		latest.win.Restore()
		latest.win.Show()
		latest.win.Focus()
	}
}

// RegisterProtocol 注册预览自定义协议（必须在 App.Run 前调用）。
func (u *UI) RegisterProtocol() error {
	return mygo.Protocol.Handle(app.PreviewScheme, u.App.PreviewHandler())
}

func (u *UI) registerWindow(ws *WindowState) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if ws.win != nil {
		u.byWin[ws.win] = ws
	}
	u.byID[ws.id] = ws
}

func (u *UI) unregisterWindow(ws *WindowState) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if ws.win != nil {
		delete(u.byWin, ws.win)
	}
	delete(u.byID, ws.id)
}

func (u *UI) windowByID(id int) *WindowState {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.byID[id]
}

func (u *UI) windowFor(win *mygo.Window) *WindowState {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.byWin[win]
}

func (u *UI) currentWindow() *mygo.Window {
	// MyGo 没有稳定的跨平台 CurrentWindow 公开 API，这里遍历已注册窗口，
	// 使用最近创建的窗口作为后备。
	u.mu.Lock()
	defer u.mu.Unlock()
	var latest *WindowState
	for _, ws := range u.byWin {
		if latest == nil || ws.seq > latest.seq {
			latest = ws
		}
	}
	if latest == nil {
		return nil
	}
	return latest.win
}

func (u *UI) handlePreviewKey(session *app.PreviewSession, ev app.PreviewKeyEvent) {
	ws := u.windowByID(session.WindowID)
	if ws == nil || ws.win == nil {
		return
	}
	key, ok := keyFromPreview(ev.Key, ev.Code)
	if !ok {
		return
	}
	mods := ui.Modifiers(0)
	if ev.Meta {
		mods |= ui.Super
	}
	if ev.Ctrl {
		mods |= ui.Ctrl
	}
	if ev.Alt {
		mods |= ui.Alt
	}
	if ev.Shift {
		mods |= ui.Shift
	}
	ws.win.Update(func() {
		ws.handleKey(ui.KeyEvent{Key: key, Mods: mods})
	})
}

func (u *UI) claimInitialWindow(win *mygo.Window, target *model.OpenTarget) {
	ws := u.windowFor(win)
	if ws != nil {
		ws.setTarget(target)
	}
}

// openTargetWindow 由应用控制器调用，打开目标窗口或启动页窗口。
func (u *UI) openTargetWindow(target *model.OpenTarget, parent *mygo.Window) *mygo.Window {
	return u.newWindow(target, parent)
}

// isNonWorkspaceWindowTarget 报告目标是否属于非工作区窗口（已存在文件或未命名临时文档）。
func isNonWorkspaceWindowTarget(target *model.OpenTarget) bool {
	return target != nil && (target.Kind == "file" || target.Kind == "temp")
}

// latestNonWorkspaceWindow 返回最近创建且仍存在的非工作区窗口。
func (u *UI) latestNonWorkspaceWindow() *WindowState {
	u.mu.Lock()
	defer u.mu.Unlock()
	var latest *WindowState
	for _, ws := range u.byID {
		if ws.win != nil && ws.win.IsDestroyed() {
			continue
		}
		cur := ws.workspace.Peek()
		if cur == nil || !isNonWorkspaceWindowTarget(cur.target) {
			continue
		}
		if latest == nil || ws.seq > latest.seq {
			latest = ws
		}
	}
	return latest
}

// openExternalFile 把外部打开的文件放进已有非工作区窗口的新标签页。
// 没有可用非工作区窗口时返回 nil，由调用方新开窗口。
func (u *UI) openExternalFile(target *model.OpenTarget) *mygo.Window {
	if target == nil || target.Kind != "file" {
		return nil
	}
	ws := u.latestNonWorkspaceWindow()
	if ws == nil {
		return nil
	}
	open := func() {
		cur := ws.workspace.Peek()
		if cur == nil || !isNonWorkspaceWindowTarget(cur.target) || cur.tabs == nil {
			return
		}
		cur.tabs.openFile(target.Path)
	}
	if ws.win != nil && !ws.win.IsDestroyed() {
		ws.win.Update(open)
		return ws.win
	}
	open()
	return nil
}

func (u *UI) newWindow(target *model.OpenTarget, parent *mygo.Window) *mygo.Window {
	u.mu.Lock()
	u.nextSeq++
	seq := u.nextSeq
	u.mu.Unlock()

	opts := mygo.WindowOptions{
		Title:           "Veda",
		Width:           app.DefaultWindowWidth,
		Height:          app.DefaultWindowHeight,
		MinWidth:        app.MinWindowWidth,
		MinHeight:       app.MinWindowHeight,
		BackgroundColor: themeBackgroundCSS,
		TitleBarStyle:   mygo.TitleBarHidden,
	}
	if runtime.GOOS == "darwin" {
		opts.TitleBarStyle = mygo.TitleBarHiddenInset
		// 显式固定隐藏式标题栏高度，避免 macOS 26 工具栏把红绿灯区撑高，
		// 同时让红绿灯在紧凑的标题栏内垂直居中。
		opts.TitleBarHeight = compactBarHeight
	}
	if parent != nil {
		if bounds := parent.Bounds(); bounds.Width > 0 && bounds.Height > 0 {
			work := mygo.Rectangle{}
			if disp := mygo.Screen.DisplayMatching(bounds); disp.WorkArea.Width > 0 {
				work = disp.WorkArea
			} else if disp := mygo.Screen.PrimaryDisplay(); disp.WorkArea.Width > 0 {
				work = disp.WorkArea
			}
			layout := app.SpawnWindowLayout(
				app.WindowRect{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: bounds.Height},
				app.WindowRect{X: work.X, Y: work.Y, Width: work.Width, Height: work.Height},
			)
			opts.Width = layout.Width
			opts.Height = layout.Height
			opts.Position = &mygo.Point{X: layout.X, Y: layout.Y}
		}
	}

	ws := newWindowState(u, nil, seq)
	opts.Content = ui.View(ws.view)
	win := mygo.NewWindow(opts)
	ws.win = win
	ws.id = win.ID()
	u.registerWindow(ws)
	if target != nil {
		ws.initTarget(target)
	}
	win.OnClose(func(e *mygo.CloseEvent) {
		ws.saveAllSync()
	})
	win.OnClosed(func() {
		ws.dispose()
		u.unregisterWindow(ws)
	})
	return win
}

// OpenNewWindow 打开一个空白的启动页窗口。
func (u *UI) OpenNewWindow(parent *mygo.Window) *mygo.Window {
	return u.newWindow(nil, parent)
}

func (u *UI) pickCurrentFile() (*model.OpenTarget, error) {
	parent := u.currentWindow()
	return u.pickFile(parent)
}

func (u *UI) pickCurrentFolder() (*model.OpenTarget, error) {
	parent := u.currentWindow()
	return u.pickFolder(parent)
}

func defaultPickFile(parent *mygo.Window) (*model.OpenTarget, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:  parent,
		Title:   "打开文件",
		Filters: []mygo.FileFilter{{Name: "文本与 Markdown", Extensions: []string{"md", "markdown", "txt", "text"}, MIMETypes: []string{"text/*"}}},
	})
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	abs, err := filepath.Abs(paths[0])
	if err != nil {
		return nil, err
	}
	return &model.OpenTarget{Kind: "file", Path: abs}, nil
}

func defaultPickFolder(parent *mygo.Window) (*model.OpenTarget, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: "打开文件夹", Directory: true})
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	abs, err := filepath.Abs(paths[0])
	if err != nil {
		return nil, err
	}
	return &model.OpenTarget{Kind: "directory", Path: abs}, nil
}

func defaultPickSave(parent *mygo.Window, defaultName string) (string, error) {
	if strings.TrimSpace(defaultName) == "" {
		defaultName = "未命名.md"
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:            parent,
		Title:             "保存",
		DefaultPath:       defaultName,
		CreateDirectories: true,
		Filters:           []mygo.FileFilter{{Name: "Markdown 与文本", Extensions: []string{"md", "markdown", "txt", "text"}, MIMETypes: []string{"text/*"}}},
	})
	if err != nil || strings.TrimSpace(path) == "" {
		return "", err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return abs, nil
}

// OpenTargetNewWindow 在当前或指定窗口打开目标（用于菜单/对话框）。
func (u *UI) OpenTargetNewWindow(target *model.OpenTarget, parent *mygo.Window) *mygo.Window {
	if target == nil {
		return nil
	}
	if target.Kind == "directory" {
		_, _ = u.App.RegisterWorkspace(target.Path)
	}
	return u.App.OpenTarget(target, parent)
}

// SetupMenu 安装应用菜单。
func (u *UI) SetupMenu() {
	mygo.App.SetMenu(NewAppMenu(u))
}

// FolderName 返回路径最后一段。
func FolderName(path string) string {
	trimmed := strings.TrimRight(path, `/\`)
	if trimmed == "" {
		return path
	}
	if i := strings.LastIndexAny(trimmed, `/\`); i >= 0 {
		return trimmed[i+1:]
	}
	return trimmed
}

// FileName 返回路径最后一段。
func FileName(path string) string { return FolderName(path) }

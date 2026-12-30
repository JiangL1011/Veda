package ui

import (
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"veda/internal/app"
	"veda/internal/model"
)

// WindowState 是一个窗口的运行期状态。
type WindowState struct {
	u   *UI
	app *app.App
	win *mygo.Window
	id  int
	seq int
	c   *ui.Context

	workspace *ui.Signal[*WorkspaceState]

	settingsOpen *ui.Signal[bool]
	settingsPage *ui.Signal[int]

	launchQuery      *ui.Signal[string]
	launchWorkspaces *ui.Signal[[]string]
	launchOpen       *ui.Signal[bool]
	newWorkspaceOpen *ui.Signal[bool]
	newWorkspaceName *ui.Signal[string]
	newWorkspaceLoc  *ui.Signal[string]
	newWorkspaceErr  *ui.Signal[string]

	fileDrag      *ui.Signal[bool]
	fileDropLabel *ui.Signal[string]

	localeGen     *ui.Signal[int]
	settingsDraft *ui.Signal[model.AppSettings]
	settingsErr   *ui.Signal[string]
	settingsTimer *time.Timer

	newWebView func(rawURL, token string, sessionState []byte) (*previewWebView, error)

	// HTML 预览：整个窗口复用一个 WebView，在活动 HTML 标签间切换地址。
	previewHandle     *previewWebView
	previewOwner      string
	previewTokenMu    sync.Mutex
	previewToken      string
	previewWebSession *mygo.Session
	previewCrashes    int
	previewViewSig    *ui.Signal[ui.NativeWebView]
	previewOwnerSig   *ui.Signal[string]

	mu     sync.Mutex
	closed bool

	// mainQueue 在无窗口的界面测试里保存后台回调，由主线程（测试 goroutine）
	// 通过 drainMain 串行执行，避免与视图渲染或断言并发读写界面状态。
	mainMu    sync.Mutex
	mainQueue []func()
}

func newWindowState(u *UI, target *model.OpenTarget, seq int) *WindowState {
	w := &WindowState{
		u:                u,
		app:              u.App,
		seq:              seq,
		workspace:        ui.NewSignal[*WorkspaceState](nil),
		settingsOpen:     ui.NewSignal(false),
		settingsPage:     ui.NewSignal(0),
		launchQuery:      ui.NewSignal(""),
		launchWorkspaces: ui.NewSignalFunc([]string(nil), slices.Equal),
		launchOpen:       ui.NewSignal(false),
		newWorkspaceOpen: ui.NewSignal(false),
		newWorkspaceName: ui.NewSignal("untitled"),
		newWorkspaceLoc:  ui.NewSignal(""),
		newWorkspaceErr:  ui.NewSignal(""),
		fileDrag:         ui.NewSignal(false),
		fileDropLabel:    ui.NewSignal(""),
		localeGen:        ui.NewSignal(0),
		settingsDraft:    ui.NewSignal(u.settings.Peek()),
		settingsErr:      ui.NewSignal(""),
		previewViewSig:   ui.NewSignal[ui.NativeWebView](nil),
		previewOwnerSig:  ui.NewSignal(""),
	}
	u.mu.Lock()
	u.fakeID--
	w.id = u.fakeID
	u.mu.Unlock()
	if target != nil {
		w.initTarget(target)
	} else {
		w.reloadLaunchWorkspaces()
	}
	return w
}

// initTarget 在窗口（或测试）准备好后初始化打开目标。真实窗口中此时 win 已赋值，
// 因此目录树与文档加载会走异步 goroutine，不阻塞主线程。
func (w *WindowState) initTarget(target *model.OpenTarget) {
	if target == nil {
		return
	}
	if target.Kind != "temp" && target.Path == "" {
		return
	}
	if target.Kind != "temp" {
		w.app.AllowTarget(target)
	}
	w.workspace.Set(newWorkspaceState(w, target))
}

func (w *WindowState) lang() string { return w.u.settings.Peek().General.Language }

func (w *WindowState) tr(key string) string { return Tr(w.lang(), key) }

func (w *WindowState) tf(key string, vars map[string]string) string {
	return Tf(w.lang(), key, vars)
}

func (w *WindowState) settings() model.AppSettings { return w.u.settings.Peek() }

func (w *WindowState) setTarget(target *model.OpenTarget) {
	if target == nil {
		return
	}
	if target.Kind != "temp" && target.Path == "" {
		return
	}
	apply := func() { w.initTarget(target) }
	if w.win != nil {
		w.win.Update(apply)
	} else {
		apply()
	}
}

func (w *WindowState) openTempDocument() {
	apply := func() {
		if ws := w.workspace.Peek(); ws != nil && ws.tabs != nil {
			ws.tabs.openTemp()
			return
		}
		target := &model.OpenTarget{Kind: "temp"}
		w.workspace.Set(newWorkspaceState(w, target))
	}
	if w.win != nil {
		w.win.Update(apply)
	} else {
		apply()
	}
}

func (w *WindowState) view() {
	w.drainMain()
	c := ui.Current()
	w.c = c
	w.u.registerWindow(w)
	applyVedaTheme(c)

	root := ui.Column().Style(fillCol)
	root.OnKey(func(ev ui.KeyEvent) bool { return w.handleKey(ev) })
	root.OnFileDrop(func(files []string) { w.handleDroppedFiles(files, "") })
	root.OnFileDragOver(func(over bool) {
		w.fileDrag.Set(over)
		if !over {
			w.fileDropLabel.Set("")
			if ws := w.workspace.Peek(); ws != nil && ws.tree != nil {
				ws.tree.dropHover.Set("")
			}
		} else if ws := w.workspace.Peek(); ws != nil && ws.target.Kind == "directory" {
			w.fileDropLabel.Set(filepath.Base(ws.target.Path))
		}
	})
	root.Children(func() {
		w.registerWindowShortcuts()
		ui.DynamicOn(func() int { return w.localeGen.Get() }, func(int) {
			ui.Dynamic(func() {
				ws := w.workspace.Get()
				if ws == nil {
					w.launchView()
				} else {
					ws.view()
				}
			})
		})
		w.settingsDialog()
		// 系统文件拖拽提示层。
		ui.Show(func() bool { return w.fileDrag.Get() }, func() {
			ui.Column().Style(
				s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0),
				s.Align(s.Start), s.Justify(s.End), s.Padding(24),
			).Children(func() {
				ui.Box().Style(
					s.Padding(10, 18),
					s.Radius(10),
					s.Background(s.Palette.Inverse),
					s.TextColor(s.Palette.InverseText),
					s.FontSize(13),
				).Children(func() {
					ui.Text(func() string {
						if label := w.fileDropLabel.Get(); label != "" {
							return w.tf("drop.hint", map[string]string{"target": label})
						}
						return w.tr("drop.hintGeneric")
					})
				})
			})
		})
	})
}

// registerWindowShortcuts 把设置中的快捷键注册为窗口级快捷键：
// 只要焦点还在应用内（包括未聚焦任何输入框、焦点在侧边栏或查找栏时）都会触发。
func (w *WindowState) registerWindowShortcuts() {
	ui.DynamicOn(func() string {
		sc := w.u.settings.Get().Shortcuts
		return sc.SearchCurrentFile + "\x00" + sc.SearchWorkspace + "\x00" + sc.CloseTab
	}, func(string) {
		sc := w.u.settings.Peek().Shortcuts
		bindWindowShortcut(sc.SearchWorkspace, func() {
			if w.settingsOpen.Peek() {
				return
			}
			if ws := w.workspace.Peek(); ws != nil && ws.target.Kind == "directory" {
				ws.openSearch()
			}
		})
		bindWindowShortcut(sc.CloseTab, func() {
			if w.settingsOpen.Peek() {
				return
			}
			if ws := w.workspace.Peek(); ws != nil && ws.search != nil && ws.search.open.Peek() {
				return
			}
			w.closeTabOrWindow()
		})
		// 文件内查找栏打开时，无论焦点在窗口的哪个元素上，Escape 都关闭它。
		ui.Shortcut(0, ui.KeyEscape, func() {
			if w.settingsOpen.Peek() {
				return
			}
			if ws := w.workspace.Peek(); ws != nil && ws.tabs != nil {
				if d := ws.tabs.activeDoc(); d != nil && d.find.open.Peek() {
					d.find.open.Set(false)
				}
			}
		})
		bindWindowShortcut(sc.SearchCurrentFile, func() {
			if w.settingsOpen.Peek() {
				return
			}
			if ws := w.workspace.Peek(); ws != nil {
				ws.startFindInActive()
			}
		})
	})
}

func bindWindowShortcut(raw string, fn func()) {
	ks := parseShortcut(raw)
	if ks.IsZero() {
		return
	}
	ui.Shortcut(ks.Mods, ks.Key, fn)
}

func (w *WindowState) handleKey(ev ui.KeyEvent) bool {
	if w.settingsOpen.Peek() {
		return false
	}
	if ev.Key == ui.KeyS && (ev.Mods == ui.Cmd || ev.Mods == ui.Ctrl) {
		w.saveActive()
		return true
	}
	return false
}

func (w *WindowState) closeTabOrWindow() {
	if ws := w.workspace.Peek(); ws != nil && ws.tabs != nil && ws.tabs.closeActive() {
		return
	}
	if w.win != nil {
		w.win.Close()
	}
}

func (w *WindowState) saveActive() {
	if ws := w.workspace.Peek(); ws != nil && ws.tabs != nil {
		if d := ws.tabs.activeDoc(); d != nil {
			d.SaveNow()
		}
	}
}

func (w *WindowState) saveAllSync() {
	if ws := w.workspace.Peek(); ws != nil {
		ws.saveAllSync()
	}
}

func (w *WindowState) dispose() {
	if w.settingsTimer != nil {
		w.settingsTimer.Stop()
		w.settingsTimer = nil
	}
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.closed = true
	w.mu.Unlock()
	w.saveAllSync()
	if ws := w.workspace.Peek(); ws != nil {
		ws.dispose()
	}
	w.destroyPreviewHandle()
	w.app.ReleaseWindowPreviews(w.id)
}

func (w *WindowState) handleDroppedFiles(files []string, hintDir string) {
	w.fileDrag.Set(false)
	w.fileDropLabel.Set("")
	if len(files) == 0 {
		return
	}
	ws := w.workspace.Peek()
	if ws == nil || ws.target.Kind != "directory" {
		for _, target := range app.DroppedTargets(files) {
			// 非工作区窗口（含临时文档）里拖入的普通文件直接作为新标签页打开；
			// 目录仍然交给新窗口。
			if ws != nil && isNonWorkspaceWindowTarget(ws.target) && ws.tabs != nil && target.Kind == "file" {
				w.app.AllowTarget(target)
				ws.tabs.openFile(target.Path)
				continue
			}
			w.u.OpenTargetNewWindow(target, w.win)
		}
		return
	}
	ws.handleSystemDrop(files, hintDir)
}

func (w *WindowState) openSettings(page int) {
	w.settingsDraft.Set(w.u.settings.Peek())
	w.settingsErr.Set("")
	w.settingsPage.Set(page)
	w.settingsOpen.Set(true)
}

func (w *WindowState) runOnMain(fn func()) {
	if w.win == nil {
		w.mainMu.Lock()
		w.mainQueue = append(w.mainQueue, fn)
		w.mainMu.Unlock()
		return
	}
	if w.win.IsDestroyed() {
		return
	}
	w.win.Update(fn)
}

// drainMain 在当前（主）线程上依次执行排队后的后台回调。
func (w *WindowState) drainMain() {
	for {
		w.mainMu.Lock()
		if len(w.mainQueue) == 0 {
			w.mainMu.Unlock()
			return
		}
		fn := w.mainQueue[0]
		w.mainQueue[0] = nil
		w.mainQueue = w.mainQueue[1:]
		w.mainMu.Unlock()
		fn()
	}
}

func (w *WindowState) settingsButton() {
	iconButton("settings", w.tr("sidebar.settings"), w.tr("sidebar.settings"), iconBtn, s.Padding(5, 8)).OnClick(func() {
		w.openSettings(0)
	})
}

func (w *WindowState) updateButton() {
	ui.Show(func() bool { return w.u.available.Get() != "" }, func() {
		el := ui.Button("").Label(w.tr("update.button")).Tooltip(w.tr("update.buttonHint")).Style(iconBtn, s.Padding(5, 8), s.TextColor(s.Palette.Accent)).OnClick(func() {
			checkForUpdates()
		})
		el.Children(func() {
			ui.Icon(svgIcon("download")).Style(s.Width(15), s.Height(15), s.NoShrink(true))
			ui.Text(func() string { return w.u.available.Get() }).Style(s.FontSize(12))
		})
	})
}

// runAsync 在真实窗口中把工作放到 goroutine，完成后经 Window.Update 回到主线程；
// 在无窗口的界面测试里同步执行，便于断言。
func runAsync[T any](w *WindowState, work func() T, apply func(T)) {
	if w == nil || w.win == nil {
		apply(work())
		return
	}
	go func() {
		result := work()
		if w.win.IsDestroyed() {
			return
		}
		w.win.Update(func() { apply(result) })
	}()
}

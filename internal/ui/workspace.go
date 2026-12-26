package ui

import (
	"path/filepath"
	"slices"

	"github.com/egoist/mygo/ui"

	s "github.com/egoist/mygo/style"

	"veda/internal/app"
	"veda/internal/model"
)

// WorkspaceState 是一个窗口里打开的文件或目录工作区的运行期状态。
type WorkspaceState struct {
	w   *WindowState
	u   *UI
	app *app.App

	target *model.OpenTarget
	tree   *TreeState
	tabs   *TabsState
	search *WorkspaceSearchState

	sidebarWidth *ui.Signal[float32]

	dropPrompt     *ui.Signal[*DropPromptState]
	dropErrorsOpen *ui.Signal[bool]
	dropErrors     *ui.Signal[[]string]

	watch *workspaceWatch
}

// DropPromptState 是一次等待用户选择复制/移动的拖拽导入。
type DropPromptState struct {
	Files     []string
	DestDir   string
	Workspace string
}

func newWorkspaceState(w *WindowState, target *model.OpenTarget) *WorkspaceState {
	ws := &WorkspaceState{
		w:              w,
		u:              w.u,
		app:            w.app,
		target:         target,
		tabs:           newTabsState(w),
		sidebarWidth:   ui.NewSignal(float32(256)),
		dropPrompt:     ui.NewSignal[*DropPromptState](nil),
		dropErrorsOpen: ui.NewSignal(false),
		dropErrors:     ui.NewSignalFunc([]string(nil), slices.Equal),
		search:         newWorkspaceSearchState(w),
	}
	ws.tabs.ws = ws
	if target.Kind == "directory" {
		ws.tree = newTreeState(ws, target.Path)
		ws.tree.loadDir(target.Path)
	} else if target.Kind == "temp" {
		ws.tabs.openTemp()
	} else {
		ws.tabs.openFile(target.Path)
	}
	ws.startWatching()
	return ws
}

func (ws *WorkspaceState) view() {
	if ws.target.Kind == "directory" {
		ws.directoryView()
	} else {
		ws.fileView()
	}
	if ws.search != nil {
		ws.search.view()
	}
	ws.dropDialogs()
}

func (ws *WorkspaceState) directoryView() {
	c := ui.Current()
	bar := c.TitleBar()
	ui.Row().Style(fillRow).Children(func() {
		ws.sidebarView(bar)
		// 拖动分隔条调整侧边栏宽度（仅运行期有效）。
		ws.resizeHandle(ws.sidebarWidth, 180, 480, false)
		ui.Column().Style(fillCol, s.Grow(1), s.MinWidth(0), s.Background(s.Palette.Background)).Children(func() {
			ws.tabs.tabStrip(bar, true)
			ws.tabs.docPane(true)
		})
	})
}

func (ws *WorkspaceState) fileView() {
	c := ui.Current()
	bar := c.TitleBar()
	ui.Column().Style(fillCol, s.Background(s.Palette.Background)).Children(func() {
		ws.tabs.tabStrip(bar, false)
		ws.tabs.docPane(false)
	})
}

func (ws *WorkspaceState) sidebarView(bar ui.Reader[ui.TitleBar]) {
	ui.Column().Style(sidePanel, s.Dynamic(func() s.Attr { return s.Width(s.Px(ws.sidebarWidth.Get())) })).Children(func() {
		// 顶部留出窗口控件空间，同时作为拖拽区。
		ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
			b := bar.Get()
			return s.Of(
				s.Width(s.Fill), s.Height(titleBarHeight(b)),
				s.Padding(0, 10, 0, sidebarHeaderLeftPad(b)),
				s.Align(s.Center), s.Gap(6),
			)
		})).Children(func() {
			ui.Text(func() string { return filepath.Base(ws.target.Path) }).Style(s.FontWeight(s.Semibold), s.FontSize(13), s.SingleLine(true), s.Grow(1))
			docLabel := ws.w.tr("sidebar.newDocument")
			folderLabel := ws.w.tr("sidebar.newFolder")
			iconButton("file-plus", docLabel, docLabel, iconBtn, s.Padding(2, 6)).OnClick(func() {
				if ws.tree != nil {
					ws.tree.startCreate(ws.target.Path, "document")
				}
			})
			iconButton("folder-plus", folderLabel, folderLabel, iconBtn, s.Padding(2, 6)).OnClick(func() {
				if ws.tree != nil {
					ws.tree.startCreate(ws.target.Path, "folder")
				}
			})
		})
		ui.Box().Style(dividerH)
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(4, 4)).OnDragOver[string](func(src string, in bool) {
			if ws.tree != nil {
				if in {
					ws.tree.dropHover.Set(ws.target.Path)
				} else {
					ws.tree.dropHover.Set("")
				}
			}
		}).OnDrop[string](func(src string, at ui.Point) {
			if ws.tree != nil {
				ws.tree.moveEntry(src, ws.target.Path)
			}
		}).OnFileDragOver(func(over bool) {
			ws.w.fileDrag.Set(over)
			if over {
				ws.w.fileDropLabel.Set(filepath.Base(ws.target.Path))
			} else {
				ws.w.fileDropLabel.Set("")
			}
		}).OnFileDrop(func(files []string) {
			ws.w.handleDroppedFiles(files, ws.target.Path)
		}).Children(func() {
			if ws.tree != nil {
				ws.tree.rowsView(ws.target.Path)
			}
		})
		ui.Box().Style(dividerH)
		ui.Row().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(4), s.Align(s.Center)).Children(func() {
			ws.w.settingsButton()
			ws.w.updateButton()
			ui.Spacer()
		})
	})
}

// resizeHandle 创建一个可拖动的分隔条，更新 width。
func (ws *WorkspaceState) resizeHandle(width *ui.Signal[float32], lo, hi float32, invert bool) {
	var dragging bool
	var startX, startW float32
	ui.Box().Style(
		s.Width(5), s.Height(s.Fill), s.NoShrink(true), s.Cursor(s.CursorResizeEW),
		s.Hover(s.Background(s.Palette.Accent.Alpha(0.25))),
	).OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button == 0 {
				dragging = true
				startX = ev.Window.X
				startW = width.Peek()
			}
		case ui.PointerMove:
			if !dragging {
				return
			}
			delta := ev.Window.X - startX
			if invert {
				delta = -delta
			}
			next := startW + delta
			if next < lo {
				next = lo
			}
			if next > hi {
				next = hi
			}
			width.Set(next)
		case ui.PointerRelease, ui.PointerCancel:
			dragging = false
		}
	})
}

func (ws *WorkspaceState) handleSystemDrop(files []string, hintDir string) {
	if len(files) == 0 {
		return
	}
	workspace := ws.target.Path
	destDir := ws.app.ResolveDropDir(workspace, hintDir)
	mode := ws.app.DragDropMode()
	if mode == model.DragDropCopy || mode == model.DragDropMove {
		move := mode == model.DragDropMove
		runAsync(ws.w, func() *model.FileDropOutcome {
			return ws.app.ApplyFileDrop(files, destDir, workspace, move)
		}, func(outcome *model.FileDropOutcome) {
			ws.applyDropOutcome(outcome)
		})
		return
	}
	ws.app.RememberPendingDrop(ws.w.id, &app.PendingFileDrop{Files: files, DestDir: destDir, Workspace: workspace})
	ws.dropPrompt.Set(&DropPromptState{Files: files, DestDir: destDir, Workspace: workspace})
}

func (ws *WorkspaceState) applyDropOutcome(outcome *model.FileDropOutcome) {
	if outcome == nil {
		return
	}
	if ws.tree != nil {
		ws.tree.refreshDir(outcome.DestDir)
		flash := map[string]bool{}
		for _, entry := range outcome.Imported {
			flash[entry.Path] = true
		}
		ws.tree.setFlash(flash)
	}
	if len(outcome.Errors) > 0 {
		ws.dropErrors.Set(append([]string(nil), outcome.Errors...))
		ws.dropErrorsOpen.Set(true)
	}
	for _, entry := range outcome.Imported {
		if !entry.IsDir {
			ws.tabs.openFile(entry.Path)
			break
		}
	}
}

func (ws *WorkspaceState) resolveDrop(action string) {
	ws.dropPrompt.Set(nil)
	ws.dropErrorsOpen.Set(false)
	id := ws.w.id
	runAsync(ws.w, func() *struct {
		outcome *model.FileDropOutcome
		err     error
	} {
		out, err := ws.app.ResolveFileDrop(id, action)
		return &struct {
			outcome *model.FileDropOutcome
			err     error
		}{out, err}
	}, func(res *struct {
		outcome *model.FileDropOutcome
		err     error
	}) {
		if res.err != nil {
			ws.dropErrors.Set([]string{res.err.Error()})
			ws.dropErrorsOpen.Set(true)
			return
		}
		ws.applyDropOutcome(res.outcome)
	})
}

func (ws *WorkspaceState) dropDialogs() {
	ui.DialogFor(ws.dropPrompt, func(p *DropPromptState, panel ui.Element) {
		panel.Style(s.Width(500), s.MaxWidth(620), s.Padding(20)).Label(ws.w.tr("drop.title"))
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Text(ws.w.tr("drop.title")).Style(s.FontSize(17), s.FontWeight(s.Bold))
			ui.Text(ws.w.tf("drop.fileCount", map[string]string{"count": itoa(len(p.Files))})).Style(mutedText)
			ui.Text(ws.w.tr("drop.destination")+": "+p.DestDir).Style(s.FontSize(12), s.SingleLine(true))
			ui.ScrollView().Style(s.MaxHeight(180), s.Width(s.Fill), s.Padding(6), s.Radius(6), s.Background(s.Palette.Surface)).Children(func() {
				for _, f := range p.Files {
					ui.Text(filepath.Base(f)).Style(s.FontSize(12), s.SingleLine(true))
				}
			})
			ui.Text(ws.w.tr("drop.question")).Style(s.FontSize(13))
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(ws.w.tr("drop.cancel")).OnClick(func() { ws.resolveDrop("cancel") })
				ui.Button(ws.w.tr("drop.copy")).OnClick(func() { ws.resolveDrop(model.DragDropCopy) })
				ui.PrimaryButton(ws.w.tr("drop.move")).OnClick(func() { ws.resolveDrop(model.DragDropMove) })
			})
		})
	})
	ui.Dialog(ws.dropErrorsOpen, func(panel ui.Element) {
		panel.Style(s.Width(480), s.Padding(20)).Label(ws.w.tr("drop.failedTitle"))
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Text(ws.w.tr("drop.failedTitle")).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
			ui.ScrollView().Style(s.MaxHeight(180), s.Width(s.Fill)).Children(func() {
				ui.For(ws.dropErrors, func(err string) string { return err }, func(err string) {
					ui.Text(err).Style(s.FontSize(12))
				})
			})
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				ui.Button(ws.w.tr("drop.close")).OnClick(func() { ws.dropErrorsOpen.Set(false) })
			})
		})
	})
}

func (ws *WorkspaceState) openSearch() {
	if ws.search != nil {
		ws.search.open.Set(true)
	}
}

func (ws *WorkspaceState) startFindInActive() {
	if ws.tabs == nil {
		return
	}
	if d := ws.tabs.activeDoc(); d != nil {
		d.startFind()
	}
}

func (ws *WorkspaceState) saveAllSync() {
	if ws == nil || ws.tabs == nil {
		return
	}
	ws.tabs.saveAllSync()
}

func (ws *WorkspaceState) dispose() {
	if ws == nil {
		return
	}
	ws.stopWatching()
	if ws.tabs != nil {
		ws.tabs.dispose()
	}
	if ws.search != nil {
		ws.search.cancelAll()
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

package ui

import (
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"

	"veda/internal/app"
	"veda/internal/model"
)

func (u *UI) windowForFocused(win *mygo.Window) *WindowState {
	if win != nil {
		if ws := u.windowFor(win); ws != nil {
			return ws
		}
	}
	if win := mygo.FocusedWindow(); win != nil {
		if ws := u.windowFor(win); ws != nil {
			return ws
		}
	}
	if win := mygo.CurrentWindow(); win != nil {
		if ws := u.windowFor(win); ws != nil {
			return ws
		}
	}
	return nil
}

// NewAppMenu 构建应用菜单。语言取自当前全局设置。
func NewAppMenu(u *UI) *mygo.Menu {
	lang := u.settings.Peek().General.Language
	tr := func(key, fallback string) string {
		v := Tr(lang, key)
		if v == key {
			return fallback
		}
		return v
	}
	fileMenu := &mygo.MenuItem{
		Label: tr("menu.file", "文件"),
		Submenu: []*mygo.MenuItem{
			{Label: tr("menu.newWindow", "新建窗口"), Accelerator: "CmdOrCtrl+Shift+N", Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				u.OpenNewWindow(win)
			}},
			{Label: tr("menu.openFile", "打开文件…"), Accelerator: "CmdOrCtrl+O", Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				parent := win
				go func() {
					target, err := u.pickFile(parent)
					if err != nil || target == nil {
						return
					}
					mygo.RunOnMain(func() { u.OpenTargetNewWindow(target, parent) })
				}()
			}},
			{Label: tr("menu.openFolder", "打开文件夹…"), Accelerator: "CmdOrCtrl+Shift+O", Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				parent := win
				go func() {
					target, err := u.pickFolder(parent)
					if err != nil || target == nil {
						return
					}
					mygo.RunOnMain(func() {
						_, _ = u.App.RegisterWorkspace(target.Path)
						u.OpenTargetNewWindow(target, parent)
					})
				}()
			}},
			mygo.Separator(),
			{Label: tr("menu.save", "保存"), Accelerator: "CmdOrCtrl+S", Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				if ws := u.windowForFocused(win); ws != nil {
					ws.saveActive()
				}
			}},
			mygo.Separator(),
			{Label: tr("menu.closeWindow", "关闭窗口"), Click: func(_ *mygo.MenuItem, win *mygo.Window) {
				if win == nil {
					win = mygo.FocusedWindow()
				}
				if win != nil {
					win.Close()
				}
			}},
		},
	}
	if runtime.GOOS != "darwin" {
		fileMenu.Submenu = append(fileMenu.Submenu, mygo.Separator(), &mygo.MenuItem{Role: mygo.RoleQuit})
	}
	items := []*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		fileMenu,
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleFormatMenu},
	}
	if runtime.GOOS == "darwin" {
		items = append(items, &mygo.MenuItem{Role: mygo.RoleWindowMenu})
	} else {
		// 非 macOS 的窗口角色菜单带 CmdOrCtrl+W，会抢占关闭标签快捷键，手工构造。
		items = append(items, &mygo.MenuItem{
			Label: tr("menu.window", "窗口"),
			Submenu: []*mygo.MenuItem{
				{Role: mygo.RoleMinimize},
				{Role: mygo.RoleZoom},
			},
		})
	}
	items = append(items, &mygo.MenuItem{Role: mygo.RoleHelp})
	return mygo.NewMenu(items)
}

// MenuPickTarget 供菜单回调复用的打开目标辅助（逻辑同 LaunchPage）。
func MenuPickTarget(kind, path string) *model.OpenTarget {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil
	}
	return &model.OpenTarget{Kind: kind, Path: abs}
}

var _ = app.AssociatedFileExtensions

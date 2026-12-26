package ui

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"veda/internal/model"
)

func (w *WindowState) launchView() {
	c := ui.Current()
	bar := c.TitleBar()
	ui.Column().Style(fillCol, s.Background(s.Palette.Background)).Children(func() {
		// 顶部标题栏拖拽区。
		ui.Box().DragWindow().Style(s.Dynamic(func() s.Attr {
			b := bar.Get()
			return s.Of(s.Width(s.Fill), s.Height(titleBarHeight(b)), s.NoShrink(true))
		}))
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(24), s.Gap(10)).Children(func() {
			ui.Text("VEDA").Style(s.FontSize(12), s.FontWeight(s.Bold), s.LetterSpacing(3), s.TextColor(s.Palette.TextMuted))
			ui.Text(w.tr("launch.title")).Style(s.FontSize(28), s.FontWeight(s.Semibold))
			ui.Text(w.tr("launch.subtitle")).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Gap(16), s.Margin(20, 0, 0, 0)).Children(func() {
				w.launchCard("launch.openFile", "launch.openFileHint", "file", func() {
					w.chooseTarget("file")
				})
				w.launchCard("launch.openFolder", "launch.openFolderHint", "folder", func() {
					w.chooseTarget("directory")
				})
				w.launchCard("launch.openProject", "launch.openProjectHint", "folders", func() {
					w.openProjectPicker()
				})
			})
			ui.Row().Style(s.Gap(10), s.Margin(18, 0, 0, 0)).Children(func() {
				ui.Button(w.tr("launch.openFile")).OnClick(func() { w.chooseTarget("file") })
				ui.Button(w.tr("launch.openFolder")).OnClick(func() { w.chooseTarget("directory") })
			})
		})
		// 左下角设置与更新入口。
		ui.Row().Style(
			s.Position(s.Absolute), s.Left(12), s.Bottom(12), s.Gap(4), s.Align(s.Center),
		).Children(func() {
			w.settingsButton()
			w.updateButton()
		})
	})
}

func (w *WindowState) launchCard(titleKey, hintKey, iconName string, onClick func()) {
	ui.Column().Style(cardStyle, s.Width(210), s.Gap(8)).OnClick(onClick).Children(func() {
		ui.Icon(svgIcon(iconName)).Style(s.Width(28), s.Height(28))
		ui.Text(w.tr(titleKey)).Style(s.FontSize(16), s.FontWeight(s.Medium))
		ui.Text(w.tr(hintKey)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
}

func (w *WindowState) chooseTarget(kind string) {
	pick := w.u.pickFile
	if kind == "directory" {
		pick = w.u.pickFolder
	} else {
		pick = w.u.pickFile
	}
	if w.win == nil {
		t, err := pick(nil)
		if err == nil && t != nil {
			if kind == "directory" {
				_, _ = w.app.RegisterWorkspace(t.Path)
			}
			w.setTarget(t)
		}
		return
	}
	parent := w.win
	go func() {
		t, err := pick(parent)
		if err != nil || t == nil {
			return
		}
		if parent.IsDestroyed() {
			return
		}
		parent.Update(func() {
			if kind == "directory" {
				_, _ = w.app.RegisterWorkspace(t.Path)
			}
			w.setTarget(t)
		})
	}()
}

func (w *WindowState) openProjectPicker() {
	paths, _ := w.app.WorkspacePaths()
	w.projects.Set(paths)
	w.projectOpen.Set(true)
}

func (w *WindowState) projectDialog() {
	ui.Dialog(w.projectOpen, func(panel ui.Element) {
		panel.Style(s.Width(480), s.MaxWidth(620), s.Padding(18)).Label(w.tr("launch.pickWorkspace"))
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Text(w.tr("launch.pickWorkspace")).Style(s.FontSize(16), s.FontWeight(s.Bold))
			ui.Show(func() bool { return len(w.projects.Get()) == 0 }, func() {
				ui.Text(w.tr("launch.noWorkspaces")).Style(mutedText, s.Padding(12, 0))
			}, func() {
				ui.ScrollView().Style(s.MaxHeight(340), s.Width(s.Fill)).Children(func() {
					ui.For(w.projects, func(p string) string { return p }, func(p string) {
						ui.Column().Style(
							s.Padding(10, 12), s.Radius(8), s.Gap(2), s.Cursor(s.CursorPointer),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
						).OnClick(func() {
							w.projectOpen.Set(false)
							w.app.Allow(p)
							w.setTarget(&model.OpenTarget{Kind: "directory", Path: p})
						}).Children(func() {
							ui.Text(filepath.Base(p)).Style(s.FontWeight(s.Medium), s.SingleLine(true))
							ui.Text(p).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
						})
					})
				})
			})
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				ui.Button(w.tr("launch.close")).OnClick(func() { w.projectOpen.Set(false) })
			})
		})
	})
}

func fileBase(path string) string {
	if i := strings.LastIndexAny(path, `/\`); i >= 0 {
		return path[i+1:]
	}
	return path
}

var _ = mygo.App

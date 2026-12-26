package ui

import (
	"os"
	"path/filepath"
	"slices"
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
		// 主区域：搜索框、操作按钮与工作区列表。
		ui.Column().Style(
			fillCol, s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Background(s.Palette.Background),
		).Children(func() {
			ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
				b := bar.Get()
				return s.Of(
					s.Width(s.Fill), s.Padding(14, 20, 14, launchHeaderLeftPad(b)),
					s.Gap(8), s.Align(s.Center),
				)
			})).Children(func() {
				ui.Row().Style(
					s.Grow(1), s.Height(34), s.MinWidth(120), s.Gap(6), s.Align(s.Center),
					s.Padding(0, 10), s.Radius(7),
					s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				).Children(func() {
					ui.Icon(svgIcon("search")).Style(s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
					ui.TextInput(w.launchQuery).Placeholder(w.tr("launch.searchPlaceholder")).Label(w.tr("launch.searchPlaceholder")).Style(
						s.Grow(1), s.MinWidth(0), s.Height(30), s.BorderWidth(0), s.Background(s.Transparent),
					)
				})
				ui.Button(w.tr("launch.open")).OnClick(func() { w.launchOpen.Set(true) })
				ui.Button(w.tr("launch.newWorkspace")).OnClick(func() { w.openNewWorkspaceDialog() })
				ui.Button(w.tr("launch.newTempDoc")).OnClick(func() { w.openTempDocument() })
			})
			visible := ui.NewMemoFunc(func() []string {
				paths := w.launchWorkspaces.Get()
				q := strings.ToLower(strings.TrimSpace(w.launchQuery.Get()))
				if q == "" {
					return paths
				}
				out := make([]string, 0, len(paths))
				for _, p := range paths {
					if strings.Contains(strings.ToLower(fileBase(p)), q) || strings.Contains(strings.ToLower(p), q) {
						out = append(out, p)
					}
				}
				return out
			}, slices.Equal)
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(8, 20, 20, 20)).Children(func() {
				ui.Show(func() bool { return len(visible.Get()) == 0 }, func() {
					ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
						ui.Text(func() string {
							if len(w.launchWorkspaces.Get()) == 0 {
								return w.tr("launch.noWorkspaces")
							}
							return w.tr("launch.noMatches")
						}).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
					})
				}, func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						ui.For(visible, func(p string) string { return p }, func(p string) {
							w.launchWorkspaceRow(p)
						})
					})
				})
			})
			ui.Box().Style(dividerH)
			ui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(4), s.Align(s.Center)).Children(func() {
				w.settingsButton()
				w.updateButton()
				ui.Spacer()
			})
		})
		w.launchDialogs()
	})
}

func launchHeaderLeftPad(b ui.TitleBar) float32 {
	if b.ControlsLeft > 0 || b.Left > 0 {
		return b.Left + 12
	}
	return 20
}
func (w *WindowState) reloadLaunchWorkspaces() {
	if w.launchWorkspaces == nil {
		return
	}
	paths, err := w.app.WorkspacePaths()
	if err != nil {
		paths = nil
	}
	w.launchWorkspaces.Set(paths)
}

func (w *WindowState) launchWorkspaceRow(path string) {
	name := fileBase(path)
	color := launchIconColor(path)
	row := ui.Row().Style(
		s.Width(s.Fill), s.Padding(12, 14), s.Radius(8), s.Gap(12), s.Align(s.Center),
		s.Cursor(s.CursorPointer), s.Background(s.Palette.Surface),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	row.OnClick(func() { w.openLaunchWorkspace(path) })
	row.Children(func() {
		ui.Box().Style(
			s.Width(38), s.Height(38), s.Radius(8), s.NoShrink(true),
			s.Background(s.Hex(color)), s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Text(launchInitial(name)).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#ffffff")))
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(name).Style(s.FontSize(14), s.FontWeight(s.Medium), s.SingleLine(true))
			ui.Text(path).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		removeLabel := w.tr("launch.removeWorkspace")
		iconButton("x", removeLabel, removeLabel, iconBtn).OnClick(func() {
			w.removeLaunchWorkspace(path)
		})
	})
}

func launchInitial(name string) string {
	rs := []rune(strings.TrimSpace(name))
	if len(rs) == 0 {
		return "?"
	}
	return strings.ToUpper(string(rs[0]))
}

var launchIconPalette = []string{
	"#c97b63", "#6f8fbf", "#6fa37f", "#9a7bb8", "#c49a5a", "#5f9ea0", "#b86f8e", "#7f8c5f",
}

func launchIconColor(path string) string {
	sum := 0
	for _, b := range []byte(path) {
		sum += int(b)
	}
	if sum < 0 {
		sum = -sum
	}
	return launchIconPalette[sum%len(launchIconPalette)]
}

func (w *WindowState) openLaunchWorkspace(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	w.app.Allow(path)
	w.setTarget(&model.OpenTarget{Kind: "directory", Path: path})
}

func (w *WindowState) removeLaunchWorkspace(path string) {
	paths, err := w.app.RemoveWorkspace(path)
	if err != nil {
		return
	}
	w.launchWorkspaces.Set(paths)
	w.projects.Set(paths)
}

func (w *WindowState) launchDialogs() {
	ui.Dialog(w.launchOpen, func(panel ui.Element) {
		panel.Style(s.Width(400), s.MaxWidth(520), s.Padding(18)).Label(w.tr("launch.open"))
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Text(w.tr("launch.open")).Style(s.FontSize(17), s.FontWeight(s.Bold))
			ui.Text(w.tr("launch.openHint")).Style(mutedText)
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(w.tr("drop.cancel")).OnClick(func() { w.launchOpen.Set(false) })
				ui.Button(w.tr("launch.openFile")).OnClick(func() {
					w.launchOpen.Set(false)
					w.chooseTarget("file")
				})
				ui.Button(w.tr("launch.openFolder")).OnClick(func() {
					w.launchOpen.Set(false)
					w.chooseTarget("directory")
				})
			})
		})
	})
	ui.Dialog(w.newWorkspaceOpen, func(panel ui.Element) {
		panel.Style(s.Width(560), s.MaxWidth(680), s.Padding(20)).Label(w.tr("launch.newWorkspace"))
		ui.Column().Style(s.Gap(12)).Children(func() {
			ui.Text(w.tr("launch.newWorkspace")).Style(s.FontSize(18), s.FontWeight(s.Bold))
			ui.Text(w.tr("launch.newWorkspaceHint")).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(w.tr("launch.name")).Style(s.Width(72), s.NoShrink(true), s.FontSize(13))
				ui.TextInput(w.newWorkspaceName).OnSubmit(w.confirmNewWorkspace).AutoFocus().Label(w.tr("launch.name")).Style(s.Grow(1))
			})
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(w.tr("launch.location")).Style(s.Width(72), s.NoShrink(true), s.FontSize(13))
				ui.TextInput(w.newWorkspaceLoc).OnSubmit(w.confirmNewWorkspace).Label(w.tr("launch.location")).Style(s.Grow(1), s.MinWidth(0))
				iconButton("folder", w.tr("launch.chooseLocation"), w.tr("launch.chooseLocation"), iconBtn).OnClick(func() {
					w.chooseNewWorkspaceLocation()
				})
			})
			ui.Show(func() bool {
				return strings.TrimSpace(w.newWorkspaceName.Get()) != "" && strings.TrimSpace(w.newWorkspaceLoc.Get()) != ""
			}, func() {
				ui.Text(func() string {
					loc := strings.TrimSpace(w.newWorkspaceLoc.Get())
					name := strings.TrimSpace(w.newWorkspaceName.Get())
					return w.tf("launch.workspaceWillCreate", map[string]string{"path": filepath.Join(loc, name)})
				}).Style(mutedText)
			})
			ui.Show(func() bool { return w.newWorkspaceErr.Get() != "" }, func() {
				ui.Text(func() string { return w.newWorkspaceErr.Get() }).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
			})
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(w.tr("drop.cancel")).OnClick(func() { w.newWorkspaceOpen.Set(false) })
				ui.PrimaryButton(w.tr("launch.create")).OnClick(w.confirmNewWorkspace)
			})
		})
	})
}

func (w *WindowState) openNewWorkspaceDialog() {
	home, _ := os.UserHomeDir()
	w.newWorkspaceName.Set(w.tr("launch.newWorkspaceDefaultName"))
	w.newWorkspaceLoc.Set(home)
	w.newWorkspaceErr.Set("")
	w.newWorkspaceOpen.Set(true)
}

func (w *WindowState) chooseNewWorkspaceLocation() {
	pick := w.u.pickFolder
	if w.win == nil {
		t, err := pick(nil)
		if err == nil && t != nil && t.Path != "" {
			w.newWorkspaceLoc.Set(t.Path)
		}
		return
	}
	parent := w.win
	go func() {
		t, err := pick(parent)
		if err != nil || t == nil || t.Path == "" || parent.IsDestroyed() {
			return
		}
		parent.Update(func() {
			w.newWorkspaceLoc.Set(t.Path)
			w.newWorkspaceErr.Set("")
		})
	}()
}

func (w *WindowState) confirmNewWorkspace() {
	name := strings.TrimSpace(w.newWorkspaceName.Peek())
	loc := strings.TrimSpace(w.newWorkspaceLoc.Peek())
	if name == "" {
		w.newWorkspaceErr.Set(w.tr("launch.workspaceNameRequired"))
		return
	}
	if loc == "" {
		w.newWorkspaceErr.Set(w.tr("launch.workspaceLocationRequired"))
		return
	}
	entry, err := w.app.CreateWorkspace(loc, name)
	if err != nil {
		w.newWorkspaceErr.Set(w.tr("launch.createWorkspaceFailed") + ": " + err.Error())
		return
	}
	w.newWorkspaceOpen.Set(false)
	w.newWorkspaceErr.Set("")
	w.reloadLaunchWorkspaces()
	w.setTarget(&model.OpenTarget{Kind: "directory", Path: entry.Path})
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
				w.reloadLaunchWorkspaces()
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
				w.reloadLaunchWorkspaces()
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
							w.openLaunchWorkspace(p)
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

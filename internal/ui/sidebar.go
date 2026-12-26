package ui

import (
	"path/filepath"
	"runtime"

	"veda/internal/model"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (t *TreeState) rowsView() {
	rows := ui.NewMemoFunc(func() []treeRow {
		_ = t.revisionSignal()
		return t.flatRows()
	}, treeRowsEqual)
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(1), s.Padding(2, 2)).Children(func() {
			ui.For(rows, treeRowKey, func(r treeRow) {
				if r.IsCreate {
					t.creatingRow(r)
				} else {
					t.entryRow(r)
				}
			})
		})
	})
	t.deleteDialog()
}

func (t *TreeState) entryRow(r treeRow) {
	entry := r.Entry
	padLeft := float32(8 + r.Depth*14)
	row := ui.Box().Group().Style(s.Of(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
		s.Padding(4, 6, 4, padLeft), s.Radius(5), s.MaxWidth(s.Fill),
		s.Cursor(s.CursorPointer),
	), s.Dynamic(func() s.Attr {
		base := s.Of(
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		)
		_ = t.revision.Get()
		if t.flash[entry.Path] {
			base = s.Of(base, s.Background(s.Palette.Warning.Alpha(0.25)))
		}
		if t.dropHover.Get() == entry.Path {
			base = s.Of(base, s.Background(s.Palette.Accent.Alpha(0.18)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent))
		}
		if t.selected.Get() == entry.Path {
			base = s.Of(base, s.Background(s.Palette.Selection))
		}
		return base
	}))
	row.OnClick(func() {
		t.selected.Set(entry.Path)
		if entry.IsDir {
			t.toggleDir(entry.Path)
		} else {
			t.ws.tabs.openFile(entry.Path)
		}
	})
	// 树内拖拽排序/移动。
	row.Drag(entry.Path)
	if entry.IsDir {
		row.OnDragOver[string](func(src string, in bool) {
			if in && canMovePath(src, entry.Path) {
				t.dropHover.Set(entry.Path)
			} else if t.dropHover.Peek() == entry.Path {
				t.dropHover.Set("")
			}
		})
		row.OnDrop[string](func(src string, _ ui.Point) {
			t.dropHover.Set("")
			t.moveEntry(src, entry.Path)
		})
		row.OnFileDragOver(func(over bool) {
			t.w.fileDrag.Set(over)
			if over {
				t.w.fileDropLabel.Set(entry.Name)
			} else {
				t.w.fileDropLabel.Set("")
			}
		})
		row.OnFileDrop(func(files []string) {
			t.w.handleDroppedFiles(files, entry.Path)
		})
	}
	row.ContextMenu(func(m *ui.Menu) {
		m.Item(t.w.tr("sidebar.rename")).OnClick(func() { t.startRename(entry) })
		revealKey := "sidebar.reveal.mac"
		switch runtime.GOOS {
		case "windows":
			revealKey = "sidebar.reveal.windows"
		case "darwin":
		default:
			revealKey = "sidebar.reveal.linux"
		}
		m.Item(t.w.tr(revealKey)).OnClick(func() {
			_ = t.w.app.RevealInFileManager(entry.Path)
		})
		m.Separator()
		m.Item(t.w.tr("sidebar.copyName")).OnClick(func() {
			mygo.Clipboard.WriteText(entry.Name)
		})
		m.Item(t.w.tr("sidebar.copyRelPath")).OnClick(func() {
			rel, err := filepath.Rel(t.root, entry.Path)
			if err != nil {
				rel = entry.Path
			}
			mygo.Clipboard.WriteText(filepath.ToSlash(rel))
		})
		m.Item(t.w.tr("sidebar.copyAbsPath")).OnClick(func() {
			mygo.Clipboard.WriteText(entry.Path)
		})
		m.Item(t.w.tr("sidebar.copyFile")).OnClick(func() {
			_ = t.w.app.CopyFile(entry.Path)
		})
		m.Separator()
		m.Item(t.w.tr("sidebar.delete")).Danger().OnClick(func() {
			t.deleteTarget.Set(&entry)
		})
	})
	row.Children(func() {
		// 折叠箭头 / 图标。
		if entry.IsDir {
			ui.Icon(svgIcon("chevron-right")).Style(
				s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
				s.Dynamic(func() s.Attr {
					_ = t.revisionSignal()
					if t.open[entry.Path] {
						return s.Rotate(90)
					}
					return s.Attr{}
				}),
			)
		} else {
			ui.Box().Style(s.Width(12), s.NoShrink(true))
		}
		ui.Icon(svgIcon(fileTypeIcon(entry))).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
		// 行内重命名或名称。
		ui.Show(func() bool { return t.renaming.Get() == entry.Path }, func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				t.inlineNameInput(t.renameName, func() { t.commitRename(entry.Path) }, t.cancelRename)
				ui.Show(func() bool { return t.renameErr.Get() != "" }, func() {
					ui.Text(func() string { return t.renameErr.Get() }).Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
				})
			})
		}, func() {
			ui.Text(entry.Name).Style(s.FontSize(13), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
		})
		if entry.IsDir {
			ui.Row().Style(
				s.Opacity(0), s.GroupHover(s.Opacity(1)), s.Gap(2), s.NoShrink(true), s.Align(s.Center),
			).Children(func() {
				docLabel := t.w.tr("sidebar.newDocument")
				folderLabel := t.w.tr("sidebar.newFolder")
				iconButtonSized("file-plus", docLabel, docLabel, 14, iconBtn, s.Padding(0, 4)).OnClick(func() {
					t.startCreate(entry.Path, "document")
				})
				iconButtonSized("folder-plus", folderLabel, folderLabel, 14, iconBtn, s.Padding(0, 4)).OnClick(func() {
					t.startCreate(entry.Path, "folder")
				})
			})
		}
	})
}

func (t *TreeState) inlineNameInput(name *ui.Signal[string], commit, cancel func()) {
	submitted := false
	commitOnce := func() {
		if submitted {
			return
		}
		submitted = true
		commit()
	}
	cancelOnce := func() {
		submitted = true
		cancel()
	}
	input := ui.TextInput(name)
	input.AutoFocus()
	input.OnSubmit(commitOnce)
	input.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Key == ui.KeyEscape && ev.Mods == 0 {
			cancelOnce()
			return true
		}
		return false
	})
	input.OnFocusLeave(commitOnce)
	input.Style(s.Grow(1), s.MinWidth(0), s.Padding(2, 6), s.FontSize(12))
}

func (t *TreeState) creatingRow(r treeRow) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Row().Style(
			s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
			s.Padding(4, 6, 4, float32(8+r.Depth*14)),
		).Children(func() {
			ui.Box().Style(s.Width(12), s.NoShrink(true))
			iconName := "markdown"
			if r.CreateKind == "folder" {
				iconName = "folder"
			}
			ui.Icon(svgIcon(iconName)).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			t.inlineNameInput(t.createName, func() { t.commitCreate(r.CreateParent, r.CreateKind) }, t.cancelCreate)
		})
		ui.Show(func() bool { return t.createError.Get() != "" }, func() {
			ui.Text(func() string { return t.createError.Get() }).Style(
				s.FontSize(11), s.TextColor(s.Palette.Danger),
				s.Padding(0, 8, 4, float32(8+r.Depth*14+26)),
			)
		})
	})
}

func (t *TreeState) deleteDialog() {
	ui.DialogFor(t.deleteTarget, func(entry *model.FileEntry, panel ui.Element) {
		panel.Style(s.Width(460), s.Padding(20)).Label(t.w.tr("sidebar.delete"))
		busy := ui.NewSignal(false)
		errSig := ui.NewSignal("")
		closeDialog := func() {
			if !busy.Peek() {
				t.deleteTarget.Set(nil)
			}
		}
		titleKey := "sidebar.deleteFileTitle"
		confirmKey := "sidebar.deleteConfirmFile"
		if entry.IsDir {
			titleKey = "sidebar.deleteFolderTitle"
			confirmKey = "sidebar.deleteConfirmFolder"
		}
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Text(t.w.tr(titleKey)).Style(s.FontSize(16), s.FontWeight(s.Bold))
			ui.Text(t.w.tf(confirmKey, map[string]string{"name": entry.Name})).Style(s.FontSize(13))
			if entry.IsDir {
				ui.Text(t.w.tr("sidebar.deleteFolderHint")).Style(mutedText)
			}
			ui.Text(t.w.tr("sidebar.deleteIrreversible")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Show(func() bool { return errSig.Get() != "" }, func() {
				ui.Text(func() string { return errSig.Get() }).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
			})
			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Button(t.w.tr("sidebar.deleteCancel")).Disabled(func() bool { return busy.Get() }).OnClick(closeDialog)
				doDelete := func(toTrash bool) {
					if busy.Peek() {
						return
					}
					busy.Set(true)
					errSig.Set("")
					t.saveAffected(entry.Path)
					runAsync(t.w, func() error {
						if toTrash {
							return t.w.app.MoveToTrash(entry.Path)
						}
						return t.w.app.Delete(entry.Path)
					}, func(err error) {
						busy.Set(false)
						if err != nil {
							errSig.Set(t.errorMessage(err, "delete"))
							return
						}
						t.deleteTarget.Set(nil)
						t.ws.tabs.removePaths(entry.Path)
						t.forgetTreePath(entry.Path)
						t.loadDir(filepath.Dir(entry.Path))
					})
				}
				ui.Button(t.w.tr("sidebar.moveToTrash")).Disabled(func() bool { return busy.Get() }).OnClick(func() { doDelete(true) })
				ui.Button(t.w.tr("sidebar.deleteConfirm")).Disabled(func() bool { return busy.Get() }).Style(s.Background(s.Palette.Danger), s.TextColor(s.LightDark(s.Hex("#faf9f7"), s.Hex("#1f1e1c")))).OnClick(func() { doDelete(false) })
			})
		})
	})
}

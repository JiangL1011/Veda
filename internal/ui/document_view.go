package ui

import (
	"path/filepath"
	"strings"

	"veda/internal/files"
	"veda/internal/store"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (d *DocState) view(hasSidebar bool) {
	ui.Column().Style(fillCol, s.Position(s.Relative)).Children(func() {
		d.headingOpenHandle(hasSidebar)
		d.find.view()
		d.header(hasSidebar)
		ui.Box().Style(dividerH)
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Position(s.Relative)).Children(func() {
			ui.Show(func() bool { return !d.loaded.Get() }, func() {
				ui.Column().Style(centerCol).Children(func() {
					ui.Text(d.w.tr("editor.loading")).Style(mutedText)
				})
			}, func() {
				ui.Show(func() bool { return d.missing.Get() }, func() {
					ui.Column().Style(centerCol).Children(func() {
						ui.Text(d.w.tr("editor.missing")).Style(mutedText)
					})
				}, func() {
					ui.Show(func() bool { return d.loadErr.Get() != "" }, func() {
						ui.Column().Style(centerCol, s.Padding(24)).Children(func() {
							ui.Text(func() string { return d.loadErr.Get() }).Style(s.TextColor(s.Palette.Danger))
						})
					}, func() {
						d.body(hasSidebar)
					})
				})
			})
		})
	})
	d.linkDialog()
	d.remoteImageDialog()
}

func (d *DocState) header(hasSidebar bool) {
	ui.Row().Style(
		s.Width(s.Fill), s.Height(40), s.NoShrink(true), s.Padding(0, 12),
		s.Gap(8), s.Align(s.Center), s.Background(s.Palette.Background),
	).Children(func() {
		ui.Text(d.title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
		ui.Text(func() string {
			switch d.status.Get() {
			case docStatusSaving:
				return d.w.tr("editor.saving")
			case docStatusSaved:
				return d.w.tr("editor.saved")
			case docStatusError:
				if msg := d.saveErr.Get(); msg != "" {
					return d.w.tr("editor.savedFailed") + ": " + msg
				}
				return d.w.tr("editor.savedFailed")
			}
			return ""
		}).Style(s.Dynamic(func() s.Attr {
			if d.status.Get() == docStatusError {
				return s.Of(mutedText, s.TextColor(s.Palette.Danger))
			}
			return mutedText
		}))
		ui.Show(func() bool {
			if !d.loaded.Get() || (d.kind != "markdown" && d.kind != "text" && d.kind != "html") {
				return false
			}
			// 预览模式或只读模式下不显示保存按钮。
			if !d.writable.Get() || !d.editing.Get() {
				return false
			}
			return !(d.isHTML && d.previewMode.Get())
		}, func() {
			saveLabel := d.w.tr("menu.save")
			iconButton("device-floppy", saveLabel, saveLabel, iconBtn).OnClick(func() {
				_ = d.SaveNow()
			})
		})
		ui.Show(func() bool { return d.isHTML && d.loaded.Get() && !d.editing.Get() }, func() {
			ui.Button("").Label(func() string {
				if d.previewMode.Get() {
					return d.w.tr("editor.previewSource")
				}
				return d.w.tr("editor.previewHtml")
			}).Tooltip(func() string {
				if d.previewMode.Get() {
					return d.w.tr("editor.previewSource")
				}
				return d.w.tr("editor.previewHtml")
			}).Style(iconBtn).OnClick(func() {
				d.previewMode.Set(!d.previewMode.Peek())
			}).Children(func() {
				ui.Icon(func() *ui.SVG {
					if d.previewMode.Get() {
						return svgIcon("code")
					}
					return svgIcon("eye")
				}).Style(s.Width(16), s.Height(16), s.NoShrink(true))
			})
		})
		ui.Button("").Label(func() string {
			if d.editing.Get() {
				return d.w.tr("editor.lockOn")
			}
			return d.w.tr("editor.lockOff")
		}).Tooltip(func() string {
			if d.editing.Get() {
				return d.w.tr("editor.lockOn")
			}
			return d.w.tr("editor.lockOff")
		}).Disabled(func() bool { return !d.writable.Get() }).Style(iconBtn).OnClick(func() {
			d.setEditing(!d.editing.Peek())
		}).Children(func() {
			ui.Icon(func() *ui.SVG {
				if d.editing.Get() {
					return svgIcon("lock-open")
				}
				return svgIcon("lock")
			}).Style(s.Width(16), s.Height(16), s.NoShrink(true))
		})
		if !hasSidebar {
			d.w.settingsButton()
			d.w.updateButton()
		}
	})
}

type docBodyKey struct {
	gen     int
	editing bool
	preview bool
	kind    string
}

// headingOpenHandle 在大纲面板收起时显示在文档区左边缘中间的细长把手，
// 工作区窗口中贴在侧边栏与文档区交界处，非工作区窗口中位于窗口最左侧。
func (d *DocState) headingOpenHandle(hasSidebar bool) {
	ui.Show(func() bool {
		return d.loaded.Get() && d.kind == "markdown" && !d.headingOpen.Get()
	}, func() {
		label := d.w.tr("headingPanel.open")
		btn := ui.Button("").Label(label).Tooltip(label).Style(
			s.Width(16), s.Height(48), s.Padding(0), s.Radius(8), s.NoShrink(true),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer),
			s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.12)}),
			s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
			ui.Animate(headingHandleTransition),
			s.Enter(s.Opacity(0), s.X(-6)), s.Exit(s.Opacity(0), s.X(-6)),
		)
		if hasSidebar {
			btn.Style(s.Attach(s.AnchorLeft, s.AnchorCenter))
		} else {
			btn.Style(s.Attach(s.AnchorLeft, s.AnchorLeft))
		}
		btn.OnClick(func() { d.headingOpen.Set(true) })
		btn.Children(func() {
			ui.Icon(svgIcon("chevron-right")).Style(s.Width(13), s.Height(13), s.NoShrink(true))
		})
	})
}

func (d *DocState) body(hasSidebar bool) {
	ui.DynamicOn(func() docBodyKey {
		return docBodyKey{
			gen:     d.generation.Get(),
			editing: d.editing.Get(),
			preview: d.isHTML && !d.editing.Get() && d.previewMode.Get(),
			kind:    d.kind,
		}
	}, func(key docBodyKey) {
		switch key.kind {
		case "media":
			d.mediaView()
		case "markdown", "text", "html":
			if key.preview {
				d.htmlPreviewView()
				return
			}
			d.editorArea(key.editing, hasSidebar)
		default:
			ui.Column().Style(centerCol).Children(func() {
				ui.Text(d.w.tr("editor.unsupported")).Style(mutedText)
			})
		}
	})
}

func (d *DocState) editorArea(editing bool, hasSidebar bool) {
	if d.kind != "markdown" {
		ui.Column().Style(fillCol, s.Align(s.Center)).Children(func() {
			d.editorContent(editing)
		})
		return
	}
	// 拖动调整大纲面板宽度。
	var dragging bool
	var startX, startW float32
	ui.Row().Style(fillRow).Children(func() {
		// 大纲面板与拖动条放在同一个裁剪容器里，收起时宽度动画到 0。
		// 拖动过程中关掉过渡，避免指针移动被动画追赶。
		ui.Row().Style(fillRow, s.NoShrink(true), s.Overflow(s.Clip),
			s.Dynamic(func() s.Attr {
				w := float32(0)
				if d.headingOpen.Get() {
					w = d.headingWidth.Get() + headingResizeHandleWidth
				}
				if dragging {
					return s.Of(s.Width(s.Px(w)), ui.Animate(nil))
				}
				return s.Of(s.Width(s.Px(w)), ui.Animate(headingPanelTransition))
			}),
		).AccessHidden(func() bool { return !d.headingOpen.Get() }).IgnoreInput(func() bool { return !d.headingOpen.Get() }).Children(func() {
			d.headingPanelView()
			ui.Box().Style(
				s.Width(headingResizeHandleWidth), s.Height(s.Fill), s.NoShrink(true), s.Cursor(s.CursorResizeEW),
				s.Hover(s.Background(s.Palette.Accent.Alpha(0.25))),
			).OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					if ev.Button == 0 {
						dragging = true
						startX = ev.Window.X
						startW = d.headingWidth.Peek()
					}
				case ui.PointerMove:
					if !dragging {
						return
					}
					next := startW + ev.Window.X - startX
					if next < 160 {
						next = 160
					}
					if next > 560 {
						next = 560
					}
					d.headingWidth.Set(next)
				case ui.PointerRelease, ui.PointerCancel:
					dragging = false
				}
			})
		})
		ui.Column().Style(fillCol, s.Grow(1), s.MinWidth(0), s.Align(s.Center)).Children(func() {
			d.editorContent(editing)
		})
	})
}

const (
	editorPadY     = 10
	editorPadX     = 12
	sidebarResizeW = 5
)

// editorTargetWidth 返回编辑区文本栏的期望宽度（包含左右内边距），
// 百分比相对于当前编辑区可用宽度，超出可用宽度时按可用宽度截断。
func (d *DocState) editorTargetWidth(paneW float32) float32 {
	amount, percent := store.ParseEditorWidth(d.w.settings().Markdown.EditorWidth)
	var target float32
	if percent {
		target = paneW * float32(amount) / 100
	} else {
		target = float32(amount)
	}
	if paneW > 0 && target > paneW {
		target = paneW
	}
	return target
}

// editorHorizontalPad 让占满编辑区的编辑器保持居中文本栏宽度，
// 同时把自身滚动条固定到编辑区最右侧。
func (d *DocState) editorHorizontalPad(paneW float32) float32 {
	if paneW <= 0 {
		return editorPadX
	}
	pad := (paneW-d.editorTargetWidth(paneW))/2 + editorPadX
	if pad < editorPadX {
		return editorPadX
	}
	return pad
}

// editorPaneFallbackWidth 在元素尚未完成第一帧布局（或处于隐藏标签页）时，
// 根据窗口与侧栏/大纲宽度估算编辑区宽度，避免首帧文本铺满后再跳回居中。
func (d *DocState) editorPaneFallbackWidth() float32 {
	c := d.w.c
	if c == nil {
		return 0
	}
	w := c.Size().Get().Width
	if ws := d.w.workspace.Peek(); ws != nil && ws.target != nil && ws.target.Kind == "directory" {
		w -= ws.sidebarWidth.Get() + sidebarResizeW
	}
	if d.kind == "markdown" && d.headingOpen.Get() {
		w -= d.headingWidth.Get() + headingResizeHandleWidth
	}
	return w
}

func (d *DocState) editorPaneWidth(size ui.Reader[ui.Size]) float32 {
	if w := size.Get().Width; w > 0 {
		return w
	}
	return d.editorPaneFallbackWidth()
}

// editorStyle 让编辑器占满整个编辑区，再通过左右内边距保持文本栏居中，
// 这样编辑器自己的滚动条始终贴在编辑区最右侧。
// 上下留白放在外层容器上，避免编辑器元素自身带纵向内边距导致滚动定位偏移。
func (d *DocState) editorStyle(size ui.Reader[ui.Size]) s.Attr {
	return s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Dynamic(func() s.Attr {
			return s.Padding(0, d.editorHorizontalPad(d.editorPaneWidth(size)))
		}),
	)
}

// editorShell 给编辑器套一层只带上下留白的容器，横向留白仍由编辑器自身承担，
// 使滚动条固定在编辑区最右侧，同时保证纵向滚动定位不受内边距影响。
func (d *DocState) editorShell(build func() ui.Element) {
	ui.Box().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Padding(editorPadY, 0),
	).Children(func() {
		el := build()
		// 焦点在编辑器（或其中的块）时，Escape 先关闭打开的文件内查找栏，
		// 避免被编辑器自身的取消/折叠选区逻辑吞掉。
		el.OnKey(func(k ui.KeyEvent) bool {
			if k.Key == ui.KeyEscape && k.Mods == 0 && d.find.open.Peek() {
				d.find.open.Set(false)
				return true
			}
			return false
		})
		size := el.Size()
		el.Style(d.editorStyle(size)).KeepScrollbars(true)
	})
}

func (d *DocState) editorContent(editing bool) {
	if d.kind == "markdown" {
		d.markdownToolbar(editing)
	}
	if d.kind == "markdown" {
		d.markdownEditor(editing)
	} else {
		d.textEditor(editing)
	}
}

func (d *DocState) headingPanelView() {
	headings := ui.NewMemoFunc(func() []headingItem {
		if d.doc == nil {
			return nil
		}
		ver := d.doc.Version()
		_ = ver
		var out []headingItem
		ord := 0
		for _, par := range d.doc.Text().Paragraphs() {
			idx := ord
			ord++
			if par.Style.Heading <= 0 {
				continue
			}
			var sb strings.Builder
			for _, run := range par.Runs {
				sb.WriteString(run.Text)
			}
			text := strings.TrimSpace(sb.String())
			if text == "" {
				text = d.w.tr("headingPanel.empty")
			}
			out = append(out, headingItem{Index: idx, Level: par.Style.Heading, Text: text})
		}
		return out
	}, headingsEqual)
	ui.Column().Style(
		s.Height(s.Fill), s.Background(s.Palette.Surface),
		s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border),
		s.Dynamic(func() s.Attr { return s.Width(s.Px(d.headingWidth.Get())) }),
		s.MinWidth(0), s.NoShrink(true),
	).Children(func() {
		ui.Row().Style(s.Padding(8, 10), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(d.w.tr("headingPanel.title")).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.Grow(1))
			closeLabel := d.w.tr("headingPanel.close")
			iconButtonSized("x", closeLabel, closeLabel, 14, iconBtn, s.Padding(1, 4)).OnClick(func() {
				d.headingOpen.Set(false)
			})
		})
		ui.Box().Style(dividerH)
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Show(func() bool { return len(headings.Get()) == 0 }, func() {
				ui.Text(d.w.tr("headingPanel.empty")).Style(mutedText, s.Padding(10, 12))
			}, func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(4, 4), s.Gap(1)).Children(func() {
					ui.For(headings, func(h headingItem) int { return h.Index }, func(h headingItem) {
						ui.Text(h.Text).Style(
							s.Radius(5), s.FontSize(13),
							s.SingleLine(true), s.Cursor(s.CursorPointer), s.MaxWidth(s.Fill),
							s.Padding(4, 6, 4, 8+float32(min(h.Level-1, 3))*10),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
						).OnClick(func() {
							if d.doc != nil {
								d.doc.ScrollToParagraph(h.Index, s.Start)
								d.flashHeading(h.Index)
							}
						})
					})
				})
			})
		})
	})
}

type headingItem struct {
	Index int
	Level int
	Text  string
}

func headingsEqual(a, b []headingItem) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (d *DocState) openLinkDialog() {
	url := ""
	if d.doc != nil {
		url = d.doc.Formatting().Link
	}
	d.linkURL.Set(url)
	d.linkOpen.Set(true)
}

func (d *DocState) linkDialog() {
	ui.Dialog(d.linkOpen, func(panel ui.Element) {
		panel.Style(s.Width(420), s.Padding(18)).Label(d.w.tr("editor.linkTitle"))
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Text(d.w.tr("editor.linkTitle")).Style(s.FontSize(13), s.FontWeight(s.Medium))
			ui.TextInput(d.linkURL).Placeholder("https://").Label(d.w.tr("editor.linkTitle")).AutoFocus()
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Show(func() bool { return d.doc != nil && d.doc.Formatting().Link != "" }, func() {
					ui.Button(d.w.tr("editor.linkRemove")).OnClick(func() {
						if d.doc != nil {
							d.doc.SetLink("")
							d.markDirty()
						}
						d.linkOpen.Set(false)
					})
				})
				ui.Button(d.w.tr("drop.cancel")).OnClick(func() { d.linkOpen.Set(false) })
				ui.PrimaryButton(d.w.tr("editor.linkConfirm")).OnClick(func() {
					if d.doc != nil {
						d.doc.SetLink(strings.TrimSpace(d.linkURL.Peek()))
						d.markDirty()
					}
					d.linkOpen.Set(false)
				})
			})
		})
	})
}

func (d *DocState) remoteImageDialog() {
	ui.Dialog(d.remoteOpen, func(panel ui.Element) {
		panel.Style(s.Width(440), s.Padding(18)).Label(d.w.tr("editor.importRemoteImage"))
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Text(d.w.tr("editor.remoteImagePrompt")).Style(s.FontSize(13), s.FontWeight(s.Medium))
			ui.TextInput(d.remoteURL).Placeholder("https://").Label(d.w.tr("editor.remoteImageUrl")).AutoFocus()
			ui.Show(func() bool { return d.remoteErr.Get() != "" }, func() {
				ui.Text(func() string { return d.remoteErr.Get() }).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
			})
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(d.w.tr("remoteImageCancel")).OnClick(func() { d.remoteOpen.Set(false) })
				ui.PrimaryButton(d.w.tr("remoteImageConfirm")).OnClick(func() {
					raw := strings.TrimSpace(d.remoteURL.Peek())
					if !isRemoteImageURL(raw) {
						d.remoteErr.Set(d.w.tr("editor.remoteImageInvalid"))
						return
					}
					d.remoteErr.Set("")
					d.remoteOpen.Set(false)
					d.insertRemoteImage(raw)
				})
			})
		})
	})
}

func (d *DocState) openLink(raw string) {
	target := strings.TrimSpace(raw)
	if target == "" || strings.HasPrefix(target, "#") {
		return
	}
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "mailto:") {
		_ = d.app.OpenURL(target)
		return
	}
	// 工作区内的相对链接：尝试打开对应文本文件。
	ws := d.w.workspace.Peek()
	if ws != nil && ws.target.Kind == "directory" {
		candidate := filepath.Clean(filepath.Join(filepath.Dir(d.path), filepath.FromSlash(files.StripURLMeta(target))))
		if files.IsSameOrInside(ws.target.Path, candidate) {
			if meta, err := d.app.Stat(candidate); err == nil && meta.Exists && !meta.IsDir {
				ws.tabs.openFile(candidate)
				return
			}
		}
	}
	_ = d.app.OpenURL(target)
}

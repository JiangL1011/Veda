package ui

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func (d *DocState) markdownToolbar(editing bool) {
	if !editing || d.doc == nil {
		return
	}
	doc := d.doc
	f := ui.NewMemoFunc(doc.Formatting, func(a, b richtext.Formatting) bool { return a == b })
	toolBtn2 := s.Of(toolBtn, s.FontSize(12))
	tr := d.w.tr
	apply := func(fn func()) {
		fn()
		d.markDirty()
	}
	button := func(iconName, label, tip string, on func(f richtext.Formatting) bool, run func()) ui.Element {
		el := ui.Button("").Label(label).Tooltip(tip).OnClick(func() { apply(run) }).Style(s.Dynamic(func() s.Attr {
			base := toolBtn2
			if on != nil && on(f.Get()) {
				return s.Of(base, s.Background(s.Palette.Accent.Alpha(0.18)), s.TextColor(s.Palette.Accent))
			}
			return base
		}))
		el.Children(func() {
			ui.Icon(svgIcon(iconName)).Style(s.Width(16), s.Height(16), s.NoShrink(true))
		})
		return el
	}
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Padding(6, 12), s.Gap(4), s.Align(s.Center),
		s.Background(s.Palette.Background), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
	).Children(func() {
		// 标题级别选择。
		levelSig := ui.NewSignal("Body")
		names := map[int]string{0: "Body", 1: "H1", 2: "H2", 3: "H3", 4: "H4", 5: "H5", 6: "H6"}
		reverse := map[string]int{"Body": 0, "H1": 1, "H2": 2, "H3": 3, "H4": 4, "H5": 5, "H6": 6}
		ui.Watch(func() string {
			fm := f.Get()
			if fm.ParagraphsMixed {
				return ""
			}
			return names[fm.Paragraph.Heading]
		}, func(v, _ string) { levelSig.Set(v) })
		ui.SelectNamed(levelSig, []string{"Body", "H1", "H2", "H3", "H4", "H5", "H6"}, func(v string) string {
			if v == "Body" {
				return tr("editor.style.body")
			}
			return v
		}).Style(s.Width(84), s.NoShrink(true)).Label(tr("editor.style.paragraph")).OnChange(func() {
			if level, ok := reverse[levelSig.Peek()]; ok {
				current := doc.Formatting().Paragraph.Heading
				if current != level {
					apply(func() { doc.SetHeading(level) })
				}
			}
		})
		ui.Box().Style(s.Width(1), s.Height(18), s.Background(s.Palette.Border))
		button("bold", tr("editor.toolbar.bold"), tr("editor.toolbar.bold"), func(fm richtext.Formatting) bool { return fm.Bold == richtext.FormatOn }, doc.ToggleBold)
		button("italic", tr("editor.toolbar.italic"), tr("editor.toolbar.italic"), func(fm richtext.Formatting) bool { return fm.Italic == richtext.FormatOn }, doc.ToggleItalic)
		button("underline", tr("editor.toolbar.underline"), tr("editor.toolbar.underline"), func(fm richtext.Formatting) bool { return fm.Underline == richtext.FormatOn }, doc.ToggleUnderline)
		button("strikethrough", tr("editor.toolbar.strikethrough"), tr("editor.toolbar.strikethrough"), func(fm richtext.Formatting) bool { return fm.Strikethrough == richtext.FormatOn }, doc.ToggleStrikethrough)
		button("code", tr("editor.toolbar.code"), tr("editor.toolbar.code"), func(fm richtext.Formatting) bool { return fm.Code == richtext.FormatOn }, doc.ToggleCode)
		button("link", tr("editor.toolbar.link"), tr("editor.toolbar.link"), func(fm richtext.Formatting) bool { return fm.Link != "" }, func() { d.openLinkDialog() })
		ui.Box().Style(s.Width(1), s.Height(18), s.Background(s.Palette.Border))
		button("list", tr("editor.toolbar.bulletedList"), tr("editor.toolbar.bulletedList"), func(fm richtext.Formatting) bool { return fm.Paragraph.List == richtext.Bullets }, func() { doc.ToggleList(richtext.Bullets) })
		button("list-numbers", tr("editor.toolbar.numberedList"), tr("editor.toolbar.numberedList"), func(fm richtext.Formatting) bool { return fm.Paragraph.List == richtext.Numbers }, func() { doc.ToggleList(richtext.Numbers) })
		button("checklist", tr("editor.toolbar.checklist"), tr("editor.toolbar.checklist"), func(fm richtext.Formatting) bool { return fm.Paragraph.List == richtext.Tasks }, func() { doc.ToggleList(richtext.Tasks) })
		button("indent-increase", tr("editor.toolbar.indent"), tr("editor.toolbar.indent"), nil, func() { doc.Indent(1) })
		button("indent-decrease", tr("editor.toolbar.outdent"), tr("editor.toolbar.outdent"), nil, func() { doc.Indent(-1) })
		button("quote", tr("editor.toolbar.quote"), tr("editor.toolbar.quote"), func(fm richtext.Formatting) bool { return fm.Paragraph.Quote }, doc.ToggleQuote)
		button("braces", tr("editor.toolbar.codeBlock"), tr("editor.toolbar.codeBlock"), func(fm richtext.Formatting) bool { return fm.Paragraph.CodeBlock }, doc.ToggleCodeBlock)
		ui.Box().Style(s.Width(1), s.Height(18), s.Background(s.Palette.Border))
		button("photo-plus", tr("editor.importLocalImage"), tr("editor.importLocalImage"), nil, func() { d.pickLocalImage() })
		button("world", tr("editor.importRemoteImage"), tr("editor.importRemoteImage"), nil, func() {
			d.remoteURL.Set("")
			d.remoteErr.Set("")
			d.remoteOpen.Set(true)
		})
		ui.Spacer()
		iconButton("arrow-back-up", tr("editor.toolbar.undo"), tr("editor.toolbar.undo"), toolBtn2).Disabled(func() bool { return !doc.CanUndo() }).OnClick(func() { apply(doc.Undo) })
		iconButton("arrow-forward-up", tr("editor.toolbar.redo"), tr("editor.toolbar.redo"), toolBtn2).Disabled(func() bool { return !doc.CanRedo() }).OnClick(func() { apply(doc.Redo) })
	})
}

func (d *DocState) markdownEditor(editing bool) {
	if d.doc == nil {
		return
	}
	opts := richtext.EditorOptions{
		Label:         d.displayName(),
		ReadOnly:      !editing,
		Menu:          func(m *ui.Menu) { m.EditItems() },
		OnChange:      func() { d.markDirty() },
		OnLink:        d.openLink,
		OnLinkCommand: d.openLinkDialog,
		Theme:         richtext.DefaultTheme(),
		SpansVersion:  func() int { return d.spansVersion.Get() },
		Spans:         d.spansForEditor,
		OnCommand: func(name string) bool {
			if name == "paste" {
				return d.pasteImage()
			}
			return false
		},
	}
	d.editorShell(func() ui.Element {
		return richtext.EditorBase(d.doc, opts)
	})
}

func (d *DocState) spansForEditor(p int, st richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
	out := spans
	if st.CodeBlock {
		out = highlightCodeSpans(st.CodeInfo, out)
	}
	if d.highlightPara.Peek() == p {
		out = applySpanHighlight(out, d.highlightStart.Peek(), d.highlightEnd.Peek(), s.Background(s.Palette.Selection))
	}
	if d.headingFlashPara == p && d.headingFlashAlpha > 0 {
		out = applySpanHighlight(out, 0, 1<<30, s.Background(headingFlashBackground.Alpha(d.headingFlashAlpha)))
	}
	return out
}

func (d *DocState) pickLocalImage() {
	if d.w.win == nil {
		return
	}
	parent := d.w.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: parent,
			Title:  d.w.tr("editor.importLocalImage"),
			Filters: []mygo.FileFilter{
				{Name: d.w.tr("editor.imagesFilter"), MIMETypes: []string{"image/*"}, Extensions: []string{"png", "jpg", "jpeg", "gif", "webp", "svg", "bmp"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		path := paths[0]
		data, err := os.ReadFile(path)
		if err != nil {
			return
		}
		if parent.IsDestroyed() {
			return
		}
		parent.Update(func() {
			d.insertLocalImage(filepath.Base(path), data)
		})
	}()
}

// pasteImage 尝试把系统剪贴板里的 PNG 图片导入并插入 editor；没有图片时返回 false
// 让 richtext 走默认粘贴。
func (d *DocState) pasteImage() bool {
	clip := ui.Current().Clipboard()
	formats := clip.Formats()
	found := false
	for _, f := range formats {
		if f == transfer.PNG {
			found = true
			break
		}
	}
	if !found {
		return false
	}
	data := clip.Data(transfer.PNG)
	raw, err := data.Read(transfer.PNG)
	if err != nil || len(raw) == 0 {
		return false
	}
	name := "pasted.png"
	d.insertLocalImage(name, raw)
	return true
}

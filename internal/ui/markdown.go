package ui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"veda/internal/model"
)

func (d *DocState) markdownToolbar(editing bool) {
	if !editing || d.doc == nil {
		return
	}
	doc := d.doc
	f := ui.NewMemoFunc(doc.Formatting, func(a, b richtext.Formatting) bool { return a == b })
	toolBtn2 := s.Of(toolBtn, s.FontSize(12))
	apply := func(fn func()) {
		fn()
		d.markDirty()
	}
	button := func(label, tip string, on func(f richtext.Formatting) bool, run func(), look s.Attr) ui.Element {
		return ui.Button(label).Tooltip(tip).OnClick(func() { apply(run) }).Style(s.Dynamic(func() s.Attr {
			base := s.Of(toolBtn2, look)
			if on != nil && on(f.Get()) {
				return s.Of(base, s.Background(s.Palette.Accent.Alpha(0.18)), s.TextColor(s.Palette.Accent))
			}
			return base
		}))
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
		ui.Select(levelSig, []string{"Body", "H1", "H2", "H3", "H4", "H5", "H6"}).Style(s.Width(84), s.NoShrink(true)).Label("Paragraph style").OnChange(func() {
			if level, ok := reverse[levelSig.Peek()]; ok {
				current := doc.Formatting().Paragraph.Heading
				if current != level {
					apply(func() { doc.SetHeading(level) })
				}
			}
		})
		ui.Box().Style(s.Width(1), s.Height(18), s.Background(s.Palette.Border))
		button("B", "Bold", func(fm richtext.Formatting) bool { return fm.Bold == richtext.FormatOn }, doc.ToggleBold, s.FontWeight(s.Bold))
		button("I", "Italic", func(fm richtext.Formatting) bool { return fm.Italic == richtext.FormatOn }, doc.ToggleItalic, s.Italic(true))
		button("U", "Underline", func(fm richtext.Formatting) bool { return fm.Underline == richtext.FormatOn }, doc.ToggleUnderline, s.Underline(true))
		button("S", "Strikethrough", func(fm richtext.Formatting) bool { return fm.Strikethrough == richtext.FormatOn }, doc.ToggleStrikethrough, s.Strikethrough(true))
		button("</>", "Code", func(fm richtext.Formatting) bool { return fm.Code == richtext.FormatOn }, doc.ToggleCode, s.Attr{})
		button("Link", "Link", func(fm richtext.Formatting) bool { return fm.Link != "" }, func() { d.openLinkDialog() }, s.Attr{})
		ui.Box().Style(s.Width(1), s.Height(18), s.Background(s.Palette.Border))
		button("•", "Bulleted list", func(fm richtext.Formatting) bool { return fm.Paragraph.List == richtext.Bullets }, func() { doc.ToggleList(richtext.Bullets) }, s.Attr{})
		button("1.", "Numbered list", func(fm richtext.Formatting) bool { return fm.Paragraph.List == richtext.Numbers }, func() { doc.ToggleList(richtext.Numbers) }, s.Attr{})
		button("☐", "Checklist", func(fm richtext.Formatting) bool { return fm.Paragraph.List == richtext.Tasks }, func() { doc.ToggleList(richtext.Tasks) }, s.Attr{})
		button("→", "Indent", nil, func() { doc.Indent(1) }, s.Attr{})
		button("←", "Outdent", nil, func() { doc.Indent(-1) }, s.Attr{})
		button("❝", "Quote", func(fm richtext.Formatting) bool { return fm.Paragraph.Quote }, doc.ToggleQuote, s.Attr{})
		button("{}", "Code block", func(fm richtext.Formatting) bool { return fm.Paragraph.CodeBlock }, doc.ToggleCodeBlock, s.Attr{})
		ui.Box().Style(s.Width(1), s.Height(18), s.Background(s.Palette.Border))
		button("Img", "Import local image", nil, func() { d.pickLocalImage() }, s.Attr{})
		button("https", "Import web image", nil, func() {
			d.remoteURL.Set("")
			d.remoteErr.Set("")
			d.remoteOpen.Set(true)
		}, s.Attr{})
		ui.Spacer()
		ui.Button("↶").Tooltip("Undo").Disabled(func() bool { return !doc.CanUndo() }).Style(toolBtn2).OnClick(func() { apply(doc.Undo) })
		ui.Button("↷").Tooltip("Redo").Disabled(func() bool { return !doc.CanRedo() }).Style(toolBtn2).OnClick(func() { apply(doc.Redo) })
	})
}

func (d *DocState) markdownEditor(editing bool, styleWidth s.Attr) {
	if d.doc == nil {
		return
	}
	opts := richtext.EditorOptions{
		Label:         fileBase(d.path),
		ReadOnly:      !editing,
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
	richtext.Editor(d.doc, opts).Style(styleWidth)
}

func (d *DocState) spansForEditor(p int, st richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
	out := spans
	if st.CodeBlock {
		out = highlightCodeSpans(st.CodeInfo, out)
	}
	if d.highlightPara.Peek() == p {
		out = applySpanHighlight(out, d.highlightStart.Peek(), d.highlightEnd.Peek(), s.Palette.Warning.Alpha(0.38))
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
				{Name: "Images", MIMETypes: []string{"image/*"}, Extensions: []string{"png", "jpg", "jpeg", "gif", "webp", "svg", "bmp"}},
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

var _ = strings.TrimSpace
var _ = model.FileEntry{}

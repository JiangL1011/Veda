package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func (d *DocState) textEditor(editing bool, styleWidth s.Attr, isHTML bool) {
	if d.doc == nil {
		return
	}
	font := "Menlo"
	if goos == "windows" {
		font = "Consolas"
	}
	opts := richtext.EditorOptions{
		Label:        fileBase(d.path),
		ReadOnly:     !editing,
		Menu:         func(m *ui.Menu) { m.EditItems() },
		NoMarkdown:   true,
		Font:         font,
		FontSize:     13,
		OnChange:     func() { d.markDirty() },
		OnLink:       d.openLink,
		Theme:        richtext.DefaultTheme(),
		SpansVersion: func() int { return d.spansVersion.Get() },
		Spans:        d.spansForEditor,
	}
	richtext.EditorBase(d.doc, opts).Style(styleWidth, s.Padding(10, 12))
}

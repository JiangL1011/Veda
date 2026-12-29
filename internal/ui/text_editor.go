package ui

import (
	"runtime"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func (d *DocState) textEditor(editing bool) {
	if d.doc == nil {
		return
	}
	font := "Menlo"
	if runtime.GOOS == "windows" {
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
	el := richtext.EditorBase(d.doc, opts)
	size := el.Size()
	el.Style(d.editorStyle(size)).KeepScrollbars(true)
}

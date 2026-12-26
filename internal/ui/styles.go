package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	fillBox   = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	fillCol   = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Vertical), s.Align(s.Stretch), s.MinWidth(0), s.MinHeight(0))
	fillRow   = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Direction(s.Horizontal), s.Align(s.Stretch), s.MinWidth(0), s.MinHeight(0))
	centerCol = s.Of(fillCol, s.Align(s.Center), s.Justify(s.Center), s.Gap(10))
	mutedText = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	smallText = s.Of(s.FontSize(12))
	dividerH  = s.Of(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
	dividerV  = s.Of(s.Width(1), s.Height(s.Fill), s.Background(s.Palette.Border))
	iconBtn   = s.Of(s.Padding(4, 7), s.Radius(5), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)))
	toolBtn   = s.Of(s.Padding(3, 8), s.MinWidth(28), s.NoShrink(true), s.Radius(5), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	sidePanel = s.Of(s.Height(s.Fill), s.Background(s.Palette.Surface), s.Direction(s.Vertical), s.Align(s.Stretch), s.NoShrink(true))
	cardStyle = s.Of(s.Padding(18), s.Radius(14), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	fieldCol  = s.Of(s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(4))
)

func sFillRowTight() s.Attr {
	return s.Of(s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center))
}

func sFontSizeDanger() s.Attr {
	return s.Of(s.FontSize(12), s.TextColor(s.Palette.Danger))
}

func sDynamicChecked(sig *ui.Signal[bool]) s.Attr {
	return s.Dynamic(func() s.Attr {
		if sig.Get() {
			return s.Of(s.Background(s.Palette.Accent.Alpha(0.18)), s.TextColor(s.Palette.Accent))
		}
		return s.Attr{}
	})
}

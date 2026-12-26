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

// compactBarHeight 是自绘标题栏、标签栏与侧边栏顶部条的紧凑高度。
// 系统窗口控件不低于该高度时以控件高度为准。
const compactBarHeight = 34

func titleBarHeight(b ui.TitleBar) float32 {
	return max(b.Height, compactBarHeight)
}

// sidebarHeaderLeftPad 在左侧存在窗口控件（macOS 红绿灯、左置按钮的桌面）时
// 为侧边栏标题让出空间；Windows 控件位于右侧，不会遮挡侧边栏左侧。
func sidebarHeaderLeftPad(b ui.TitleBar) float32 {
	if b.ControlsLeft > 0 || b.Left > 0 {
		return b.Left + 10
	}
	return 10
}

// searchModeButton 创建查找/搜索共用的模式切换按钮，点击后翻转 sig 并触发 onChange。
func searchModeButton(w *WindowState, label string, sig *ui.Signal[bool], tipKey string, onChange func()) {
	ui.Button(label).Tooltip(w.tr(tipKey)).Style(toolBtn, sDynamicChecked(sig)).OnClick(func() {
		sig.Set(!sig.Peek())
		onChange()
	})
}

func sDynamicChecked(sig *ui.Signal[bool]) s.Attr {
	return s.Dynamic(func() s.Attr {
		if sig.Get() {
			return s.Of(s.Background(s.Palette.Accent.Alpha(0.18)), s.TextColor(s.Palette.Accent))
		}
		return s.Attr{}
	})
}

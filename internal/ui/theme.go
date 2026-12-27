package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 应用整体配色：在 MyGo 默认浅/深色主题基础上降低文字、背景与边框的对比度，
// 使用偏暖的中性色和低饱和强调色，避免纯黑纯白带来的刺眼观感。
const (
	themeBackgroundLight = "#f8f7f4"
	themeBackgroundDark  = "#1f1e1c"
	themeBackgroundCSS   = "light-dark(" + themeBackgroundLight + ", " + themeBackgroundDark + ")"
)

// 查找命中高亮：浅色主题用明黄底配深色文字，深色主题用更实的琥珀黄，
// 确保在正文和代码块中都足够醒目且文字可读。
var (
	findMatchBackground = s.LightDark(s.RGBA(255, 193, 7, 0.50), s.RGBA(255, 193, 7, 0.78))
	findMatchTextColor  = s.LightDark(s.Hex("#3a3733"), s.Hex("#1f1e1c"))
)

func vedaLightTheme() *ui.Theme {
	t := *ui.LightTheme()
	t.Background = s.Hex(themeBackgroundLight)
	t.Surface = s.Hex("#f1efeb")
	t.SurfaceHover = s.Hex("#e8e5e0")
	t.SurfacePressed = s.Hex("#ddd9d3")
	t.Border = s.Hex("#ddd8d1")
	t.Text = s.Hex("#3a3733")
	t.TextMuted = s.Hex("#756f68")
	t.Accent = s.Hex("#5a7495")
	t.AccentHover = s.Hex("#4d6685")
	t.AccentPressed = s.Hex("#415672")
	t.AccentText = s.Hex("#faf9f7")
	t.InactiveAccent = s.Hex("#8b847c")
	t.Danger = s.Hex("#ab5752")
	t.Warning = s.Hex("#916534")
	t.Success = s.Hex("#497a60")
	t.Selection = s.RGBA(90, 116, 149, 0.22)
	t.Focus = s.RGBA(90, 116, 149, 0.45)
	t.Scrollbar = s.RGBA(0, 0, 0, 0.22)
	t.Inverse = s.RGBA(58, 55, 51, 0.92)
	t.InverseText = s.Hex("#f8f7f4")
	return &t
}

func vedaDarkTheme() *ui.Theme {
	t := *ui.DarkTheme()
	t.Background = s.Hex(themeBackgroundDark)
	t.Surface = s.Hex("#282624")
	t.SurfaceHover = s.Hex("#312f2c")
	t.SurfacePressed = s.Hex("#3a3834")
	t.Border = s.Hex("#3b3834")
	t.Text = s.Hex("#d9d5cf")
	t.TextMuted = s.Hex("#969089")
	t.Accent = s.Hex("#88a1c0")
	t.AccentHover = s.Hex("#98aecb")
	t.AccentPressed = s.Hex("#728ba9")
	t.AccentText = s.Hex("#1f1e1c")
	t.InactiveAccent = s.Hex("#6d6860")
	t.Danger = s.Hex("#c87973")
	t.Warning = s.Hex("#d2a15f")
	t.Success = s.Hex("#7cab89")
	t.Selection = s.RGBA(136, 161, 192, 0.30)
	t.Focus = s.RGBA(136, 161, 192, 0.48)
	t.Scrollbar = s.RGBA(255, 255, 255, 0.24)
	t.Inverse = s.RGBA(217, 213, 207, 0.92)
	t.InverseText = s.Hex("#1f1e1c")
	return &t
}

// applyVedaTheme 为窗口安装自定义浅/深色主题，并继续跟随系统的提高对比度与
// 文字缩放偏好；强调色保留 Veda 自己的低饱和配色，不被系统强调色覆盖。
func applyVedaTheme(c *ui.Context) {
	ui.Effect(func() {
		prefs := c.Preferences()
		prefs.Accent = s.Color{}
		c.SetThemes(vedaLightTheme().WithPreferences(prefs), vedaDarkTheme().WithPreferences(prefs))
	})
}

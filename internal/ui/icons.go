package ui

import (
	"embed"
	"fmt"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Tabler Icons v3.48.0（MIT），图标源文件与许可见 icons/ 目录。
//
//go:embed icons/*.svg
var iconFiles embed.FS

var (
	iconMu    sync.Mutex
	iconCache = map[string]*ui.SVG{}
)

// svgIcon 按名称返回内嵌的 Tabler 图标，同一图标只解析一次。
func svgIcon(name string) *ui.SVG {
	iconMu.Lock()
	defer iconMu.Unlock()
	if svg, ok := iconCache[name]; ok {
		return svg
	}
	data, err := iconFiles.ReadFile("icons/" + name + ".svg")
	if err != nil {
		panic(fmt.Sprintf("ui: unknown icon %q", name))
	}
	svg := ui.MustParseSVG(data)
	iconCache[name] = svg
	return svg
}

// iconSized 返回按 size（DIP）绘制的图标元素，颜色继承当前文字颜色。
func iconSized(name string, size float32) ui.Element {
	return ui.Icon(svgIcon(name)).Style(s.Width(size), s.Height(size), s.NoShrink(true))
}

// icon 返回 16 DIP 的图标元素，颜色继承当前文字颜色。
func icon(name string) ui.Element {
	return iconSized(name, 16)
}

// iconButton 创建 16 DIP 图标的纯图标按钮；label 供辅助技术识别，tip 是悬停提示。
func iconButton(name, label, tip string, styles ...s.Attr) ui.Element {
	return iconButtonSized(name, label, tip, 16, styles...)
}

// iconButtonSized 与 iconButton 相同，可指定图标尺寸。
func iconButtonSized(name, label, tip string, size float32, styles ...s.Attr) ui.Element {
	el := ui.Button("").Label(label).Tooltip(tip).Style(styles...)
	el.Children(func() {
		ui.Icon(svgIcon(name)).Style(s.Width(size), s.Height(size), s.NoShrink(true))
	})
	return el
}

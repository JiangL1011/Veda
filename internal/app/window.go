package app

import "veda/internal/model"

const (
	DefaultWindowWidth  = 1200
	DefaultWindowHeight = 800
	MinWindowWidth      = 720
	MinWindowHeight     = 480

	// 从别的窗口打开的新窗口，尺寸为工作区域的四分之三，并相对父窗口
	// 向右下方偏移一步居中。
	SpawnWindowScreenPart = 0.75
	SpawnWindowCenterStep = 32
)

// WindowRect 是运行期窗口几何（屏幕坐标与 DIP 尺寸）。
type WindowRect struct {
	X      int
	Y      int
	Width  int
	Height int
}

// ClampWindowSize 把窗口尺寸限制到最小尺寸以上。
func ClampWindowSize(width, height int) (int, int) {
	if width < MinWindowWidth {
		width = MinWindowWidth
	}
	if height < MinWindowHeight {
		height = MinWindowHeight
	}
	return width, height
}

// ClampLayoutToWorkArea 把窗口几何约束到工作区域内。
func ClampLayoutToWorkArea(layout *WindowRect, work WindowRect) {
	if layout == nil {
		return
	}
	layout.Width, layout.Height = ClampWindowSize(layout.Width, layout.Height)
	if work.Width > 0 && layout.Width > work.Width {
		layout.Width = work.Width
	}
	if work.Height > 0 && layout.Height > work.Height {
		layout.Height = work.Height
	}
	minX, minY := 0, 0
	if work.Width > 0 {
		minX = work.X
	}
	if work.Height > 0 {
		minY = work.Y
	}
	if layout.X < minX {
		layout.X = minX
	}
	if layout.Y < minY {
		layout.Y = minY
	}
	if work.Width > 0 && layout.X > work.X+work.Width-80 {
		layout.X = max(minX, work.X+work.Width-80)
	}
	if work.Height > 0 && layout.Y > work.Y+work.Height-80 {
		layout.Y = max(minY, work.Y+work.Height-80)
	}
}

// SpawnWindowLayout 计算由 parent 打开的新窗口位置：尺寸取工作区域的四分之三，
// 相对父窗口向右下方偏移一步居中，并保证完整落在工作区域内。
func SpawnWindowLayout(parent WindowRect, work WindowRect) WindowRect {
	width, height := DefaultWindowWidth, DefaultWindowHeight
	if work.Width > 0 {
		width = int(float64(work.Width) * SpawnWindowScreenPart)
	}
	if work.Height > 0 {
		height = int(float64(work.Height) * SpawnWindowScreenPart)
	}
	width, height = ClampWindowSize(width, height)
	out := WindowRect{
		X:      parent.X + parent.Width/2 + SpawnWindowCenterStep - width/2,
		Y:      parent.Y + parent.Height/2 + SpawnWindowCenterStep - height/2,
		Width:  width,
		Height: height,
	}
	if work.Width > 0 {
		out.X = min(out.X, work.X+work.Width-width)
	}
	if work.Height > 0 {
		out.Y = min(out.Y, work.Y+work.Height-height)
	}
	ClampLayoutToWorkArea(&out, work)
	return out
}

// WindowRectFor 把 MyGo 屏幕上的矩形换算为 WindowRect（供 UI 层使用）。
func WindowRectFor(x, y, width, height int) WindowRect {
	return WindowRect{X: x, Y: y, Width: width, Height: height}
}

// TargetKind 返回目标是否为目录工作区。
func TargetKind(target *model.OpenTarget) string {
	if target == nil {
		return ""
	}
	return target.Kind
}

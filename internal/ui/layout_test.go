package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCompactTitleBarMetrics(t *testing.T) {
	// macOS 红绿灯：标题栏高度被显式固定为 compactBarHeight。
	mac := ui.TitleBar{Height: 34, Left: 70, Bottom: 24, ControlsLeft: 20}
	if got := titleBarHeight(mac); got != compactBarHeight {
		t.Fatalf("mac title bar height = %v", got)
	}
	if got := sidebarHeaderLeftPad(mac); got != 80 {
		t.Fatalf("mac sidebar left pad = %v, want 80", got)
	}
	if got := tabsLeftPad(false, mac); got != 78 {
		t.Fatalf("mac non-workspace tabs left pad = %v, want 78", got)
	}
	if got := tabsLeftPad(true, mac); got != 8 {
		t.Fatalf("mac sidebar tabs left pad = %v, want 8", got)
	}

	// Windows 控件在右侧：侧边栏标题保持普通左边距，标签栏避开右侧按钮。
	win := ui.TitleBar{Height: 32, Right: 138, Bottom: 32}
	if got := titleBarHeight(win); got != compactBarHeight {
		t.Fatalf("windows title bar height = %v, want %v", got, compactBarHeight)
	}
	if got := sidebarHeaderLeftPad(win); got != 10 {
		t.Fatalf("windows sidebar left pad = %v, want 10", got)
	}
	if got := tabsLeftPad(false, win); got != 8 {
		t.Fatalf("windows tabs left pad = %v, want 8", got)
	}
}

package app

import "testing"

func TestClampWindowSize(t *testing.T) {
	w, h := ClampWindowSize(100, 100)
	if w != MinWindowWidth || h != MinWindowHeight {
		t.Fatalf("min size: %dx%d", w, h)
	}
	w, h = ClampWindowSize(1600, 1000)
	if w != 1600 || h != 1000 {
		t.Fatalf("passthrough: %dx%d", w, h)
	}
}

func TestClampLayoutToWorkArea(t *testing.T) {
	layout := WindowRect{X: -20, Y: -8, Width: 80, Height: 40}
	ClampLayoutToWorkArea(&layout, WindowRect{})
	if layout.X != 0 || layout.Y != 0 || layout.Width != MinWindowWidth || layout.Height != MinWindowHeight {
		t.Fatalf("clamped: %+v", layout)
	}
}

func TestSpawnWindowLayout(t *testing.T) {
	work := WindowRect{Width: 3000, Height: 2000}
	parent := WindowRect{X: 800, Y: 600, Width: 1200, Height: 800}
	got := SpawnWindowLayout(parent, work)
	if got.Width != 2250 || got.Height != 1500 {
		t.Fatalf("three quarters: %+v", got)
	}
	if got.X+got.Width/2 != parent.X+parent.Width/2+SpawnWindowCenterStep ||
		got.Y+got.Height/2 != parent.Y+parent.Height/2+SpawnWindowCenterStep {
		t.Fatalf("offset center: %+v", got)
	}

	small := SpawnWindowLayout(parent, WindowRect{Width: 900, Height: 600})
	if small.Width != MinWindowWidth || small.Height != MinWindowHeight {
		t.Fatalf("minimum size on small screens: %+v", small)
	}
	if small.X < 0 || small.Y < 0 || small.X+small.Width > 900 || small.Y+small.Height > 600 {
		t.Fatalf("must stay inside work area: %+v", small)
	}
}

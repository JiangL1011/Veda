package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"veda/internal/files"
)

const tempDocKey = "veda://temporary-document"

func tempDocKeyFor(seq int) string {
	if seq <= 0 {
		return tempDocKey
	}
	return fmt.Sprintf("%s:%d", tempDocKey, seq)
}

func numberedUntitledName(base string, n int) string {
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	return fmt.Sprintf("%s%d%s", stem, n, ext)
}

// TabsState 管理一个窗口的文档标签顺序与活动标签（仅运行期）。
type TabsState struct {
	w  *WindowState
	ws *WorkspaceState

	order   *ui.Signal[[]string]
	recent  *ui.Signal[[]string]
	active  *ui.Signal[string]
	docs    map[string]*DocState
	scroll  *ui.ScrollState
	tempSeq int
}

func newTabsState(w *WindowState) *TabsState {
	return &TabsState{
		w:      w,
		ws:     w.workspace.Peek(),
		order:  ui.NewSignalFunc([]string(nil), slices.Equal),
		recent: ui.NewSignalFunc([]string(nil), slices.Equal),
		active: ui.NewSignal(""),
		docs:   map[string]*DocState{},
		scroll: ui.NewScrollState(),
	}
}

func (t *TabsState) activeDoc() *DocState {
	p := t.active.Peek()
	if p == "" {
		return nil
	}
	return t.docs[p]
}

func (t *TabsState) openFile(path string) {
	if path == "" {
		return
	}
	if _, ok := t.docs[path]; ok {
		t.activate(path)
		return
	}
	d := newDocState(t, path)
	t.docs[path] = d
	t.order.Update(func(list []string) []string {
		if slices.Contains(list, path) {
			return list
		}
		return append(append([]string(nil), list...), path)
	})
	t.activate(path)
	d.startExternalWatch()
	d.load()
	t.prune()
}

func (t *TabsState) openTemp() {
	seq := t.tempSeq
	t.tempSeq++
	key := tempDocKeyFor(seq)
	name := t.w.tr("editor.untitled")
	if seq > 0 {
		name = numberedUntitledName(name, seq)
	}
	d := newDocState(t, key)
	d.path = ""
	d.tempKey = key
	t.docs[key] = d
	t.order.Update(func(list []string) []string {
		if slices.Contains(list, key) {
			return list
		}
		return append(append([]string(nil), list...), key)
	})
	t.activate(key)
	d.initTemp(name)
	t.prune()
}

func (t *TabsState) rekey(from, to string) {
	if from == "" || to == "" || from == to {
		return
	}
	d, ok := t.docs[from]
	if !ok {
		return
	}
	delete(t.docs, from)
	t.docs[to] = d
	replace := func(list []string) []string {
		out := make([]string, 0, len(list))
		for _, p := range list {
			if p == from {
				if !slices.Contains(out, to) {
					out = append(out, to)
				}
				continue
			}
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
		return out
	}
	t.order.Update(replace)
	t.recent.Update(replace)
	if t.active.Peek() == from {
		t.active.Set(to)
	}
	if t.ws != nil && t.ws.tree != nil && t.ws.tree.selected.Peek() == from {
		t.ws.tree.revealPath(to)
		t.ws.tree.selected.Set(to)
	}
}

func (t *TabsState) activate(path string) {
	if path == "" {
		return
	}
	if _, ok := t.docs[path]; !ok {
		return
	}
	t.active.Set(path)
	if t.ws != nil && t.ws.tree != nil {
		t.ws.tree.revealPath(path)
		t.ws.tree.selected.Set(path)
	}
	t.recent.Update(func(list []string) []string {
		out := make([]string, 0, len(list)+1)
		out = append(out, path)
		for _, p := range list {
			if p != path {
				out = append(out, p)
			}
		}
		return out
	})
}

func (t *TabsState) prune() {
	// 非工作区窗口不限制标签页数量；上限只适用于工作区窗口。
	if t.ws == nil || t.ws.target == nil || t.ws.target.Kind != "directory" {
		return
	}
	max := t.w.settings().General.MaxDocTabs
	if max < 1 {
		max = 1
	}
	for len(t.order.Peek()) > max {
		recent := t.recent.Peek()
		active := t.active.Peek()
		victim := ""
		for i := len(recent) - 1; i >= 0; i-- {
			if recent[i] != active {
				victim = recent[i]
				break
			}
		}
		if victim == "" {
			break
		}
		if !t.closeTab(victim) {
			break
		}
	}
}

func (t *TabsState) closeTab(path string) bool {
	return t.closeTabInternal(path, true)
}

// closeTabDiscarding 关闭标签页但不保存草稿，用于文件已在 Veda 外部被删除的场景，
// 避免自动保存把已删除的文件重新写回磁盘。
func (t *TabsState) closeTabDiscarding(path string) bool {
	return t.closeTabInternal(path, false)
}

func (t *TabsState) closeTabInternal(path string, save bool) bool {
	d, ok := t.docs[path]
	if !ok {
		return false
	}
	wasActive := t.active.Peek() == path
	if save {
		d.SaveNowQuiet()
	}
	d.dispose()
	delete(t.docs, path)
	if t.ws != nil && t.ws.tree != nil && t.ws.tree.selected.Peek() == path {
		t.ws.tree.selected.Set("")
	}
	t.order.Update(func(list []string) []string {
		out := make([]string, 0, len(list))
		for _, p := range list {
			if p != path {
				out = append(out, p)
			}
		}
		return out
	})
	t.recent.Update(func(list []string) []string {
		out := make([]string, 0, len(list))
		for _, p := range list {
			if p != path {
				out = append(out, p)
			}
		}
		return out
	})
	if wasActive {
		next := ""
		if rec := t.recent.Peek(); len(rec) > 0 {
			next = rec[0]
			if _, ok := t.docs[next]; !ok {
				next = ""
			}
		}
		if next == "" {
			if ord := t.order.Peek(); len(ord) > 0 {
				next = ord[len(ord)-1]
			}
		}
		t.active.Set(next)
		if t.ws != nil && t.ws.tree != nil {
			t.ws.tree.revealPath(next)
			t.ws.tree.selected.Set(next)
		}
	}
	// 非工作区窗口没有标签页时直接关闭窗口，不保留空白窗口。
	if len(t.order.Peek()) == 0 && t.ws != nil && t.ws.target != nil && t.ws.target.Kind != "directory" {
		if t.w.win != nil && !t.w.win.IsDestroyed() {
			t.w.win.Close()
		}
	}
	return true
}

func (t *TabsState) closeActive() bool {
	p := t.active.Peek()
	if p == "" {
		return false
	}
	return t.closeTab(p)
}

func (t *TabsState) closeMany(victims []string, anchor string) {
	if len(victims) == 0 {
		return
	}
	active := t.active.Peek()
	activeClosed := slices.Contains(victims, active)
	for _, p := range victims {
		t.closeTab(p)
	}
	if (activeClosed || active == "") && anchor != "" {
		if _, ok := t.docs[anchor]; ok {
			t.activate(anchor)
		}
	}
}

func (t *TabsState) closeOthers(anchor string) {
	if _, ok := t.docs[anchor]; !ok {
		return
	}
	var victims []string
	for _, p := range t.order.Peek() {
		if p != anchor {
			victims = append(victims, p)
		}
	}
	t.closeMany(victims, anchor)
}

func (t *TabsState) closeLeft(anchor string) {
	order := t.order.Peek()
	idx := slices.Index(order, anchor)
	if idx <= 0 {
		return
	}
	t.closeMany(append([]string(nil), order[:idx]...), anchor)
}

func (t *TabsState) closeRight(anchor string) {
	order := t.order.Peek()
	idx := slices.Index(order, anchor)
	if idx < 0 || idx >= len(order)-1 {
		return
	}
	t.closeMany(append([]string(nil), order[idx+1:]...), anchor)
}

func (t *TabsState) closeAll() {
	t.closeMany(append([]string(nil), t.order.Peek()...), "")
}

func (t *TabsState) moveTab(from, target string, after bool) {
	if from == target {
		return
	}
	order := append([]string(nil), t.order.Peek()...)
	fromIdx := slices.Index(order, from)
	if fromIdx < 0 {
		return
	}
	order = slices.Delete(order, fromIdx, fromIdx+1)
	targetIdx := slices.Index(order, target)
	if targetIdx < 0 {
		targetIdx = len(order)
	} else if after {
		targetIdx++
	}
	order = slices.Insert(order, targetIdx, from)
	t.order.Set(order)
}

func (t *TabsState) moveTabToEnd(from string) {
	if from == "" {
		return
	}
	order := append([]string(nil), t.order.Peek()...)
	fromIdx := slices.Index(order, from)
	if fromIdx < 0 || fromIdx == len(order)-1 {
		return
	}
	order = slices.Delete(order, fromIdx, fromIdx+1)
	order = append(order, from)
	t.order.Set(order)
}

func (t *TabsState) rewritePath(from, to string) {
	if from == "" || from == to {
		return
	}
	rewrite := func(p string) string {
		if p == from {
			return to
		}
		if len(p) > len(from) && p[:len(from)] == from && (p[len(from)] == '/' || p[len(from)] == '\\') {
			return to + p[len(from):]
		}
		return p
	}
	nextDocs := map[string]*DocState{}
	for p, d := range t.docs {
		np := rewrite(p)
		if np != p {
			d.rewritePath(np)
		}
		nextDocs[np] = d
	}
	t.docs = nextDocs
	t.order.Update(func(list []string) []string {
		out := make([]string, 0, len(list))
		for _, p := range list {
			np := rewrite(p)
			if !slices.Contains(out, np) {
				out = append(out, np)
			}
		}
		return out
	})
	t.recent.Update(func(list []string) []string {
		out := make([]string, 0, len(list))
		for _, p := range list {
			np := rewrite(p)
			if !slices.Contains(out, np) {
				out = append(out, np)
			}
		}
		return out
	})
	t.active.Update(rewrite)
}

func (t *TabsState) removePaths(path string) {
	if path == "" {
		return
	}
	var victims []string
	for p := range t.docs {
		if p == path || files.IsSameOrInside(path, p) {
			victims = append(victims, p)
		}
	}
	for _, p := range victims {
		t.closeTab(p)
	}
}

// closePathsDiscarding 关闭被外部删除的文件（或其所在目录）对应的所有标签页，不写回磁盘。
func (t *TabsState) closePathsDiscarding(path string) {
	if t == nil || path == "" {
		return
	}
	var victims []string
	for p := range t.docs {
		if p == path || files.IsSameOrInside(path, p) {
			victims = append(victims, p)
		}
	}
	for _, p := range victims {
		t.closeTabDiscarding(p)
	}
}

func (t *TabsState) saveAllSync() {
	for _, d := range t.docs {
		d.SaveNowQuiet()
	}
}

func (t *TabsState) dispose() {
	for p, d := range t.docs {
		d.dispose()
		delete(t.docs, p)
	}
}

func (t *TabsState) tabStrip(bar ui.Reader[ui.TitleBar], hasSidebar bool) {
	layout := func() string { return t.w.u.settings.Get().General.DocTabsLayout }
	ui.DynamicOn(layout, func(layout string) {
		outer := ui.Column().Style(s.Dynamic(func() s.Attr {
			b := bar.Get()
			h := titleBarHeight(b)
			if layout == "multi" {
				return s.Of(s.Width(s.Fill), s.MaxHeight(120), s.Background(s.Palette.Background), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border))
			}
			return s.Of(
				s.Width(s.Fill), s.Height(h), s.NoShrink(true),
				s.Background(s.Palette.Background), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
				s.Padding(0, max(b.Right, 6), 0, tabsLeftPad(hasSidebar, b)),
				s.Direction(s.Horizontal), s.Align(s.Center),
			)
		}))
		outer.DragWindow()
		outer.Children(func() {
			if layout == "multi" {
				ui.ScrollView().Style(s.Width(s.Fill)).OnDrop[string](func(from string, _ ui.Point) {
					t.moveTabToEnd(from)
				}).Children(func() {
					ui.Row().Style(s.Wrap(true), s.GapX(2), s.GapY(2), s.Padding(4, 4)).Children(func() {
						t.tabRows()
					})
				})
			} else {
				ui.Show(func() bool { return t.scroll.X() > 1 }, func() {
					label := t.w.tr("tabs.scrollLeft")
					iconButtonSized("chevron-left", label, label, 14, iconBtn, s.Padding(0), s.Width(24), s.Height(s.Fill), s.Radius(0), s.NoShrink(true)).OnClick(func() {
						t.scroll.ScrollTo(max(0, t.scroll.X()-140), 0)
					})
				})
				ui.ScrollView().TrackScroll(t.scroll).Style(s.Grow(1), s.Height(s.Fill), s.Overflow(s.ScrollX), s.MinWidth(0)).OnDrop[string](func(from string, _ ui.Point) {
					t.moveTabToEnd(from)
				}).Children(func() {
					ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.Height(s.Fill)).Children(func() {
						t.tabRows()
					})
				})
				ui.Show(func() bool { return t.scroll.X() < t.scroll.MaxX()-1 }, func() {
					label := t.w.tr("tabs.scrollRight")
					iconButtonSized("chevron-right", label, label, 14, iconBtn, s.Padding(0), s.Width(24), s.Height(s.Fill), s.Radius(0), s.NoShrink(true)).OnClick(func() {
						t.scroll.ScrollTo(min(t.scroll.MaxX(), t.scroll.X()+140), 0)
					})
				})
			}
		})
	})
}

func tabsLeftPad(hasSidebar bool, b ui.TitleBar) float32 {
	if hasSidebar {
		return 8
	}
	// 非工作区窗口没有侧边栏，需要避开左侧窗口控件（macOS 红绿灯等）。
	if b.ControlsLeft > 0 || b.Left > 0 {
		return b.Left + 8
	}
	return 8
}

func (t *TabsState) tabRows() {
	ui.For(t.order, func(path string) string { return path }, func(path string) {
		t.tabItem(path)
	})
}

func (t *TabsState) tabItem(path string) {
	row := ui.Row().Style(
		s.Dynamic(func() s.Attr {
			base := s.Of(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
				s.Padding(4, 8, 4, 10), s.Radius(6), s.Cursor(s.CursorPointer),
				s.MaxWidth(220), s.NoShrink(true),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
			)
			if t.active.Get() == path {
				return s.Of(base, s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
			}
			return base
		}),
	)
	row.OnClick(func() { t.activate(path) })
	row.Drag(path)
	row.OnDragOver[string](func(_ string, in bool) {})
	row.OnDrop[string](func(from string, at ui.Point) {
		r := row.Bounds()
		t.moveTab(from, path, at.X > r.X+r.W/2)
	})
	row.ContextMenu(func(m *ui.Menu) {
		order := t.order.Peek()
		idx := slices.Index(order, path)
		total := len(order)
		m.Item(t.w.tr("tabs.closeCurrent")).OnClick(func() { t.closeTab(path) })
		m.Item(t.w.tr("tabs.closeOthers")).Disabled(total <= 1).OnClick(func() { t.closeOthers(path) })
		m.Item(t.w.tr("tabs.closeAll")).OnClick(func() { t.closeAll() })
		m.Item(t.w.tr("tabs.closeLeft")).Disabled(idx <= 0).OnClick(func() { t.closeLeft(path) })
		m.Item(t.w.tr("tabs.closeRight")).Disabled(idx < 0 || idx >= total-1).OnClick(func() { t.closeRight(path) })
	})
	row.Children(func() {
		if d := t.docs[path]; d != nil && d.title != nil {
			ui.Text(d.title).Style(s.FontSize(12), s.SingleLine(true), s.MaxWidth(150))
		} else {
			ui.Text(fileBase(path)).Style(s.FontSize(12), s.SingleLine(true), s.MaxWidth(150))
		}
		closeLabel := t.w.tr("tabs.close")
		iconButtonSized("x", closeLabel, closeLabel, 12, iconBtn, s.Padding(1, 4)).OnClick(func() {
			t.closeTab(path)
		})
	})
}

func (t *TabsState) docPane(hasSidebar bool) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.MinWidth(0), s.Position(s.Relative)).Children(func() {
		ui.Show(func() bool { return t.active.Get() == "" }, func() {
			ui.Column().Style(centerCol).Children(func() {
				ui.Text(t.w.tr("editor.empty")).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
			})
		}, func() {
			ui.For(t.order, func(path string) string { return path }, func(path string) {
				d := t.docs[path]
				if d == nil {
					return
				}
				ui.Column().Style(fillCol).Hidden(func() bool { return t.active.Get() != path }).Children(func() {
					d.view(hasSidebar)
				})
			})
		})
	})
}

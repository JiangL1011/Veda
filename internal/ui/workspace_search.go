package ui

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"veda/internal/model"
)

type wsSearchItem struct {
	ID      string
	Path    string
	RelPath string
	Match   model.SearchMatch
}

type WorkspaceSearchState struct {
	w   *WindowState
	app interface {
		SearchWorkspace(context.Context, string, string, model.SearchOptions) (*model.SearchResult, error)
	}

	open          *ui.Signal[bool]
	query         *ui.Signal[string]
	caseSensitive *ui.Signal[bool]
	wholeWord     *ui.Signal[bool]
	useRegex      *ui.Signal[bool]
	active        *ui.Signal[string]
	result        *ui.Signal[*model.SearchResult]
	searchErr     *ui.Signal[string]
	loading       *ui.Signal[bool]

	timer  *time.Timer
	cancel context.CancelFunc
	seq    int
}

func newWorkspaceSearchState(w *WindowState) *WorkspaceSearchState {
	return &WorkspaceSearchState{
		w:             w,
		app:           w.app,
		open:          ui.NewSignal(false),
		query:         ui.NewSignal(""),
		caseSensitive: ui.NewSignal(false),
		wholeWord:     ui.NewSignal(false),
		useRegex:      ui.NewSignal(false),
		active:        ui.NewSignal(""),
		result:        ui.NewSignal[*model.SearchResult](nil),
		searchErr:     ui.NewSignal(""),
		loading:       ui.NewSignal(false),
	}
}

func (s *WorkspaceSearchState) cancelSearch() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}

func (s *WorkspaceSearchState) cancelAll() {
	s.cancelSearch()
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
}

func (s *WorkspaceSearchState) schedule() {
	if s.timer != nil {
		s.timer.Stop()
	}
	s.timer = time.AfterFunc(220*time.Millisecond, func() {
		s.w.runOnMain(func() { s.startSearch() })
	})
}

func (s *WorkspaceSearchState) startSearch() {
	ws := s.w.workspace.Peek()
	if ws == nil || ws.target == nil || ws.target.Kind != "directory" {
		return
	}
	query := s.query.Peek()
	if strings.TrimSpace(query) == "" {
		s.cancelSearch()
		s.result.Set(nil)
		s.searchErr.Set("")
		s.loading.Set(false)
		return
	}
	s.cancelSearch()
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.seq++
	seq := s.seq
	opts := model.SearchOptions{
		CaseSensitive: s.caseSensitive.Peek(),
		WholeWord:     s.wholeWord.Peek(),
		UseRegex:      s.useRegex.Peek(),
		MaxMatches:    800,
		MaxPerFile:    50,
		ContextLines:  1,
	}
	workspace := ws.target.Path
	s.loading.Set(true)
	s.searchErr.Set("")
	apply := func(res *model.SearchResult, err error) {
		if seq != s.seq {
			return
		}
		s.loading.Set(false)
		if err != nil {
			s.result.Set(nil)
			s.searchErr.Set(err.Error())
			return
		}
		s.result.Set(res)
		s.searchErr.Set("")
		s.active.Set(s.firstItemID())
	}
	if s.w.win == nil {
		res, err := s.app.SearchWorkspace(ctx, workspace, query, opts)
		apply(res, err)
		return
	}
	parent := s.w.win
	go func() {
		res, err := s.app.SearchWorkspace(ctx, workspace, query, opts)
		if parent.IsDestroyed() {
			return
		}
		parent.Update(func() { apply(res, err) })
	}()
}

func (s *WorkspaceSearchState) firstItemID() string {
	items := s.items()
	if len(items) == 0 {
		return ""
	}
	return items[0].ID
}

func (s *WorkspaceSearchState) items() []wsSearchItem {
	res := s.result.Peek()
	if res == nil {
		return nil
	}
	var out []wsSearchItem
	for _, file := range res.Files {
		for i, m := range file.Matches {
			out = append(out, wsSearchItem{
				ID:      file.Path + ":" + strconv.Itoa(i) + ":" + strconv.Itoa(m.StartByte),
				Path:    file.Path,
				RelPath: file.RelPath,
				Match:   m,
			})
		}
	}
	return out
}

func (s *WorkspaceSearchState) jump(it wsSearchItem) {
	s.open.Set(false)
	ws := s.w.workspace.Peek()
	if ws == nil {
		return
	}
	ws.tabs.openFile(it.Path)
	if d, ok := ws.tabs.docs[it.Path]; ok {
		d.pendingReveal = &it.Match
		if d.loaded.Peek() {
			d.revealPendingMatch()
		}
	}
}

func (s *WorkspaceSearchState) view() {
	ui.Dialog(s.open, func(panel ui.Element) {
		panel.Style(st.Width(760), st.MaxWidth(st.Percent(92)), st.Height(560), st.MaxHeight(st.Percent(82)), st.Padding(0), st.Overflow(st.Clip)).Label(s.w.tr("search.workspaceTitle"))
		ui.Column().Style(fillCol).Children(func() {
			// 搜索输入栏。
			ui.Row().Style(st.Padding(12, 14), st.Gap(8), st.Align(st.Center), st.BorderWidth(0, 0, 1, 0), st.BorderColor(st.Palette.Border)).Children(func() {
				input := ui.TextInput(s.query).Placeholder(s.w.tr("search.workspacePlaceholder")).Style(st.Grow(1), st.MinWidth(0)).Label(s.w.tr("search.workspacePlaceholder"))
				input.AutoFocus()
				input.OnChange(func() { s.schedule() })
				input.OnKey(func(ev ui.KeyEvent) bool {
					if ev.Key == ui.KeyEscape && ev.Mods == 0 {
						s.open.Set(false)
						return true
					}
					if ev.Key == ui.KeyEnter && ev.Mods == 0 {
						items := s.items()
						if len(items) > 0 {
							idx := 0
							for i, it := range items {
								if it.ID == s.active.Peek() {
									idx = i
									break
								}
							}
							s.jump(items[idx])
						}
						return true
					}
					if (ev.Key == ui.KeyDown || ev.Key == ui.KeyUp) && ev.Mods == 0 {
						items := s.items()
						if len(items) == 0 {
							return true
						}
						idx := 0
						for i, it := range items {
							if it.ID == s.active.Peek() {
								idx = i
								break
							}
						}
						if ev.Key == ui.KeyDown {
							idx = (idx + 1) % len(items)
						} else {
							idx = (idx - 1 + len(items)) % len(items)
						}
						s.active.Set(items[idx].ID)
						return true
					}
					return false
				})
				s.modeButton("Aa", s.caseSensitive, "search.matchCase")
				s.modeButton("ab", s.wholeWord, "search.wholeWord")
				s.modeButton(".*", s.useRegex, "search.regex")
			})
			ui.Show(func() bool { return s.searchErr.Get() != "" }, func() {
				ui.Text(func() string { return s.searchErr.Get() }).Style(st.Padding(10, 14), st.TextColor(st.Palette.Danger), st.FontSize(12))
			})
			items := ui.NewMemoFunc(func() []wsSearchItem {
				_ = s.result.Get()
				return s.items()
			}, func(a, b []wsSearchItem) bool {
				return slices.EqualFunc(a, b, func(x, y wsSearchItem) bool { return x.ID == y.ID })
			})
			ui.Box().Style(st.Grow(1), st.Width(st.Fill), st.MinHeight(0)).Children(func() {
				ui.Show(func() bool { return s.query.Get() == "" }, func() {
					ui.Column().Style(centerCol).Children(func() {
						ui.Text(s.w.tr("search.workspaceEmpty")).Style(mutedText)
					})
				}, func() {
					ui.Show(func() bool { return len(items.Get()) == 0 && !s.loading.Get() && s.searchErr.Get() == "" }, func() {
						ui.Column().Style(centerCol).Children(func() {
							ui.Text(s.w.tr("search.workspaceNone")).Style(mutedText)
						})
					}, func() {
						ui.Column().Style(fillCol).Children(func() {
							list := ui.List(items, func(it wsSearchItem) string { return it.ID }, func(it wsSearchItem, r ui.ListRow) {
								row := ui.Column().Style(st.Padding(6, 14), st.Gap(2), st.Width(st.Fill), st.Cursor(st.CursorPointer)).OnClick(func() {
									s.active.Set(it.ID)
								})
								row.ContextMenu(func(m *ui.Menu) {
									m.Item(s.w.tr("search.openMatch")).OnClick(func() { s.jump(it) })
								})
								row.Children(func() {
									ui.Row().Style(st.Gap(8), st.Align(st.Center)).Children(func() {
										rel := it.RelPath
										if rel == "" {
											rel = filepath.Base(it.Path)
										}
										ui.Text(rel).Style(st.FontSize(12), st.FontWeight(st.Medium), st.SingleLine(true), st.Grow(1))
										ui.Text(strconv.Itoa(it.Match.Line+1)).Style(st.FontSize(11), st.TextColor(st.Palette.TextMuted))
									})
									ui.Text(strings.TrimSpace(it.Match.LineText)).Style(st.FontSize(12), st.TextColor(st.Palette.TextMuted), st.SingleLine(true))
								})
							}).Select(s.active).RowLabel(func(it wsSearchItem) string { return it.RelPath + ":" + it.Match.Match }).Label(s.w.tr("search.workspaceTitle")).Style(st.Grow(1), st.Width(st.Fill))
							listOnActivate(list, s.jump)
						})
					})
				})
			})
			ui.Row().Style(st.Padding(8, 14), st.Align(st.Center), st.Gap(8), st.BorderWidth(1, 0, 0, 0), st.BorderColor(st.Palette.Border)).Children(func() {
				ui.Show(func() bool { return s.loading.Get() }, func() {
					ui.Text(s.w.tr("editor.loading")).Style(mutedText)
				})
				ui.Show(func() bool {
					res := s.result.Get()
					return res != nil && res.Truncated
				}, func() {
					ui.Text(s.w.tr("search.truncated")).Style(mutedText)
				})
				ui.Spacer()
				ui.Button(s.w.tr("launch.close")).OnClick(func() { s.open.Set(false) })
			})
		})
	})
}

func listOnActivate(list *ui.ListElement[wsSearchItem, string], fn func(wsSearchItem)) {
	list.OnActivate(fn)
}

func (s *WorkspaceSearchState) modeButton(label string, sig *ui.Signal[bool], tipKey string) {
	ui.Button(label).Tooltip(s.w.tr(tipKey)).Style(toolBtn, sDynamicChecked(sig)).OnClick(func() {
		sig.Set(!sig.Peek())
		s.schedule()
	})
}

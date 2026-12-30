package ui

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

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

	input ui.Element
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

// focusInput 把焦点移回搜索框。
func (s *WorkspaceSearchState) focusInput() {
	s.input.Focus()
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
		s.active.Set("")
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
		ContextLines:  3,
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

func (s *WorkspaceSearchState) activeIndex(items []wsSearchItem) int {
	active := s.active.Peek()
	for i, it := range items {
		if it.ID == active {
			return i
		}
	}
	return 0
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
		// 对话框打开时会拦住窗口级快捷键，这里在模态层内重新绑定工作区搜索
		// 快捷键，再次按下时把焦点移回搜索框。
		bindWindowShortcut(s.w.settings().Shortcuts.SearchWorkspace, func() { s.focusInput() })
		panel.Style(
			st.Width(780), st.MaxWidth(st.Percent(94)), st.Height(620), st.MaxHeight(st.Percent(88)),
			st.Padding(0), st.Overflow(st.Clip), st.Background(st.Palette.Background), st.Radius(12),
		).Label(s.w.tr("search.workspaceTitle"))
		ui.Column().Style(fillCol).Children(func() {
			// 搜索栏：紧挨着搜索框上方与下方的标题栏和作用域标签栏均省略。
			ui.Row().Style(st.Padding(12, 14), st.Gap(8), st.Align(st.Center), st.BorderWidth(0, 0, 1, 0), st.BorderColor(st.Palette.Border)).Children(func() {
				ui.Icon(svgIcon("search")).Style(st.Width(15), st.Height(15), st.NoShrink(true), st.TextColor(st.Palette.TextMuted))
				input := ui.TextInput(s.query).Placeholder(s.w.tr("search.workspacePlaceholder")).Style(st.Grow(1), st.MinWidth(0)).Label(s.w.tr("search.workspacePlaceholder"))
				s.input = input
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
							s.jump(items[s.activeIndex(items)])
						}
						return true
					}
					if (ev.Key == ui.KeyDown || ev.Key == ui.KeyUp) && ev.Mods == 0 {
						items := s.items()
						if len(items) == 0 {
							return true
						}
						idx := s.activeIndex(items)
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
				searchModeButton(s.w, "Aa", s.caseSensitive, "search.matchCase", s.schedule)
				searchModeButton(s.w, "ab", s.wholeWord, "search.wholeWord", s.schedule)
				searchModeButton(s.w, ".*", s.useRegex, "search.regex", s.schedule)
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
			activeItem := ui.NewMemoFunc(func() wsActiveItem {
				list := items.Get()
				if len(list) == 0 {
					return wsActiveItem{}
				}
				id := s.active.Get()
				for _, it := range list {
					if it.ID == id {
						return wsActiveItem{Item: it, OK: true}
					}
				}
				return wsActiveItem{Item: list[0], OK: true}
			}, func(a, b wsActiveItem) bool {
				return a.OK == b.OK && a.Item.ID == b.Item.ID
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
							// 上方结果列表。
							ui.Box().Style(
								st.Height(214), st.Width(st.Fill), st.NoShrink(true),
								st.BorderWidth(0, 0, 1, 0), st.BorderColor(st.Palette.Border),
							).Children(func() {
								list := ui.List(items, func(it wsSearchItem) string { return it.ID }, func(it wsSearchItem, r ui.ListRow) {
									// 单击由 List 自身选中当前项并更新下方预览，双击或回车通过
									// OnActivate 跳转。
									row := ui.Row().Style(
										st.Padding(6, 14), st.Gap(12), st.Align(st.Center),
										st.Width(st.Fill), st.Cursor(st.CursorPointer),
									)
									row.ContextMenu(func(m *ui.Menu) {
										m.Item(s.w.tr("search.openMatch")).OnClick(func() { s.jump(it) })
									})
									row.Children(func() {
										snippet := searchLineSnippet(it.Match)
										ui.Spans(highlightLineSpans(snippet.Text, snippet.Start, snippet.End, st.Attr{})).Style(
											st.Grow(1), st.MinWidth(0), st.SingleLine(true), st.FontSize(12),
										)
										rel := it.RelPath
										if rel == "" {
											rel = filepath.Base(it.Path)
										}
										// 不显式设置文字颜色，让路径和行号跟随列表行的
										// 选中/聚焦配色，避免在深色选中背景上变黑。
										ui.Text(rel).Style(
											st.FontSize(12), st.NoShrink(true), st.SingleLine(true), st.MaxWidth(220),
										)
										ui.Text(strconv.Itoa(it.Match.Line)).Style(
											st.FontSize(11), st.NoShrink(true),
										)
									})
								}).Select(s.active).RowLabel(func(it wsSearchItem) string {
									return it.RelPath + ":" + strconv.Itoa(it.Match.Line) + ":" + it.Match.Match
								}).Label(s.w.tr("search.workspaceTitle")).Style(st.Grow(1), st.Width(st.Fill))
								list.OnActivate(s.jump)
							})
							// 下方当前命中位置的文件预览。
							ui.Dynamic(func() {
								act := activeItem.Get()
								if !act.OK {
									return
								}
								s.matchPreview(act.Item)
							})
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
				ui.Show(func() bool { return s.query.Get() != "" && len(items.Get()) > 0 }, func() {
					ui.Text(func() string {
						return s.w.tf("search.matchCount", map[string]string{"count": strconv.Itoa(len(items.Get()))})
					}).Style(mutedText)
				})
				ui.Spacer()
				ui.Button(s.w.tr("launch.close")).OnClick(func() { s.open.Set(false) })
			})
		})
	})
}

type wsActiveItem struct {
	Item wsSearchItem
	OK   bool
}

type searchSnippet struct {
	Text       string
	Start, End int
}

// searchLineSnippet 去掉行首尾空白，并把命中的 rune 范围换算到裁剪后的文本。
func searchLineSnippet(m model.SearchMatch) searchSnippet {
	text := strings.TrimRight(m.LineText, "\r")
	runes := []rune(text)
	start, end := matchRuneRange(runes, m)
	lead := 0
	for lead < len(runes) && unicode.IsSpace(runes[lead]) {
		lead++
	}
	trail := len(runes)
	for trail > lead && unicode.IsSpace(runes[trail-1]) {
		trail--
	}
	if lead == trail {
		return searchSnippet{Text: strings.TrimSpace(text), Start: 0, End: 0}
	}
	start = clampInt(start-lead, 0, trail-lead)
	end = clampInt(end-lead, start, trail-lead)
	return searchSnippet{Text: string(runes[lead:trail]), Start: start, End: end}
}

func matchRuneRange(runes []rune, m model.SearchMatch) (int, int) {
	start := m.Column - 1
	if start < 0 {
		start = 0
	}
	if start > len(runes) {
		start = len(runes)
	}
	end := start + utf8.RuneCountInString(m.Match)
	if m.EndLine == m.Line && m.EndColumn > 0 {
		end = m.EndColumn - 1
	}
	if end < start {
		end = start
	}
	if end > len(runes) {
		end = len(runes)
	}
	return start, end
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// highlightLineSpans 把 [start,end) rune 范围套上命中高亮。
func highlightLineSpans(text string, start, end int, base st.Attr) []ui.Span {
	runes := []rune(text)
	start = clampInt(start, 0, len(runes))
	end = clampInt(end, start, len(runes))
	mark := st.Of(base, st.Background(st.Palette.Selection))
	out := make([]ui.Span, 0, 3)
	if start > 0 {
		out = append(out, ui.Span{Text: string(runes[:start]), Style: base})
	}
	if end > start {
		out = append(out, ui.Span{Text: string(runes[start:end]), Style: mark})
	}
	if end < len(runes) {
		out = append(out, ui.Span{Text: string(runes[end:]), Style: base})
	}
	if len(out) == 0 {
		out = append(out, ui.Span{Text: text, Style: base})
	}
	return out
}

func (s *WorkspaceSearchState) matchPreview(it wsSearchItem) {
	m := it.Match
	base := filepath.Base(it.Path)
	dir := filepath.Dir(it.RelPath)
	ui.Column().Style(fillCol, st.MinHeight(0)).Children(func() {
		// 预览文件标题。
		ui.Row().Style(
			st.Padding(8, 14), st.Gap(8), st.Align(st.Center), st.Width(st.Fill),
			st.NoShrink(true), st.Background(st.Palette.Surface),
		).Children(func() {
			ui.Text(base).Style(st.FontSize(12), st.FontWeight(st.Medium), st.SingleLine(true))
			if dir != "." && dir != "" && dir != "/" {
				ui.Text(filepath.ToSlash(dir)).Style(st.FontSize(11), st.TextColor(st.Palette.TextMuted), st.SingleLine(true))
			}
			ui.Spacer()
			ui.Text(it.RelPath).Style(st.FontSize(11), st.TextColor(st.Palette.TextMuted), st.SingleLine(true), st.MaxWidth(300))
		})
		ui.ScrollView().Style(st.Grow(1), st.Width(st.Fill), st.MinHeight(0)).Children(func() {
			ui.Column().Style(st.Width(st.Fill), st.Padding(8, 0)).Children(func() {
				lineBase := st.Of(st.FontSize(12), st.Font("monospace"))
				startLine := m.Line - len(m.Before)
				if startLine < 1 {
					startLine = 1
				}
				for i, line := range m.Before {
					s.previewLine(startLine+i, line, 0, 0, false, lineBase)
				}
				runes := []rune(strings.TrimRight(m.LineText, "\r"))
				start, end := matchRuneRange(runes, m)
				s.previewLine(m.Line, string(runes), start, end, true, lineBase)
				for i, line := range m.After {
					s.previewLine(m.Line+1+i, line, 0, 0, false, lineBase)
				}
			})
		})
	})
}

func (s *WorkspaceSearchState) previewLine(lineNo int, text string, start, end int, matched bool, base st.Attr) {
	rowStyle := st.Of(st.Width(st.Fill), st.Direction(st.Horizontal), st.Align(st.Start), st.Gap(12), st.Padding(1, 14))
	if matched {
		rowStyle = st.Of(rowStyle, st.Background(st.Palette.SurfaceHover))
	}
	ui.Row().Style(rowStyle).Children(func() {
		ui.Text(strconv.Itoa(lineNo)).Style(
			st.Width(34), st.NoShrink(true), st.TextAlign(st.End), st.FontSize(11),
			st.TextColor(st.Palette.TextMuted), st.Font("monospace"),
		)
		spans := []ui.Span{{Text: text, Style: base}}
		if matched && len(text) > 0 {
			spans = highlightLineSpans(text, start, end, base)
		}
		ui.Spans(spans).Style(st.Grow(1), st.MinWidth(0), st.SingleLine(true), st.FontSize(12), st.Font("monospace"))
	})
}

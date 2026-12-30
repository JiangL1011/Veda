package ui

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"veda/internal/model"
)

// FindState 是单个文档的当前文件查找状态。
type FindState struct {
	d *DocState

	open          *ui.Signal[bool]
	query         *ui.Signal[string]
	current       *ui.Signal[int]
	count         *ui.Signal[int]
	err           *ui.Signal[string]
	caseSensitive *ui.Signal[bool]
	wholeWord     *ui.Signal[bool]
	useRegex      *ui.Signal[bool]

	matches []model.SearchMatch
	content string
	timer   *time.Timer

	input *ui.TextInputElement
}

func newFindState(d *DocState) *FindState {
	return &FindState{
		d:             d,
		open:          ui.NewSignal(false),
		query:         ui.NewSignal(""),
		current:       ui.NewSignal(0),
		count:         ui.NewSignal(0),
		err:           ui.NewSignal(""),
		caseSensitive: ui.NewSignal(false),
		wholeWord:     ui.NewSignal(false),
		useRegex:      ui.NewSignal(false),
	}
}

func (f *FindState) start() {
	if f.open.Peek() {
		f.focusInput()
		return
	}
	f.open.Set(true)
	if q := f.query.Peek(); q != "" {
		f.compute()
	}
}

// focusInput 把焦点移回搜索框并选中已有查询词，便于直接输入新内容。
func (f *FindState) focusInput() {
	if f.input == nil {
		return
	}
	f.input.Focus()
	f.input.SetTextSelection(0, utf8.RuneCountInString(f.query.Peek()))
}

func (f *FindState) options() model.SearchOptions {
	return model.SearchOptions{
		CaseSensitive: f.caseSensitive.Peek(),
		WholeWord:     f.wholeWord.Peek(),
		UseRegex:      f.useRegex.Peek(),
		MaxMatches:    2000,
		MaxPerFile:    2000,
		ContextLines:  0,
	}
}

func (f *FindState) schedule() {
	if f.timer != nil {
		f.timer.Stop()
	}
	f.timer = time.AfterFunc(120*time.Millisecond, func() {
		f.d.runOnMain(func() { f.compute() })
	})
}

func (f *FindState) compute() {
	query := f.query.Peek()
	if strings.TrimSpace(query) == "" {
		f.matches = nil
		f.count.Set(0)
		f.current.Set(0)
		f.err.Set("")
		f.d.clearHighlight()
		return
	}
	if f.d.doc == nil {
		return
	}
	content := f.d.doc.Text().String()
	opts := f.options()
	res, err := f.d.app.SearchContent(content, query, opts)
	if err != nil {
		f.matches = nil
		f.content = content
		f.count.Set(0)
		f.current.Set(0)
		f.err.Set(f.d.w.tr("search.invalidRegex"))
		f.d.clearHighlight()
		return
	}
	f.err.Set("")
	f.matches = nil
	if len(res.Files) > 0 {
		f.matches = res.Files[0].Matches
	}
	f.content = content
	f.count.Set(len(f.matches))
	f.current.Set(0)
	if len(f.matches) > 0 {
		f.reveal(0)
	} else {
		f.d.clearHighlight()
	}
}

func (f *FindState) reveal(i int) {
	if i < 0 || i >= len(f.matches) || f.d.doc == nil {
		return
	}
	match := f.matches[i]
	content := f.content
	if content == "" {
		content = f.d.doc.Text().String()
	}
	if match.StartByte < 0 || match.EndByte > len(content) || match.StartByte > match.EndByte {
		return
	}
	startRune := utf8.RuneCountInString(content[:match.StartByte])
	endRune := utf8.RuneCountInString(content[:match.EndByte])
	para := strings.Count(content[:match.StartByte], "\n")
	doc := f.d.doc
	doc.SetSelection(startRune, endRune)
	doc.ScrollToParagraph(para, s.Center)
	// 计算段落内局部 rune 偏移用于 Spans 高亮。
	// ParagraphRange 接收的是全局 rune 偏移，而不是段落序号。
	pa, _ := doc.Text().ParagraphRange(startRune)
	localStart := startRune - pa
	localEnd := endRune - pa
	if localStart < 0 {
		localStart = 0
	}
	if localEnd < localStart {
		localEnd = localStart
	}
	f.d.highlightPara.Set(para)
	f.d.highlightStart.Set(localStart)
	f.d.highlightEnd.Set(localEnd)
	f.d.spansVersion.Update(func(v int) int { return v + 1 })
}

func (f *FindState) view() {
	ui.Watch(f.query.Get, func(q, prev string) {
		if f.open.Peek() {
			f.schedule()
		}
	})
	ui.Watch(f.open.Get, func(open, prev bool) {
		if prev && !open {
			f.matches = nil
			f.count.Set(0)
			f.err.Set("")
			f.d.clearHighlight()
		}
	})
	ui.Watch(f.current.Get, func(i, prev int) {
		if f.open.Peek() && len(f.matches) > 0 {
			f.reveal(i)
		}
	})
	f.findBar()
	ui.Show(func() bool { return f.open.Get() }, func() {
		ui.Row().Style(
			sFillRowTight(), s.Padding(2, 10), s.Gap(6), s.Align(s.Center), s.Background(s.Palette.Surface),
		).Children(func() {
			searchModeButton(f.d.w, "Aa", f.caseSensitive, "search.matchCase", f.schedule)
			searchModeButton(f.d.w, "ab", f.wholeWord, "search.wholeWord", f.schedule)
			searchModeButton(f.d.w, ".*", f.useRegex, "search.regex", f.schedule)
			ui.Text(func() string { return f.err.Get() }).Style(sFontSizeDanger())
		})
	})
}

// findBar 自绘查找栏：复用 MyGo 的查找交互，但把关闭按钮的文案交给应用文案控制。
func (f *FindState) findBar() {
	w := f.d.w
	ui.Show(f.open, func() {
		step := func(d int) {
			if n := f.count.Peek(); n > 0 {
				f.current.Set((f.current.Peek() + d + n) % n)
			}
		}
		bar := ui.Row().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Padding(2, 10), s.Gap(6),
			s.Align(s.Center), s.Background(s.Palette.Surface),
		).Role(ui.RoleToolbar).Label(w.tr("find.title"))
		bar.Children(func() {
			in := ui.SearchField(f.query)
			f.input = in
			in.Label(w.tr("find.placeholder"))
			in.Placeholder(w.tr("find.placeholder"))
			// Escape 先于 SearchField 自带的清空处理，直接关闭整个查找栏。
			in.OnKey(func(k ui.KeyEvent) bool {
				if k.Key == ui.KeyEscape && k.Mods == 0 {
					f.open.Set(false)
					return true
				}
				return false
			})
			in.OnTextKey(func(k ui.TextKey) bool {
				if k.Key != ui.KeyEnter || (k.Mods != 0 && k.Mods != ui.Shift) {
					return false
				}
				if k.Mods == ui.Shift {
					step(-1)
				} else {
					step(1)
				}
				return true
			})
			f.focusInput()
			in.Style(s.Grow(1), s.MinWidth(100), s.MaxWidth(360))
			ui.Text(func() string {
				if f.query.Get() == "" {
					return ""
				}
				n := f.count.Get()
				if n == 0 {
					return w.tr("find.noMatches")
				}
				return w.tf("find.matches", map[string]string{
					"current": strconv.Itoa(f.current.Get() + 1),
					"total":   strconv.Itoa(n),
				})
			}).Style(s.MinWidth(72), s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.NoWrap(true)).Role(ui.RoleStatus)
			for _, item := range []struct {
				glyph string
				key   string
				delta int
			}{
				{"↑", "find.previous", -1},
				{"↓", "find.next", 1},
			} {
				label := w.tr(item.key)
				ui.Button(item.glyph).Label(label).Tooltip(label).Style(toolBtn, s.MinWidth(32), s.Justify(s.Center)).
					Disabled(func() bool { return f.count.Get() == 0 }).
					OnClick(func() { step(item.delta) })
			}
			ui.Button(w.tr("find.close")).OnClick(func() { f.open.Set(false) })
			ui.Shortcut(ui.Cmd, ui.KeyG, func() { step(1) })
			ui.Shortcut(ui.Shift|ui.Cmd, ui.KeyG, func() { step(-1) })
			ui.Shortcut(0, ui.KeyF3, func() { step(1) })
			ui.Shortcut(ui.Shift, ui.KeyF3, func() { step(-1) })
		})
		bar.OnKey(func(k ui.KeyEvent) bool {
			if k.Key == ui.KeyEscape && k.Mods == 0 {
				f.open.Set(false)
				return true
			}
			return false
		})
		ui.Box().Style(dividerH)
	})
}

// applySpanHighlight 在段落 spans 中把 [start,end) rune 范围套上高亮样式。
func applySpanHighlight(spans []ui.Span, start, end int, hl s.Attr) []ui.Span {
	if start >= end {
		return spans
	}
	out := make([]ui.Span, 0, len(spans)+2)
	pos := 0
	for _, sp := range spans {
		n := utf8.RuneCountInString(sp.Text)
		spStart, spEnd := pos, pos+n
		pos = spEnd
		a := max(start, spStart)
		b := min(end, spEnd)
		if a >= b {
			out = append(out, sp)
			continue
		}
		runes := []rune(sp.Text)
		if a > spStart {
			part := sp
			part.Text = string(runes[:a-spStart])
			out = append(out, part)
		}
		mid := sp
		mid.Text = string(runes[a-spStart : b-spStart])
		mid.Style = s.Of(mid.Style, hl)
		out = append(out, mid)
		if b < spEnd {
			part := sp
			part.Text = string(runes[b-spStart:])
			out = append(out, part)
		}
	}
	return out
}

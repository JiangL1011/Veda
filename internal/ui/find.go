package ui

import (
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

	matches     []model.SearchMatch
	content     string
	timer       *time.Timer
	highlightOn bool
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
		return
	}
	f.open.Set(true)
	if q := f.query.Peek(); q != "" {
		f.compute()
	}
}

func (f *FindState) close() {
	f.open.Set(false)
	f.matches = nil
	f.count.Set(0)
	f.err.Set("")
	f.d.clearHighlight()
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
	pa, _ := doc.Text().ParagraphRange(para)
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
	f.highlightOn = true
}

func (f *FindState) step(delta int) {
	count := f.count.Peek()
	if count <= 0 {
		return
	}
	next := (f.current.Peek() + delta) % count
	if next < 0 {
		next += count
	}
	f.current.Set(next)
	f.reveal(next)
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
	ui.FindBar(f.open, f.query, func() int { return f.count.Get() }, f.current)
	ui.Show(func() bool { return f.open.Get() }, func() {
		ui.Row().Style(
			sFillRowTight(), s.Padding(2, 10), s.Gap(6), s.Align(s.Center), s.Background(s.Palette.Surface),
		).Children(func() {
			f.modeToggle("Aa", f.caseSensitive, "search.matchCase")
			f.modeToggle("ab", f.wholeWord, "search.wholeWord")
			f.modeToggle(".*", f.useRegex, "search.regex")
			ui.Text(func() string { return f.err.Get() }).Style(sFontSizeDanger())
		})
	})
}

func (f *FindState) modeToggle(label string, sig *ui.Signal[bool], tipKey string) {
	ui.Button(label).Tooltip(f.d.w.tr(tipKey)).Style(toolBtn, sDynamicChecked(sig)).OnClick(func() {
		sig.Set(!sig.Peek())
		f.schedule()
	})
}

// applySpanHighlight 在段落 spans 中把 [start,end) rune 范围标上背景色。
func applySpanHighlight(spans []ui.Span, start, end int, bg s.Color) []ui.Span {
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
		mid.Style = s.Of(mid.Style, s.Background(bg))
		out = append(out, mid)
		if b < spEnd {
			part := sp
			part.Text = string(runes[b-spStart:])
			out = append(out, part)
		}
	}
	return out
}

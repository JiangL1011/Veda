package ui

import (
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/syntax"
)

var codeTokenColors = map[syntax.TokenKind]s.Color{
	syntax.TokenKeyword:   s.LightDark(s.Hex("#7a5c9e"), s.Hex("#a496bc")),
	syntax.TokenType:      s.LightDark(s.Hex("#3f7a72"), s.Hex("#83b0a8")),
	syntax.TokenFunction:  s.LightDark(s.Hex("#4a6fa5"), s.Hex("#86a4c7")),
	syntax.TokenVariable:  s.LightDark(s.Hex("#a35a64"), s.Hex("#bd979c")),
	syntax.TokenConstant:  s.LightDark(s.Hex("#9a6b3e"), s.Hex("#bfa582")),
	syntax.TokenNumber:    s.LightDark(s.Hex("#9a6b3e"), s.Hex("#bfa582")),
	syntax.TokenString:    s.LightDark(s.Hex("#4f7d5a"), s.Hex("#8fb396")),
	syntax.TokenEscape:    s.LightDark(s.Hex("#3f7f7a"), s.Hex("#85b0a7")),
	syntax.TokenRegexp:    s.LightDark(s.Hex("#3f7f7a"), s.Hex("#85b0a7")),
	syntax.TokenComment:   s.LightDark(s.Hex("#7d7770"), s.Hex("#8e8880")),
	syntax.TokenOperator:  s.LightDark(s.Hex("#a35a64"), s.Hex("#bd979c")),
	syntax.TokenTag:       s.LightDark(s.Hex("#a6564f"), s.Hex("#bc918b")),
	syntax.TokenAttribute: s.LightDark(s.Hex("#8a6b3a"), s.Hex("#bda57b")),
	syntax.TokenMeta:      s.LightDark(s.Hex("#6f5b95"), s.Hex("#a798bf")),
	syntax.TokenHeading:   s.LightDark(s.Hex("#45689a"), s.Hex("#8eabd0")),
}

type codeSeg struct {
	start, end int // rune offsets
	color      s.Color
}

func highlightCodeSpans(codeInfo string, spans []ui.Span) []ui.Span {
	fields := strings.Fields(codeInfo)
	if len(fields) == 0 {
		return spans
	}
	name := strings.TrimSpace(fields[0])
	lang := syntax.LanguageNamed(name)
	if lang == nil || lang.Tokenizer == nil {
		return spans
	}
	var sb strings.Builder
	for _, sp := range spans {
		sb.WriteString(sp.Text)
	}
	text := sb.String()
	if text == "" {
		return spans
	}
	tokens, _ := lang.Tokenizer.Tokenize(text, 0, nil)
	if len(tokens) == 0 {
		return spans
	}
	var segs []codeSeg
	startByte := 0
	for _, tok := range tokens {
		end := tok.End
		if end > len(text) {
			end = len(text)
		}
		if end < startByte {
			end = startByte
		}
		for end < len(text) && !utf8.RuneStart(text[end]) {
			end++
		}
		if end > len(text) {
			end = len(text)
		}
		startRune := utf8.RuneCountInString(text[:startByte])
		endRune := utf8.RuneCountInString(text[:end])
		if endRune > startRune {
			if c, ok := codeTokenColors[tok.Kind]; ok {
				segs = append(segs, codeSeg{start: startRune, end: endRune, color: c})
			}
		}
		startByte = end
	}
	if len(segs) == 0 {
		return spans
	}
	// 按 token 颜色切分 span。
	var bounds []int
	for _, seg := range segs {
		bounds = append(bounds, seg.start, seg.end)
	}
	split := splitSpansAtRunes(spans, bounds)
	out := make([]ui.Span, 0, len(split))
	pos := 0
	for _, sp := range split {
		n := utf8.RuneCountInString(sp.Text)
		var color s.Color
		for _, seg := range segs {
			if pos >= seg.start && pos < seg.end {
				color = seg.color
				break
			}
		}
		if color.IsSet() {
			sp.Style = s.Of(sp.Style, s.TextColor(color))
		}
		out = append(out, sp)
		pos += n
	}
	return out
}

func splitSpansAtRunes(spans []ui.Span, bounds []int) []ui.Span {
	sorted := make([]int, 0, len(bounds))
	for _, b := range bounds {
		if b < 0 {
			b = 0
		}
		dup := false
		for _, x := range sorted {
			if x == b {
				dup = true
				break
			}
		}
		if !dup {
			sorted = append(sorted, b)
		}
	}
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[j] < sorted[i] {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}
	var out []ui.Span
	pos := 0
	for _, sp := range spans {
		runes := []rune(sp.Text)
		n := len(runes)
		cur := 0
		for cur < n {
			next := n
			for _, b := range sorted {
				if b > pos+cur && b < pos+next {
					next = b - pos
				}
			}
			if next <= cur {
				next = cur + 1
			}
			part := sp
			part.Text = string(runes[cur:next])
			out = append(out, part)
			cur = next
		}
		pos += n
	}
	return out
}

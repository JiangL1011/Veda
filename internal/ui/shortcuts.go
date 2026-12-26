package ui

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
)

// normalizeShortcutInput 把设置里的快捷键写法（如 "Mod+F"）转换为 MyGo 可解析的形式。
func normalizeShortcutInput(raw string) string {
	parts := strings.Split(strings.TrimSpace(raw), "+")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		switch strings.ToLower(p) {
		case "mod", "cmdorctrl", "cmdorcontrol", "commandorcontrol":
			out = append(out, "CmdOrCtrl")
		case "cmd", "command", "meta", "super", "win", "windows":
			out = append(out, "Super")
		case "ctrl", "control":
			out = append(out, "Ctrl")
		case "alt", "option", "opt":
			out = append(out, "Alt")
		case "shift":
			out = append(out, "Shift")
		default:
			switch strings.ToLower(p) {
			case "esc":
				out = append(out, "Escape")
			case "return":
				out = append(out, "Enter")
			case "del":
				out = append(out, "Delete")
			case "up":
				out = append(out, "Up")
			case "down":
				out = append(out, "Down")
			case "left":
				out = append(out, "Left")
			case "right":
				out = append(out, "Right")
			default:
				if len([]rune(p)) == 1 {
					out = append(out, strings.ToUpper(p))
				} else if len(p) > 1 && (p[0] == 'f' || p[0] == 'F') {
					out = append(out, strings.ToUpper(p))
				} else {
					out = append(out, p)
				}
			}
		}
	}
	return strings.Join(out, "+")
}

// parseShortcut 解析设置中的快捷键，返回 MyGo 的 KeyShortcut。
func parseShortcut(raw string) ui.KeyShortcut {
	if strings.TrimSpace(raw) == "" {
		return ui.KeyShortcut{}
	}
	ks, err := ui.ParseKeyShortcut(normalizeShortcutInput(raw))
	if err != nil {
		return ui.KeyShortcut{}
	}
	return ks
}

// shortcutMatches 判断键盘事件是否匹配设置中的快捷键。
func shortcutMatches(raw string, ev ui.KeyEvent) bool {
	ks := parseShortcut(raw)
	if ks.IsZero() {
		return false
	}
	return ks.Key == ev.Key && ks.Mods == ev.Mods
}

// formatShortcutForDisplay 返回用于设置页展示的快捷键文本。
func formatShortcutForDisplay(raw string) string {
	ks := parseShortcut(raw)
	if ks.IsZero() {
		return ""
	}
	return ks.String()
}

// shortcutFromKeyShortcut 把录制得到的结果写回设置字符串。空快捷键写空串。
func shortcutFromKeyShortcut(ks ui.KeyShortcut) string {
	if ks.IsZero() {
		return ""
	}
	return ks.Accelerator()
}

// keyNameFromPreview 把预览桥接的按键事件转换为 ui.Key 与修饰键。
func keyFromPreview(name, code string) (ui.Key, bool) {
	name = strings.TrimSpace(name)
	code = strings.TrimSpace(code)
	// 字母键优先看 code，避免布局差异。
	if len(code) == 4 && strings.EqualFold(code[:3], "Key") {
		c := unicode.ToUpper(rune(code[3]))
		if c >= 'A' && c <= 'Z' {
			if k, ok := letterKeys[c]; ok {
				return k, true
			}
		}
	}
	if len(code) == 6 && strings.EqualFold(code[:5], "Digit") {
		d := code[5]
		if d >= '0' && d <= '9' {
			if k, ok := digitKeys[d]; ok {
				return k, true
			}
		}
	}
	lower := strings.ToLower(name)
	if lower == "escape" || lower == "esc" {
		return ui.KeyEscape, true
	}
	if lower == "enter" || lower == "return" {
		return ui.KeyEnter, true
	}
	if lower == " " || lower == "space" || lower == "spacebar" {
		return ui.KeySpace, true
	}
	if lower == "backspace" {
		return ui.KeyBackspace, true
	}
	if lower == "delete" || lower == "del" {
		return ui.KeyDelete, true
	}
	if lower == "tab" {
		return ui.KeyTab, true
	}
	if lower == "arrowup" || lower == "up" {
		return ui.KeyUp, true
	}
	if lower == "arrowdown" || lower == "down" {
		return ui.KeyDown, true
	}
	if lower == "arrowleft" || lower == "left" {
		return ui.KeyLeft, true
	}
	if lower == "arrowright" || lower == "right" {
		return ui.KeyRight, true
	}
	if strings.HasPrefix(lower, "f") && len(lower) <= 3 {
		if n := lower[1:]; len(n) > 0 && n[0] >= '1' && n[0] <= '9' {
			if len(n) == 1 {
				return fKeys[int(n[0]-'0')], true
			}
			if len(n) == 2 && n[0] == '1' && n[1] >= '0' && n[1] <= '2' {
				v := int(n[0]-'0')*10 + int(n[1]-'0')
				return fKeys[v], true
			}
		}
	}
	if len(name) == 1 {
		r := unicode.ToUpper(rune(name[0]))
		if k, ok := letterKeys[r]; ok {
			return k, true
		}
		if r >= '0' && r <= '9' {
			if k, ok := digitKeys[byte(r)]; ok {
				return k, true
			}
		}
		switch r {
		case ',':
			return ui.KeyComma, true
		case '.':
			return ui.KeyPeriod, true
		case '/':
			return ui.KeySlash, true
		case '-':
			return ui.KeyMinus, true
		case '=':
			return ui.KeyEqual, true
		case '[':
			return ui.KeyBracketLeft, true
		case ']':
			return ui.KeyBracketRight, true
		}
	}
	return ui.KeyUnknown, false
}

var letterKeys = map[rune]ui.Key{
	'A': ui.KeyA, 'B': ui.KeyB, 'C': ui.KeyC, 'D': ui.KeyD, 'E': ui.KeyE, 'F': ui.KeyF,
	'G': ui.KeyG, 'H': ui.KeyH, 'I': ui.KeyI, 'J': ui.KeyJ, 'K': ui.KeyK, 'L': ui.KeyL,
	'M': ui.KeyM, 'N': ui.KeyN, 'O': ui.KeyO, 'P': ui.KeyP, 'Q': ui.KeyQ, 'R': ui.KeyR,
	'S': ui.KeyS, 'T': ui.KeyT, 'U': ui.KeyU, 'V': ui.KeyV, 'W': ui.KeyW, 'X': ui.KeyX,
	'Y': ui.KeyY, 'Z': ui.KeyZ,
}

var digitKeys = map[byte]ui.Key{
	'0': ui.Key0, '1': ui.Key1, '2': ui.Key2, '3': ui.Key3, '4': ui.Key4,
	'5': ui.Key5, '6': ui.Key6, '7': ui.Key7, '8': ui.Key8, '9': ui.Key9,
}

var fKeys = map[int]ui.Key{
	1: ui.KeyF1, 2: ui.KeyF2, 3: ui.KeyF3, 4: ui.KeyF4, 5: ui.KeyF5, 6: ui.KeyF6,
	7: ui.KeyF7, 8: ui.KeyF8, 9: ui.KeyF9, 10: ui.KeyF10, 11: ui.KeyF11, 12: ui.KeyF12,
}

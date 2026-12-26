package store

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"veda/internal/jsonutil"
	"veda/internal/model"
)

const (
	docTabsSingle     = "single"
	docTabsMulti      = "multi"
	defaultMaxDocTabs = 10
	minMaxDocTabs     = 1
	maxMaxDocTabs     = 100
	htmlViewSource    = "source"
	htmlViewPreview   = "preview"
)

const (
	defaultSearchCurrentFile = "Mod+F"
	defaultSearchWorkspace   = "Mod+Shift+F"
)

const defaultEditorWidth = "750px"

// defaultCloseTab 在 macOS 上是 Cmd+W，其余平台上 Ctrl+W 会被系统和 WebView 抢走，
// 所以改用 Alt+W。
func defaultCloseTab() string {
	if runtime.GOOS == "darwin" {
		return "Mod+W"
	}
	return "Alt+W"
}

// SettingsStore 读写全局设置文件 ~/.veda/settings.json。
type SettingsStore struct {
	mu sync.Mutex
}

// DefaultSettings 返回默认全局设置。
func DefaultSettings() model.AppSettings {
	return model.AppSettings{
		General: model.GeneralSettings{
			Theme:            "system",
			Language:         "zh-CN",
			AutoReadonly:     true,
			MaxDocTabs:       defaultMaxDocTabs,
			DocTabsLayout:    docTabsSingle,
			AutoCheckUpdates: true,
			DragDropMode:     model.DragDropAsk,
		},
		Shortcuts: model.ShortcutSettings{
			SearchCurrentFile: defaultSearchCurrentFile,
			SearchWorkspace:   defaultSearchWorkspace,
			CloseTab:          defaultCloseTab(),
		},
		Html: model.HtmlSettings{DefaultView: htmlViewPreview},
		Markdown: model.MarkdownSettings{
			EditorWidth:      defaultEditorWidth,
			ShowHeadingPanel: true,
		},
	}
}

func normalizeGeneral(s *model.GeneralSettings) {
	switch s.Theme {
	case "light", "dark", "system":
	default:
		s.Theme = "system"
	}
	switch s.Language {
	case "zh-CN", "en":
	default:
		s.Language = "zh-CN"
	}
	if s.MaxDocTabs < minMaxDocTabs {
		s.MaxDocTabs = minMaxDocTabs
	} else if s.MaxDocTabs > maxMaxDocTabs {
		s.MaxDocTabs = maxMaxDocTabs
	}
	switch s.DocTabsLayout {
	case docTabsSingle, docTabsMulti:
	default:
		s.DocTabsLayout = docTabsSingle
	}
	switch s.DragDropMode {
	case model.DragDropAsk, model.DragDropCopy, model.DragDropMove:
	default:
		s.DragDropMode = model.DragDropAsk
	}
}

func normalizeHtml(s *model.HtmlSettings) {
	switch s.DefaultView {
	case htmlViewSource, htmlViewPreview:
	default:
		s.DefaultView = htmlViewPreview
	}
}

// ParseEditorWidth 解析 "750px" / "60%" 形式的编辑区宽度，返回数值以及是否为百分比。
// 非法值回退默认的 750px。
func ParseEditorWidth(value string) (amount float64, percent bool) {
	trimmed := strings.TrimSpace(value)
	unit := "px"
	if strings.HasSuffix(strings.ToLower(trimmed), "%") {
		percent = true
		unit = "%"
		trimmed = strings.TrimSpace(trimmed[:len(trimmed)-1])
	} else if strings.HasSuffix(strings.ToLower(trimmed), "px") {
		trimmed = strings.TrimSpace(trimmed[:len(trimmed)-2])
	}
	n, err := strconv.ParseFloat(trimmed, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 750, false
	}
	if unit == "%" {
		n = math.Min(100, math.Max(10, n))
	} else {
		n = math.Min(10000, math.Max(200, n))
	}
	return n, percent
}

// NormalizeEditorWidth 把编辑区宽度归一化为合法的 px 或百分比字符串。
func NormalizeEditorWidth(value string) string {
	n, percent := ParseEditorWidth(value)
	s := strconv.FormatFloat(math.Round(n), 'f', -1, 64)
	if percent {
		return s + "%"
	}
	return s + "px"
}

// EditorWidthPixels 把编辑区宽度解析为可用于布局的 style.Length 数值由调用方转换。
// 返回百分比时为 0 到 1 的比例，否则为像素值。
func EditorWidthSize(value string) (size float64, percent bool) { return ParseEditorWidth(value) }

func normalizeSettings(s *model.AppSettings) {
	normalizeGeneral(&s.General)
	normalizeHtml(&s.Html)
	s.Markdown.EditorWidth = NormalizeEditorWidth(s.Markdown.EditorWidth)
	s.Shortcuts.SearchCurrentFile = strings.TrimSpace(s.Shortcuts.SearchCurrentFile)
	s.Shortcuts.SearchWorkspace = strings.TrimSpace(s.Shortcuts.SearchWorkspace)
	s.Shortcuts.CloseTab = strings.TrimSpace(s.Shortcuts.CloseTab)
}

func asStringMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func mapString(m map[string]any, key string) (string, bool) {
	if m == nil {
		return "", false
	}
	v, ok := m[key]
	if !ok || v == nil {
		return "", false
	}
	s, ok := v.(string)
	return s, ok && s != ""
}

func mapBool(m map[string]any, key string) (bool, bool) {
	if m == nil {
		return false, false
	}
	v, ok := m[key]
	if !ok || v == nil {
		return false, false
	}
	b, ok := v.(bool)
	return b, ok
}

func mapInt(m map[string]any, key string) (int, bool) {
	if m == nil {
		return 0, false
	}
	v, ok := m[key]
	if !ok || v == nil {
		return 0, false
	}
	n, ok := v.(float64)
	return int(n), ok && n == float64(int(n))
}

func applyShortcut(dst *string, shortcuts map[string]any, key string) {
	v, ok := shortcuts[key]
	if !ok {
		return
	}
	if s, isStr := v.(string); isStr {
		*dst = strings.TrimSpace(s)
	}
}

func applySettingsMap(base *model.AppSettings, raw map[string]any) {
	if raw == nil {
		return
	}
	if general := asStringMap(raw["general"]); general != nil {
		if v, ok := mapString(general, "theme"); ok {
			base.General.Theme = v
		}
		if v, ok := mapString(general, "language"); ok {
			base.General.Language = v
		}
		if v, ok := mapBool(general, "autoReadonly"); ok {
			base.General.AutoReadonly = v
		}
		if v, ok := mapInt(general, "maxDocTabs"); ok {
			base.General.MaxDocTabs = v
		}
		if v, ok := mapString(general, "docTabsLayout"); ok {
			base.General.DocTabsLayout = v
		}
		if v, ok := mapBool(general, "autoCheckUpdates"); ok {
			base.General.AutoCheckUpdates = v
		}
		if v, ok := mapString(general, "dragDropMode"); ok {
			base.General.DragDropMode = v
		}
	}
	if markdown := asStringMap(raw["markdown"]); markdown != nil {
		if v, ok := mapString(markdown, "editorWidth"); ok {
			base.Markdown.EditorWidth = v
		}
		if v, ok := mapBool(markdown, "showHeadingPanel"); ok {
			base.Markdown.ShowHeadingPanel = v
		}
	}
	if shortcuts := asStringMap(raw["shortcuts"]); shortcuts != nil {
		applyShortcut(&base.Shortcuts.SearchCurrentFile, shortcuts, "searchCurrentFile")
		applyShortcut(&base.Shortcuts.SearchWorkspace, shortcuts, "searchWorkspace")
		applyShortcut(&base.Shortcuts.CloseTab, shortcuts, "closeTab")
	}
	if html := asStringMap(raw["html"]); html != nil {
		if v, ok := mapString(html, "defaultView"); ok {
			base.Html.DefaultView = v
		}
	}
	normalizeSettings(base)
}

func parseSettingsJSON(raw []byte) model.AppSettings {
	out := DefaultSettings()
	if len(strings.TrimSpace(string(raw))) == 0 {
		return out
	}
	var overlay map[string]any
	if err := json.Unmarshal(raw, &overlay); err != nil {
		return out
	}
	applySettingsMap(&out, overlay)
	return out
}

func globalSettingsPath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, settingsFileName), nil
}

func writeSettingsFile(path string, settings model.AppSettings) error {
	normalizeSettings(&settings)
	return jsonutil.WriteFile(path, settings)
}

func (s *SettingsStore) ensureLocked() error {
	path, err := globalSettingsPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	return writeSettingsFile(path, DefaultSettings())
}

// Ensure 在首次运行时写出默认设置文件。
func (s *SettingsStore) Ensure() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ensureLocked()
}

// Load 读取全局设置，缺失字段用默认值补齐，旧的已废弃字段被忽略。
func (s *SettingsStore) Load() (model.AppSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureLocked(); err != nil {
		return DefaultSettings(), err
	}
	path, err := globalSettingsPath()
	if err != nil {
		return DefaultSettings(), err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultSettings(), nil
		}
		return DefaultSettings(), err
	}
	return parseSettingsJSON(raw), nil
}

// Save 整体写回全局设置。
func (s *SettingsStore) Save(settings model.AppSettings) (model.AppSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	normalizeSettings(&settings)
	path, err := globalSettingsPath()
	if err != nil {
		return settings, err
	}
	if err := writeSettingsFile(path, settings); err != nil {
		return settings, err
	}
	return settings, nil
}

// ParseSettingsJSON 供测试与迁移读取原始 JSON。
func ParseSettingsJSON(raw []byte) (model.AppSettings, error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return DefaultSettings(), nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return DefaultSettings(), errors.New("设置文件格式无效")
	}
	return parseSettingsJSON(raw), nil
}

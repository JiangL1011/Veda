package store

import (
	"os"
	"path/filepath"
	"testing"
)

func withTempHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

func TestDefaultSettingsAndNormalize(t *testing.T) {
	withTempHome(t)
	s := New().Settings
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.General.Theme != "system" || got.General.Language != "zh-CN" || !got.General.AutoReadonly ||
		got.General.MaxDocTabs != 10 || got.General.DocTabsLayout != "single" ||
		!got.General.AutoCheckUpdates || got.General.DragDropMode != "ask" {
		t.Fatalf("unexpected defaults: %+v", got.General)
	}
	if got.Markdown.EditorWidth != "750px" || !got.Markdown.ShowHeadingPanel {
		t.Fatalf("unexpected markdown defaults: %+v", got.Markdown)
	}
	if got.Html.DefaultView != "preview" {
		t.Fatalf("unexpected html defaults: %+v", got.Html)
	}
	if got.Shortcuts.SearchCurrentFile != "Mod+F" || got.Shortcuts.SearchWorkspace != "Mod+Shift+F" {
		t.Fatalf("unexpected shortcut defaults: %+v", got.Shortcuts)
	}
}

func TestParseOldSettingsIgnoresDeletedFieldsAndKeepsOverrides(t *testing.T) {
	home := withTempHome(t)
	raw := `{
  "general": {
    "theme": "dark",
    "language": "en",
    "startup": "last",
    "resourceDirectory": "media",
    "showResourceDirectory": true,
    "maxDocTabs": 500,
    "dragDropMode": "copy"
  },
  "markdown": {
    "editorWidth": "60%",
    "showHeadingPanel": false,
    "styles": {"paragraph": {"color": {"light": "#000", "dark": "#fff"}}}
  },
  "shortcuts": {"searchCurrentFile": "", "closeTab": "Mod+Shift+W"},
  "html": {"defaultView": "source"}
}`
	path := filepath.Join(home, ".veda", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	s := New().Settings
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.General.Theme != "dark" || got.General.Language != "en" || got.General.DragDropMode != "copy" {
		t.Fatalf("overrides lost: %+v", got.General)
	}
	if got.General.MaxDocTabs != 100 {
		t.Fatalf("maxDocTabs should clamp to 100, got %d", got.General.MaxDocTabs)
	}
	if got.Markdown.EditorWidth != "60%" || got.Markdown.ShowHeadingPanel {
		t.Fatalf("markdown override lost: %+v", got.Markdown)
	}
	if got.Shortcuts.SearchCurrentFile != "" || got.Shortcuts.SearchWorkspace != "Mod+Shift+F" || got.Shortcuts.CloseTab != "Mod+Shift+W" {
		t.Fatalf("shortcuts: %+v", got.Shortcuts)
	}
	if got.Html.DefaultView != "source" {
		t.Fatalf("html: %+v", got.Html)
	}

	// 重新保存后只写出当前字段，不包含已删除的 styles/resourceDirectory。
	if _, err := s.Save(got); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(saved)
	for _, banned := range []string{"styles", "resourceDirectory", "startup"} {
		if contains(text, banned) {
			t.Fatalf("saved settings should not contain %q:\n%s", banned, text)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestEditorWidthNormalization(t *testing.T) {
	cases := map[string]string{
		"":        "750px",
		"abc":     "750px",
		"100px":   "200px",
		"20000px": "10000px",
		"5%":      "10%",
		"150%":    "100%",
		"60%":     "60%",
	}
	for in, want := range cases {
		if got := NormalizeEditorWidth(in); got != want {
			t.Fatalf("NormalizeEditorWidth(%q) = %q, want %q", in, got, want)
		}
	}
}

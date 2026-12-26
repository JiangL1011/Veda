package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceStoreCompatibleWithLegacyMapAndArray(t *testing.T) {
	home := withTempHome(t)
	ws1 := t.TempDir()
	ws2 := t.TempDir()
	missing := filepath.Join(t.TempDir(), "gone")
	path := filepath.Join(home, ".veda", "workspace.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	old := map[string]any{"workspaces": map[string]string{ws1: "uuid-1", ws2: "uuid-2", missing: "uuid-3"}}
	raw, _ := json.Marshal(old)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	s := New().Workspaces
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("should filter missing and keep existing: %v", got)
	}
	seen := map[string]bool{}
	for _, p := range got {
		seen[p] = true
	}
	if !seen[ws1] || !seen[ws2] {
		t.Fatalf("missing expected workspaces: %v", got)
	}

	ws3 := t.TempDir()
	added, err := s.Add(ws3)
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 3 {
		t.Fatalf("after add: %v", added)
	}
	// 新格式应是路径数组。
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatalf("workspace.json should be path array: %v\n%s", err, raw)
	}
	if len(list) != 3 {
		t.Fatalf("saved list: %v", list)
	}
}

func TestVedaDirOnlyContainsSettingsAndWorkspace(t *testing.T) {
	home := withTempHome(t)
	ws := t.TempDir()
	store := New()
	if err := store.Settings.Ensure(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Workspaces.Add(ws); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(home, ".veda"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("~/.veda should only hold settings.json and workspace.json, got %v", names)
	}
}

package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRenameMoveDeleteDoNotWriteExtraVedaFiles(t *testing.T) {
	home := withTempHome(t)
	a := New(func() string { return "0.0.0" })
	workspace := t.TempDir()
	a.Allow(workspace)
	src := filepath.Join(workspace, "a.md")
	writeFile(t, src, "a")
	sub := filepath.Join(workspace, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	renamed, err := a.Rename(src, "b.md")
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Path != filepath.Join(workspace, "b.md") {
		t.Fatalf("renamed: %+v", renamed)
	}
	if !a.IsAllowed(renamed.Path) {
		t.Fatal("allowed set should include renamed path")
	}
	moved, err := a.Move(renamed.Path, sub)
	if err != nil {
		t.Fatal(err)
	}
	if moved.Path != filepath.Join(sub, "b.md") {
		t.Fatalf("moved: %+v", moved)
	}
	if err := a.Delete(moved.Path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(moved.Path); !os.IsNotExist(err) {
		t.Fatalf("deleted file still exists: %v", err)
	}

	entries, err := os.ReadDir(filepath.Join(home, ".veda"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "settings.json" && e.Name() != "workspace.json" {
			t.Fatalf("unexpected file in ~/.veda: %s", e.Name())
		}
	}
}

func TestCannotDeleteWorkspaceRoot(t *testing.T) {
	a := newTestApp(t)
	workspace := t.TempDir()
	a.Allow(workspace)
	if err := a.Delete(workspace); err == nil {
		t.Fatal("workspace root deletion must be rejected")
	}
}

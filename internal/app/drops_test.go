package app

import (
	"os"
	"path/filepath"
	"testing"

	"veda/internal/model"
)

func TestResolveDropDir(t *testing.T) {
	a := &App{}
	root := t.TempDir()
	sub := filepath.Join(root, "notes")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if got := a.ResolveDropDir(root, ""); got != root {
		t.Fatalf("empty hint: %s", got)
	}
	if got := a.ResolveDropDir(root, sub); got != sub {
		t.Fatalf("inside hint: %s", got)
	}
	if got := a.ResolveDropDir(root, outside); got != root {
		t.Fatalf("outside hint: %s", got)
	}
	if got := a.ResolveDropDir(root, filepath.Join(root, "missing")); got != root {
		t.Fatalf("missing hint: %s", got)
	}
}

func TestDragDropModeComesFromGlobalSettings(t *testing.T) {
	a := newTestApp(t)
	s, err := a.Settings()
	if err != nil {
		t.Fatal(err)
	}
	s.General.DragDropMode = model.DragDropMove
	if _, err := a.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if got := a.DragDropMode(); got != model.DragDropMove {
		t.Fatalf("mode = %s", got)
	}
}

func TestApplyFileDropCopiesAndMovesAndResolveCancel(t *testing.T) {
	a := newTestApp(t)
	root := t.TempDir()
	src := t.TempDir()
	from := filepath.Join(src, "note.md")
	writeFile(t, from, "note")

	outcome := a.ApplyFileDrop([]string{from}, root, root, false)
	if len(outcome.Errors) != 0 || len(outcome.Imported) != 1 {
		t.Fatalf("copy outcome: %+v", outcome)
	}
	if !a.IsAllowed(outcome.Imported[0].Path) {
		t.Fatal("imported file should be allowed")
	}
	if _, err := os.Stat(from); err != nil {
		t.Fatal("copy must keep source")
	}

	moved := a.ApplyFileDrop([]string{from}, root, root, true)
	if len(moved.Errors) != 0 || moved.Imported[0].Name != "note(1).md" {
		t.Fatalf("move outcome: %+v", moved)
	}
	if a.IsAllowed(from) {
		t.Fatal("moved source should not stay allowed")
	}

	a.RememberPendingDrop(7, &PendingFileDrop{Files: []string{from}, DestDir: root, Workspace: root})
	if drop := a.TakePendingDrop(7); drop == nil {
		t.Fatal("pending drop missing")
	}
	if drop := a.TakePendingDrop(7); drop != nil {
		t.Fatal("pending drop should be consumed")
	}
	a.RememberPendingDrop(7, &PendingFileDrop{Files: []string{from}, DestDir: root, Workspace: root})
	if out, err := a.ResolveFileDrop(7, "cancel"); err != nil || out != nil {
		t.Fatalf("cancel: %+v %v", out, err)
	}
}

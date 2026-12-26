package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"

	"veda/internal/model"
)

func TestOpenTargetForPath(t *testing.T) {
	root := t.TempDir()
	note := filepath.Join(root, "NOTE.MD")
	if err := os.WriteFile(note, []byte("# note"), 0o644); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(root, "image.png")
	if err := os.WriteFile(other, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := OpenTargetForPath(root, ""); got == nil || got.Kind != "directory" || got.Path != root {
		t.Fatalf("dir target: %+v", got)
	}
	if got := OpenTargetForPath(note, ""); got == nil || got.Kind != "file" || got.Path != note {
		t.Fatalf("file target: %+v", got)
	}
	if got := OpenTargetForPath(other, ""); got != nil {
		t.Fatalf("unsupported target: %+v", got)
	}
	if got := OpenTargetForPath(filepath.Join(root, "missing.md"), ""); got != nil {
		t.Fatalf("missing target: %+v", got)
	}
}

func TestOpenTargetsFromArgs(t *testing.T) {
	root := t.TempDir()
	note := filepath.Join(root, "note.txt")
	if err := os.WriteFile(note, []byte("note"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := OpenTargetsFromArgs([]string{"veda", "note.txt", note, "--ignored", "missing.md"}, root)
	if len(got) != 1 || got[0].Kind != "file" || got[0].Path != note {
		t.Fatalf("targets: %+v", got)
	}
}

func TestExternalOpenCoordinatorConsumesSuppressionOnce(t *testing.T) {
	c := NewExternalOpenCoordinator(nil)
	path := filepath.Join(t.TempDir(), "note.md")
	c.SuppressFrameworkOpen(path)
	if !c.ConsumeSuppressed(path) {
		t.Fatal("first suppression should match")
	}
	if c.ConsumeSuppressed(path) {
		t.Fatal("suppression should be consumed")
	}
}

func TestOpenExternalTargetPrefersExistingNonWorkspaceWindow(t *testing.T) {
	a := New(nil)
	externalCalls, fallbackCalls := 0, 0
	a.SetExternalFileOpener(func(target *model.OpenTarget) *mygo.Window {
		externalCalls++
		return nil
	})
	a.SetWindowOpener(func(target *model.OpenTarget, parent *mygo.Window) *mygo.Window {
		fallbackCalls++
		return nil
	})
	root := t.TempDir()
	file := filepath.Join(root, "note.md")
	if err := os.WriteFile(file, []byte("# note"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.OpenExternalTarget(&model.OpenTarget{Kind: "file", Path: file})
	if externalCalls != 1 || fallbackCalls != 1 {
		t.Fatalf("file open calls: external=%d fallback=%d, want 1/1", externalCalls, fallbackCalls)
	}
	a.OpenExternalTarget(&model.OpenTarget{Kind: "directory", Path: root})
	if externalCalls != 1 || fallbackCalls != 2 {
		t.Fatalf("directory open should skip external reuse, calls: external=%d fallback=%d", externalCalls, fallbackCalls)
	}
}

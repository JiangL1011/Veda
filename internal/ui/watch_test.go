package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"veda/internal/model"
)

func waitUntil(t *testing.T, w *WindowState, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		w.drainMain()
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	w.drainMain()
	if !cond() {
		t.Fatal("condition not reached before timeout")
	}
}

func TestWorkspaceExternalAddModifyDeleteRename(t *testing.T) {
	u, _ := newTestUI(t)
	root := t.TempDir()
	a := filepath.Join(root, "a.md")
	writeFile(t, a, "# Old")
	w := newWindowState(u, &model.OpenTarget{Kind: "directory", Path: root}, 1)
	ws := w.workspace.Peek()
	ws.tabs.openFile(a)
	d := ws.tabs.docs[a]
	if d == nil {
		t.Fatal("doc missing")
	}
	// 外部修改。
	writeFile(t, a, "# New\n\nbody")
	waitUntil(t, w, 3*time.Second, func() bool {
		return d.doc != nil && d.lastSaved == "# New\n\nbody"
	})
	// 外部新增。
	b := filepath.Join(root, "b.txt")
	writeFile(t, b, "hello")
	waitUntil(t, w, 3*time.Second, func() bool {
		for _, r := range ws.tree.flatRows() {
			if r.Entry.Path == b {
				return true
			}
		}
		return false
	})
	// 外部重命名。
	c := filepath.Join(root, "c.txt")
	if err := os.Rename(b, c); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, w, 3*time.Second, func() bool {
		var hasC, hasB bool
		for _, r := range ws.tree.flatRows() {
			if r.Entry.Path == c {
				hasC = true
			}
			if r.Entry.Path == b {
				hasB = true
			}
		}
		return hasC && !hasB
	})
	// 外部删除：目录树移除该文件，对应标签页自动关闭。
	if err := os.Remove(a); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, w, 3*time.Second, func() bool {
		if _, ok := ws.tabs.docs[a]; ok {
			return false
		}
		for _, r := range ws.tree.flatRows() {
			if r.Entry.Path == a {
				return false
			}
		}
		return true
	})
	// 删除后重建文件不会自动重新打开已关闭的标签页。
	writeFile(t, a, "# Back")
	waitUntil(t, w, 3*time.Second, func() bool {
		for _, r := range ws.tree.flatRows() {
			if r.Entry.Path == a {
				return true
			}
		}
		return false
	})
	if _, ok := ws.tabs.docs[a]; ok {
		t.Fatal("recreated file should not reopen closed tab")
	}
}

func TestNonWorkspaceExternalModifyAndRenameFollow(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "note.md")
	writeFile(t, file, "one")
	w := newWindowState(u, &model.OpenTarget{Kind: "file", Path: file}, 1)
	ws := w.workspace.Peek()
	d := ws.tabs.docs[file]
	writeFile(t, file, "two")
	waitUntil(t, w, 3*time.Second, func() bool { return d.lastSaved == "two" })
	renamed := filepath.Join(dir, "renamed.md")
	if err := os.Rename(file, renamed); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, w, 3*time.Second, func() bool { return ws.tabs.active.Peek() == renamed })
	if d.path != renamed {
		t.Fatalf("doc path = %q, want %q", d.path, renamed)
	}
	// 非工作区窗口外部删除：关闭最后一个标签页。
	if err := os.Remove(renamed); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, w, 3*time.Second, func() bool {
		_, ok := ws.tabs.docs[renamed]
		return !ok && ws.tabs.active.Peek() == ""
	})
}

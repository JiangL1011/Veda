package ui

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"

	"veda/internal/files"
)

const workspaceWatchMaxEntries = 65536

type workspaceWatch struct {
	root   string
	cancel context.CancelFunc
	closed atomic.Bool
}

type docWatch struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	dir    string
	seq    int
}

func ignoreWorkspaceWatchPath(rel string, isDir bool) bool {
	if rel == "" || rel == "." {
		return false
	}
	rel = filepath.ToSlash(rel)
	name := rel
	if i := strings.LastIndexByte(rel, '/'); i >= 0 {
		name = rel[i+1:]
	}
	// .assets 虽然不在目录树中显示，但文档引用的图片改动需要同步。
	if name == ".assets" {
		return false
	}
	return files.ShouldSkipName(name)
}

func directoryWatchOptions() mygo.FileWatchOptions {
	return mygo.FileWatchOptions{
		Recursive:  true,
		Ignore:     ignoreWorkspaceWatchPath,
		MaxEntries: workspaceWatchMaxEntries,
	}
}

func joinWatchPath(root, rel string) string {
	if rel == "" || rel == "." {
		return root
	}
	return filepath.Join(root, filepath.FromSlash(rel))
}

func (ws *WorkspaceState) startWatching() {
	if ws == nil || ws.target == nil || ws.target.Kind != "directory" || ws.target.Path == "" {
		return
	}
	ws.stopWatching()
	root := ws.target.Path
	ctx, cancel := context.WithCancel(context.Background())
	ww := &workspaceWatch{root: root, cancel: cancel}
	watcher, err := mygo.WatchFiles(ctx, root, directoryWatchOptions())
	if err != nil {
		cancel()
		return
	}
	ws.watch = ww
	go func() {
		defer watcher.Close()
		for {
			events, err := watcher.Next(ctx)
			if err != nil {
				return
			}
			if len(events) == 0 {
				continue
			}
			batch := append([]mygo.FileEvent(nil), events...)
			ws.w.runOnMain(func() {
				if ww.closed.Load() || ws.watch != ww {
					return
				}
				ws.handleDirectoryEvents(root, batch)
			})
		}
	}()
}

func (ws *WorkspaceState) stopWatching() {
	if ws == nil || ws.watch == nil {
		return
	}
	w := ws.watch
	ws.watch = nil
	w.closed.Store(true)
	w.cancel()
}

func (ws *WorkspaceState) handleDirectoryEvents(root string, events []mygo.FileEvent) {
	if ws == nil || len(events) == 0 {
		return
	}
	tree := ws.tree
	tabs := ws.tabs
	refreshDirs := map[string]struct{}{}
	reloadDocs := map[*DocState]struct{}{}
	reloadAssets := map[*DocState]struct{}{}
	previewDocs := map[*DocState]struct{}{}
	handledDocs := map[*DocState]struct{}{}
	closePaths := map[string]struct{}{}

	markReload := func(abs, oldAbs string) {
		if tabs == nil {
			return
		}
		for _, d := range tabs.docs {
			if d == nil || d.closed || d.tempDoc || d.path == "" {
				continue
			}
			if _, ok := handledDocs[d]; ok {
				continue
			}
			if d.path == abs || (oldAbs != "" && d.path == oldAbs) ||
				files.IsSameOrInside(abs, d.path) ||
				(oldAbs != "" && files.IsSameOrInside(oldAbs, d.path)) {
				reloadDocs[d] = struct{}{}
				continue
			}
			if d.matchesLocalAsset(abs) || (oldAbs != "" && d.matchesLocalAsset(oldAbs)) {
				reloadAssets[d] = struct{}{}
				continue
			}
			if d.isHTML && !d.dirty {
				previewDocs[d] = struct{}{}
			}
		}
	}

	markRemoved := func(abs string) {
		if tabs == nil {
			return
		}
		for _, d := range tabs.docs {
			if d == nil || d.closed || d.tempDoc || d.path == "" {
				continue
			}
			if _, ok := handledDocs[d]; ok {
				continue
			}
			if d.path == abs || files.IsSameOrInside(abs, d.path) {
				closePaths[d.path] = struct{}{}
				continue
			}
			if d.matchesLocalAsset(abs) {
				reloadAssets[d] = struct{}{}
				continue
			}
			if d.isHTML && !d.dirty {
				previewDocs[d] = struct{}{}
			}
		}
	}

	for _, ev := range events {
		abs := joinWatchPath(root, ev.Path)
		oldAbs := ""
		if ev.OldPath != "" {
			oldAbs = joinWatchPath(root, ev.OldPath)
		}
		switch ev.Op {
		case mygo.FileRename:
			if oldAbs != "" && oldAbs != abs {
				if tree != nil {
					tree.applyExternalRename(oldAbs, abs)
				}
				refreshDirs[filepath.Dir(oldAbs)] = struct{}{}
				refreshDirs[filepath.Dir(abs)] = struct{}{}
				if tabs != nil {
					for d := range tabs.handleExternalRename(oldAbs, abs) {
						handledDocs[d] = struct{}{}
					}
				}
				markReload(abs, oldAbs)
			}
		case mygo.FileRemove:
			if tree != nil {
				tree.applyExternalRemove(abs, ev.IsDir)
			}
			refreshDirs[filepath.Dir(abs)] = struct{}{}
			if abs == root {
				refreshDirs[root] = struct{}{}
			}
			markRemoved(abs)
		case mygo.FileCreate:
			if tree != nil {
				refreshDirs[filepath.Dir(abs)] = struct{}{}
				if abs == root {
					refreshDirs[root] = struct{}{}
				}
			}
			markReload(abs, "")
		case mygo.FileWrite:
			markReload(abs, "")
		}
	}

	if tree != nil {
		for dir := range refreshDirs {
			tree.refreshLoadedDir(dir)
		}
	}
	for p := range closePaths {
		if tabs != nil {
			tabs.closePathsDiscarding(p)
		}
	}
	for d := range reloadDocs {
		d.reloadExternal()
	}
	for d := range reloadAssets {
		d.reloadExternalAssets()
	}
	for d := range previewDocs {
		d.refreshExternalPreview()
	}
	if ws.search != nil && ws.search.open.Peek() && strings.TrimSpace(ws.search.query.Peek()) != "" {
		ws.search.schedule()
	}
}

func (d *DocState) matchesLocalAsset(abs string) bool {
	if d == nil || abs == "" || len(d.localAssets) == 0 {
		return false
	}
	abs = filepath.Clean(abs)
	for asset := range d.localAssets {
		if asset == abs || files.IsSameOrInside(abs, asset) {
			return true
		}
	}
	return false
}

func (d *DocState) refreshExternalPreview() {
	if d == nil || d.closed || !d.isHTML || d.editing.Peek() || !d.previewMode.Peek() {
		return
	}
	if d.tabs == nil || d.tabs.active.Peek() != d.path {
		return
	}
	state := d.previewState.Peek()
	if state != previewLive && state != previewLoading {
		return
	}
	d.destroyPreview()
	d.previewState.Set(previewNone)
	d.ensurePreview()
}

func (t *TreeState) refreshLoadedDir(dir string) {
	if t == nil || dir == "" {
		return
	}
	if dir != t.root && !files.IsSameOrInside(t.root, dir) {
		return
	}
	if dir != t.root && !t.loaded[dir] {
		return
	}
	t.refreshDir(dir)
}

func rewritePathPrefix(from, to, p string) (string, bool) {
	if from == "" || to == "" || p == "" {
		return p, false
	}
	if p == from {
		return to, true
	}
	if files.IsSameOrInside(from, p) {
		return to + p[len(from):], true
	}
	return p, false
}

func (t *TreeState) applyExternalRename(oldPath, newPath string) {
	if t == nil || oldPath == "" || newPath == "" || oldPath == newPath {
		return
	}
	t.rewriteTreeKeys(oldPath, newPath)
	if len(t.flash) > 0 {
		next := map[string]bool{}
		for p, v := range t.flash {
			if np, ok := rewritePathPrefix(oldPath, newPath, p); ok {
				next[np] = v
			}
		}
		t.flash = next
	}
	if sel := t.selected.Peek(); sel != "" {
		if np, ok := rewritePathPrefix(oldPath, newPath, sel); ok {
			t.selected.Set(np)
		}
	}
	if hover := t.dropHover.Peek(); hover != "" && (hover == oldPath || files.IsSameOrInside(oldPath, hover)) {
		t.dropHover.Set("")
	}
	if r := t.renaming.Peek(); r != "" && (r == oldPath || files.IsSameOrInside(oldPath, r)) {
		t.cancelRename()
	}
	if dt := t.deleteTarget.Peek(); dt != nil && (dt.Path == oldPath || files.IsSameOrInside(oldPath, dt.Path)) {
		t.deleteTarget.Set(nil)
	}
	t.bump()
}

func (t *TreeState) applyExternalRemove(path string, isDir bool) {
	if t == nil || path == "" {
		return
	}
	t.forgetTreePath(path)
	for p := range t.flash {
		if p == path || files.IsSameOrInside(path, p) {
			delete(t.flash, p)
		}
	}
	if sel := t.selected.Peek(); sel != "" && (sel == path || files.IsSameOrInside(path, sel)) {
		t.selected.Set("")
	}
	if hover := t.dropHover.Peek(); hover != "" && (hover == path || files.IsSameOrInside(path, hover)) {
		t.dropHover.Set("")
	}
	if r := t.renaming.Peek(); r != "" && (r == path || files.IsSameOrInside(path, r)) {
		t.cancelRename()
	}
	if dt := t.deleteTarget.Peek(); dt != nil && (dt.Path == path || files.IsSameOrInside(path, dt.Path)) {
		t.deleteTarget.Set(nil)
	}
	t.bump()
}

// handleExternalRename 跟随 Veda 外部发生的重命名，同步更新已打开标签页的路径并重新加载。
func (t *TabsState) handleExternalRename(from, to string) map[*DocState]struct{} {
	affected := map[*DocState]struct{}{}
	if t == nil || from == "" || to == "" || from == to {
		return affected
	}
	rewrite := func(p string) (string, bool) {
		return rewritePathPrefix(from, to, p)
	}
	nextDocs := map[string]*DocState{}
	for p, d := range t.docs {
		np, ok := rewrite(p)
		if ok && np != p {
			affected[d] = struct{}{}
			if d.dirty {
				d.rewritePathKeepDraft(np)
			} else {
				d.rewritePath(np)
			}
		}
		nextDocs[np] = d
	}
	t.docs = nextDocs
	replace := func(list []string) []string {
		out := make([]string, 0, len(list))
		for _, p := range list {
			np, _ := rewrite(p)
			if !slices.Contains(out, np) {
				out = append(out, np)
			}
		}
		return out
	}
	t.order.Update(replace)
	t.recent.Update(replace)
	t.active.Update(func(p string) string {
		if np, ok := rewrite(p); ok {
			return np
		}
		return p
	})
	return affected
}

func (d *DocState) startExternalWatch() {
	if d == nil || d.closed || d.tempDoc || d.path == "" {
		return
	}
	ws := d.w.workspace.Peek()
	if ws != nil && ws.target != nil && ws.target.Kind == "directory" {
		return
	}
	if d.watch == nil {
		d.watch = &docWatch{}
	}
	dir := filepath.Dir(d.path)
	d.watch.mu.Lock()
	if d.watch.cancel != nil && d.watch.dir == dir {
		d.watch.mu.Unlock()
		return
	}
	if d.watch.cancel != nil {
		d.watch.cancel()
		d.watch.cancel = nil
	}
	d.watch.seq++
	token := d.watch.seq
	ctx, cancel := context.WithCancel(context.Background())
	d.watch.cancel = cancel
	d.watch.dir = dir
	d.watch.mu.Unlock()

	watcher, err := mygo.WatchFiles(ctx, dir, mygo.FileWatchOptions{
		Recursive:  false,
		MaxEntries: 1024,
	})
	if err != nil {
		d.watch.mu.Lock()
		if d.watch.seq == token {
			d.watch.cancel = nil
			d.watch.dir = ""
		}
		d.watch.mu.Unlock()
		cancel()
		return
	}
	go func() {
		defer func() {
			d.watch.mu.Lock()
			if d.watch.seq == token {
				d.watch.cancel = nil
				d.watch.dir = ""
			}
			d.watch.mu.Unlock()
		}()
		defer watcher.Close()
		for {
			events, err := watcher.Next(ctx)
			if err != nil {
				return
			}
			if len(events) == 0 {
				continue
			}
			batch := append([]mygo.FileEvent(nil), events...)
			d.w.runOnMain(func() {
				d.watch.mu.Lock()
				alive := d.watch.seq == token && d.watch.dir == dir
				d.watch.mu.Unlock()
				if !alive || d.closed || d.path == "" || filepath.Dir(d.path) != dir {
					return
				}
				d.handleDocWatchEvents(dir, batch)
			})
		}
	}()
}

func (d *DocState) stopExternalWatch() {
	if d == nil || d.watch == nil {
		return
	}
	d.watch.mu.Lock()
	d.watch.seq++
	if d.watch.cancel != nil {
		d.watch.cancel()
		d.watch.cancel = nil
	}
	d.watch.dir = ""
	d.watch.mu.Unlock()
}

func (d *DocState) handleDocWatchEvents(parent string, events []mygo.FileEvent) {
	if d == nil || d.path == "" {
		return
	}
	base := filepath.Base(d.path)
	for _, ev := range events {
		if ev.Path == "." {
			if ev.Op == mygo.FileRemove {
				d.closeExternal()
			}
			continue
		}
		evAbs := joinWatchPath(parent, ev.Path)
		evBase := filepath.Base(evAbs)
		switch ev.Op {
		case mygo.FileRename:
			if ev.OldPath == "" {
				if evBase == base {
					d.reloadExternal()
				}
				continue
			}
			if ev.OldPath == "." {
				continue
			}
			oldAbs := joinWatchPath(parent, ev.OldPath)
			oldBase := filepath.Base(oldAbs)
			if oldBase == base && evBase != base {
				if d.tabs != nil {
					affected := d.tabs.handleExternalRename(oldAbs, evAbs)
					if _, ok := affected[d]; ok {
						continue
					}
				}
				if d.path == oldAbs {
					d.rewritePath(evAbs)
				}
				continue
			}
			if evBase == base {
				d.reloadExternal()
			}
		case mygo.FileRemove:
			if evBase == base {
				d.closeExternal()
			}
		case mygo.FileWrite, mygo.FileCreate:
			if evBase == base {
				d.reloadExternal()
			}
		}
	}
}

// closeExternal 在文件被 Veda 外部删除时关闭对应标签页。
func (d *DocState) closeExternal() {
	if d == nil || d.closed {
		return
	}
	if d.tabs != nil && d.path != "" {
		d.tabs.closePathsDiscarding(d.path)
		return
	}
	d.dispose()
}

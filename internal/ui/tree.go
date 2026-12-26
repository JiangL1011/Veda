package ui

import (
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"veda/internal/files"
	"veda/internal/model"
)

type treeRow struct {
	Entry        model.FileEntry
	Depth        int
	IsCreate     bool
	CreateParent string
	CreateKind   string
}

func treeRowKey(r treeRow) string {
	if r.IsCreate {
		return "__create__/" + r.CreateKind + "/" + r.CreateParent
	}
	return r.Entry.Path
}

func treeRowsEqual(a, b []treeRow) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

type createState struct {
	Parent string
	Kind   string // "folder" | "document"
}

// TreeState 是工作区窗口的懒加载文件树状态。
type TreeState struct {
	ws   *WorkspaceState
	w    *WindowState
	root string

	open     map[string]bool
	loaded   map[string]bool
	children map[string][]model.FileEntry
	flash    map[string]bool

	revision *ui.Signal[int]

	selected   *ui.Signal[string]
	renaming   *ui.Signal[string]
	renameName *ui.Signal[string]
	renameErr  *ui.Signal[string]

	creating    *ui.Signal[*createState]
	createName  *ui.Signal[string]
	createError *ui.Signal[string]

	deleteTarget *ui.Signal[*model.FileEntry]
	dropHover    *ui.Signal[string]
}

func newTreeState(ws *WorkspaceState, root string) *TreeState {
	return &TreeState{
		ws:           ws,
		w:            ws.w,
		root:         root,
		open:         map[string]bool{root: true},
		loaded:       map[string]bool{},
		children:     map[string][]model.FileEntry{},
		flash:        map[string]bool{},
		revision:     ui.NewSignalFunc(0, nil),
		selected:     ui.NewSignal(""),
		renaming:     ui.NewSignal(""),
		renameName:   ui.NewSignal(""),
		renameErr:    ui.NewSignal(""),
		creating:     ui.NewSignal[*createState](nil),
		createName:   ui.NewSignal(""),
		createError:  ui.NewSignal(""),
		deleteTarget: ui.NewSignal[*model.FileEntry](nil),
		dropHover:    ui.NewSignal(""),
	}
}

func sortEntries(rows []model.FileEntry) []model.FileEntry {
	out := append([]model.FileEntry(nil), rows...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		li, lj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if li != lj {
			return li < lj
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (t *TreeState) bump() {
	t.revision.Update(func(v int) int { return v + 1 })
}

type dirLoadResult struct {
	dir     string
	entries []model.FileEntry
	err     error
}

func (t *TreeState) loadDir(dir string) {
	runAsync(t.w, func() dirLoadResult {
		entries, err := t.w.app.ReadDir(dir)
		return dirLoadResult{dir: dir, entries: sortEntries(entries), err: err}
	}, func(res dirLoadResult) {
		if res.err != nil {
			t.children[res.dir] = nil
		} else {
			t.children[res.dir] = res.entries
		}
		t.loaded[res.dir] = true
		t.bump()
	})
}

func (t *TreeState) setFlash(paths map[string]bool) {
	t.flash = paths
	t.bump()
	time.AfterFunc(1700*time.Millisecond, func() {
		if t.w.win == nil {
			return
		}
		if t.w.win.IsDestroyed() {
			return
		}
		t.w.win.Update(func() {
			t.flash = map[string]bool{}
			t.bump()
		})
	})
}

func (t *TreeState) toggleDir(path string) {
	if t.open[path] {
		t.open[path] = false
		t.bump()
		return
	}
	t.open[path] = true
	if !t.loaded[path] {
		t.loadDir(path)
	}
	t.bump()
}

// revealPath 展开文件所在的所有祖先目录，并在需要时懒加载它们，
// 使文件行在目录树中可见（例如切换标签页时）。
func (t *TreeState) revealPath(path string) {
	if path == "" || !files.IsSameOrInside(t.root, path) {
		return
	}
	changed := false
	var dirs []string
	dir := filepath.Dir(path)
	for {
		dirs = append(dirs, dir)
		if dir == t.root {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	for _, d := range dirs {
		if !files.IsSameOrInside(t.root, d) {
			continue
		}
		if !t.open[d] {
			t.open[d] = true
			changed = true
		}
		if !t.loaded[d] {
			t.loadDir(d)
		}
	}
	if changed {
		t.bump()
	}
}

func (t *TreeState) flatRows() []treeRow {
	var out []treeRow
	if c := t.creating.Peek(); c != nil && c.Parent == t.root {
		out = append(out, treeRow{IsCreate: true, CreateParent: c.Parent, CreateKind: c.Kind, Depth: 0})
	}
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		for _, e := range t.children[dir] {
			out = append(out, treeRow{Entry: e, Depth: depth})
			if e.IsDir && t.open[e.Path] {
				walk(e.Path, depth+1)
			}
		}
	}
	walk(t.root, 0)
	// 若正在新建的父目录不是根（或嵌套在树中），把新建行放到父目录下。
	if c := t.creating.Peek(); c != nil && c.Parent != t.root {
		idx := -1
		for i, r := range out {
			if !r.IsCreate && r.Entry.IsDir && r.Entry.Path == c.Parent {
				idx = i
			}
		}
		if idx >= 0 {
			depth := out[idx].Depth + 1
			row := treeRow{IsCreate: true, CreateParent: c.Parent, CreateKind: c.Kind, Depth: depth}
			out = append(out[:idx+1], append([]treeRow{row}, out[idx+1:]...)...)
		}
	}
	return out
}

// revisionSignal 让调用方在动态计算中订阅 revision。
func (t *TreeState) revisionSignal() int {
	rev := t.revision.Get()
	// 同时订阅 creating 变化，保证新建行及时出现/消失。
	_ = t.creating.Get()
	return rev
}

func (t *TreeState) startCreate(parent, kind string) {
	defaultName := t.w.tr("sidebar.defaultFolder")
	if kind == "document" {
		defaultName = t.w.tr("sidebar.defaultDocument")
	}
	t.creating.Set(&createState{Parent: parent, Kind: kind})
	t.createName.Set(defaultName)
	t.createError.Set("")
	t.open[parent] = true
	if !t.loaded[parent] {
		t.loadDir(parent)
	}
	t.bump()
}

func (t *TreeState) cancelCreate() {
	t.creating.Set(nil)
	t.createError.Set("")
	t.bump()
}

func (t *TreeState) commitCreate(parent, kind string) {
	name := strings.TrimSpace(t.createName.Peek())
	if name == "" {
		name = t.w.tr("sidebar.defaultDocument")
		if kind == "folder" {
			name = t.w.tr("sidebar.defaultFolder")
		}
	}
	runAsync(t.w, func() *struct {
		entry *model.FileEntry
		err   error
	} {
		var entry *model.FileEntry
		var err error
		if kind == "folder" {
			entry, err = t.w.app.CreateFolder(parent, name)
		} else {
			entry, err = t.w.app.CreateDocument(parent, name)
		}
		return &struct {
			entry *model.FileEntry
			err   error
		}{entry, err}
	}, func(res *struct {
		entry *model.FileEntry
		err   error
	}) {
		if res.err != nil {
			t.createError.Set(t.errorMessage(res.err, "create"))
			return
		}
		t.creating.Set(nil)
		t.createError.Set("")
		if res.entry != nil {
			t.loadDir(parent)
			if !res.entry.IsDir {
				t.ws.tabs.openFile(res.entry.Path)
			}
			t.setFlash(map[string]bool{res.entry.Path: true})
		}
	})
}

func (t *TreeState) startRename(entry model.FileEntry) {
	t.renaming.Set(entry.Path)
	t.renameName.Set(entry.Name)
	t.renameErr.Set("")
}

func (t *TreeState) cancelRename() {
	t.renaming.Set("")
	t.renameErr.Set("")
}

func (t *TreeState) commitRename(oldPath string) {
	name := strings.TrimSpace(t.renameName.Peek())
	if name == "" {
		t.cancelRename()
		return
	}
	// 重命名前先保存所有受影响文档。
	t.saveAffected(oldPath)
	runAsync(t.w, func() *struct {
		entry *model.FileEntry
		err   error
	} {
		entry, err := t.w.app.Rename(oldPath, name)
		return &struct {
			entry *model.FileEntry
			err   error
		}{entry, err}
	}, func(res *struct {
		entry *model.FileEntry
		err   error
	}) {
		if res.err != nil {
			t.renameErr.Set(t.errorMessage(res.err, "rename"))
			return
		}
		if res.entry == nil {
			t.cancelRename()
			return
		}
		oldParent := filepath.Dir(oldPath)
		t.renameErr.Set("")
		t.renaming.Set("")
		t.ws.tabs.rewritePath(oldPath, res.entry.Path)
		t.rewriteTreeKeys(oldPath, res.entry.Path)
		t.loadDir(oldParent)
		if res.entry.IsDir {
			t.loadDir(res.entry.Path)
		}
		t.setFlash(map[string]bool{res.entry.Path: true})
	})
}

func (t *TreeState) rewriteTreeKeys(oldPath, newPath string) {
	rewrite := func(p string) string {
		if p == oldPath {
			return newPath
		}
		if files.IsSameOrInside(oldPath, p) {
			return newPath + p[len(oldPath):]
		}
		return p
	}
	nextChildren := map[string][]model.FileEntry{}
	for dir, entries := range t.children {
		if files.IsSameOrInside(oldPath, dir) {
			continue
		}
		nd := rewrite(dir)
		out := make([]model.FileEntry, len(entries))
		for i, e := range entries {
			ne := e
			if files.IsSameOrInside(oldPath, e.Path) {
				ne.Path = rewrite(e.Path)
				ne.Name = filepath.Base(ne.Path)
			}
			out[i] = ne
		}
		nextChildren[nd] = out
	}
	nextOpen := map[string]bool{}
	nextLoaded := map[string]bool{}
	for k, v := range t.open {
		if files.IsSameOrInside(oldPath, k) {
			nk := rewrite(k)
			nextOpen[nk] = v
			continue
		}
		nextOpen[k] = v
	}
	for k, v := range t.loaded {
		if files.IsSameOrInside(oldPath, k) {
			continue
		}
		nextLoaded[k] = v
	}
	t.children = nextChildren
	t.open = nextOpen
	t.loaded = nextLoaded
	t.bump()
	if t.open[newPath] && !t.loaded[newPath] {
		t.loadDir(newPath)
	}
}

func (t *TreeState) moveEntry(src, destDir string) {
	if src == "" || destDir == "" {
		return
	}
	if src == destDir || files.IsSameOrInside(src, destDir) || filepath.Dir(src) == destDir {
		return
	}
	t.saveAffected(src)
	runAsync(t.w, func() *struct {
		entry *model.FileEntry
		err   error
	} {
		entry, err := t.w.app.Move(src, destDir)
		return &struct {
			entry *model.FileEntry
			err   error
		}{entry, err}
	}, func(res *struct {
		entry *model.FileEntry
		err   error
	}) {
		if res.err != nil {
			t.ws.dropErrors.Set([]string{t.errorMessage(res.err, "move")})
			t.ws.dropErrorsOpen.Set(true)
			return
		}
		if res.entry == nil || res.entry.Path == src {
			return
		}
		oldParent := filepath.Dir(src)
		t.ws.tabs.rewritePath(src, res.entry.Path)
		t.rewriteTreeKeys(src, res.entry.Path)
		t.loadDir(oldParent)
		t.loadDir(destDir)
		t.setFlash(map[string]bool{res.entry.Path: true})
	})
}

func canMovePath(src, destDir string) bool {
	if src == "" || destDir == "" || src == destDir {
		return false
	}
	if filepath.Dir(src) == destDir {
		return false
	}
	if files.IsSameOrInside(src, destDir) {
		return false
	}
	return true
}

func (t *TreeState) saveAffected(path string) {
	for p, d := range t.ws.tabs.docs {
		if p == path || files.IsSameOrInside(path, p) {
			d.SaveNow()
		}
	}
}

func (t *TreeState) forgetTreePath(path string) {
	for k := range t.children {
		if k == path || files.IsSameOrInside(path, k) {
			delete(t.children, k)
			delete(t.loaded, k)
		}
	}
	for k := range t.open {
		if k == path || files.IsSameOrInside(path, k) {
			delete(t.open, k)
		}
	}
	t.bump()
}

// errorMessage 把后端带 [code] 的错误转换为当前语言提示。
func (t *TreeState) errorMessage(err error, kind string) string {
	if err == nil {
		return ""
	}
	raw := err.Error()
	code := ""
	text := raw
	if strings.HasPrefix(raw, "[") {
		if end := strings.IndexByte(raw, ']'); end > 0 {
			code = raw[1:end]
			text = strings.TrimSpace(raw[end+1:])
		}
	}
	w := t.w
	switch code {
	case "unsupported-doc-type":
		if kind == "rename" {
			return w.tr("sidebar.docTypeRenameUnsupported")
		}
		return w.tr("sidebar.docTypeUnsupported")
	case "non-text-extension":
		return w.tr("sidebar.nonTextRenameUnsupported")
	case "move-into-self":
		return w.tr("sidebar.moveIntoSelf")
	}
	if text != "" {
		return text
	}
	switch kind {
	case "rename":
		return w.tr("sidebar.renameFailed")
	case "move":
		return w.tr("sidebar.moveFailed")
	case "delete":
		return w.tr("sidebar.deleteFailed")
	default:
		return w.tr("sidebar.createFailed")
	}
}

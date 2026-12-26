// Package app 是 Veda 的应用控制器：负责工作区/设置读写、文件操作、资源保存、
// 预览协议、外部打开协调与拖拽导入等不依赖具体界面组件的逻辑。
package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo"

	"veda/internal/files"
	"veda/internal/model"
	"veda/internal/search"
	"veda/internal/store"
)

// App 持有单个进程的运行期状态。
type App struct {
	Store   *store.Store
	version func() string

	mu             sync.Mutex
	roots          map[string]struct{}
	files          map[string]struct{}
	workspaceRoots map[string]struct{}
	pendingDrops   map[int]*PendingFileDrop
	opener         func(target *model.OpenTarget, parent *mygo.Window) *mygo.Window
	externalFile   func(target *model.OpenTarget) *mygo.Window
	claimInitial   func(win *mygo.Window, target *model.OpenTarget)
	preview        map[string]*PreviewSession
	previewSeq     int
	onPreviewKey   func(session *PreviewSession, ev PreviewKeyEvent)
}

// New 创建应用控制器。version 返回当前应用版本，用于“关于”页。
func New(version func() string) *App {
	if version == nil {
		version = func() string { return "0.0.0" }
	}
	a := &App{
		Store:          store.New(),
		version:        version,
		roots:          map[string]struct{}{},
		files:          map[string]struct{}{},
		workspaceRoots: map[string]struct{}{},
		pendingDrops:   map[int]*PendingFileDrop{},
		preview:        map[string]*PreviewSession{},
	}
	_ = a.Store.Settings.Ensure()
	return a
}

// Version 返回当前应用版本。
func (a *App) Version() string { return a.version() }

// SetWindowOpener 注册创建窗口的回调（由 UI 层设置）。
func (a *App) SetWindowOpener(fn func(target *model.OpenTarget, parent *mygo.Window) *mygo.Window) {
	a.mu.Lock()
	a.opener = fn
	a.mu.Unlock()
}

// SetExternalFileOpener 注册外部文件打开请求的复用回调（由 UI 层设置）：
// 已有非工作区窗口时在窗口中新建标签页并返回该窗口，否则返回 nil。
func (a *App) SetExternalFileOpener(fn func(target *model.OpenTarget) *mygo.Window) {
	a.mu.Lock()
	a.externalFile = fn
	a.mu.Unlock()
}

// SetInitialWindowClaimer 注册冷启动初始窗口被文件/关联事件占用时的回调。
func (a *App) SetInitialWindowClaimer(fn func(win *mygo.Window, target *model.OpenTarget)) {
	a.mu.Lock()
	a.claimInitial = fn
	a.mu.Unlock()
}

// OpenTarget 打开一个文件或目录目标（在新窗口中）。
func (a *App) OpenTarget(target *model.OpenTarget, parent *mygo.Window) *mygo.Window {
	if target == nil || target.Path == "" {
		return nil
	}
	a.AllowTarget(target)
	a.mu.Lock()
	opener := a.opener
	if target.Kind == "directory" {
		a.workspaceRoots[target.Path] = struct{}{}
	}
	a.mu.Unlock()
	if target.Kind == "directory" {
		_, _ = a.Store.Workspaces.Add(target.Path)
	}
	if opener == nil {
		return nil
	}
	return opener(target, parent)
}

// OpenExternalTarget 处理来自操作系统的打开请求。
// 文件目标优先复用已有非工作区窗口；没有可复用的窗口时新开窗口。
func (a *App) OpenExternalTarget(target *model.OpenTarget) *mygo.Window {
	if target == nil || target.Path == "" {
		return nil
	}
	if target.Kind == "file" {
		a.AllowTarget(target)
		a.mu.Lock()
		opener := a.externalFile
		a.mu.Unlock()
		if opener != nil {
			if win := opener(target); win != nil {
				return win
			}
		}
	}
	return a.OpenTarget(target, nil)
}

// AllowTarget 允许后续读取目标路径（拖拽导入、媒体等）。
func (a *App) AllowTarget(target *model.OpenTarget) {
	if target == nil {
		return
	}
	a.Allow(target.Path)
	if target.File != "" {
		a.Allow(target.File)
	}
}

func (a *App) Allow(path string) {
	if path == "" {
		return
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return
	}
	info, err := os.Stat(abs)
	if err != nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if info.IsDir() {
		a.roots[abs] = struct{}{}
		a.workspaceRoots[abs] = struct{}{}
		return
	}
	a.files[abs] = struct{}{}
	a.roots[filepath.Dir(abs)] = struct{}{}
}

func (a *App) IsAllowed(path string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.files[abs]; ok {
		return true
	}
	for root := range a.roots {
		if files.IsSameOrInside(root, abs) {
			return true
		}
	}
	return false
}

func (a *App) rewriteAllowed(oldPath, newPath string) {
	if oldPath == newPath {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	rewrite := func(m map[string]struct{}) {
		next := make([]string, 0)
		for p := range m {
			if p == oldPath || files.IsSameOrInside(oldPath, p) {
				delete(m, p)
				next = append(next, newPath+p[len(oldPath):])
			}
		}
		for _, p := range next {
			m[p] = struct{}{}
		}
	}
	rewrite(a.roots)
	rewrite(a.files)
	rewrite(a.workspaceRoots)
}

func (a *App) forgetAllowed(oldPath string) {
	if oldPath == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, m := range []map[string]struct{}{a.roots, a.files, a.workspaceRoots} {
		for p := range m {
			if p == oldPath || files.IsSameOrInside(oldPath, p) {
				delete(m, p)
			}
		}
	}
}

// Settings 返回全局设置。
func (a *App) Settings() (model.AppSettings, error) {
	return a.Store.Settings.Load()
}

// SaveSettings 保存全局设置。
func (a *App) SaveSettings(settings model.AppSettings) (model.AppSettings, error) {
	return a.Store.Settings.Save(settings)
}

// WorkspacePaths 返回仍然存在的已知工作区。
func (a *App) WorkspacePaths() ([]string, error) {
	return a.Store.Workspaces.Load()
}

// RegisterWorkspace 记录一个已存在的工作区目录。
func (a *App) RegisterWorkspace(path string) ([]string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	return a.Store.Workspaces.Add(abs)
}

// Stat 返回某个路径的元信息。
func (a *App) Stat(path string) (*model.FileMeta, error) {
	meta, err := files.FileMeta(path)
	if err == nil && meta != nil && meta.Exists {
		a.Allow(meta.Path)
	}
	return meta, err
}

// ReadDir 列出目录内容。
func (a *App) ReadDir(path string) ([]model.FileEntry, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	a.Allow(abs)
	return files.ReadDirEntries(abs)
}

// ReadText 读取 Markdown 或纯文本文件。
func (a *App) ReadText(path string) (*model.TextFile, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	a.Allow(abs)
	return files.ReadText(abs)
}

// WriteText 保存文本文件，不改变原有权限。
func (a *App) WriteText(path, content string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if !a.IsAllowed(abs) {
		a.Allow(abs)
	}
	return files.WriteText(abs, content)
}

// CreateFolder 在 parent 下创建不重名文件夹。
func (a *App) CreateFolder(parent, name string) (*model.FileEntry, error) {
	abs, err := filepath.Abs(parent)
	if err != nil {
		return nil, err
	}
	a.Allow(abs)
	entry, err := files.CreateFolder(abs, name)
	if err == nil {
		a.Allow(entry.Path)
	}
	return entry, err
}

// CreateDocument 在 parent 下创建不重名文本文件。
func (a *App) CreateDocument(parent, name string) (*model.FileEntry, error) {
	abs, err := filepath.Abs(parent)
	if err != nil {
		return nil, err
	}
	a.Allow(abs)
	entry, err := files.CreateDocument(abs, name)
	if err == nil {
		a.Allow(entry.Path)
	}
	return entry, err
}

// Rename 原地重命名文件或文件夹；只做磁盘操作与当前允许集合更新，
// 运行期标签/文档路径由 UI 层同步改写。
func (a *App) Rename(path, newName string) (*model.FileEntry, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	a.Allow(abs)
	entry, err := files.RenameEntry(abs, newName)
	if err != nil {
		return nil, err
	}
	a.rewriteAllowed(abs, entry.Path)
	a.Allow(entry.Path)
	return entry, nil
}

// Move 把文件或文件夹移动到 destDir。
func (a *App) Move(path, destDir string) (*model.FileEntry, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	dest, err := filepath.Abs(destDir)
	if err != nil {
		return nil, err
	}
	entry, err := files.MoveEntryTo(abs, dest)
	if err != nil {
		return nil, err
	}
	if entry.Path != abs {
		a.rewriteAllowed(abs, entry.Path)
	}
	a.Allow(entry.Path)
	return entry, nil
}

// Delete 永久删除文件或文件夹；当前工作区根目录不允许删除。
func (a *App) Delete(path string) error {
	return a.removeEntry(path, files.DeleteEntry)
}

// MoveToTrash 把文件或文件夹移入系统回收站。
func (a *App) MoveToTrash(path string) error {
	return a.removeEntry(path, files.MoveToTrash)
}

func (a *App) removeEntry(path string, remove func(string) error) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	a.mu.Lock()
	_, isRoot := a.workspaceRoots[abs]
	a.mu.Unlock()
	if isRoot {
		return errors.New("不能删除当前工作区")
	}
	if err := remove(abs); err != nil {
		return err
	}
	a.forgetAllowed(abs)
	return nil
}

// RevealInFileManager 在系统文件管理器中定位条目。
func (a *App) RevealInFileManager(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	a.Allow(abs)
	return files.RevealInFileManager(abs)
}

// CopyFile 把文件或文件夹复制到系统剪贴板（可在文件管理器中粘贴）。
func (a *App) CopyFile(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	a.Allow(abs)
	return files.CopyFileToClipboard(abs)
}

// ResolvePath 把目录和一个（可能是相对的）路径拼接起来。
func (a *App) ResolvePath(fromDir, src string) (string, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return "", errors.New("空路径")
	}
	if filepath.IsAbs(src) {
		return filepath.Clean(src), nil
	}
	return filepath.Clean(filepath.Join(fromDir, src)), nil
}

// SearchContent 在内存草稿里匹配查询词。
func (a *App) SearchContent(content, query string, opts model.SearchOptions) (*model.SearchResult, error) {
	return search.Content(content, query, opts)
}

// SearchWorkspace 遍历工作区文本文件搜索。
func (a *App) SearchWorkspace(ctx context.Context, workspacePath, query string, opts model.SearchOptions) (*model.SearchResult, error) {
	abs, err := filepath.Abs(workspacePath)
	if err != nil {
		return nil, err
	}
	a.Allow(abs)
	return search.Workspace(ctx, abs, query, opts)
}

// OpenURL 用系统默认浏览器打开 http/https/mailto 链接。
func (a *App) OpenURL(raw string) error {
	target := strings.TrimSpace(raw)
	if target == "" || strings.HasPrefix(target, "#") {
		return nil
	}
	lower := strings.ToLower(target)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "mailto:") {
		if strings.Contains(target, "://") {
			return errors.New("不支持的链接类型")
		}
		target = "https://" + target
	}
	return mygo.Shell.OpenExternal(target)
}

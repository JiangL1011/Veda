package app

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo"

	"veda/internal/model"
)

// AssociatedFileExtensions 是应用关联的文件扩展名。
var AssociatedFileExtensions = []string{".md", ".markdown", ".txt", ".text"}

func isAssociatedFileExtension(ext string) bool {
	ext = strings.ToLower(ext)
	for _, known := range AssociatedFileExtensions {
		if ext == known {
			return true
		}
	}
	return false
}

// OpenTargetForPath 校验来自操作系统的路径并转换为打开目标。
func OpenTargetForPath(path, workingDir string) *model.OpenTarget {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	if !filepath.IsAbs(path) && workingDir != "" {
		path = filepath.Join(workingDir, path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil
	}
	if info.IsDir() {
		return &model.OpenTarget{Kind: "directory", Path: abs}
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	if !isAssociatedFileExtension(filepath.Ext(abs)) {
		return nil
	}
	return &model.OpenTarget{Kind: "file", Path: abs}
}

// OpenTargetsFromArgs 从命令行参数解析打开目标。
func OpenTargetsFromArgs(args []string, workingDir string) []*model.OpenTarget {
	if len(args) < 2 {
		return nil
	}
	targets := make([]*model.OpenTarget, 0, len(args)-1)
	seen := make(map[string]struct{}, len(args)-1)
	for _, arg := range args[1:] {
		target := OpenTargetForPath(arg, workingDir)
		if target == nil {
			continue
		}
		if _, ok := seen[target.Path]; ok {
			continue
		}
		seen[target.Path] = struct{}{}
		targets = append(targets, target)
	}
	return targets
}

// ExternalOpenCoordinator 统一处理文件关联、命令行与二次启动请求。
type ExternalOpenCoordinator struct {
	svc *App

	mu               sync.Mutex
	initialWindow    *mygo.Window
	initialClaimable bool
	suppressed       map[string]int
}

func NewExternalOpenCoordinator(svc *App) *ExternalOpenCoordinator {
	return &ExternalOpenCoordinator{svc: svc, suppressed: map[string]int{}}
}

// SetInitialWindow 记录冷启动时创建的初始窗口。window 可为 nil（测试）。
func (c *ExternalOpenCoordinator) SetInitialWindow(win *mygo.Window, claimable bool) {
	c.mu.Lock()
	c.initialWindow = win
	c.initialClaimable = claimable
	c.mu.Unlock()
	if win != nil && claimable {
		win.OnReadyToShow(func() {
			c.mu.Lock()
			if c.initialWindow == win {
				c.initialClaimable = false
			}
			c.mu.Unlock()
		})
	}
}

func (c *ExternalOpenCoordinator) SuppressFrameworkOpen(path string) {
	c.mu.Lock()
	c.suppressed[filepath.Clean(path)]++
	c.mu.Unlock()
}

func (c *ExternalOpenCoordinator) ConsumeSuppressed(path string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	path = filepath.Clean(path)
	if c.suppressed[path] == 0 {
		return false
	}
	c.suppressed[path]--
	if c.suppressed[path] == 0 {
		delete(c.suppressed, path)
	}
	return true
}

func (c *ExternalOpenCoordinator) ClaimInitialWindow() *mygo.Window {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.initialClaimable || c.initialWindow == nil {
		return nil
	}
	c.initialClaimable = false
	return c.initialWindow
}

func (c *ExternalOpenCoordinator) OpenPath(path, workingDir string, frameworkEvent bool) {
	target := OpenTargetForPath(path, workingDir)
	if target == nil {
		return
	}
	if frameworkEvent && c.ConsumeSuppressed(target.Path) {
		return
	}
	c.OpenTarget(target)
}

func (c *ExternalOpenCoordinator) OpenArgs(args []string, workingDir string, frameworkEvent bool) {
	for _, target := range OpenTargetsFromArgs(args, workingDir) {
		if frameworkEvent && c.ConsumeSuppressed(target.Path) {
			continue
		}
		c.OpenTarget(target)
	}
}

func (c *ExternalOpenCoordinator) OpenTarget(target *model.OpenTarget) {
	if target == nil || c.svc == nil {
		return
	}
	if win := c.ClaimInitialWindow(); win != nil {
		c.svc.AllowTarget(target)
		if target.Kind == "directory" {
			_, _ = c.svc.Store.Workspaces.Add(target.Path)
		}
		c.svc.mu.Lock()
		claimer := c.svc.claimInitial
		c.svc.mu.Unlock()
		if claimer != nil {
			claimer(win, target)
		}
		win.Show()
		win.Focus()
		return
	}
	win := c.svc.OpenExternalTarget(target)
	if win != nil {
		win.Show()
		win.Focus()
	}
}

package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"veda/internal/files"
	"veda/internal/model"
)

// CreateWorkspace 在 parent 下创建名为 name 的新目录（不自动改名；已存在则报错）。
func (a *App) CreateWorkspace(parent, name string) (*model.FileEntry, error) {
	absParent, err := filepath.Abs(strings.TrimSpace(parent))
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(absParent)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("位置不是目录")
	}
	clean, err := files.SanitizeChildName(name)
	if err != nil {
		return nil, err
	}
	full := filepath.Join(absParent, clean)
	if _, err := os.Stat(full); err == nil {
		return nil, errors.New("目标目录已存在")
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if err := os.Mkdir(full, 0o755); err != nil {
		return nil, err
	}
	a.Allow(full)
	return &model.FileEntry{Name: clean, Path: full, IsDir: true, Kind: files.KindDir}, nil
}

// RemoveWorkspace 从 workspace.json 中移除工作区路径，不会删除目录里的文件。
func (a *App) RemoveWorkspace(path string) ([]string, error) {
	abs, err := filepath.Abs(strings.TrimSpace(path))
	if err != nil {
		return nil, err
	}
	return a.Store.Workspaces.Remove(abs)
}

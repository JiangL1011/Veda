// Package store 只负责两项本地持久化：
// ~/.veda/settings.json（全局设置）与 ~/.veda/workspace.json（已知工作区路径列表）。
package store

import (
	"os"
	"path/filepath"
)

const (
	DataDirName       = ".veda"
	settingsFileName  = "settings.json"
	workspaceFileName = "workspace.json"
)

// Store 聚合全局设置与工作区列表读写。
type Store struct {
	Settings   *SettingsStore
	Workspaces *WorkspaceStore
}

// New 创建指向默认数据目录的存储层。
func New() *Store {
	return &Store{Settings: &SettingsStore{}, Workspaces: &WorkspaceStore{}}
}

// DataDir 返回 ~/.veda 的绝对路径（不保证目录已存在）。
func DataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, DataDirName), nil
}

package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"veda/internal/jsonutil"
)

// WorkspaceStore 读写 ~/.veda/workspace.json：只保存已知工作区路径列表。
type WorkspaceStore struct {
	mu sync.Mutex
}

func workspaceFilePath() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, workspaceFileName), nil
}

func decodeWorkspacePaths(raw []byte) []string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		return list
	}
	var wrapper struct {
		Workspaces map[string]string `json:"workspaces"`
	}
	if err := json.Unmarshal(raw, &wrapper); err == nil && wrapper.Workspaces != nil {
		out := make([]string, 0, len(wrapper.Workspaces))
		for path := range wrapper.Workspaces {
			out = append(out, path)
		}
		sort.Strings(out)
		return out
	}
	// 兼容没有 workspaces 包装、直接以路径为 key 的旧 map 格式。
	var plain map[string]any
	if err := json.Unmarshal(raw, &plain); err == nil {
		out := make([]string, 0, len(plain))
		for path := range plain {
			out = append(out, path)
		}
		sort.Strings(out)
		return out
	}
	return nil
}

func normalizeWorkspacePaths(paths []string, keepExisting bool) []string {
	out := make([]string, 0, len(paths))
	seen := map[string]struct{}{}
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		if _, ok := seen[abs]; ok {
			continue
		}
		if keepExisting {
			info, err := os.Stat(abs)
			if err != nil || !info.IsDir() {
				continue
			}
		}
		seen[abs] = struct{}{}
		out = append(out, abs)
	}
	return out
}

func readWorkspacePathsLocked() ([]string, error) {
	path, err := workspaceFilePath()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return decodeWorkspacePaths(raw), nil
}

// Load 返回仍然存在的已知工作区路径。
func (s *WorkspaceStore) Load() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	paths, err := readWorkspacePathsLocked()
	if err != nil {
		return nil, err
	}
	return normalizeWorkspacePaths(paths, true), nil
}

// Add 把一个已存在的目录登记到工作区列表。
func (s *WorkspaceStore) Add(path string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	abs, err := filepath.Abs(strings.TrimSpace(path))
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, os.ErrInvalid
	}
	paths, err := readWorkspacePathsLocked()
	if err != nil {
		return nil, err
	}
	paths = normalizeWorkspacePaths(append(paths, abs), true)
	file, err := workspaceFilePath()
	if err != nil {
		return nil, err
	}
	if err := jsonutil.WriteFile(file, paths); err != nil {
		return nil, err
	}
	return paths, nil
}

// Remove 从工作区列表中移除指定路径，不改动磁盘上的目录和文件。
func (s *WorkspaceStore) Remove(path string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	abs, err := filepath.Abs(strings.TrimSpace(path))
	if err != nil {
		return nil, err
	}
	paths, err := readWorkspacePathsLocked()
	if err != nil {
		return nil, err
	}
	kept := make([]string, 0, len(paths))
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		pAbs, absErr := filepath.Abs(p)
		if absErr == nil && pAbs == abs {
			continue
		}
		kept = append(kept, p)
	}
	normalized := normalizeWorkspacePaths(kept, true)
	file, err := workspaceFilePath()
	if err != nil {
		return nil, err
	}
	if err := jsonutil.WriteFile(file, normalized); err != nil {
		return nil, err
	}
	return normalized, nil
}

// Save 写回工作区路径列表（仅保存仍然存在的目录，去重）。
func (s *WorkspaceStore) Save(paths []string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	normalized := normalizeWorkspacePaths(paths, true)
	file, err := workspaceFilePath()
	if err != nil {
		return nil, err
	}
	if err := jsonutil.WriteFile(file, normalized); err != nil {
		return nil, err
	}
	return normalized, nil
}

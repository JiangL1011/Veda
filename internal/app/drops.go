package app

import (
	"errors"
	"os"
	"path/filepath"

	"veda/internal/files"
	"veda/internal/model"
)

// PendingFileDrop 是一次等待用户选择「复制还是移动」的拖拽导入。
type PendingFileDrop struct {
	Files     []string
	DestDir   string
	Workspace string
}

// ResolveDropDir 把落点给出的目录收敛成工作区内的真实目录，越界或已不存在时回到根目录。
func (a *App) ResolveDropDir(workspace, hintDir string) string {
	root, err := filepath.Abs(workspace)
	if err != nil {
		return workspace
	}
	if hintDir == "" {
		return root
	}
	candidate, err := filepath.Abs(hintDir)
	if err != nil || !files.IsSameOrInside(root, candidate) {
		return root
	}
	info, err := os.Stat(candidate)
	if err != nil || !info.IsDir() {
		return root
	}
	return candidate
}

// DragDropMode 读取全局拖拽处理方式，非法值回退 ask。
func (a *App) DragDropMode() string {
	settings, err := a.Settings()
	if err != nil {
		return model.DragDropAsk
	}
	switch settings.General.DragDropMode {
	case model.DragDropCopy:
		return model.DragDropCopy
	case model.DragDropMove:
		return model.DragDropMove
	default:
		return model.DragDropAsk
	}
}

// ApplyFileDrop 把 paths 复制或移动到 destDir，返回包含成功条目与失败原因的结果。
func (a *App) ApplyFileDrop(paths []string, destDir, workspace string, move bool) *model.FileDropOutcome {
	action := model.DragDropCopy
	if move {
		action = model.DragDropMove
	}
	result := files.ImportPathsInto(paths, destDir, move)
	outcome := &model.FileDropOutcome{
		DestDir:   destDir,
		Workspace: workspace,
		Action:    action,
		Imported:  result.Entries,
		Errors:    result.Errors,
	}
	for _, entry := range result.Entries {
		a.Allow(entry.Path)
	}
	if move {
		for _, p := range paths {
			if abs, err := filepath.Abs(p); err == nil {
				a.forgetAllowed(abs)
			}
		}
	}
	return outcome
}

func (a *App) RememberPendingDrop(windowID int, drop *PendingFileDrop) {
	if drop == nil {
		return
	}
	a.mu.Lock()
	a.pendingDrops[windowID] = drop
	a.mu.Unlock()
}

func (a *App) TakePendingDrop(windowID int) *PendingFileDrop {
	a.mu.Lock()
	defer a.mu.Unlock()
	drop, ok := a.pendingDrops[windowID]
	if !ok {
		return nil
	}
	delete(a.pendingDrops, windowID)
	return drop
}

// ResolveFileDrop 处理“复制/移动/取消”选择，返回落盘结果。
func (a *App) ResolveFileDrop(windowID int, action string) (*model.FileDropOutcome, error) {
	drop := a.TakePendingDrop(windowID)
	if drop == nil {
		return nil, errors.New("没有等待处理的拖拽文件")
	}
	if action == "cancel" {
		return nil, nil
	}
	if action != model.DragDropCopy && action != model.DragDropMove {
		a.RememberPendingDrop(windowID, drop)
		return nil, errors.New("无效的处理方式")
	}
	return a.ApplyFileDrop(drop.Files, drop.DestDir, drop.Workspace, action == model.DragDropMove), nil
}

// DroppedTargets 把系统拖入的路径转换为打开目标（文件或目录）。
func DroppedTargets(paths []string) []*model.OpenTarget {
	out := make([]*model.OpenTarget, 0, len(paths))
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		info, err := os.Stat(abs)
		if err != nil {
			continue
		}
		kind := "file"
		if info.IsDir() {
			kind = "directory"
		}
		out = append(out, &model.OpenTarget{Kind: kind, Path: abs})
	}
	return out
}

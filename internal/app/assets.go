package app

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"veda/internal/files"
	"veda/internal/model"
)

const maxImportedAssetBytes = 32 << 20

var numberedAssetName = regexp.MustCompile(`^(.*)\((\d+)\)$`)

func imageExtension(name, contentType string, data []byte) (string, error) {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".ico", ".avif", ".tif", ".tiff", ".svg":
		return ext, nil
	}
	kind := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	switch kind {
	case "image/png":
		return ".png", nil
	case "image/jpeg":
		return ".jpg", nil
	case "image/gif":
		return ".gif", nil
	case "image/webp":
		return ".webp", nil
	case "image/bmp":
		return ".bmp", nil
	case "image/x-icon", "image/vnd.microsoft.icon":
		return ".ico", nil
	case "image/avif":
		return ".avif", nil
	case "image/tiff":
		return ".tiff", nil
	case "image/svg+xml":
		return ".svg", nil
	}
	detected := http.DetectContentType(data)
	if detected != contentType {
		return imageExtension(name, detected, nil)
	}
	return "", errors.New("仅支持导入图片文件")
}

func safeAssetName(name, contentType string, data []byte) (string, error) {
	name = filepath.Base(strings.TrimSpace(name))
	if name == "" || name == "." {
		name = "image"
	}
	name, err := files.SanitizeChildName(name)
	if err != nil {
		return "", err
	}
	ext, err := imageExtension(name, contentType, data)
	if err != nil {
		return "", err
	}
	currentExt := filepath.Ext(name)
	if currentExt == "" {
		name += ext
	} else if strings.ToLower(currentExt) != ext {
		name = strings.TrimSuffix(name, currentExt) + ext
	}
	return name, nil
}

func uniqueAssetFile(dir, name string) (*os.File, string, error) {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	nextNumber := 1
	if match := numberedAssetName.FindStringSubmatch(base); match != nil {
		if parsed, err := strconv.Atoi(match[2]); err == nil {
			base = match[1]
			nextNumber = parsed + 1
		}
	}
	for i := 0; i < 10000; i++ {
		next := name
		if i > 0 {
			next = fmt.Sprintf("%s(%d)%s", base, nextNumber+i-1, ext)
		}
		file, err := os.OpenFile(filepath.Join(dir, next), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			return file, next, nil
		}
		if !os.IsExist(err) {
			return nil, "", err
		}
	}
	return nil, "", errors.New("无法生成唯一资源名称")
}

// AssetDirectory 计算文档对应的固定资源目录：
//   - 工作区窗口（workspacePath 非空）：<workspace>/.assets
//   - 非工作区窗口（workspacePath 为空）：<文档所在目录>/<文档名去扩展名>.assets
func (a *App) AssetDirectory(workspacePath, docPath string) (string, error) {
	if strings.TrimSpace(workspacePath) != "" {
		base, err := filepath.Abs(workspacePath)
		if err != nil {
			return "", err
		}
		dir := filepath.Join(base, ".assets")
		if !files.IsSameOrInside(base, dir) && dir != base {
			return "", errors.New("资源目录必须位于工作区内")
		}
		return dir, nil
	}
	if strings.TrimSpace(docPath) == "" {
		return "", errors.New("缺少文档路径")
	}
	docAbs, err := filepath.Abs(docPath)
	if err != nil {
		return "", err
	}
	docDir := filepath.Dir(docAbs)
	base := filepath.Base(docAbs)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" {
		stem = base
	}
	dir := filepath.Join(docDir, stem+".assets")
	if !files.IsSameOrInside(docDir, dir) && dir != docDir {
		return "", errors.New("资源目录必须位于文档目录内")
	}
	return dir, nil
}

// SaveAsset 保存图片资源并以 []byte 直接写入，返回 Markdown 中应使用的相对路径。
// workspacePath 是工作区窗口的工作区根，非工作区窗口传空字符串；docPath 是当前文档。
func (a *App) SaveAsset(workspacePath, docPath, name, contentType string, data []byte) (*model.ImportedAsset, error) {
	if len(data) == 0 {
		return nil, errors.New("图片内容为空")
	}
	if len(data) > maxImportedAssetBytes {
		return nil, errors.New("图片超过 32 MB")
	}
	name, err := safeAssetName(name, contentType, data)
	if err != nil {
		return nil, err
	}
	dir, err := a.AssetDirectory(workspacePath, docPath)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	file, savedName, err := uniqueAssetFile(dir, name)
	if err != nil {
		return nil, err
	}
	full := filepath.Join(dir, savedName)
	ok := false
	defer func() {
		_ = file.Close()
		if !ok {
			_ = os.Remove(full)
		}
	}()
	if _, err := file.Write(data); err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	ok = true
	a.Allow(full)
	fromDir := ""
	if strings.TrimSpace(docPath) != "" {
		abs, err := filepath.Abs(docPath)
		if err == nil {
			fromDir = filepath.Dir(abs)
		}
	}
	if fromDir == "" {
		if strings.TrimSpace(workspacePath) != "" {
			fromDir, _ = filepath.Abs(workspacePath)
		} else {
			fromDir = filepath.Dir(full)
		}
	}
	markdownPath := full
	if rel, relErr := filepath.Rel(fromDir, full); relErr == nil {
		markdownPath = rel
	}
	return &model.ImportedAsset{Name: savedName, Path: full, MarkdownPath: filepath.ToSlash(markdownPath)}, nil
}

// stripURLMeta 去掉 Markdown 图片地址里的 ?query 与 #hash 元数据，用于定位磁盘上的文件。
func stripURLMeta(src string) string {
	if i := strings.IndexAny(src, "?#"); i >= 0 {
		src = src[:i]
	}
	return src
}

// ResolveImagePath 解析文档里的图片相对路径并返回本地绝对路径。
func (a *App) ResolveImagePath(workspacePath, fromDir, src string) (string, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return "", errors.New("空路径")
	}
	if decoded, err := url.PathUnescape(src); err == nil {
		src = decoded
	}
	src = filepath.FromSlash(stripURLMeta(src))
	if filepath.IsAbs(src) {
		return filepath.Clean(src), nil
	}

	direct := filepath.Clean(filepath.Join(fromDir, src))
	if existingFile(direct) {
		return direct, nil
	}
	if strings.TrimSpace(workspacePath) != "" {
		root, err := filepath.Abs(workspacePath)
		if err == nil {
			candidate := filepath.Clean(filepath.Join(root, src))
			if existingFile(candidate) {
				return candidate, nil
			}
		}
		return direct, nil
	}
	// 兼容旧文档：非工作区窗口下沿父目录查找 assets/ 下的同名资源。
	if rel, err := filepath.Rel("assets", src); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		current, err := filepath.Abs(fromDir)
		if err == nil {
			for {
				candidate := filepath.Join(current, "assets", rel)
				if existingFile(candidate) {
					return candidate, nil
				}
				parent := filepath.Dir(current)
				if parent == current {
					break
				}
				current = parent
			}
		}
	}
	return direct, nil
}

func existingFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// ReadMedia 读取图片/SVG/视频文件字节与 MIME 类型。
func (a *App) ReadMedia(path string) ([]byte, string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, "", err
	}
	kind := files.Classify(abs, false)
	if kind != files.KindImage && kind != files.KindSVG && kind != files.KindVideo {
		return nil, "", errors.New("不支持的媒体类型")
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, "", err
	}
	if info.IsDir() {
		return nil, "", errors.New("不能读取目录")
	}
	if info.Size() > 512<<20 {
		return nil, "", errors.New("媒体文件过大")
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, "", err
	}
	return data, files.MimeForExt(abs), nil
}

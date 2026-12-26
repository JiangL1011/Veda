package app

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"veda/internal/files"
)

// PreviewScheme 是 HTML 预览使用的自定义协议。
const PreviewScheme = "veda-preview"

// previewAssetTypes 是预览页面允许加载的资源类型白名单。
var previewAssetTypes = map[string]string{
	".html":        "text/html; charset=utf-8",
	".htm":         "text/html; charset=utf-8",
	".xhtml":       "application/xhtml+xml; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".js":          "text/javascript; charset=utf-8",
	".mjs":         "text/javascript; charset=utf-8",
	".cjs":         "text/javascript; charset=utf-8",
	".json":        "application/json; charset=utf-8",
	".map":         "application/json; charset=utf-8",
	".webmanifest": "application/manifest+json; charset=utf-8",
	".txt":         "text/plain; charset=utf-8",
	".csv":         "text/csv; charset=utf-8",
	".xml":         "application/xml; charset=utf-8",
	".wasm":        "application/wasm",
	".woff":        "font/woff",
	".woff2":       "font/woff2",
	".ttf":         "font/ttf",
	".otf":         "font/otf",
	".eot":         "application/vnd.ms-fontobject",
	".png":         "image/png",
	".jpg":         "image/jpeg",
	".jpeg":        "image/jpeg",
	".gif":         "image/gif",
	".webp":        "image/webp",
	".avif":        "image/avif",
	".bmp":         "image/bmp",
	".ico":         "image/x-icon",
	".tif":         "image/tiff",
	".tiff":        "image/tiff",
	".svg":         "image/svg+xml",
	".mp4":         "video/mp4",
	".webm":        "video/webm",
	".mov":         "video/quicktime",
	".m4v":         "video/quicktime",
	".ogv":         "video/ogg",
	".mp3":         "audio/mpeg",
	".m4a":         "audio/mp4",
	".wav":         "audio/wav",
	".ogg":         "audio/ogg",
	".oga":         "audio/ogg",
	".flac":        "audio/flac",
	".pdf":         "application/pdf",
}

// PreviewSession 绑定一次 HTML 预览的资源根目录与所属窗口。
type PreviewSession struct {
	Token     string
	Root      string
	Workspace string
	Path      string
	WindowID  int
	Created   time.Time
}

// PreviewKeyEvent 是预览页面转发上来的快捷键事件。
type PreviewKeyEvent struct {
	Key   string `json:"key"`
	Code  string `json:"code"`
	Meta  bool   `json:"metaKey"`
	Ctrl  bool   `json:"ctrlKey"`
	Alt   bool   `json:"altKey"`
	Shift bool   `json:"shiftKey"`
}

// SetPreviewKeyHandler 注册预览页面快捷键回调（由 UI 层设置）。
func (a *App) SetPreviewKeyHandler(fn func(session *PreviewSession, ev PreviewKeyEvent)) {
	a.mu.Lock()
	a.onPreviewKey = fn
	a.mu.Unlock()
}

func previewRoot(workspacePath, abs string) string {
	dir := filepath.Dir(abs)
	workspace := strings.TrimSpace(workspacePath)
	if workspace == "" {
		return dir
	}
	root, err := filepath.Abs(workspace)
	if err != nil {
		return dir
	}
	if files.IsSameOrInside(root, abs) && abs != root {
		return root
	}
	return dir
}

// PreviewURL 返回在 WebView 中渲染 HTML 文件时使用的自定义协议地址。
func (a *App) PreviewURL(windowID int, workspacePath, path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", errors.New("不能预览目录")
	}
	root := previewRoot(workspacePath, abs)
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", err
	}
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf[:])
	a.mu.Lock()
	a.previewSeq++
	session := &PreviewSession{
		Token:     token,
		Root:      root,
		Workspace: workspacePath,
		Path:      abs,
		WindowID:  windowID,
		Created:   time.Now(),
	}
	a.preview[token] = session
	a.mu.Unlock()
	return PreviewScheme + "://localhost/" + token + "/" + escapeURLPath(filepath.ToSlash(rel)), nil
}

func escapeURLPath(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = escapePathSegment(part)
	}
	return strings.Join(parts, "/")
}

func escapePathSegment(s string) string {
	const hexDigits = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '%' || c == '#' || c == '?' || c == '&' || c < 0x20 || c == 0x7f {
			b.WriteByte('%')
			b.WriteByte(hexDigits[c>>4])
			b.WriteByte(hexDigits[c&15])
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// ReleasePreview 释放一个预览会话（HTML 标签页关闭时调用）。
func (a *App) ReleasePreview(token string) {
	if token == "" {
		return
	}
	a.mu.Lock()
	delete(a.preview, token)
	a.mu.Unlock()
}

// ReleaseWindowPreviews 释放某窗口的所有预览会话。
func (a *App) ReleaseWindowPreviews(windowID int) {
	a.mu.Lock()
	for token, session := range a.preview {
		if session.WindowID == windowID {
			delete(a.preview, token)
		}
	}
	a.mu.Unlock()
}

// previewBridge 注入到预览 HTML 的快捷键桥脚本，token 绑定到当前预览会话。
func previewBridge(token string) string {
	return `<script>//<![CDATA[
(function () {
  if (window.__vedaPreviewBridge) { return; }
  window.__vedaPreviewBridge = true;
  window.addEventListener("keydown", function (event) {
    if (!event.metaKey && !event.ctrlKey && !event.altKey) { return; }
    try {
      fetch("/__veda-key/` + token + `", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        keepalive: true,
        body: JSON.stringify({
          key: event.key, code: event.code,
          metaKey: event.metaKey, ctrlKey: event.ctrlKey,
          altKey: event.altKey, shiftKey: event.shiftKey
        })
      }).catch(function () {});
    } catch (err) {}
  }, true);
})();
//]]></script>`
}

func injectPreviewBridge(page []byte, token string) []byte {
	bridge := []byte(previewBridge(token))
	out := make([]byte, 0, len(page)+len(bridge))
	if at := lastIndexFoldASCII(page, "</body>"); at >= 0 {
		out = append(out, page[:at]...)
		out = append(out, bridge...)
		return append(out, page[at:]...)
	}
	out = append(out, page...)
	return append(out, bridge...)
}

func lastIndexFoldASCII(data []byte, needle string) int {
	for i := len(data) - len(needle); i >= 0; i-- {
		if hasFoldASCII(data[i:], needle) {
			return i
		}
	}
	return -1
}

func hasFoldASCII(data []byte, needle string) bool {
	for i := 0; i < len(needle); i++ {
		if lowerASCII(data[i]) != needle[i] {
			return false
		}
	}
	return true
}

func lowerASCII(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

func isPreviewHTML(contentType string) bool {
	return strings.HasPrefix(contentType, "text/html") || strings.HasPrefix(contentType, "application/xhtml+xml")
}

// withinDir 判断 full 是否仍位于 root 内，拦住 ../ 逃逸。
func withinDir(root, full string) bool {
	return files.IsSameOrInside(root, full)
}

// PreviewHandler 返回注册到 mygo.Protocol 的预览协议处理器。
func (a *App) PreviewHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/__veda-key/") {
			a.handlePreviewKey(w, r)
			return
		}
		token, rel, err := parsePreviewRequestPath(r.URL.Path)
		if err != nil {
			http.Error(w, "bad preview path", http.StatusBadRequest)
			return
		}
		a.mu.Lock()
		session := a.preview[token]
		a.mu.Unlock()
		if session == nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		full := filepath.Clean(filepath.Join(session.Root, filepath.FromSlash(rel)))
		if !withinDir(session.Root, full) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		info, err := os.Stat(full)
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		contentType, ok := previewAssetTypes[strings.ToLower(filepath.Ext(full))]
		if !ok {
			http.Error(w, "unsupported", http.StatusUnsupportedMediaType)
			return
		}
		f, err := os.Open(full)
		if err != nil {
			http.Error(w, "unreadable", http.StatusInternalServerError)
			return
		}
		defer f.Close()
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if isPreviewHTML(contentType) {
			page, err := io.ReadAll(f)
			if err != nil {
				http.Error(w, "unreadable", http.StatusInternalServerError)
				return
			}
			http.ServeContent(w, r, info.Name(), info.ModTime(), bytes.NewReader(injectPreviewBridge(page, token)))
			return
		}
		http.ServeContent(w, r, info.Name(), info.ModTime(), f)
	})
}

func parsePreviewRequestPath(requestPath string) (string, string, error) {
	rest := strings.TrimPrefix(requestPath, "/")
	separator := strings.IndexByte(rest, '/')
	if separator <= 0 || separator == len(rest)-1 {
		return "", "", errors.New("预览路径不完整")
	}
	token := rest[:separator]
	if len(token) != 32 {
		return "", "", errors.New("预览令牌无效")
	}
	return token, rest[separator+1:], nil
}

func (a *App) handlePreviewKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	token := strings.TrimPrefix(r.URL.Path, "/__veda-key/")
	a.mu.Lock()
	session := a.preview[token]
	handler := a.onPreviewKey
	a.mu.Unlock()
	if session == nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 16<<10))
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var ev PreviewKeyEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if len(ev.Key) > 32 {
		ev.Key = ev.Key[:32]
	}
	if len(ev.Code) > 32 {
		ev.Code = ev.Code[:32]
	}
	if ev.Key == "" && ev.Code == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if handler != nil {
		handler(session, ev)
	}
	w.WriteHeader(http.StatusNoContent)
}

package ui

import (
	"log"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"veda/internal/app"
)

// previewWebView 是一个窗口内共享的预览 WebView 句柄。
type previewWebView struct {
	native       ui.NativeWebView
	page         *mygo.Page
	loadURL      func(rawURL string) error // 测试替身用来模拟创建后的首次加载
	reload       func() error
	destroy      func()
	sessionState func() ([]byte, error)
}

func (d *DocState) htmlPreviewView() {
	// 仅当标签处于活动、只读、预览模式且已加载时，才把窗口 WebView 切到该标签。
	ui.Watch(func() bool {
		return d.tabs.active.Get() == d.path && d.loaded.Get() && d.isHTML && !d.editing.Get() && d.previewMode.Get()
	}, func(want, _ bool) {
		if want {
			d.ensurePreview()
		}
	})
	ui.Dynamic(func() {
		state := d.previewState.Get()
		owner := d.w.previewOwnerSig.Get()
		view := d.w.previewViewSig.Get()
		switch state {
		case previewNone, previewLoading:
			ui.Column().Style(centerCol).Children(func() {
				ui.Text(d.w.tr("editor.loading")).Style(mutedText)
			})
		case previewFailed:
			ui.Column().Style(centerCol, s.Padding(24), s.Gap(10)).Children(func() {
				ui.Text(d.w.tr("editor.previewFailed")).Style(s.TextColor(s.Palette.Danger))
				ui.Text(func() string { return d.previewErr.Get() }).Style(mutedText)
				ui.Button(d.w.tr("editor.previewHtml")).OnClick(func() {
					d.retryPreview()
				})
			})
		case previewLive:
			if owner == d.path && view != nil {
				ui.WebView(view).Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Radius(0))
			} else {
				ui.Column().Style(centerCol).Children(func() {
					ui.Text(d.w.tr("editor.loading")).Style(mutedText)
				})
			}
		}
	})
}

func (d *DocState) ensurePreview() {
	d.w.ensurePreviewFor(d)
}

func (d *DocState) retryPreview() {
	d.destroyPreview()
	d.previewState.Set(previewNone)
	d.ensurePreview()
}

func (d *DocState) preparePreviewURL() (rawURL, token string, err error) {
	if d.previewToken != "" && d.previewURL != "" {
		return d.previewURL, d.previewToken, nil
	}
	ws := d.w.workspace.Peek()
	wsPath := ""
	if ws != nil && ws.target.Kind == "directory" && d.workspacePath() != "" {
		wsPath = ws.target.Path
	}
	rawURL, err = d.app.PreviewURL(d.w.id, wsPath, d.path)
	if err != nil {
		return "", "", err
	}
	d.previewToken = previewTokenOf(rawURL)
	d.previewURL = rawURL
	return rawURL, d.previewToken, nil
}

// ensurePreviewFor 让窗口唯一的 WebView 显示 d 的预览。
// 切换到另一个 HTML 标签时先保存旧页面的 SessionState，再销毁当前 WebView
// 并用目标标签保存的状态重建，从而保留滚动位置与表单字段。
func (w *WindowState) ensurePreviewFor(d *DocState) {
	if d == nil || d.closed {
		return
	}
	if w.previewHandle != nil && w.previewOwner == d.path && d.previewToken != "" {
		if d.previewState.Peek() == previewNone {
			d.previewState.Set(previewLive)
		}
		return
	}
	rawURL, token, err := d.preparePreviewURL()
	if err != nil {
		d.previewErr.Set(err.Error())
		d.previewState.Set(previewFailed)
		return
	}
	if old := w.previewOwnerDoc(); old != nil && old != d {
		if w.previewHandle != nil && w.previewOwner == old.path {
			w.saveCurrentPreviewState()
		}
		if old.previewState.Peek() != previewNone {
			old.previewState.Set(previewNone)
		}
	}
	w.destroyPreviewHandle()
	d.previewErr.Set("")
	d.previewState.Set(previewLoading)
	state := append([]byte(nil), d.previewSessionState...)
	handle, err := w.createWebView(rawURL, token, state)
	if err != nil {
		d.previewErr.Set(err.Error())
		d.previewState.Set(previewFailed)
		return
	}
	w.previewHandle = handle
	w.previewViewSig.Set(handle.native)
	w.previewCrashes = 0
	w.setPreviewToken(token)
	w.previewOwner = d.path
	w.previewOwnerSig.Set(d.path)
	if handle.loadURL != nil {
		if err := handle.loadURL(rawURL); err != nil {
			w.destroyPreviewHandle()
			d.previewErr.Set(err.Error())
			d.previewState.Set(previewFailed)
		}
	}
}

// saveCurrentPreviewState 把当前所属标签页面的 SessionState 存到该标签上。
func (w *WindowState) saveCurrentPreviewState() {
	if w.previewHandle == nil || w.previewHandle.sessionState == nil {
		return
	}
	old := w.previewOwnerDoc()
	if old == nil || old.closed || old.previewState.Peek() != previewLive {
		return
	}
	state, err := w.previewHandle.sessionState()
	if err != nil || len(state) == 0 {
		return
	}
	old.previewSessionState = state
}

// reloadPreview 在当前 WebView 上重新加载 d 的预览，不重建原生视图。
func (d *DocState) reloadPreview() {
	if d == nil || d.closed {
		return
	}
	if d.w.previewHandle == nil || d.w.previewOwner != d.path || d.w.previewHandle.reload == nil {
		d.destroyPreview()
		d.ensurePreview()
		return
	}
	d.previewErr.Set("")
	d.previewState.Set(previewLoading)
	if err := d.w.previewHandle.reload(); err != nil {
		d.previewErr.Set(err.Error())
		d.previewState.Set(previewFailed)
	}
}

func (w *WindowState) previewOwnerDoc() *DocState {
	if w.previewOwner == "" {
		return nil
	}
	ws := w.workspace.Peek()
	if ws == nil || ws.tabs == nil {
		return nil
	}
	return ws.tabs.docs[w.previewOwner]
}

func (w *WindowState) currentPreviewToken() string {
	w.previewTokenMu.Lock()
	defer w.previewTokenMu.Unlock()
	return w.previewToken
}

func (w *WindowState) setPreviewToken(token string) {
	w.previewTokenMu.Lock()
	w.previewToken = token
	w.previewTokenMu.Unlock()
}

func (w *WindowState) previewPageCurrent(page *mygo.Page) bool {
	return page != nil && w.previewHandle != nil && w.previewHandle.page == page
}

func (w *WindowState) previewURLMatches(rawURL string) bool {
	token := w.currentPreviewToken()
	if token == "" || rawURL == "about:blank" {
		return false
	}
	return strings.Contains(rawURL, "/"+token+"/") || strings.Contains(rawURL, "/__veda-key/"+token)
}

func (w *WindowState) markPreviewLive() {
	d := w.previewOwnerDoc()
	if d == nil || d.closed {
		return
	}
	w.previewCrashes = 0
	if d.previewErr.Peek() != "" {
		d.previewErr.Set("")
	}
	if d.previewState.Peek() != previewLive {
		d.previewState.Set(previewLive)
	}
}

func (w *WindowState) markPreviewFailed(msg string) {
	d := w.previewOwnerDoc()
	if d == nil || d.closed {
		return
	}
	d.previewErr.Set(msg)
	d.previewState.Set(previewFailed)
}

func (w *WindowState) recoverPreview(page *mygo.Page, reason string) {
	if !w.previewPageCurrent(page) {
		return
	}
	d := w.previewOwnerDoc()
	if d == nil || d.closed {
		return
	}
	w.previewCrashes++
	if w.previewCrashes > 1 {
		w.markPreviewFailed(reason)
		return
	}
	log.Printf("veda: preview render process gone: %s", reason)
	d.previewErr.Set("")
	d.previewState.Set(previewLoading)
	if w.previewHandle != nil && w.previewHandle.reload != nil {
		if err := w.previewHandle.reload(); err != nil {
			w.markPreviewFailed(err.Error())
		}
	}
}

// destroyPreviewHandle 销毁窗口唯一的预览 WebView；幂等。
func (w *WindowState) destroyPreviewHandle() {
	if w.previewHandle != nil {
		if w.previewHandle.destroy != nil {
			w.previewHandle.destroy()
		}
		w.previewHandle = nil
	}
	w.setPreviewToken("")
	w.previewCrashes = 0
	w.previewOwner = ""
	if w.previewOwnerSig != nil {
		w.previewOwnerSig.Set("")
	}
	if w.previewViewSig != nil {
		w.previewViewSig.Set(nil)
	}
}

func previewTokenOf(rawURL string) string {
	rest := strings.TrimPrefix(rawURL, app.PreviewScheme+"://localhost/")
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		return rest[:i]
	}
	return rest
}

func (w *WindowState) previewSession() *mygo.Session {
	if w.previewWebSession == nil {
		w.previewWebSession = mygo.NewEphemeralSession()
	}
	return w.previewWebSession
}

func (w *WindowState) createWebView(rawURL, token string, sessionState []byte) (*previewWebView, error) {
	if w.newWebView != nil {
		return w.newWebView(rawURL, token, sessionState)
	}
	if w.win == nil {
		return nil, errPreviewNoWindow
	}
	v, err := w.win.NewWebView(mygo.WebViewOptions{
		URL:             rawURL,
		BackgroundColor: themeBackgroundCSS,
		Page: mygo.PageOptions{
			Untrusted:    true,
			Session:      w.previewSession(),
			SessionState: sessionState,
		},
	})
	if err != nil {
		return nil, err
	}
	page := v.Page()
	if page != nil {
		page.SetPermissionHandler(func(mygo.PermissionRequest) bool { return false })
		page.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
			// target="_blank" 或 window.open() 的外部链接交给系统浏览器。
			if req.UserInitiated && isExternalPreviewURL(req.URL) {
				_ = w.app.OpenURL(req.URL)
			}
			return nil
		})
		page.OnWillNavigate(func(e *mygo.NavigateEvent) {
			allow, external := previewNavigationAction(e.URL, w.currentPreviewToken())
			if allow {
				return
			}
			if external && e.UserInitiated {
				_ = w.app.OpenURL(e.URL)
			}
			e.PreventDefault()
		})
		markLoaded := func() {
			if w.previewPageCurrent(page) && w.previewURLMatches(page.URL()) {
				w.markPreviewLive()
			}
		}
		page.OnDOMReady(markLoaded)
		page.OnDidFinishLoad(markLoaded)
		page.OnDidFailLoad(func(e *mygo.LoadError) {
			if e == nil || !w.previewPageCurrent(page) {
				return
			}
			if w.previewURLMatches(e.URL) {
				w.markPreviewFailed(e.Error())
			}
		})
		page.OnRenderProcessGone(func(reason string) {
			w.recoverPreview(page, reason)
		})
	}
	handle := &previewWebView{
		native: v,
		page:   page,
		reload: func() error {
			if page != nil {
				page.ReloadIgnoringCache()
			}
			return nil
		},
		destroy: v.Destroy,
		sessionState: func() ([]byte, error) {
			if page == nil {
				return nil, errPreviewNoWindow
			}
			return page.SessionState()
		},
	}
	return handle, nil
}

// previewNavigationAction 判断预览页发起的导航：允许同一预览会话内的相对/自定义协议
// 导航（Windows 上 WebView2 可能把自定义协议改写成 http://<scheme>.localhost/ 形式）；
// 其他地址阻止，其中外部链接由调用方交给系统浏览器。
func previewNavigationAction(rawURL, token string) (allow, external bool) {
	if rawURL == "about:blank" {
		return true, false
	}
	if strings.Contains(rawURL, "/"+token+"/") || strings.Contains(rawURL, "/__veda-key/"+token) {
		return true, false
	}
	return false, isExternalPreviewURL(rawURL)
}

func isExternalPreviewURL(rawURL string) bool {
	lower := strings.ToLower(strings.TrimSpace(rawURL))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:")
}

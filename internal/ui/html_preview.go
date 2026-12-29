package ui

import (
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"veda/internal/app"
)

func (d *DocState) htmlPreviewView() {
	// 仅当标签处于活动、只读、预览模式且已加载时才懒创建 WebView。
	ui.Watch(func() bool {
		return d.tabs.active.Get() == d.path && d.loaded.Get() && d.isHTML && !d.editing.Get() && d.previewMode.Get()
	}, func(want, _ bool) {
		if want {
			d.ensurePreview()
		}
	})
	ui.DynamicOn(func() int { return d.previewState.Get() }, func(state int) {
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
					d.destroyPreview()
					d.previewState.Set(previewNone)
					d.ensurePreview()
				})
			})
		case previewLive:
			if v := d.webView.Peek(); v != nil {
				ui.WebView(v).Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Radius(0))
			} else {
				ui.Column().Style(centerCol).Children(func() {
					ui.Text(d.w.tr("editor.loading")).Style(mutedText)
				})
			}
		}
	})
}

func (d *DocState) ensurePreview() {
	if d.closed {
		return
	}
	if state := d.previewState.Peek(); state == previewLive || state == previewLoading {
		return
	}
	ws := d.w.workspace.Peek()
	wsPath := ""
	if ws != nil && ws.target.Kind == "directory" && d.workspacePath() != "" {
		wsPath = ws.target.Path
	}
	rawURL, err := d.app.PreviewURL(d.w.id, wsPath, d.path)
	if err != nil {
		d.previewErr.Set(err.Error())
		d.previewState.Set(previewFailed)
		return
	}
	token := previewTokenOf(rawURL)
	d.previewState.Set(previewLoading)
	view, destroy, err := d.w.createWebView(rawURL, token)
	if err != nil {
		d.previewErr.Set(err.Error())
		d.previewState.Set(previewFailed)
		return
	}
	d.previewToken = token
	d.webViewDestroy = destroy
	d.webView.Set(view)
	d.previewState.Set(previewLive)
}

func previewTokenOf(rawURL string) string {
	rest := strings.TrimPrefix(rawURL, app.PreviewScheme+"://localhost/")
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		return rest[:i]
	}
	return rest
}

func (w *WindowState) createWebView(rawURL, token string) (view ui.NativeWebView, destroy func(), err error) {
	if w.newWebView != nil {
		return w.newWebView(rawURL, token)
	}
	if w.win == nil {
		return nil, nil, errPreviewNoWindow
	}
	v, err := w.win.NewWebView(mygo.WebViewOptions{
		URL:             rawURL,
		BackgroundColor: themeBackgroundCSS,
		Page:            mygo.PageOptions{Untrusted: true},
	})
	if err != nil {
		return nil, nil, err
	}
	if page := v.Page(); page != nil {
		page.SetPermissionHandler(func(mygo.PermissionRequest) bool { return false })
		page.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
			// target="_blank" 或 window.open() 的外部链接交给系统浏览器。
			if req.UserInitiated && isExternalPreviewURL(req.URL) {
				_ = w.app.OpenURL(req.URL)
			}
			return nil
		})
		page.OnWillNavigate(func(e *mygo.NavigateEvent) {
			allow, external := previewNavigationAction(e.URL, token)
			if allow {
				return
			}
			if external && e.UserInitiated {
				_ = w.app.OpenURL(e.URL)
			}
			e.PreventDefault()
		})
	}
	return v, v.Destroy, nil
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

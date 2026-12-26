package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func previewPath(t *testing.T, rawURL string) string {
	t.Helper()
	if !strings.HasPrefix(rawURL, PreviewScheme+"://localhost/") {
		t.Fatalf("unexpected preview URL: %q", rawURL)
	}
	return "/" + strings.TrimPrefix(rawURL, PreviewScheme+"://localhost/")
}

func TestPreviewURLUsesWorkspaceRootAndServesAssets(t *testing.T) {
	a := newTestApp(t)
	workspace := t.TempDir()
	docs := filepath.Join(workspace, "docs")
	writeFile(t, filepath.Join(docs, "page.html"), "<html><body><link rel=\"stylesheet\" href=\"style.css\"></body></html>")
	writeFile(t, filepath.Join(docs, "style.css"), "body{}")
	writeFile(t, filepath.Join(docs, "notes.secret"), "hidden")

	rawURL, err := a.PreviewURL(1, workspace, filepath.Join(docs, "page.html"))
	if err != nil {
		t.Fatal(err)
	}
	handler := a.PreviewHandler()

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, previewPath(t, rawURL), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("page status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("content type = %q", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "style.css") || !strings.Contains(body, "__vedaPreviewBridge") || !strings.Contains(body, "/__veda-key/") {
		t.Fatalf("bridge not injected: %s", body)
	}

	// 同根目录下的第二份资源可用（先注册另一个预览或直接复用该 token 的相对路径）。
	prefix := previewPath(t, rawURL)
	dirPrefix := prefix[:strings.LastIndexByte(prefix, '/')+1]
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, dirPrefix+"style.css", nil))
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/css") {
		t.Fatalf("style: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, dirPrefix+"notes.secret", nil))
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("secret status = %d", rec.Code)
	}
}

func TestPreviewHandlerRejectsUnknownTokenAndEscapes(t *testing.T) {
	a := newTestApp(t)
	workspace := t.TempDir()
	page := filepath.Join(workspace, "page.html")
	writeFile(t, page, "<html></html>")
	writeFile(t, filepath.Join(filepath.Dir(workspace), "outside.txt"), "x")

	handler := a.PreviewHandler()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/"+strings.Repeat("a", 32)+"/page.html", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unknown token status = %d", rec.Code)
	}

	rawURL, err := a.PreviewURL(1, workspace, page)
	if err != nil {
		t.Fatal(err)
	}
	prefix := previewPath(t, rawURL)
	token := strings.Split(strings.TrimPrefix(prefix, "/"), "/")[0]
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/"+token+"/../outside.txt", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("escape status = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, previewPath(t, rawURL), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("allowed status = %d", rec.Code)
	}
}

func TestPreviewNonWorkspaceRootAndBridgeKeyAuth(t *testing.T) {
	a := newTestApp(t)
	dir := t.TempDir()
	page := filepath.Join(dir, "leaf.html")
	writeFile(t, page, "<html><body></body></html>")

	rawURL, err := a.PreviewURL(9, "", page)
	if err != nil {
		t.Fatal(err)
	}
	prefix := previewPath(t, rawURL)
	token := strings.Split(strings.TrimPrefix(prefix, "/"), "/")[0]

	var gotEvent *PreviewKeyEvent
	var gotWindow int
	a.SetPreviewKeyHandler(func(s *PreviewSession, ev PreviewKeyEvent) {
		gotEvent = &ev
		gotWindow = s.WindowID
	})
	payload, _ := json.Marshal(PreviewKeyEvent{Key: "f", Code: "KeyF", Meta: true})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/__veda-key/"+token, strings.NewReader(string(payload)))
	a.PreviewHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("bridge status = %d", rec.Code)
	}
	if gotEvent == nil || gotEvent.Key != "f" || !gotEvent.Meta || gotWindow != 9 {
		t.Fatalf("bridge event: %+v window %d", gotEvent, gotWindow)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/__veda-key/deadbeef", strings.NewReader(string(payload)))
	a.PreviewHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("bad bridge token status = %d", rec.Code)
	}
}

func TestPreviewURLFallsBackToFileDirOutsideWorkspace(t *testing.T) {
	a := newTestApp(t)
	workspace := t.TempDir()
	other := t.TempDir()
	page := filepath.Join(other, "leaf.html")
	if err := os.WriteFile(page, []byte("<html></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	rawURL, err := a.PreviewURL(1, workspace, page)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	a.PreviewHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, previewPath(t, rawURL), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("fallback root status = %d", rec.Code)
	}
	// 释放后无法再访问。
	a.ReleaseWindowPreviews(1)
	rec = httptest.NewRecorder()
	a.PreviewHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, previewPath(t, rawURL), nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("released token status = %d", rec.Code)
	}
}

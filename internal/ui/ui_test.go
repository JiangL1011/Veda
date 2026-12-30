package ui

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"veda/internal/app"
	"veda/internal/model"
)

func withHome(t *testing.T) *app.App {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return app.New(func() string { return "1.2.3" })
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newTestUI(t *testing.T) (*UI, *app.App) {
	t.Helper()
	a := withHome(t)
	u := New(a)
	return u, a
}

func assertClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
	if e := tt.StaticEffects(); len(e) > 0 {
		t.Errorf("static effects: %v", e)
	}
}

func TestLaunchViewAndOpenFolder(t *testing.T) {
	u, _ := newTestUI(t)
	w := newWindowState(u, nil, 1)
	tt := ui.NewTester(func() { w.view() }, 960, 640)
	if !tt.HasText("搜索工作区") {
		t.Fatal("launch search box missing")
	}
	for _, label := range []string{"打开", "新建工作区", "新建临时文档"} {
		if !tt.HasText(label) {
			t.Fatalf("launch button %q missing, texts=%v", label, tt.Texts())
		}
	}
	assertClean(t, tt)

	root := t.TempDir()
	writeFile(t, filepath.Join(root, "note.md"), "# Note")
	writeFile(t, filepath.Join(root, "sub", "deep.txt"), "deep")
	u.pickFolder = func(*mygo.Window) (*model.OpenTarget, error) {
		return &model.OpenTarget{Kind: "directory", Path: root}, nil
	}
	if err := tt.Click("打开"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("打开文件夹"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("note.md") {
		t.Fatalf("tree missing note.md, texts=%v", tt.Texts())
	}
	if !tt.HasText("sub") {
		t.Fatalf("tree missing sub, texts=%v", tt.Texts())
	}
	// 展开目录。
	if err := tt.Click("sub"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("deep.txt") {
		t.Fatalf("expanded tree missing deep.txt, texts=%v", tt.Texts())
	}
	assertClean(t, tt)
}

func TestNonWorkspaceDocOpenReadonlyAndSave(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "note.md")
	writeFile(t, file, "# Title\n\nHello")
	w := newWindowState(u, &model.OpenTarget{Kind: "file", Path: file}, 1)
	ws := w.workspace.Peek()
	d := ws.tabs.docs[file]
	if d == nil {
		t.Fatal("doc not opened")
	}
	if !d.loaded.Peek() {
		t.Fatal("doc should load synchronously in tester")
	}
	if d.editing.Peek() {
		t.Fatal("autoReadonly should open document locked")
	}
	tt := ui.NewTester(func() { w.view() }, 1000, 700)
	if !tt.HasText("note.md") {
		t.Fatalf("header filename missing, texts=%v", tt.Texts())
	}
	assertClean(t, tt)
	// 点击锁切换到编辑模式。
	if err := tt.Click("切换为编辑"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !d.editing.Peek() {
		t.Fatal("clicking lock should enable editing")
	}
	if !tt.HasText("切换为只读") {
		t.Fatalf("lock label should change, texts=%v", tt.Texts())
	}
	// 模拟编辑并直接保存（自动保存定时器在真实窗口中生效）。
	d.doc.InsertText(" world")
	d.markDirty()
	if err := d.SaveNow(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(raw); got != "# Title\n\nHello world" {
		t.Fatalf("saved markdown = %q", got)
	}
	assertClean(t, tt)
}

func TestTreeInlineRenameCreateDelete(t *testing.T) {
	u, _ := newTestUI(t)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.md"), "a")
	w := newWindowState(u, &model.OpenTarget{Kind: "directory", Path: root}, 1)
	tt := ui.NewTester(func() { w.view() }, 1100, 760)
	if !tt.HasText("a.md") {
		t.Fatalf("missing a.md, texts=%v", tt.Texts())
	}
	tree := w.workspace.Peek().tree
	// 重命名。
	tree.startRename(model.FileEntry{Name: "a.md", Path: filepath.Join(root, "a.md")})
	tree.renameName.Set("b.md")
	tree.commitRename(filepath.Join(root, "a.md"))
	tt.Frame()
	if _, err := os.Stat(filepath.Join(root, "b.md")); err != nil {
		t.Fatalf("rename failed: %v", err)
	}
	if !tt.HasText("b.md") {
		t.Fatalf("tree did not refresh after rename, texts=%v", tt.Texts())
	}
	// 新建文件并自动打开标签。
	tree.startCreate(root, "document")
	tree.createName.Set("new.md")
	tree.commitCreate(root, "document")
	tt.Frame()
	if _, err := os.Stat(filepath.Join(root, "new.md")); err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if !tt.HasText("new.md") {
		t.Fatalf("new.md missing from UI, texts=%v", tt.Texts())
	}
	// 删除确认弹窗。
	entry, _ := u.App.Stat(filepath.Join(root, "a.md"))
	_ = entry
	target := model.FileEntry{Name: "b.md", Path: filepath.Join(root, "b.md")}
	tree.deleteTarget.Set(&target)
	tt.Frame()
	if !tt.HasText("删除文件") {
		t.Fatalf("delete dialog missing, texts=%v", tt.Texts())
	}
	if err := tt.Click("永久删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, err := os.Stat(target.Path); !os.IsNotExist(err) {
		t.Fatalf("file should be deleted, err=%v", err)
	}
	assertClean(t, tt)
}

func TestHTMLPreviewLifecycleSingleWebViewReuse(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	html1 := filepath.Join(dir, "one.html")
	html2 := filepath.Join(dir, "two.html")
	writeFile(t, html1, "<html><body>one</body></html>")
	writeFile(t, html2, "<html><body>two</body></html>")
	w := newWindowState(u, &model.OpenTarget{Kind: "file", Path: html1}, 1)
	ws := w.workspace.Peek()
	ws.tabs.openFile(html2) // 活动标签为 two.html

	created, loaded, reloaded, destroyed := 0, 0, 0, 0
	var urls []string
	var states [][]byte
	w.newWebView = func(rawURL, token string, sessionState []byte) (*previewWebView, error) {
		created++
		states = append(states, append([]byte(nil), sessionState...))
		return &previewWebView{
			native: &ui.TestWebView{},
			loadURL: func(rawURL string) error {
				loaded++
				urls = append(urls, rawURL)
				w.markPreviewLive()
				return nil
			},
			reload: func() error {
				reloaded++
				w.markPreviewLive()
				return nil
			},
			destroy: func() { destroyed++ },
			sessionState: func() ([]byte, error) {
				return []byte("state:" + w.previewOwner), nil
			},
		}, nil
	}
	tt := ui.NewTester(func() { w.view() }, 1000, 700)
	tt.Frame()
	if created != 1 {
		t.Fatalf("only active HTML tab should create a webview, created=%d", created)
	}
	if loaded != 1 || destroyed != 0 {
		t.Fatalf("initial load loaded=%d destroyed=%d", loaded, destroyed)
	}

	// 切换到第一个 HTML 标签：保存旧页状态并重建唯一 WebView。
	ws.tabs.activate(html1)
	tt.Frame()
	if created != 2 || loaded != 2 || destroyed != 1 {
		t.Fatalf("switching HTML tab should recreate webview, created=%d loaded=%d destroyed=%d", created, loaded, destroyed)
	}
	if len(urls) != 2 || !strings.Contains(urls[1], "/one.html") {
		t.Fatalf("expected second load to target one.html, urls=%v", urls)
	}

	// 切到源码视图：隐藏 WebView，不销毁、不重新加载。
	if err := tt.Click("查看源码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if destroyed != 1 || created != 2 || loaded != 2 {
		t.Fatalf("source mode must retain webview, created=%d loaded=%d destroyed=%d", created, loaded, destroyed)
	}
	if !tt.HasText("one.html") {
		t.Fatalf("doc header missing after source toggle, texts=%v", tt.Texts())
	}
	// 切回预览视图：仍复用当前 WebView。
	if err := tt.Click("预览 HTML"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if created != 2 || destroyed != 1 {
		t.Fatalf("preview toggle should reuse webview, created=%d destroyed=%d", created, destroyed)
	}
	// 外部资源变化：只重载当前页面，不重建 WebView。
	ws.tabs.docs[html1].refreshExternalPreview()
	tt.Frame()
	if created != 2 || reloaded != 1 || destroyed != 1 {
		t.Fatalf("reload should reuse webview, created=%d reloaded=%d destroyed=%d", created, reloaded, destroyed)
	}

	// 切回 two.html：应把保存的 SessionState 传给新 WebView。
	ws.tabs.activate(html2)
	tt.Frame()
	if created != 3 || destroyed != 2 || loaded != 3 {
		t.Fatalf("switching back should recreate webview, created=%d loaded=%d destroyed=%d", created, loaded, destroyed)
	}
	if len(states) != 3 || string(states[2]) != "state:"+html2 {
		t.Fatalf("restored session state = %q, want state:%s", states, html2)
	}
	if len(urls) != 3 || !strings.Contains(urls[2], "/two.html") {
		t.Fatalf("expected third load to target two.html, urls=%v", urls)
	}

	// 关闭非活动 HTML 标签：不影响窗口 WebView。
	if !ws.tabs.closeTab(html1) {
		t.Fatal("close tab failed")
	}
	tt.Frame()
	if destroyed != 2 || created != 3 {
		t.Fatalf("closing inactive HTML tab must not destroy shared webview, created=%d destroyed=%d", created, destroyed)
	}
	// 关闭最后一个 HTML 标签：销毁共享 WebView。
	ws.tabs.closeTab(html2)
	tt.Frame()
	if destroyed != 3 {
		t.Fatalf("closing last HTML tab should destroy webview, destroyed=%d", destroyed)
	}
	if ws.tabs.active.Peek() != "" {
		t.Fatalf("active tab should be empty, got %q", ws.tabs.active.Peek())
	}
}

func TestMarkdownHeadingPanelReopen(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "note.md")
	writeFile(t, file, "# Title\n\nHello\n\n## Sub\n\nworld")
	w := newWindowState(u, &model.OpenTarget{Kind: "file", Path: file}, 1)
	d := w.workspace.Peek().tabs.docs[file]
	tt := ui.NewTester(func() { w.view() }, 1000, 700)
	tt.Frame()
	if !d.headingOpen.Peek() {
		t.Fatal("heading panel should start open")
	}
	if err := tt.Click("关闭标题栏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.headingOpen.Peek() {
		t.Fatal("heading panel should be closed")
	}
	if !tt.HasText("展开标题栏") {
		t.Fatalf("reopen handle missing, texts=%v", tt.Texts())
	}
	if err := tt.Click("展开标题栏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !d.headingOpen.Peek() {
		t.Fatal("heading panel should reopen from handle")
	}
	if tt.HasText("展开标题栏") {
		t.Fatal("reopen handle should hide while panel is open")
	}
	assertClean(t, tt)
}

func TestMarkdownHeadingPanelClickScrollStable(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "note.md")
	var sb strings.Builder
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&sb, "## Section %02d\n\nParagraph body number %d with some text.\n\n", i, i)
	}
	writeFile(t, file, sb.String())
	w := newWindowState(u, &model.OpenTarget{Kind: "file", Path: file}, 1)
	d := w.workspace.Peek().tabs.docs[file]
	tt := ui.NewTester(func() { w.view() }, 1000, 700)
	tt.Frame()
	// 标题 8 是第 16 段；重复点击大纲标题后正文标题应稳定停在视口顶部，而不是上下跳动。
	for i := 0; i < 4; i++ {
		if err := tt.Click("Section 08"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		var box richtext.ParagraphBox
		found := false
		for _, b := range d.doc.VisibleParagraphs() {
			if b.Index == 16 {
				box, found = b, true
				break
			}
		}
		if !found {
			t.Fatalf("click %d: heading paragraph not in view", i+1)
		}
		if box.Top < -1 || box.Top > 1 {
			t.Fatalf("click %d: heading top = %v, want aligned near 0", i+1, box.Top)
		}
	}
	assertClean(t, tt)
}

func TestMarkdownHeadingPanelClickFlashesHeading(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "note.md")
	var sb strings.Builder
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&sb, "## Section %02d\n\nParagraph body number %d with some text.\n\n", i, i)
	}
	writeFile(t, file, sb.String())
	w := newWindowState(u, &model.OpenTarget{Kind: "file", Path: file}, 1)
	d := w.workspace.Peek().tabs.docs[file]
	tt := ui.NewTester(func() { w.view() }, 1000, 700)
	tt.Frame()
	if d.headingFlashPara != -1 {
		t.Fatalf("initial flash paragraph = %d, want -1", d.headingFlashPara)
	}
	if err := tt.Click("Section 08"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.headingFlashPara != 16 {
		t.Fatalf("flash paragraph = %d, want 16", d.headingFlashPara)
	}
	// 渐入阶段：透明度从 0 平滑上升。
	tt.Advance(120 * time.Millisecond)
	if d.headingFlashAlpha <= 0 || d.headingFlashAlpha >= 1 {
		t.Fatalf("fade-in alpha = %v, want between 0 and 1", d.headingFlashAlpha)
	}
	spans := d.spansForEditor(16, richtext.ParagraphStyle{Heading: 2}, []ui.Span{{Text: "Section 08"}})
	if !st.Resolve(spans[0].Style).Background().IsSet() {
		t.Fatal("flashing heading span should have a background")
	}
	plain := d.spansForEditor(17, richtext.ParagraphStyle{}, []ui.Span{{Text: "Paragraph body"}})
	if st.Resolve(plain[0].Style).Background().IsSet() {
		t.Fatal("non-flashing paragraph should not be highlighted")
	}
	// 峰值保持阶段。
	tt.Advance(180 * time.Millisecond)
	if d.headingFlashPara != 16 || d.headingFlashAlpha != 1 {
		t.Fatalf("peak flash para=%d alpha=%v", d.headingFlashPara, d.headingFlashAlpha)
	}
	// 渐出阶段：透明度平滑下降后再清除。
	tt.Advance(200 * time.Millisecond)
	if d.headingFlashAlpha <= 0 || d.headingFlashAlpha >= 1 {
		t.Fatalf("fade-out alpha = %v, want between 0 and 1", d.headingFlashAlpha)
	}
	tt.Advance(400 * time.Millisecond)
	if d.headingFlashPara != -1 || d.headingFlashAlpha != 0 {
		t.Fatalf("flash should clear, para=%d alpha=%v", d.headingFlashPara, d.headingFlashAlpha)
	}
	// 连续点击不同标题时，新闪烁应重新计时且不被旧定时器提前清除。
	if err := tt.Click("Section 08"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if err := tt.Click("Section 09"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if d.headingFlashPara != 18 {
		t.Fatalf("flash paragraph = %d, want 18", d.headingFlashPara)
	}
	tt.Advance(300 * time.Millisecond)
	if d.headingFlashPara != 18 || d.headingFlashAlpha <= 0 {
		t.Fatalf("new flash cleared early, para=%d alpha=%v", d.headingFlashPara, d.headingFlashAlpha)
	}
	tt.Advance(600 * time.Millisecond)
	if d.headingFlashPara != -1 {
		t.Fatalf("flash should clear after restart, para=%d", d.headingFlashPara)
	}
	assertClean(t, tt)
}

func TestMarkdownRoundTripPreservesUnsupportedContent(t *testing.T) {
	cases := []struct {
		name  string
		input string
		keep  []string
	}{
		{
			name:  "common",
			input: "# Title\n\nParagraph with **bold**, *italic*, ~~strike~~, `code` and [link](https://example.com).\n\n- Item\n- [x] Done\n\n> Quote\n\n```go\nfmt.Println(\"hi\")\n```\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n",
			keep:  []string{"# Title", "**bold**", "*italic*", "~~strike~~", "`code`", "[link](https://example.com)", "- Item", "- [x] Done", "> Quote", "```go", "fmt.Println(\"hi\")", "| A | B |", "| 1 | 2 |"},
		},
		{
			name:  "image-metadata",
			input: "![pic](../.assets/pic.png?with=240&height=120&align=center#frag)\n",
			keep:  []string{"![pic](../.assets/pic.png?with=240&height=120&align=center#frag)"},
		},
		{
			name:  "unsupported-kept-as-text",
			input: "$$\nE = mc^2\n$$\n\n---\n\n```mermaid\ngraph TD\nA-->B\n```\n\n> [!NOTE]\n> callout body\n\n[^1]: footnote text\n",
			keep:  []string{"E = mc^2", "graph TD", "A-->B", "callout body", "footnote text"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			text := richtext.ParseMarkdown(tc.input)
			out := text.Markdown()
			for _, want := range tc.keep {
				if !strings.Contains(out, want) {
					t.Errorf("roundtrip lost %q\noutput:\n%s", want, out)
				}
			}
			// 再解析一次不应丢失内容。
			out2 := richtext.ParseMarkdown(out).Markdown()
			for _, want := range tc.keep {
				if !strings.Contains(out2, want) {
					t.Errorf("second roundtrip lost %q\noutput:\n%s", want, out2)
				}
			}
		})
	}
	// 验证 --- 至少不丢失分隔线语义（不被吞掉）。
	out := richtext.ParseMarkdown("a\n\n---\n\nb\n").Markdown()
	if !strings.Contains(out, "a") || !strings.Contains(out, "b") {
		t.Fatalf("content lost around hr: %q", out)
	}
}

func TestFindAndHighlight(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "note.md")
	writeFile(t, file, "# Title\n\nAlpha beta alpha\nSecond alpha\n")
	w := newWindowState(u, &model.OpenTarget{Kind: "file", Path: file}, 1)
	d := w.workspace.Peek().tabs.docs[file]
	d.startFind()
	d.find.query.Set("alpha")
	d.find.compute()
	if got := d.find.count.Peek(); got != 3 {
		t.Fatalf("case-insensitive matches = %d, want 3", got)
	}
	if d.find.current.Peek() != 0 {
		t.Fatalf("current match = %d", d.find.current.Peek())
	}
	a, z := d.doc.Selection()
	if a == z || a < 0 {
		t.Fatalf("selection not set: %d,%d", a, z)
	}
	if d.highlightPara.Peek() < 0 {
		t.Fatal("highlight paragraph not set")
	}
	// 大小写敏感。
	d.find.caseSensitive.Set(true)
	d.find.compute()
	if got := d.find.count.Peek(); got != 2 {
		t.Fatalf("case-sensitive matches = %d, want 2", got)
	}
	// 高亮 span 拆分。
	// 高亮 span 拆分（使用命中所在段落的完整可见文本，包含软换行）。
	paraText := ""
	ord := 0
	for _, par := range d.doc.Text().Paragraphs() {
		if ord == d.highlightPara.Peek() {
			for _, run := range par.Runs {
				paraText += run.Text
			}
		}
		ord++
	}
	spans := d.spansForEditor(d.highlightPara.Peek(), richtext.ParagraphStyle{}, []ui.Span{{Text: paraText}})
	var joined strings.Builder
	for _, sp := range spans {
		joined.WriteString(sp.Text)
	}
	if joined.String() != paraText {
		t.Fatalf("spans text changed: %q", joined.String())
	}
	if len(spans) == 1 {
		t.Fatalf("expected highlight to split spans, got %+v", spans)
	}
	// 正则错误提示。
	d.find.useRegex.Set(true)
	d.find.query.Set("[")
	d.find.compute()
	if d.find.err.Peek() == "" && d.find.count.Peek() != 0 {
		t.Fatalf("invalid regex should report error, count=%d", d.find.count.Peek())
	}
	// 视图挂载不产生未跟踪读取。
	tt := ui.NewTester(func() { w.view() }, 1000, 700)
	tt.Frame()
	if !tt.HasExactText("关闭") || tt.HasExactText("完成") {
		t.Fatalf("find bar should show 关闭 instead of 完成, texts=%v", tt.Texts())
	}
	assertClean(t, tt)
}

func TestFindHighlightOffsetsInMultibyteTableRow(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "Credentials.md")
	writeFile(t, file, "# Credentials\n\n## GitHub\n\n### Token & ApiKey\n\n| 用途 | token |\n| --- | --- |\n| 萌宠小队开发 | ghp_fake_token |\n| Jenkins | github_pat_fake_token_for_test |\n")
	w := newWindowState(u, &model.OpenTarget{Kind: "file", Path: file}, 1)
	d := w.workspace.Peek().tabs.docs[file]
	d.startFind()
	d.find.query.Set("github")
	d.find.compute()
	if len(d.find.matches) != 2 {
		t.Fatalf("matches = %d, want 2", len(d.find.matches))
	}
	d.find.reveal(1)
	if got, want := d.highlightPara.Peek(), 5; got != want {
		t.Fatalf("highlight paragraph = %d, want %d", got, want)
	}
	// "Jenkins\t" 占 8 个 rune，命中 "github" 位于 8..14。
	if got, want := d.highlightStart.Peek(), 8; got != want {
		t.Fatalf("highlight start = %d, want %d", got, want)
	}
	if got, want := d.highlightEnd.Peek(), 14; got != want {
		t.Fatalf("highlight end = %d, want %d", got, want)
	}
}

func TestSearchCurrentFileShortcutWorksWithoutEditorFocus(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "note.md")
	writeFile(t, file, "alpha\n")
	w := newWindowState(u, &model.OpenTarget{Kind: "file", Path: file}, 1)
	tt := ui.NewTester(func() { w.view() }, 1000, 700)
	tt.Frame()
	// 清掉当前焦点，模拟用户点击了侧边栏/空白区域：快捷键仍需触发查找。
	tt.SetFocused(false)
	tt.Key(ui.Cmd, ui.KeyF)
	d := w.workspace.Peek().tabs.docs[file]
	if d == nil {
		t.Fatal("document not opened")
	}
	if !d.find.open.Peek() {
		t.Fatal("search current file shortcut should open the find bar regardless of focus")
	}
	assertClean(t, tt)
}

func TestCodeHighlightSpans(t *testing.T) {
	spans := []ui.Span{{Text: "package main // hi"}}
	out := highlightCodeSpans("go", spans)
	var joined strings.Builder
	for _, sp := range out {
		joined.WriteString(sp.Text)
	}
	if joined.String() != "package main // hi" {
		t.Fatalf("text changed: %q", joined.String())
	}
	if len(out) < 2 {
		t.Fatalf("expected multiple highlighted spans, got %+v", out)
	}
	// 未知语言原样返回。
	plain := highlightCodeSpans("unknownlang", spans)
	if len(plain) != 1 || plain[0].Text != spans[0].Text {
		t.Fatalf("unknown language should pass through: %+v", plain)
	}
}

func TestSettingsDialogAndPersistence(t *testing.T) {
	u, a := newTestUI(t)
	w := newWindowState(u, nil, 1)
	tt := ui.NewTester(func() { w.view() }, 1000, 700)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("通用") {
		t.Fatalf("settings nav missing, texts=%v", tt.Texts())
	}
	assertClean(t, tt)
	// 修改最大标签数并持久化。
	before := w.settingsDraft.Peek().General.MaxDocTabs
	if err := tt.Click("增加"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := w.settingsDraft.Peek().General.MaxDocTabs; got != before+1 {
		t.Fatalf("maxDocTabs = %d, want %d", got, before+1)
	}
	w.updateDraft(func(s *model.AppSettings) {
		s.General.Theme = "dark"
		s.Markdown.EditorWidth = "60%"
	})
	w.flushSettingsSave()
	if err := w.settingsErr.Peek(); err != "" {
		t.Fatalf("save failed: %s", err)
	}
	loaded, err := a.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.General.Theme != "dark" || loaded.Markdown.EditorWidth != "60%" || loaded.General.MaxDocTabs != before+1 {
		t.Fatalf("persisted settings: %+v", loaded)
	}
	if u.settings.Peek().General.Theme != "dark" {
		t.Fatal("shared settings signal not updated")
	}
	// 切到快捷键页面。
	w.settingsPage.Set(3)
	tt.Frame()
	if !tt.HasText("搜索当前文件") {
		t.Fatalf("shortcut page missing, texts=%v", tt.Texts())
	}
	assertClean(t, tt)
	// 解析与匹配辅助。
	ks := parseShortcut("Mod+Shift+F")
	if ks.IsZero() || ks.Key != ui.KeyF || ks.Mods&ui.Shift == 0 {
		t.Fatalf("parseShortcut: %+v", ks)
	}
	if !shortcutMatches("Mod+Shift+F", ui.KeyEvent{Key: ui.KeyF, Mods: ks.Mods}) {
		t.Fatal("shortcut should match")
	}
	if shortcutMatches("Mod+Shift+F", ui.KeyEvent{Key: ui.KeyF, Mods: ui.Cmd}) {
		t.Fatal("shortcut should not match without Shift")
	}
	if parseShortcut("").IsZero() == false {
		t.Fatal("empty shortcut should be zero")
	}
}

func TestWorkspaceSearchAndJump(t *testing.T) {
	u, _ := newTestUI(t)
	root := t.TempDir()
	fileA := filepath.Join(root, "notes", "a.md")
	writeFile(t, fileA, "# Alpha\n\nhello world\n")
	writeFile(t, filepath.Join(root, "b.txt"), "nothing here")
	w := newWindowState(u, &model.OpenTarget{Kind: "directory", Path: root}, 1)
	ws := w.workspace.Peek()
	ws.search.open.Set(true)
	ws.search.query.Set("hello")
	ws.search.startSearch()
	tt := ui.NewTester(func() { w.view() }, 1100, 760)
	tt.Frame()
	if res := ws.search.result.Peek(); res == nil || len(res.Files) != 1 {
		t.Fatalf("search result = %+v", res)
	}
	items := ws.search.items()
	if len(items) != 1 || items[0].Path != fileA {
		t.Fatalf("items = %+v", items)
	}
	if !tt.HasText("a.md") {
		t.Fatalf("search dialog missing result row, texts=%v", tt.Texts())
	}
	// 单击只选中结果项，不跳转。
	if err := tt.Click("notes/a.md"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !ws.search.open.Peek() {
		t.Fatal("single click should keep search dialog open")
	}
	if ws.tabs.active.Peek() == fileA || ws.tabs.docs[fileA] != nil {
		t.Fatal("single click should not open target doc")
	}
	// 双击搜索结果应打开文档并定位命中位置。
	rect, ok := tt.Find("notes/a.md")
	if !ok {
		t.Fatal("search result row missing")
	}
	tt.PressButton(rect.Center(), 0, 2)
	tt.ReleaseButton(rect.Center(), 0)
	tt.Frame()
	if ws.tabs.active.Peek() != fileA {
		t.Fatalf("double click should activate target doc, got %q", ws.tabs.active.Peek())
	}
	d := ws.tabs.docs[fileA]
	if d == nil || !d.loaded.Peek() {
		t.Fatal("double clicked doc not loaded")
	}
	if a, z := d.doc.Selection(); a == z {
		t.Fatal("double clicked doc should select match text")
	}
	if d.highlightPara.Peek() >= 0 {
		t.Fatal("jump should not keep persistent search highlight")
	}
	// 已打开的标签页应复用，而不是新开标签。
	openCount := len(ws.tabs.order.Peek())
	ws.search.open.Set(true)
	ws.search.startSearch()
	tt.Frame()
	rect, ok = tt.Find("notes/a.md")
	if !ok {
		t.Fatal("search result row missing after reopening")
	}
	tt.PressButton(rect.Center(), 0, 2)
	tt.ReleaseButton(rect.Center(), 0)
	tt.Frame()
	if got := len(ws.tabs.order.Peek()); got != openCount {
		t.Fatalf("should reuse open tab, got %d tabs want %d", got, openCount)
	}
	if ws.tabs.docs[fileA] != d {
		t.Fatal("existing document state should be reused")
	}
	if a, z := d.doc.Selection(); a == z {
		t.Fatal("reused doc should select match text")
	}
	if d.highlightPara.Peek() >= 0 {
		t.Fatal("jump should not keep persistent search highlight")
	}
	assertClean(t, tt)
}

func TestWorkspaceSearchShortcutOpensDialog(t *testing.T) {
	u, _ := newTestUI(t)
	root := t.TempDir()
	fileA := filepath.Join(root, "notes", "a.md")
	writeFile(t, fileA, "# Alpha\n\nneedle here\n")
	w := newWindowState(u, &model.OpenTarget{Kind: "directory", Path: root}, 1)
	tt := ui.NewTester(func() { w.view() }, 1100, 760)
	tt.Frame()
	// 焦点不在编辑器上时快捷键也应打开全局搜索弹窗。
	tt.SetFocused(false)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()
	ws := w.workspace.Peek()
	if !ws.search.open.Peek() {
		t.Fatal("CmdOrCtrl+Shift+F should open workspace search dialog")
	}
	ws.search.query.Set("needle")
	ws.search.startSearch()
	tt.Frame()
	if !tt.HasText("a.md") {
		t.Fatalf("search dialog missing result row, texts=%v", tt.Texts())
	}
	if !tt.HasText("needle here") {
		t.Fatalf("search dialog missing preview line, texts=%v", tt.Texts())
	}
	if !tt.HasText("共 1 处匹配") {
		t.Fatalf("search dialog missing match count, texts=%v", tt.Texts())
	}
	assertClean(t, tt)
}

func TestFileDropCopyAskAndTreeRefresh(t *testing.T) {
	u, a := newTestUI(t)
	root := t.TempDir()
	w := newWindowState(u, &model.OpenTarget{Kind: "directory", Path: root}, 1)
	ws := w.workspace.Peek()
	src := t.TempDir()
	file1 := filepath.Join(src, "dropped.md")
	writeFile(t, file1, "# dropped")
	settings, _ := a.Settings()
	settings.General.DragDropMode = model.DragDropCopy
	if _, err := a.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func() { w.view() }, 1100, 760)
	w.handleDroppedFiles([]string{file1}, root)
	tt.Frame()
	dst := filepath.Join(root, "dropped.md")
	if _, err := os.Stat(dst); err != nil {
		t.Fatalf("drop copy failed: %v", err)
	}
	if !tt.HasText("dropped.md") {
		t.Fatalf("tree did not show dropped file, texts=%v", tt.Texts())
	}
	if ws.tabs.active.Peek() != dst {
		t.Fatalf("first imported file should open, active=%q", ws.tabs.active.Peek())
	}

	// ask 模式弹出选择框。
	file2 := filepath.Join(src, "asked.md")
	writeFile(t, file2, "# asked")
	settings.General.DragDropMode = model.DragDropAsk
	if _, err := a.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	w.handleDroppedFiles([]string{file2}, root)
	tt.Frame()
	if !tt.HasText("导入文件到工作区") {
		t.Fatalf("ask dialog missing, texts=%v", tt.Texts())
	}
	if err := tt.Click("复制到工作区"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, err := os.Stat(filepath.Join(root, "asked.md")); err != nil {
		t.Fatalf("ask copy failed: %v", err)
	}
	assertClean(t, tt)
}

func TestLaunchWorkspaceRowOpensWorkspace(t *testing.T) {
	u, a := newTestUI(t)
	base := t.TempDir()
	project := filepath.Join(base, "ProjectA")
	writeFile(t, filepath.Join(project, "readme.md"), "# hi")
	if _, err := a.RegisterWorkspace(project); err != nil {
		t.Fatal(err)
	}
	w := newWindowState(u, nil, 1)
	tt := ui.NewTester(func() { w.view() }, 1000, 700)
	if !tt.HasText("ProjectA") {
		t.Fatalf("launch list missing workspace, texts=%v", tt.Texts())
	}
	if err := tt.Click("ProjectA"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	ws := w.workspace.Peek()
	if ws == nil || ws.target.Kind != "directory" || ws.target.Path != project {
		t.Fatalf("workspace not opened: %+v", ws)
	}
	if !tt.HasText("readme.md") {
		t.Fatalf("tree missing file after workspace open, texts=%v", tt.Texts())
	}
	assertClean(t, tt)
}

func TestInsertLocalImageAndHydrateMetadata(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	docPath := filepath.Join(dir, "note.md")
	writeFile(t, docPath, "")
	// 构造一个最小的合法 PNG。
	png := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 'I', 'H', 'D', 'R', 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00, 0x0a, 'I', 'D', 'A', 'T', 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00, 0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 'I', 'E', 'N', 'D', 0xae, 0x42, 0x60, 0x82}
	w := newWindowState(u, &model.OpenTarget{Kind: "file", Path: docPath}, 1)
	d := w.workspace.Peek().tabs.docs[docPath]
	d.setEditing(true)
	d.insertLocalImage("pic.png", png)
	if r, err := os.Stat(filepath.Join(dir, "note.assets", "pic.png")); err != nil || r.IsDir() {
		t.Fatalf("asset not written: %v", err)
	}
	if err := d.SaveNow(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "![pic.png](note.assets/pic.png)") {
		t.Fatalf("markdown missing image link: %q", string(raw))
	}

	// 重新打开带元数据的图片：保留 URL，解析尺寸与对齐。
	mdPath := filepath.Join(dir, "meta.md")
	writeFile(t, mdPath, "![pic](note.assets/pic.png?with=120&height=80&align=center#frag)\n")
	w2 := newWindowState(u, &model.OpenTarget{Kind: "file", Path: mdPath}, 2)
	d2 := w2.workspace.Peek().tabs.docs[mdPath]
	if d2 == nil || !d2.loaded.Peek() {
		t.Fatal("meta doc not loaded")
	}
	found := false
	ord := 0
	for _, par := range d2.doc.Text().Paragraphs() {
		if ord == 0 && par.Style.Align != richtext.AlignCenter {
			t.Fatalf("align = %v, want center", par.Style.Align)
		}
		for _, run := range par.Runs {
			if at := run.Attributes.Attachment; at != nil {
				found = true
				if at.URL != "note.assets/pic.png?with=120&height=80&align=center#frag" {
					t.Fatalf("attachment URL = %q", at.URL)
				}
				if at.Width != 120 || at.Height != 80 {
					t.Fatalf("attachment size = %vx%v", at.Width, at.Height)
				}
				if at.Image == nil {
					t.Fatal("local attachment image was not decoded")
				}
			}
		}
		ord++
	}
	if !found {
		t.Fatal("attachment not found after parsing markdown")
	}
	if out := d2.doc.Text().Markdown(); !strings.Contains(out, "with=120&height=80&align=center#frag") {
		t.Fatalf("roundtrip lost metadata: %q", out)
	}
}

func TestUpdateConfigAndAboutPage(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "mygo.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Name             string `json:"name"`
		Slug             string `json:"slug"`
		Identifier       string `json:"identifier"`
		Version          string `json:"version"`
		Icon             string `json:"icon"`
		FileAssociations []struct {
			Ext      []string `json:"ext"`
			Name     string   `json:"name"`
			MimeType string   `json:"mimeType"`
			Role     string   `json:"role"`
		} `json:"fileAssociations"`
		MacOS struct {
			MinimumSystemVersion string `json:"minimumSystemVersion"`
		} `json:"macos"`
		Updates struct {
			PublicKey string `json:"publicKey"`
			GitHub    string `json:"github"`
			TagPrefix string `json:"tagPrefix"`
			Changelog string `json:"changelog"`
			Deltas    int    `json:"deltas"`
		} `json:"updates"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Name != "Veda" || cfg.Identifier != "com.jiangling.veda" || cfg.Slug != "veda" || cfg.Version == "" {
		t.Fatalf("unexpected app config: %+v", cfg)
	}
	if cfg.Icon != "resources/icon.png" {
		t.Fatalf("icon = %q", cfg.Icon)
	}
	if _, err := os.Stat(filepath.Join("..", "..", cfg.Icon)); err != nil {
		t.Fatalf("icon missing: %v", err)
	}
	if cfg.MacOS.MinimumSystemVersion != "13.0" {
		t.Fatalf("macOS min = %q", cfg.MacOS.MinimumSystemVersion)
	}
	if len(cfg.FileAssociations) < 2 {
		t.Fatalf("file associations = %+v", cfg.FileAssociations)
	}
	exts := map[string]bool{}
	for _, fa := range cfg.FileAssociations {
		if fa.Role != "Editor" || fa.Name == "" || fa.MimeType == "" {
			t.Fatalf("invalid association: %+v", fa)
		}
		for _, ext := range fa.Ext {
			exts["."+ext] = true
		}
	}
	for _, ext := range app.AssociatedFileExtensions {
		if !exts[ext] {
			t.Fatalf("association missing %s (have %v)", ext, exts)
		}
	}
	if cfg.Updates.GitHub != "JiangL1011/Veda" || cfg.Updates.TagPrefix != "v" || cfg.Updates.Changelog != "CHANGELOG.md" {
		t.Fatalf("updates config: %+v", cfg.Updates)
	}
	pub, err := base64.StdEncoding.DecodeString(strings.TrimSpace(cfg.Updates.PublicKey))
	if err != nil || len(pub) != 32 {
		t.Fatalf("invalid ed25519 public key: len=%d err=%v", len(pub), err)
	}
	if _, err := os.Stat(filepath.Join("..", "..", "CHANGELOG.md")); err != nil {
		t.Fatalf("changelog missing: %v", err)
	}

	// 更新器包装在未安装插件时也安全返回。
	if v := availableVersion(); v != "" {
		t.Fatalf("availableVersion without plugin = %q", v)
	}
	if !lastCheck().IsZero() {
		t.Fatal("lastCheck without plugin should be zero")
	}

	// 关于页渲染版本与平台。
	u, _ := newTestUI(t)
	w := newWindowState(u, nil, 1)
	w.openSettings(4)
	tt := ui.NewTester(func() { w.view() }, 1000, 700)
	tt.Frame()
	if !tt.HasText("1.2.3") {
		t.Fatalf("about page missing version, texts=%v", tt.Texts())
	}
	if !tt.HasText("关于") {
		t.Fatalf("about page missing title, texts=%v", tt.Texts())
	}
	assertClean(t, tt)
}

func TestTreeMoveEntryRewritesTabsAndPaths(t *testing.T) {
	u, _ := newTestUI(t)
	root := t.TempDir()
	file := filepath.Join(root, "note.md")
	writeFile(t, file, "# Title\n\nBody")
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	w := newWindowState(u, &model.OpenTarget{Kind: "directory", Path: root}, 1)
	ws := w.workspace.Peek()
	ws.tabs.openFile(file)
	d := ws.tabs.docs[file]
	if d == nil {
		t.Fatal("doc missing")
	}
	tt := ui.NewTester(func() { w.view() }, 1100, 760)
	tt.Frame()
	tree := ws.tree
	tree.moveEntry(file, sub)
	tt.Frame()
	moved := filepath.Join(sub, "note.md")
	if _, err := os.Stat(moved); err != nil {
		t.Fatalf("move failed: %v", err)
	}
	if ws.tabs.active.Peek() != moved {
		t.Fatalf("active tab path = %q, want %q", ws.tabs.active.Peek(), moved)
	}
	if _, ok := ws.tabs.docs[moved]; !ok {
		t.Fatalf("docs keys not rewritten: %v", len(ws.tabs.docs))
	}
	if d.path != moved {
		t.Fatalf("doc path = %q", d.path)
	}
	assertClean(t, tt)
}

func TestTabsReorderAndMaxTabsPrune(t *testing.T) {
	u, a := newTestUI(t)
	s, _ := a.Settings()
	s.General.MaxDocTabs = 2
	if _, err := a.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	u.settings.Set(s)
	root := t.TempDir()
	files := []string{filepath.Join(root, "a.md"), filepath.Join(root, "b.md"), filepath.Join(root, "c.md")}
	for _, f := range files {
		writeFile(t, f, "x")
	}
	w := newWindowState(u, &model.OpenTarget{Kind: "directory", Path: root}, 1)
	ws := w.workspace.Peek()
	ws.tabs.openFile(files[0])
	ws.tabs.openFile(files[1])
	ws.tabs.openFile(files[2])
	// 上限 2：最久未用的 a.md 应被淘汰，当前 c.md 保留。
	if got := ws.tabs.order.Peek(); len(got) != 2 || got[0] != files[1] || got[1] != files[2] {
		t.Fatalf("order after prune = %v", got)
	}
	if _, ok := ws.tabs.docs[files[0]]; ok {
		t.Fatal("oldest tab should be dropped")
	}
	// 拖拽排序：把 c 移到 b 前面。
	ws.tabs.moveTab(files[2], files[1], false)
	if got := ws.tabs.order.Peek(); len(got) != 2 || got[0] != files[2] || got[1] != files[1] {
		t.Fatalf("order after move = %v", got)
	}
}

func TestNonWorkspaceWindowDropOpensTabsWithoutLimit(t *testing.T) {
	u, a := newTestUI(t)
	s, _ := a.Settings()
	s.General.MaxDocTabs = 1
	if _, err := a.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	u.settings.Set(s)
	dir := t.TempDir()
	fileA := filepath.Join(dir, "a.md")
	fileB := filepath.Join(dir, "b.md")
	fileC := filepath.Join(dir, "c.md")
	writeFile(t, fileA, "# A")
	writeFile(t, fileB, "# B")
	writeFile(t, fileC, "# C")
	w := newWindowState(u, &model.OpenTarget{Kind: "file", Path: fileA}, 1)
	ws := w.workspace.Peek()

	w.handleDroppedFiles([]string{fileB, fileC}, "")
	order := ws.tabs.order.Peek()
	if len(order) != 3 || !slices.Contains(order, fileA) || !slices.Contains(order, fileB) || !slices.Contains(order, fileC) {
		t.Fatalf("dropped files should open as tabs without limit, order=%v", order)
	}
	if ws.tabs.active.Peek() != fileC {
		t.Fatalf("last dropped file should be active, active=%q", ws.tabs.active.Peek())
	}
}

func TestTempDocumentWindowDropOpensTabs(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "note.md")
	writeFile(t, file, "# Note")
	w := newWindowState(u, &model.OpenTarget{Kind: "temp"}, 1)
	ws := w.workspace.Peek()

	w.handleDroppedFiles([]string{file}, "")
	order := ws.tabs.order.Peek()
	if !slices.Contains(order, tempDocKey) || !slices.Contains(order, file) {
		t.Fatalf("dropped file should open alongside temp document, order=%v", order)
	}
	if ws.tabs.active.Peek() != file {
		t.Fatalf("dropped file should be active, active=%q", ws.tabs.active.Peek())
	}
}

func TestTabSwitchExpandsCollapsedTreeAncestors(t *testing.T) {
	u, _ := newTestUI(t)
	root := t.TempDir()
	other := filepath.Join(root, "other.md")
	nested := filepath.Join(root, "sub", "deep", "note.md")
	writeFile(t, other, "other")
	writeFile(t, nested, "note")
	w := newWindowState(u, &model.OpenTarget{Kind: "directory", Path: root}, 1)
	ws := w.workspace.Peek()
	tree := ws.tree
	ws.tabs.openFile(other)
	// 首次打开深层文件：祖先目录尚未加载/展开，切换标签时应自动展开。
	ws.tabs.openFile(nested)
	ws.tabs.activate(other)
	ws.tabs.activate(nested)
	if got := tree.selected.Peek(); got != nested {
		t.Fatalf("tree selection = %q, want %q", got, nested)
	}
	hasRow := func(path string) bool {
		for _, r := range tree.flatRows() {
			if r.Entry.Path == path {
				return true
			}
		}
		return false
	}
	if !hasRow(nested) {
		t.Fatalf("nested file row should be visible after tab switch, rows=%v", tree.flatRows())
	}
	// 手动折叠祖先目录后，再次切换标签页仍应自动展开。
	tree.toggleDir(filepath.Join(root, "sub"))
	tree.toggleDir(filepath.Join(root, "sub", "deep"))
	ws.tabs.activate(other)
	ws.tabs.activate(nested)
	if !tree.open[filepath.Join(root, "sub")] || !tree.open[filepath.Join(root, "sub", "deep")] {
		t.Fatal("collapsed ancestors should be expanded after tab switch")
	}
	if !hasRow(nested) {
		t.Fatalf("nested file row should reappear after tab switch, rows=%v", tree.flatRows())
	}
}

func TestTabsReorderAfterAndCloseActions(t *testing.T) {
	u, _ := newTestUI(t)
	root := t.TempDir()
	var files []string
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		f := filepath.Join(root, name+".md")
		writeFile(t, f, name)
		files = append(files, f)
	}
	w := newWindowState(u, &model.OpenTarget{Kind: "directory", Path: root}, 1)
	tabs := w.workspace.Peek().tabs
	for _, f := range files {
		tabs.openFile(f)
	}
	// 把最左侧标签拖到最右侧标签之后。
	tabs.moveTab(files[0], files[4], true)
	want := []string{files[1], files[2], files[3], files[4], files[0]}
	if got := tabs.order.Peek(); !slices.Equal(got, want) {
		t.Fatalf("order after move after = %v, want %v", got, want)
	}
	// 拖到空白处也放到最右侧。
	tabs.moveTabToEnd(files[1])
	want = []string{files[2], files[3], files[4], files[0], files[1]}
	if got := tabs.order.Peek(); !slices.Equal(got, want) {
		t.Fatalf("order after move to end = %v, want %v", got, want)
	}

	// 切换到不同标签页时，目录树选中对应文件。
	tabs.activate(files[4])
	if got := w.workspace.Peek().tree.selected.Peek(); got != files[4] {
		t.Fatalf("tree selection after tab switch = %q, want %q", got, files[4])
	}

	// 关闭左侧全部：当前活动标签 e 在右侧，保持活动。
	tabs.closeLeft(files[3])
	if got := tabs.order.Peek(); !slices.Equal(got, []string{files[3], files[4], files[0], files[1]}) {
		t.Fatalf("order after close left = %v", got)
	}
	if got := tabs.active.Peek(); got != files[4] {
		t.Fatalf("active after close left = %q, want %q", got, files[4])
	}
	// 关闭右侧全部：活动标签 e 被关闭，切换到作为锚点的 d。
	tabs.closeRight(files[3])
	if got := tabs.order.Peek(); !slices.Equal(got, []string{files[3]}) {
		t.Fatalf("order after close right = %v", got)
	}
	if got := tabs.active.Peek(); got != files[3] {
		t.Fatalf("active after close right = %q, want %q", got, files[3])
	}
	if got := w.workspace.Peek().tree.selected.Peek(); got != files[3] {
		t.Fatalf("tree selection after active switch on close = %q, want %q", got, files[3])
	}

	// 关闭其他保留右键点击的标签。
	tabs.openFile(files[0])
	tabs.openFile(files[1])
	tabs.closeOthers(files[0])
	if got := tabs.order.Peek(); !slices.Equal(got, []string{files[0]}) {
		t.Fatalf("order after close others = %v", got)
	}
	if got := tabs.active.Peek(); got != files[0] {
		t.Fatalf("active after close others = %q, want %q", got, files[0])
	}
	if got := w.workspace.Peek().tree.selected.Peek(); got != files[0] {
		t.Fatalf("tree selection after close others = %q, want %q", got, files[0])
	}

	// 关闭当前选择的标签时，目录树选中状态同步取消。
	ws := w.workspace.Peek()
	ws.tree.selected.Set(files[0])
	tabs.closeTab(files[0])
	if got := ws.tree.selected.Peek(); got != "" {
		t.Fatalf("tree selection after closing selected tab = %q, want empty", got)
	}

	// 关闭全部。
	tabs.openFile(files[1])
	tabs.closeAll()
	if got := tabs.order.Peek(); len(got) != 0 {
		t.Fatalf("order after close all = %v", got)
	}
	if _, ok := tabs.docs[files[0]]; ok {
		t.Fatal("close all should drop docs")
	}
	if got := tabs.active.Peek(); got != "" {
		t.Fatalf("active after close all = %q", got)
	}
	if got := w.workspace.Peek().tree.selected.Peek(); got != "" {
		t.Fatalf("tree selection after close all = %q, want empty", got)
	}
}

func TestWindowDisposeStopsSearchAndPreview(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	html := filepath.Join(dir, "p.html")
	writeFile(t, html, "<html><body>hi</body></html>")
	w := newWindowState(u, &model.OpenTarget{Kind: "file", Path: html}, 1)
	destroyed := 0
	w.newWebView = func(rawURL, token string, sessionState []byte) (*previewWebView, error) {
		return &previewWebView{
			native:  &ui.TestWebView{},
			loadURL: func(string) error { w.markPreviewLive(); return nil },
			destroy: func() { destroyed++ },
		}, nil
	}
	tt := ui.NewTester(func() { w.view() }, 900, 600)
	tt.Frame()
	w.dispose()
	if destroyed != 1 {
		t.Fatalf("dispose should destroy preview webview, destroyed=%d", destroyed)
	}
	// 再次 dispose 应幂等。
	w.dispose()
	if destroyed != 1 {
		t.Fatalf("second dispose should be idempotent, destroyed=%d", destroyed)
	}
}

func TestLaunchWorkspaceListSearchAndRemove(t *testing.T) {
	u, a := newTestUI(t)
	base := t.TempDir()
	alpha := filepath.Join(base, "ProjectAlpha")
	beta := filepath.Join(base, "ProjectBeta")
	writeFile(t, filepath.Join(alpha, "a.md"), "# a")
	writeFile(t, filepath.Join(beta, "b.md"), "# b")
	if _, err := a.RegisterWorkspace(alpha); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RegisterWorkspace(beta); err != nil {
		t.Fatal(err)
	}
	w := newWindowState(u, nil, 1)
	tt := ui.NewTester(func() { w.view() }, 1100, 720)
	if !tt.HasText("ProjectAlpha") || !tt.HasText("ProjectBeta") {
		t.Fatalf("workspace list missing items, texts=%v", tt.Texts())
	}
	// 搜索过滤。
	w.launchQuery.Set("Alpha")
	tt.Frame()
	if !tt.HasText("ProjectAlpha") {
		t.Fatalf("search should keep ProjectAlpha, texts=%v", tt.Texts())
	}
	if tt.HasText("ProjectBeta") {
		t.Fatalf("search should filter ProjectBeta, texts=%v", tt.Texts())
	}
	w.launchQuery.Set("")
	tt.Frame()
	// 点击列表项末尾的叉按钮：仅移除配置，不删目录文件。
	if err := tt.Click("从列表移除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	paths, err := a.WorkspacePaths()
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 {
		t.Fatalf("expected one workspace after remove, got %v", paths)
	}
	// 目录和其中的文件都不能被删除。
	for _, f := range []string{filepath.Join(alpha, "a.md"), filepath.Join(beta, "b.md")} {
		if _, err := os.Stat(f); err != nil {
			t.Fatalf("workspace file must not be deleted: %s: %v", f, err)
		}
	}
	assertClean(t, tt)
}

func TestNewWorkspaceDialogCreatesAndOpens(t *testing.T) {
	u, a := newTestUI(t)
	w := newWindowState(u, nil, 1)
	tt := ui.NewTester(func() { w.view() }, 1100, 720)
	if err := tt.Click("新建工作区"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("创建一个空文件夹") {
		t.Fatalf("new workspace dialog missing, texts=%v", tt.Texts())
	}
	// 不包含 Git 选项。
	if tt.HasText("Git") || tt.HasText("git") {
		t.Fatalf("new workspace dialog should not mention git, texts=%v", tt.Texts())
	}
	parent := t.TempDir()
	w.newWorkspaceName.Set("MyNotes")
	w.newWorkspaceLoc.Set(parent)
	tt.Frame()
	if !tt.HasText(filepath.Join(parent, "MyNotes")) {
		t.Fatalf("preview path missing, texts=%v", tt.Texts())
	}
	if err := tt.Click("创建"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	created := filepath.Join(parent, "MyNotes")
	if info, err := os.Stat(created); err != nil || !info.IsDir() {
		t.Fatalf("workspace dir not created: %v", err)
	}
	paths, _ := a.WorkspacePaths()
	found := false
	for _, p := range paths {
		if p == created {
			found = true
		}
	}
	if !found {
		t.Fatalf("workspace not registered: %v", paths)
	}
	ws := w.workspace.Peek()
	if ws == nil || ws.target.Kind != "directory" || ws.target.Path != created {
		t.Fatalf("new workspace not opened: %+v", ws)
	}
	assertClean(t, tt)
}

func TestTempDocumentSaveShortcutAndIcon(t *testing.T) {
	u, _ := newTestUI(t)
	outDir := t.TempDir()
	target := filepath.Join(outDir, "note.md")
	picked := 0
	u.pickSave = func(_ *mygo.Window, defaultName string) (string, error) {
		picked++
		if !strings.Contains(defaultName, "未命名") {
			t.Fatalf("default save name = %q", defaultName)
		}
		return target, nil
	}
	w := newWindowState(u, nil, 1)
	tt := ui.NewTester(func() { w.view() }, 1100, 720)
	if err := tt.Click("新建临时文档"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	ws := w.workspace.Peek()
	if ws == nil || ws.target.Kind != "temp" {
		t.Fatalf("temp document not opened: %+v", ws)
	}
	d := ws.tabs.docs[tempDocKey]
	if d == nil {
		t.Fatal("temp doc missing")
	}
	if !d.editing.Peek() || d.kind != "markdown" {
		t.Fatalf("temp doc should be editable markdown, editing=%v kind=%q", d.editing.Peek(), d.kind)
	}
	if !tt.HasText("*未命名.md") {
		t.Fatalf("unsaved temp doc should show star, texts=%v", tt.Texts())
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("temp doc should not exist on disk before save: %v", err)
	}

	d.doc.InsertText("hello")
	d.markDirty()
	tt.Frame()
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("temp doc must stay in memory before explicit save: %v", err)
	}
	if !tt.HasText("*未命名.md") {
		t.Fatalf("dirty temp doc should keep star, texts=%v", tt.Texts())
	}

	// Cmd+S 首次保存到磁盘。
	if !w.handleKey(ui.KeyEvent{Key: ui.KeyS, Mods: ui.Cmd}) {
		t.Fatal("cmd+s should be handled")
	}
	tt.Frame()
	if picked != 1 {
		t.Fatalf("save dialog picks = %d, want 1", picked)
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("saved file missing: %v", err)
	}
	if got := string(raw); got != "hello" {
		t.Fatalf("saved content = %q", got)
	}
	if d.tempDoc || d.path != target {
		t.Fatalf("doc should now point to disk: temp=%v path=%q", d.tempDoc, d.path)
	}
	if _, ok := ws.tabs.docs[target]; !ok {
		t.Fatalf("tab should be rekeyed to saved path, docs=%v", ws.tabs.order.Peek())
	}
	if tt.HasText("*note.md") {
		t.Fatalf("star should clear after save, texts=%v", tt.Texts())
	}

	// 保存后的修改通过保存图标写回同一个文件。
	d.doc.InsertText(" world")
	d.markDirty()
	tt.Frame()
	if !tt.HasText("*note.md") {
		t.Fatalf("dirty saved doc should show star, texts=%v", tt.Texts())
	}
	if d.saveTimer == nil {
		t.Fatal("saved doc should schedule autosave after edit")
	}
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	raw, err = os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(raw); got != "hello world" {
		t.Fatalf("saved content after icon = %q", got)
	}
	if tt.HasText("*note.md") {
		t.Fatalf("star should clear after icon save, texts=%v", tt.Texts())
	}
	w.dispose()
	assertClean(t, tt)
}

func TestExternalFileOpenReusesNonWorkspaceWindow(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	fileA := filepath.Join(dir, "a.md")
	fileB := filepath.Join(dir, "b.md")
	writeFile(t, fileA, "# A")
	writeFile(t, fileB, "# B")
	w := newWindowState(u, &model.OpenTarget{Kind: "file", Path: fileA}, 1)
	u.registerWindow(w)

	u.openExternalFile(&model.OpenTarget{Kind: "file", Path: fileB})
	ws := w.workspace.Peek()
	if !slices.Contains(ws.tabs.order.Peek(), fileB) {
		t.Fatalf("external file should open as a tab in existing non-workspace window, order=%v", ws.tabs.order.Peek())
	}
	if ws.tabs.active.Peek() != fileB {
		t.Fatalf("external file tab should be active, active=%q", ws.tabs.active.Peek())
	}
}

func TestExternalFileOpenReusesTempDocumentWindow(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "note.md")
	writeFile(t, file, "# Note")
	w := newWindowState(u, &model.OpenTarget{Kind: "temp"}, 1)
	u.registerWindow(w)

	if got := u.openExternalFile(&model.OpenTarget{Kind: "file", Path: file}); got != w.win {
		t.Fatal("temp document window should be reused for external file")
	}
	ws := w.workspace.Peek()
	if !slices.Contains(ws.tabs.order.Peek(), tempDocKey) {
		t.Fatalf("temp document tab should remain, order=%v", ws.tabs.order.Peek())
	}
	if !slices.Contains(ws.tabs.order.Peek(), file) {
		t.Fatalf("external file should open as a new tab, order=%v", ws.tabs.order.Peek())
	}
	if ws.tabs.active.Peek() != file {
		t.Fatalf("external file tab should be active, active=%q", ws.tabs.active.Peek())
	}
}

func TestFileMenuNewTempDocument(t *testing.T) {
	u, _ := newTestUI(t)
	menu := NewAppMenu(u)
	var item *mygo.MenuItem
	for _, top := range menu.Items() {
		for _, sub := range top.Submenu {
			if sub.Label == "新建临时文档" {
				item = sub
			}
		}
	}
	if item == nil || item.Click == nil {
		t.Fatal("file menu item for new temp document missing")
	}
	if item.Accelerator != "CmdOrCtrl+N" {
		t.Fatalf("new temp document accelerator = %q", item.Accelerator)
	}

	w := newWindowState(u, nil, 1)
	win := &mygo.Window{}
	u.byWin[win] = w
	item.Click(item, win)
	ws := w.workspace.Peek()
	if ws == nil || ws.target.Kind != "temp" {
		t.Fatalf("menu click should open temp document, workspace=%+v", ws)
	}
	d := ws.tabs.docs[tempDocKey]
	if d == nil || !d.tempDoc || d.path != "" {
		t.Fatalf("temp document should stay in memory, doc=%+v", d)
	}
}

func TestMultipleTempDocumentsInWindow(t *testing.T) {
	u, _ := newTestUI(t)
	w := newWindowState(u, nil, 1)

	w.openTempDocument()
	w.openTempDocument()
	w.openTempDocument()
	ws := w.workspace.Peek()
	if ws == nil || ws.target.Kind != "temp" {
		t.Fatalf("temp document workspace missing: %+v", ws)
	}
	keys := []string{tempDocKey, tempDocKeyFor(1), tempDocKeyFor(2)}
	if got := ws.tabs.order.Peek(); !slices.Equal(got, keys) {
		t.Fatalf("temp tab order = %v, want %v", got, keys)
	}
	names := []string{"*未命名.md", "*未命名1.md", "*未命名2.md"}
	for i, key := range keys {
		d := ws.tabs.docs[key]
		if d == nil || !d.tempDoc || d.path != "" {
			t.Fatalf("temp doc %s missing or persisted: %+v", key, d)
		}
		if got := d.title.Peek(); got != names[i] {
			t.Fatalf("temp doc %s title = %q, want %q", key, got, names[i])
		}
	}
	if ws.tabs.active.Peek() != tempDocKeyFor(2) {
		t.Fatalf("latest temp doc should be active, active=%q", ws.tabs.active.Peek())
	}
}

func TestWorkspaceTempDocumentsRespectMaxTabs(t *testing.T) {
	u, a := newTestUI(t)
	s, _ := a.Settings()
	s.General.MaxDocTabs = 2
	if _, err := a.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	u.settings.Set(s)
	root := t.TempDir()
	file := filepath.Join(root, "a.md")
	writeFile(t, file, "a")
	w := newWindowState(u, &model.OpenTarget{Kind: "directory", Path: root}, 1)
	ws := w.workspace.Peek()
	ws.tabs.openFile(file)

	w.openTempDocument()
	if got := ws.tabs.order.Peek(); len(got) != 2 || got[1] != tempDocKey {
		t.Fatalf("temp doc should open in workspace window, order=%v", got)
	}
	if ws.target.Kind != "directory" || ws.target.Path != root || ws.tree == nil {
		t.Fatalf("workspace state should be preserved: %+v", ws.target)
	}

	// 达到上限后再次新建临时文档，按工作区标签页替换逻辑淘汰最久未用的非活动标签。
	w.openTempDocument()
	if got := ws.tabs.order.Peek(); !slices.Equal(got, []string{tempDocKey, tempDocKeyFor(1)}) {
		t.Fatalf("oldest tab should be replaced after reaching max tabs, order=%v", got)
	}
	if _, ok := ws.tabs.docs[file]; ok {
		t.Fatal("workspace file tab should be evicted")
	}
	if ws.tabs.active.Peek() != tempDocKeyFor(1) {
		t.Fatalf("new temp doc should be active, active=%q", ws.tabs.active.Peek())
	}
	if got := ws.tabs.docs[tempDocKeyFor(1)].title.Peek(); got != "*未命名1.md" {
		t.Fatalf("second temp doc title = %q", got)
	}
}

func TestSaveSecondTempDocumentRekeysCorrectTab(t *testing.T) {
	u, _ := newTestUI(t)
	outDir := t.TempDir()
	target := filepath.Join(outDir, "note1.md")
	var gotDefault string
	u.pickSave = func(_ *mygo.Window, defaultName string) (string, error) {
		gotDefault = defaultName
		return target, nil
	}
	w := newWindowState(u, nil, 1)
	w.openTempDocument()
	w.openTempDocument()
	ws := w.workspace.Peek()
	d := ws.tabs.docs[tempDocKeyFor(1)]
	if d == nil {
		t.Fatal("second temp doc missing")
	}
	if err := d.SaveNow(); err != nil {
		t.Fatal(err)
	}
	if gotDefault != "未命名1.md" {
		t.Fatalf("default save name = %q, want 未命名1.md", gotDefault)
	}
	if ws.tabs.docs[target] != d {
		t.Fatal("saved temp doc should be rekeyed to target path")
	}
	if _, ok := ws.tabs.docs[tempDocKeyFor(1)]; ok {
		t.Fatal("old temp key should be removed after save")
	}
	if _, ok := ws.tabs.docs[tempDocKey]; !ok {
		t.Fatal("first temp doc should remain open")
	}
	if !slices.Contains(ws.tabs.order.Peek(), tempDocKey) || !slices.Contains(ws.tabs.order.Peek(), target) {
		t.Fatalf("tab order after saving second temp doc = %v", ws.tabs.order.Peek())
	}
}

func TestExternalFileOpenSkipsWorkspaceWindow(t *testing.T) {
	u, _ := newTestUI(t)
	root := t.TempDir()
	file := filepath.Join(root, "note.md")
	writeFile(t, file, "# Note")
	w := newWindowState(u, &model.OpenTarget{Kind: "directory", Path: root}, 1)
	u.registerWindow(w)

	if got := u.openExternalFile(&model.OpenTarget{Kind: "file", Path: file}); got != nil {
		t.Fatal("workspace window should not be reused as non-workspace window")
	}
	if len(w.workspace.Peek().tabs.order.Peek()) != 0 {
		t.Fatalf("workspace window tabs should remain empty, order=%v", w.workspace.Peek().tabs.order.Peek())
	}
}

func TestCloseLastNonWorkspaceTabLeavesWindowEmptyForClose(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "note.md")
	writeFile(t, file, "# Note")
	w := newWindowState(u, &model.OpenTarget{Kind: "file", Path: file}, 1)
	ws := w.workspace.Peek()
	if !ws.tabs.closeActive() {
		t.Fatal("closeActive should close the last tab")
	}
	if len(ws.tabs.order.Peek()) != 0 || ws.tabs.active.Peek() != "" {
		t.Fatalf("last tab should be removed, order=%v active=%q", ws.tabs.order.Peek(), ws.tabs.active.Peek())
	}
}

func TestFindBarEscapeClosesWhenFocusOutsideSearchBox(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "note.md")
	writeFile(t, file, "# Title\n\nAlpha beta alpha\n")
	w := newWindowState(u, &model.OpenTarget{Kind: "file", Path: file}, 1)
	tt := ui.NewTester(func() { w.view() }, 1000, 700)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("alpha")
	d := w.workspace.Peek().tabs.activeDoc()
	if d == nil || !d.find.open.Peek() {
		t.Fatal("find bar should be open")
	}
	// 点击正文把焦点移出搜索框，并恢复查找命中选区：编辑器自身会消费
	// Escape（折叠选区），查找栏仍应被关闭。
	tt.ClickAt(ui.Point{X: 500, Y: 300})
	if tt.Focused("查找") {
		t.Fatal("focus should have left the search field")
	}
	if !d.find.open.Peek() {
		t.Fatal("clicking the editor should not close the find bar")
	}
	d.find.compute()
	if a, z := d.doc.Selection(); a == z {
		t.Fatal("find should select the match in the editor")
	}
	tt.Key(0, ui.KeyEscape)
	if d.find.open.Peek() {
		t.Fatal("Escape from editor should close the find bar")
	}
	assertClean(t, tt)
}

func TestFindBarEscapeClosesWithoutFocus(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "note.md")
	writeFile(t, file, "# Title\n\nalpha\n")
	w := newWindowState(u, &model.OpenTarget{Kind: "file", Path: file}, 1)
	tt := ui.NewTester(func() { w.view() }, 1000, 700)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("alpha")
	d := w.workspace.Peek().tabs.activeDoc()
	if d == nil || !d.find.open.Peek() {
		t.Fatal("find bar should be open")
	}
	// 焦点在搜索框内且带有查询词时，Escape 也应直接关闭而非只清空。
	tt.Key(0, ui.KeyEscape)
	if d.find.open.Peek() {
		t.Fatal("Escape in search box should close the find bar")
	}

	tt.Key(ui.Cmd, ui.KeyF)
	tt.SetFocused(false) // 窗口失焦会清除当前元素的焦点
	if !d.find.open.Peek() {
		t.Fatal("find bar should still be open before Escape without focus")
	}
	tt.Key(0, ui.KeyEscape)
	if d.find.open.Peek() {
		t.Fatal("Escape without focus should close the find bar")
	}
	assertClean(t, tt)
}

func TestWorkspaceSearchEscapeClosesWhenFocusOutsideInput(t *testing.T) {
	u, _ := newTestUI(t)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "note.md"), "alpha\n")
	w := newWindowState(u, &model.OpenTarget{Kind: "directory", Path: root}, 1)
	tt := ui.NewTester(func() { w.view() }, 1000, 700)
	tt.Frame()
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	ws := w.workspace.Peek()
	if ws == nil || ws.search == nil || !ws.search.open.Peek() {
		t.Fatal("workspace search dialog should be open")
	}
	if err := tt.Focus("关闭"); err != nil {
		t.Fatalf("focus dialog close button: %v", err)
	}
	if tt.Focused("搜索工作区") {
		t.Fatal("focus should have left the workspace search input")
	}
	// 再次按快捷键应把焦点移回搜索框。
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	if !tt.Focused("搜索工作区") {
		t.Fatal("pressing the workspace search shortcut again should focus the input")
	}
	if err := tt.Focus("关闭"); err != nil {
		t.Fatalf("focus dialog close button: %v", err)
	}
	tt.Key(0, ui.KeyEscape)
	if ws.search.open.Peek() {
		t.Fatal("Escape outside the search input should close workspace search")
	}
	assertClean(t, tt)
}

func TestFindShortcutRefocusesOpenFindBar(t *testing.T) {
	u, _ := newTestUI(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "note.md")
	writeFile(t, file, "# Title\n\nalpha\n")
	w := newWindowState(u, &model.OpenTarget{Kind: "file", Path: file}, 1)
	tt := ui.NewTester(func() { w.view() }, 1000, 700)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("alpha")
	if !tt.Focused("查找") {
		t.Fatal("find input should be focused right after opening")
	}
	tt.ClickAt(ui.Point{X: 500, Y: 300})
	if tt.Focused("查找") {
		t.Fatal("focus should have left the search field")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	if !tt.Focused("查找") {
		t.Fatal("pressing the find shortcut again should focus the search field")
	}
	d := w.workspace.Peek().tabs.activeDoc()
	if d == nil || !d.find.open.Peek() || d.find.query.Peek() != "alpha" {
		t.Fatal("find bar and its query should stay open")
	}
	assertClean(t, tt)
}

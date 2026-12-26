package ui

import (
	"bytes"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
	"github.com/egoist/mygo/ui/richtext"

	"veda/internal/files"
	"veda/internal/model"
)

const (
	docStatusIdle = iota
	docStatusSaving
	docStatusSaved
	docStatusError
)

const (
	previewNone = iota
	previewLoading
	previewLive
	previewFailed
)

var (
	errPreviewNoWindow = errors.New("窗口未就绪")

	headingPanelTransition = &ui.Transition{
		Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut},
		Width:     true,
	}
	headingHandleTransition = &ui.Transition{
		Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut},
		Opacity:   true,
		Pose:      true,
	}
)

const headingResizeHandleWidth = 5

// DocState 是一个打开文档的完整运行期状态（内容、编辑器、查看状态、预览、查找）。
type DocState struct {
	w    *WindowState
	tabs *TabsState
	app  interface {
		Stat(string) (*model.FileMeta, error)
		ReadText(string) (*model.TextFile, error)
		WriteText(string, string) error
		ReadMedia(string) ([]byte, string, error)
		SaveAsset(string, string, string, string, []byte) (*model.ImportedAsset, error)
		ResolveImagePath(string, string, string) (string, error)
		SearchContent(string, string, model.SearchOptions) (*model.SearchResult, error)
		PreviewURL(int, string, string) (string, error)
		ReleasePreview(string)
		OpenURL(string) error
	}
	path    string
	tempDoc bool

	// 加载状态。
	loaded     *ui.Signal[bool]
	missing    *ui.Signal[bool]
	loadErr    *ui.Signal[string]
	meta       *model.FileMeta
	kind       string // "markdown" | "text" | "html" | "media" | "unsupported"
	plain      bool
	isHTML     bool
	mediaData  []byte
	mediaErr   string
	crlf       bool
	generation *ui.Signal[int]

	// 编辑与保存状态。
	doc       *richtext.Document
	editing   *ui.Signal[bool]
	writable  *ui.Signal[bool]
	status    *ui.Signal[int]
	saveErr   *ui.Signal[string]
	dirtySig  *ui.Signal[bool]
	title     *ui.Signal[string]
	lastSaved string
	dirty     bool
	saveTimer *time.Timer
	savedGen  int
	closed    bool

	// HTML 预览状态。
	previewMode      *ui.Signal[bool]
	previewState     *ui.Signal[int]
	previewErr       *ui.Signal[string]
	webView          *ui.Signal[ui.NativeWebView]
	previewToken     string
	webViewDestroy   func()
	previewView      ui.NativeWebView
	webViewDestroyed bool

	// 查找与高亮。
	find           *FindState
	headingOpen    *ui.Signal[bool]
	headingWidth   *ui.Signal[float32]
	highlightPara  *ui.Signal[int]
	highlightStart *ui.Signal[int]
	highlightEnd   *ui.Signal[int]
	spansVersion   *ui.Signal[int]

	pendingReveal *model.SearchMatch

	// 外部文件监听与本地资源追踪。
	localAssets map[string]struct{}
	watch       *docWatch
	loadSeq     int

	// 浮动弹窗状态（链接、远程图片）。
	linkOpen   *ui.Signal[bool]
	linkURL    *ui.Signal[string]
	remoteOpen *ui.Signal[bool]
	remoteURL  *ui.Signal[string]
	remoteErr  *ui.Signal[string]
}

func newDocState(tabs *TabsState, path string) *DocState {
	w := tabs.w
	settings := w.settings()
	headOpen := settings.Markdown.ShowHeadingPanel
	d := &DocState{
		w:              w,
		tabs:           tabs,
		app:            w.app,
		path:           path,
		loaded:         ui.NewSignal(false),
		missing:        ui.NewSignal(false),
		loadErr:        ui.NewSignal(""),
		generation:     ui.NewSignal(0),
		editing:        ui.NewSignal(false),
		writable:       ui.NewSignal(false),
		status:         ui.NewSignal(docStatusIdle),
		saveErr:        ui.NewSignal(""),
		dirtySig:       ui.NewSignal(false),
		title:          ui.NewSignal(fileBase(path)),
		previewMode:    ui.NewSignal(false),
		previewState:   ui.NewSignal(previewNone),
		previewErr:     ui.NewSignal(""),
		webView:        ui.NewSignal[ui.NativeWebView](nil),
		headingOpen:    ui.NewSignal(headOpen),
		headingWidth:   ui.NewSignal(float32(224)),
		highlightPara:  ui.NewSignal(-1),
		highlightStart: ui.NewSignal(0),
		highlightEnd:   ui.NewSignal(0),
		spansVersion:   ui.NewSignal(0),
		linkOpen:       ui.NewSignal(false),
		linkURL:        ui.NewSignal(""),
		remoteOpen:     ui.NewSignal(false),
		remoteURL:      ui.NewSignal(""),
		remoteErr:      ui.NewSignal(""),
		watch:          &docWatch{},
	}
	d.find = newFindState(d)
	return d
}

type docLoadResult struct {
	meta      *model.FileMeta
	missing   bool
	err       string
	kind      string
	plain     bool
	content   string
	crlf      bool
	mediaData []byte
	mediaErr  string
}

func classifyDoc(meta *model.FileMeta) string {
	if meta == nil || !meta.Exists || meta.IsDir {
		return "unsupported"
	}
	switch meta.Kind {
	case files.KindMarkdown:
		return "markdown"
	case files.KindText:
		ext := strings.ToLower(filepath.Ext(meta.Name))
		if ext == ".html" || ext == ".htm" || ext == ".xhtml" {
			return "html"
		}
		return "text"
	case files.KindImage, files.KindSVG, files.KindVideo:
		return "media"
	default:
		return "unsupported"
	}
}

func (d *DocState) workspacePath() string {
	ws := d.w.workspace.Peek()
	if ws != nil && ws.target != nil && ws.target.Kind == "directory" {
		// 只有文档在工作区内时才使用工作区根。
		if files.IsSameOrInside(ws.target.Path, d.path) {
			return ws.target.Path
		}
	}
	return ""
}

func (d *DocState) initTemp() {
	d.tempDoc = true
	d.kind = "markdown"
	d.plain = false
	d.isHTML = false
	d.crlf = false
	d.localAssets = nil
	d.doc = richtext.NewDocument(richtext.ParseMarkdown(""))
	d.lastSaved = ""
	d.meta = &model.FileMeta{Name: d.w.tr("editor.untitled"), Kind: files.KindMarkdown, Writable: true, Exists: true}
	d.writable.Set(true)
	d.editing.Set(true)
	d.dirty = true
	d.dirtySig.Set(true)
	d.refreshTitle()
	d.status.Set(docStatusIdle)
	d.spansVersion.Update(func(v int) int { return v + 1 })
	d.generation.Update(func(v int) int { return v + 1 })
	d.loaded.Set(true)
}

func (d *DocState) refreshTitle() {
	name := fileBase(d.path)
	if name == "" {
		name = d.w.tr("editor.untitled")
	}
	if d.dirtySig.Peek() {
		name = "*" + name
	}
	if d.title != nil {
		d.title.Set(name)
	}
}

func (d *DocState) displayName() string {
	if d.title != nil {
		if v := d.title.Peek(); v != "" {
			return v
		}
	}
	name := fileBase(d.path)
	if name == "" {
		name = d.w.tr("editor.untitled")
	}
	if d.dirtySig.Peek() {
		return "*" + name
	}
	return name
}

func (d *DocState) readDoc(path string) docLoadResult {
	meta, err := d.app.Stat(path)
	if err != nil {
		return docLoadResult{err: err.Error()}
	}
	if meta == nil || !meta.Exists {
		return docLoadResult{missing: true}
	}
	res := docLoadResult{meta: meta, kind: classifyDoc(meta), plain: true}
	switch res.kind {
	case "markdown", "text", "html":
		tf, err := d.app.ReadText(path)
		if err != nil {
			res.err = err.Error()
			return res
		}
		res.content = tf.Content
		res.crlf = strings.Contains(res.content, "\r\n")
		res.plain = res.kind != "markdown"
	case "media":
		data, _, err := d.app.ReadMedia(path)
		if err != nil {
			res.mediaErr = err.Error()
			return res
		}
		res.mediaData = data
	}
	return res
}

func (d *DocState) load() {
	path := d.path
	d.loadSeq++
	seq := d.loadSeq
	d.missing.Set(false)
	d.loadErr.Set("")
	runAsync(d.w, func() docLoadResult {
		return d.readDoc(path)
	}, func(res docLoadResult) {
		if d.closed || d.loadSeq != seq || d.path != path {
			return
		}
		d.applyLoad(res)
	})
}

// reloadExternal 在磁盘上的文件被 Veda 之外的程序修改、删除或重建时重新读取。
func (d *DocState) reloadExternal() {
	d.reloadExternalMode(false)
}

// reloadExternalAssets 用于文档引用的本地资源发生变化：即使文档正文未变也重新解析附件。
func (d *DocState) reloadExternalAssets() {
	d.reloadExternalMode(true)
}

func (d *DocState) reloadExternalMode(force bool) {
	if d == nil || d.closed || d.tempDoc || d.path == "" {
		return
	}
	path := d.path
	d.loadSeq++
	seq := d.loadSeq
	runAsync(d.w, func() docLoadResult {
		return d.readDoc(path)
	}, func(res docLoadResult) {
		if d.closed || d.loadSeq != seq || d.path != path {
			return
		}
		d.applyExternalLoad(res, force)
	})
}

func (d *DocState) applyExternalLoad(res docLoadResult, force bool) {
	if d.closed {
		return
	}
	if res.err != "" {
		d.loadErr.Set(res.err)
		d.loaded.Set(true)
		return
	}
	if res.missing || res.meta == nil {
		d.destroyPreview()
		d.missing.Set(true)
		d.loadErr.Set("")
		d.loaded.Set(true)
		d.refreshTitle()
		return
	}
	wasMissing := d.missing.Peek()
	d.missing.Set(false)
	d.loadErr.Set("")
	if res.kind == "media" {
		d.meta = res.meta
		changed := wasMissing || d.kind != res.kind || d.mediaErr != res.mediaErr || !bytes.Equal(d.mediaData, res.mediaData)
		d.kind = res.kind
		d.plain = res.plain
		d.isHTML = false
		d.writable.Set(res.meta.Writable)
		if !changed {
			d.loaded.Set(true)
			return
		}
		d.mediaData = res.mediaData
		d.mediaErr = res.mediaErr
		d.generation.Update(func(v int) int { return v + 1 })
		d.refreshTitle()
		d.loaded.Set(true)
		return
	}
	isText := res.kind == "markdown" || res.kind == "text" || res.kind == "html"
	if !isText {
		d.meta = res.meta
		if wasMissing || d.kind != res.kind {
			d.kind = res.kind
			d.plain = res.plain
			d.isHTML = false
			d.writable.Set(res.meta.Writable)
			d.generation.Update(func(v int) int { return v + 1 })
		}
		d.refreshTitle()
		d.loaded.Set(true)
		return
	}
	if !force && !wasMissing && d.kind == res.kind && d.doc != nil && d.lastSaved == res.content {
		d.meta = res.meta
		d.writable.Set(res.meta.Writable)
		if !res.meta.Writable && d.editing.Peek() {
			d.editing.Set(false)
		}
		d.loaded.Set(true)
		return
	}
	// 本地有未保存修改时不覆盖用户草稿，只更新元信息。
	if d.dirty {
		d.meta = res.meta
		d.writable.Set(res.meta.Writable)
		d.loaded.Set(true)
		d.refreshTitle()
		return
	}
	wasEditing := d.editing.Peek()
	wasPreview := d.previewMode.Peek()
	d.destroyPreview()
	d.meta = res.meta
	d.kind = res.kind
	d.plain = res.plain
	d.isHTML = res.kind == "html"
	d.crlf = res.crlf
	d.mediaData = nil
	d.mediaErr = ""
	d.writable.Set(res.meta.Writable)
	var doc *richtext.Document
	if d.kind == "markdown" {
		text := d.hydrateMarkdown(richtext.ParseMarkdown(res.content))
		doc = richtext.NewDocument(text)
	} else {
		doc = richtext.NewDocument(richtext.NewText(res.content))
	}
	d.doc = doc
	d.lastSaved = res.content
	d.dirty = false
	d.dirtySig.Set(false)
	if d.saveTimer != nil {
		d.saveTimer.Stop()
		d.saveTimer = nil
	}
	editing := wasEditing
	if wasMissing {
		editing = res.meta.Writable && !d.w.settings().General.AutoReadonly
	}
	if !res.meta.Writable {
		editing = false
	}
	d.editing.Set(editing)
	if editing {
		d.previewMode.Set(false)
	} else if d.isHTML {
		d.previewMode.Set(wasPreview || wasMissing && d.w.settings().Html.DefaultView == "preview")
	} else {
		d.previewMode.Set(false)
	}
	d.clearHighlight()
	d.spansVersion.Update(func(v int) int { return v + 1 })
	d.generation.Update(func(v int) int { return v + 1 })
	d.refreshTitle()
	d.loaded.Set(true)
	if d.isHTML && !editing && d.previewMode.Peek() && d.tabs != nil && d.tabs.active.Peek() == d.path {
		d.ensurePreview()
	}
	if d.pendingReveal != nil {
		d.revealPendingMatch()
	}
}

func (d *DocState) applyLoad(res docLoadResult) {
	if d.closed {
		return
	}
	if res.err != "" {
		d.loadErr.Set(res.err)
		d.loaded.Set(true)
		return
	}
	if res.missing || res.meta == nil {
		d.missing.Set(true)
		d.loaded.Set(true)
		return
	}
	d.meta = res.meta
	d.kind = res.kind
	d.plain = res.plain
	d.isHTML = res.kind == "html"
	d.crlf = res.crlf
	d.mediaData = res.mediaData
	d.mediaErr = res.mediaErr
	d.writable.Set(res.meta.Writable)
	if d.kind == "markdown" || d.kind == "text" || d.kind == "html" {
		var doc *richtext.Document
		if d.kind == "markdown" {
			text := d.hydrateMarkdown(richtext.ParseMarkdown(res.content))
			doc = richtext.NewDocument(text)
		} else {
			doc = richtext.NewDocument(richtext.NewText(res.content))
		}
		d.doc = doc
		d.lastSaved = res.content
		editing := res.meta.Writable && !d.w.settings().General.AutoReadonly
		d.editing.Set(editing)
		if editing {
			d.previewMode.Set(false)
		} else if d.isHTML {
			d.previewMode.Set(d.w.settings().Html.DefaultView == "preview")
		} else {
			d.previewMode.Set(false)
		}
		d.spansVersion.Update(func(v int) int { return v + 1 })
		d.generation.Update(func(v int) int { return v + 1 })
	}
	d.refreshTitle()
	d.loaded.Set(true)
	if d.pendingReveal != nil {
		d.revealPendingMatch()
	}
}

// hydrateMarkdown 给解析出的图片附件加载本地图片、读取尺寸/对齐元数据，
// 并保留原始 URL（含 query/hash）用于保存。
func (d *DocState) hydrateMarkdown(text richtext.Text) richtext.Text {
	d.localAssets = map[string]struct{}{}
	wsPath := d.workspacePath()
	fromDir := filepath.Dir(d.path)
	type alignFix struct {
		start int
		align richtext.Alignment
	}
	var fixes []alignFix
	for start, par := range text.Paragraphs() {
		parLen := 0
		singleAttachment := false
		var onlyAttachment *richtext.Attachment
		for _, run := range par.Runs {
			parLen += utf8.RuneCountInString(run.Text)
			if at := run.Attributes.Attachment; at != nil {
				if len(par.Runs) == 1 && run.Text == string(richtext.ObjectReplacement) {
					singleAttachment = true
					onlyAttachment = at
				}
				d.hydrateAttachment(at, wsPath, fromDir)
			}
		}
		if singleAttachment && onlyAttachment != nil {
			align, _, _ := imageMeta(onlyAttachment.URL)
			if align != "" {
				var a richtext.Alignment
				switch align {
				case "center":
					a = richtext.AlignCenter
				case "right":
					a = richtext.AlignEnd
				default:
					a = richtext.AlignStart
				}
				fixes = append(fixes, alignFix{start: start, align: a})
			}
		}
		_ = parLen
	}
	out := text
	// 逐个段落应用对齐（使用 Paragraphs 返回的 start 与 rune 长度重新计算）。
	if len(fixes) > 0 {
		idx := 0
		for start, par := range out.Paragraphs() {
			if idx < len(fixes) && fixes[idx].start == start {
				end := start
				for _, run := range par.Runs {
					end += utf8.RuneCountInString(run.Text)
				}
				out = out.FormatParagraphs(start, end, func(ps *richtext.ParagraphStyle) {
					ps.Align = fixes[idx].align
				})
				idx++
			}
			if idx >= len(fixes) {
				break
			}
		}
	}
	return out
}

// imageMeta 解析图片 URL 中的 width/with/height/align 元数据。
func imageMeta(rawURL string) (align string, width, height float32) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", 0, 0
	}
	q := u.Query()
	align = strings.ToLower(strings.TrimSpace(q.Get("align")))
	width = parseDimension(q.Get("width"))
	if width == 0 {
		width = parseDimension(q.Get("with"))
	}
	height = parseDimension(q.Get("height"))
	return align, width, height
}

func parseDimension(v string) float32 {
	v = strings.ToLower(strings.TrimSpace(v))
	v = strings.TrimSuffix(v, "px")
	if v == "" {
		return 0
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || n < 0 {
		return 0
	}
	return float32(n)
}

func (d *DocState) hydrateAttachment(at *richtext.Attachment, wsPath, fromDir string) {
	if at == nil {
		return
	}
	rawURL := at.URL
	align, width, height := imageMeta(rawURL)
	_ = align
	if width > 0 {
		at.Width = width
	}
	if height > 0 {
		at.Height = height
	}
	if strings.HasPrefix(rawURL, "http://") || strings.HasPrefix(rawURL, "https://") {
		if at.Width == 0 {
			at.Width = 360
		}
		if at.Height == 0 {
			at.Height = 220
		}
		d.setAttachmentPlaceholder(at, rawURL)
		at.Element = remoteImageElement(rawURL, at.Height)
		return
	}
	if at.Image != nil {
		return
	}
	if rawURL == "" {
		return
	}
	clean := stripImageMeta(rawURL)
	resolved, err := d.app.ResolveImagePath(wsPath, fromDir, clean)
	if err != nil {
		d.setAttachmentPlaceholder(at, rawURL)
		return
	}
	if d.localAssets != nil {
		d.localAssets[filepath.Clean(resolved)] = struct{}{}
	}
	info, err := os.Stat(resolved)
	if err != nil || info.IsDir() || info.Size() > 64<<20 {
		d.setAttachmentPlaceholder(at, rawURL)
		return
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		d.setAttachmentPlaceholder(at, rawURL)
		return
	}
	src, err := ui.DecodeImage(data)
	if err != nil || src == nil {
		d.setAttachmentPlaceholder(at, rawURL)
		return
	}
	at.Image = src
	if at.Name == "" {
		at.Name = filepath.Base(resolved)
	}
}

func stripImageMeta(raw string) string {
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		return raw[:i]
	}
	return raw
}

func (d *DocState) setAttachmentPlaceholder(at *richtext.Attachment, label string) {
	at.Draw = func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, s.Palette.SurfaceHover, 6)
		if label == "" {
			return
		}
		layout := p.ShapeText(label, s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted)), max(r.W-16, 20))
		p.Text(layout, r.X+8, r.Y+8, s.Palette.TextMuted)
	}
}

func (d *DocState) revealPendingMatch() {
	if d.pendingReveal == nil || d.doc == nil {
		return
	}
	m := *d.pendingReveal
	d.pendingReveal = nil
	content := d.visibleText()
	start := -1
	end := -1
	if m.StartByte >= 0 && m.EndByte <= len(content) && m.StartByte <= m.EndByte && content[m.StartByte:m.EndByte] == m.Match {
		start, end = m.StartByte, m.EndByte
	} else if m.Match != "" {
		if idx := strings.Index(content, m.Match); idx >= 0 {
			start, end = idx, idx+len(m.Match)
		}
	}
	if start < 0 {
		return
	}
	startRune := utf8.RuneCountInString(content[:start])
	endRune := utf8.RuneCountInString(content[:end])
	para := strings.Count(content[:start], "\n")
	d.doc.SetSelection(startRune, endRune)
	d.doc.ScrollToParagraph(para, s.Center)
	pa, _ := d.doc.Text().ParagraphRange(para)
	d.highlightPara.Set(para)
	d.highlightStart.Set(max(0, startRune-pa))
	d.highlightEnd.Set(max(0, endRune-pa))
	d.spansVersion.Update(func(v int) int { return v + 1 })
}

func (d *DocState) visibleText() string {
	if d.doc == nil {
		return ""
	}
	return d.doc.Text().String()
}

func (d *DocState) serialize() string {
	if d.doc == nil {
		return ""
	}
	var out string
	if d.kind == "markdown" {
		out = d.doc.Text().Markdown()
	} else {
		out = d.doc.Text().String()
	}
	if d.crlf && d.kind != "markdown" {
		out = strings.ReplaceAll(strings.ReplaceAll(out, "\r\n", "\n"), "\n", "\r\n")
	}
	return out
}

func (d *DocState) runOnMain(fn func()) {
	if d.w.win == nil {
		fn()
		return
	}
	if d.w.win.IsDestroyed() {
		return
	}
	d.w.win.Update(fn)
}

func (d *DocState) markDirty() {
	if d.closed || d.doc == nil || d.kind == "media" || d.kind == "unsupported" {
		return
	}
	d.dirty = true
	d.dirtySig.Set(true)
	d.refreshTitle()
	if d.status.Peek() != docStatusSaving {
		d.status.Set(docStatusIdle)
	}
	if d.saveTimer != nil {
		d.saveTimer.Stop()
		d.saveTimer = nil
	}
	// 临时文档在首次保存前只保存在内存里，不触发磁盘写入。
	if d.tempDoc && d.path == "" {
		return
	}
	d.saveTimer = time.AfterFunc(700*time.Millisecond, func() {
		d.runOnMain(func() { _ = d.SaveNow() })
	})
}

// SaveNow 把当前草稿写回磁盘；临时文档首次保存会先弹出保存位置选择框。
func (d *DocState) SaveNow() error {
	if d.closed || d.doc == nil {
		return nil
	}
	if d.tempDoc && d.path == "" {
		return d.saveTempAs()
	}
	return d.saveNowInternal()
}

// SaveNowQuiet 在关闭窗口/标签时使用：临时文档尚未落盘时直接丢弃，不弹出保存框。
func (d *DocState) SaveNowQuiet() error {
	if d.closed || d.doc == nil {
		return nil
	}
	if d.tempDoc && d.path == "" {
		return nil
	}
	return d.saveNowInternal()
}

func (d *DocState) saveNowInternal() error {
	if d.kind != "markdown" && d.kind != "text" && d.kind != "html" {
		return nil
	}
	if !d.writable.Peek() || !d.editing.Peek() {
		return nil
	}
	if !d.dirty && d.lastSaved == d.serialize() {
		if d.dirtySig.Peek() {
			d.dirtySig.Set(false)
			d.refreshTitle()
		}
		return nil
	}
	content := d.serialize()
	d.status.Set(docStatusSaving)
	d.saveErr.Set("")
	if err := d.app.WriteText(d.path, content); err != nil {
		d.status.Set(docStatusError)
		d.saveErr.Set(err.Error())
		return err
	}
	d.lastSaved = content
	d.dirty = false
	d.dirtySig.Set(false)
	d.refreshTitle()
	d.savedGen++
	gen := d.savedGen
	d.status.Set(docStatusSaved)
	time.AfterFunc(1200*time.Millisecond, func() {
		d.runOnMain(func() {
			if !d.closed && d.savedGen == gen && d.status.Peek() == docStatusSaved {
				d.status.Set(docStatusIdle)
				d.saveErr.Set("")
			}
		})
	})
	return nil
}

func (d *DocState) saveTempAs() error {
	pick := d.w.u.pickSave
	if pick == nil {
		return errors.New("未配置保存对话框")
	}
	defaultName := d.w.tr("editor.untitled")
	if d.w.win == nil {
		path, err := pick(nil, defaultName)
		if err != nil || strings.TrimSpace(path) == "" {
			return err
		}
		return d.applySavePath(path)
	}
	parent := d.w.win
	go func() {
		path, err := pick(parent, defaultName)
		if err != nil || strings.TrimSpace(path) == "" {
			return
		}
		if parent.IsDestroyed() {
			return
		}
		parent.Update(func() {
			if d.closed {
				return
			}
			_ = d.applySavePath(path)
		})
	}()
	return nil
}

func (d *DocState) applySavePath(path string) error {
	abs, err := filepath.Abs(strings.TrimSpace(path))
	if err != nil {
		return err
	}
	d.destroyPreview()
	d.path = abs
	d.tempDoc = false
	d.meta = &model.FileMeta{
		Name:     filepath.Base(abs),
		Path:     abs,
		Dir:      filepath.Dir(abs),
		Kind:     files.KindMarkdown,
		Writable: true,
		Exists:   true,
	}
	if d.tabs != nil {
		d.tabs.rekey(tempDocKey, abs)
	}
	d.writable.Set(true)
	d.editing.Set(true)
	d.dirty = true
	d.dirtySig.Set(true)
	d.refreshTitle()
	d.startExternalWatch()
	if d.saveTimer != nil {
		d.saveTimer.Stop()
		d.saveTimer = nil
	}
	return d.saveNowInternal()
}

func (d *DocState) setEditing(editing bool) {
	if !d.writable.Peek() {
		return
	}
	d.editing.Set(editing)
	if editing {
		d.previewMode.Set(false)
	} else if d.isHTML {
		d.previewMode.Set(d.w.settings().Html.DefaultView == "preview")
	}
}

func (d *DocState) startFind() {
	if d.kind != "markdown" && d.kind != "text" && d.kind != "html" {
		return
	}
	if d.isHTML && !d.editing.Peek() && d.previewMode.Peek() {
		return
	}
	d.find.start()
}

func (d *DocState) clearHighlight() {
	d.highlightPara.Set(-1)
	d.highlightStart.Set(0)
	d.highlightEnd.Set(0)
	d.spansVersion.Update(func(v int) int { return v + 1 })
}

func (d *DocState) rewritePath(newPath string) {
	if newPath == d.path {
		return
	}
	d.destroyPreview()
	d.path = newPath
	d.dirty = false
	d.dirtySig.Set(false)
	d.refreshTitle()
	d.startExternalWatch()
	d.loaded.Set(false)
	d.missing.Set(false)
	d.loadErr.Set("")
	d.load()
}

// rewritePathKeepDraft 在外部重命名当前有未保存修改的文档时，只更新路径而保留草稿。
func (d *DocState) rewritePathKeepDraft(newPath string) {
	if newPath == d.path {
		return
	}
	d.destroyPreview()
	d.path = newPath
	if d.meta != nil {
		d.meta.Path = newPath
		d.meta.Name = filepath.Base(newPath)
		d.meta.Dir = filepath.Dir(newPath)
	}
	if d.tempDoc && d.path != "" {
		d.tempDoc = false
	}
	d.refreshTitle()
	d.startExternalWatch()
}

func (d *DocState) destroyPreview() {
	if d.webViewDestroy != nil {
		d.webViewDestroy()
		d.webViewDestroy = nil
	}
	if d.previewToken != "" {
		d.app.ReleasePreview(d.previewToken)
		d.previewToken = ""
	}
	d.previewView = nil
	d.webView.Set(nil)
	d.previewState.Set(previewNone)
	d.webViewDestroyed = true
}

func (d *DocState) dispose() {
	if d.closed {
		return
	}
	d.closed = true
	if d.saveTimer != nil {
		d.saveTimer.Stop()
		d.saveTimer = nil
	}
	if d.find != nil && d.find.timer != nil {
		d.find.timer.Stop()
	}
	d.destroyPreview()
	d.stopExternalWatch()
}

func (d *DocState) view(hasSidebar bool) {
	ui.Column().Style(fillCol, s.Position(s.Relative)).Children(func() {
		d.headingOpenHandle(hasSidebar)
		d.find.view()
		d.header(hasSidebar)
		ui.Box().Style(dividerH)
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Position(s.Relative)).Children(func() {
			ui.Show(func() bool { return !d.loaded.Get() }, func() {
				ui.Column().Style(centerCol).Children(func() {
					ui.Text(d.w.tr("editor.loading")).Style(mutedText)
				})
			}, func() {
				ui.Show(func() bool { return d.missing.Get() }, func() {
					ui.Column().Style(centerCol).Children(func() {
						ui.Text(d.w.tr("editor.missing")).Style(mutedText)
					})
				}, func() {
					ui.Show(func() bool { return d.loadErr.Get() != "" }, func() {
						ui.Column().Style(centerCol, s.Padding(24)).Children(func() {
							ui.Text(func() string { return d.loadErr.Get() }).Style(s.TextColor(s.Palette.Danger))
						})
					}, func() {
						d.body(hasSidebar)
					})
				})
			})
		})
	})
	d.linkDialog()
	d.remoteImageDialog()
}

func (d *DocState) header(hasSidebar bool) {
	ui.Row().Style(
		s.Width(s.Fill), s.Height(40), s.NoShrink(true), s.Padding(0, 12),
		s.Gap(8), s.Align(s.Center), s.Background(s.Palette.Background),
	).Children(func() {
		ui.Text(d.title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.SingleLine(true), s.MaxWidth(320))
		ui.Text(func() string {
			switch d.status.Get() {
			case docStatusSaving:
				return d.w.tr("editor.saving")
			case docStatusSaved:
				return d.w.tr("editor.saved")
			case docStatusError:
				if msg := d.saveErr.Get(); msg != "" {
					return d.w.tr("editor.savedFailed") + ": " + msg
				}
				return d.w.tr("editor.savedFailed")
			}
			return ""
		}).Style(s.Dynamic(func() s.Attr {
			if d.status.Get() == docStatusError {
				return s.Of(mutedText, s.TextColor(s.Palette.Danger))
			}
			return mutedText
		}))
		ui.Spacer()
		ui.Show(func() bool {
			if !d.loaded.Get() || (d.kind != "markdown" && d.kind != "text" && d.kind != "html") {
				return false
			}
			// 预览模式或只读模式下不显示保存按钮。
			if !d.writable.Get() || !d.editing.Get() {
				return false
			}
			return !(d.isHTML && d.previewMode.Get())
		}, func() {
			saveLabel := d.w.tr("menu.save")
			iconButton("device-floppy", saveLabel, saveLabel, iconBtn).OnClick(func() {
				_ = d.SaveNow()
			})
		})
		ui.Show(func() bool { return d.isHTML && d.loaded.Get() && !d.editing.Get() }, func() {
			ui.Button("").Label(func() string {
				if d.previewMode.Get() {
					return d.w.tr("editor.previewSource")
				}
				return d.w.tr("editor.previewHtml")
			}).Tooltip(func() string {
				if d.previewMode.Get() {
					return d.w.tr("editor.previewSource")
				}
				return d.w.tr("editor.previewHtml")
			}).Style(iconBtn).OnClick(func() {
				d.previewMode.Set(!d.previewMode.Peek())
			}).Children(func() {
				ui.Icon(func() *ui.SVG {
					if d.previewMode.Get() {
						return svgIcon("code")
					}
					return svgIcon("eye")
				}).Style(s.Width(16), s.Height(16), s.NoShrink(true))
			})
		})
		ui.Button("").Label(func() string {
			if d.editing.Get() {
				return d.w.tr("editor.lockOn")
			}
			return d.w.tr("editor.lockOff")
		}).Tooltip(func() string {
			if d.editing.Get() {
				return d.w.tr("editor.lockOn")
			}
			return d.w.tr("editor.lockOff")
		}).Disabled(func() bool { return !d.writable.Get() }).Style(iconBtn).OnClick(func() {
			d.setEditing(!d.editing.Peek())
		}).Children(func() {
			ui.Icon(func() *ui.SVG {
				if d.editing.Get() {
					return svgIcon("lock-open")
				}
				return svgIcon("lock")
			}).Style(s.Width(16), s.Height(16), s.NoShrink(true))
		})
		if !hasSidebar {
			d.w.settingsButton()
			d.w.updateButton()
		}
	})
}

type docBodyKey struct {
	gen     int
	editing bool
	preview bool
	kind    string
}

// headingOpenHandle 在大纲面板收起时显示在文档区左边缘中间的细长把手，
// 工作区窗口中贴在侧边栏与文档区交界处，非工作区窗口中位于窗口最左侧。
func (d *DocState) headingOpenHandle(hasSidebar bool) {
	ui.Show(func() bool {
		return d.loaded.Get() && d.kind == "markdown" && !d.headingOpen.Get()
	}, func() {
		label := d.w.tr("headingPanel.open")
		btn := ui.Button("").Label(label).Tooltip(label).Style(
			s.Width(16), s.Height(48), s.Padding(0), s.Radius(8), s.NoShrink(true),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer),
			s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.12)}),
			s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
			s.Pressed(s.Background(s.Palette.SurfacePressed)),
			ui.Animate(headingHandleTransition),
			s.Enter(s.Opacity(0), s.X(-6)), s.Exit(s.Opacity(0), s.X(-6)),
		)
		if hasSidebar {
			btn.Style(s.Attach(s.AnchorLeft, s.AnchorCenter))
		} else {
			btn.Style(s.Attach(s.AnchorLeft, s.AnchorLeft))
		}
		btn.OnClick(func() { d.headingOpen.Set(true) })
		btn.Children(func() {
			ui.Icon(svgIcon("chevron-right")).Style(s.Width(13), s.Height(13), s.NoShrink(true))
		})
	})
}

func (d *DocState) body(hasSidebar bool) {
	ui.DynamicOn(func() docBodyKey {
		return docBodyKey{
			gen:     d.generation.Get(),
			editing: d.editing.Get(),
			preview: d.isHTML && !d.editing.Get() && d.previewMode.Get(),
			kind:    d.kind,
		}
	}, func(key docBodyKey) {
		switch key.kind {
		case "media":
			d.mediaView()
		case "markdown", "text", "html":
			if key.preview {
				d.htmlPreviewView()
				return
			}
			d.editorArea(key.editing, hasSidebar)
		default:
			ui.Column().Style(centerCol).Children(func() {
				ui.Text(d.w.tr("editor.unsupported")).Style(mutedText)
			})
		}
	})
}

func (d *DocState) editorArea(editing bool, hasSidebar bool) {
	if d.kind != "markdown" {
		ui.Column().Style(fillCol, s.Align(s.Center)).Children(func() {
			d.editorContent(editing)
		})
		return
	}
	// 拖动调整大纲面板宽度。
	var dragging bool
	var startX, startW float32
	ui.Row().Style(fillRow).Children(func() {
		// 大纲面板与拖动条放在同一个裁剪容器里，收起时宽度动画到 0。
		// 拖动过程中关掉过渡，避免指针移动被动画追赶。
		ui.Row().Style(fillRow, s.NoShrink(true), s.Overflow(s.Clip),
			s.Dynamic(func() s.Attr {
				w := float32(0)
				if d.headingOpen.Get() {
					w = d.headingWidth.Get() + headingResizeHandleWidth
				}
				if dragging {
					return s.Of(s.Width(s.Px(w)), ui.Animate(nil))
				}
				return s.Of(s.Width(s.Px(w)), ui.Animate(headingPanelTransition))
			}),
		).AccessHidden(func() bool { return !d.headingOpen.Get() }).IgnoreInput(func() bool { return !d.headingOpen.Get() }).Children(func() {
			d.headingPanelView()
			ui.Box().Style(
				s.Width(headingResizeHandleWidth), s.Height(s.Fill), s.NoShrink(true), s.Cursor(s.CursorResizeEW),
				s.Hover(s.Background(s.Palette.Accent.Alpha(0.25))),
			).OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					if ev.Button == 0 {
						dragging = true
						startX = ev.Window.X
						startW = d.headingWidth.Peek()
					}
				case ui.PointerMove:
					if !dragging {
						return
					}
					next := startW + ev.Window.X - startX
					if next < 160 {
						next = 160
					}
					if next > 560 {
						next = 560
					}
					d.headingWidth.Set(next)
				case ui.PointerRelease, ui.PointerCancel:
					dragging = false
				}
			})
		})
		ui.Column().Style(fillCol, s.Grow(1), s.MinWidth(0), s.Align(s.Center)).Children(func() {
			d.editorContent(editing)
		})
	})
}

func (d *DocState) editorWidthAttr() s.Attr {
	amount, percent := storeParseEditorWidth(d.w.settings().Markdown.EditorWidth)
	if percent {
		return s.Width(s.Percent(float32(amount)))
	}
	return s.Width(s.Px(float32(amount)))
}

func (d *DocState) editorContent(editing bool) {
	if d.kind == "markdown" {
		d.markdownToolbar(editing)
	}
	styleWidth := s.Dynamic(func() s.Attr {
		return s.Of(d.editorWidthAttr(), s.MaxWidth(s.Fill), s.Height(s.Fill), s.AlignSelf(s.Center))
	})
	if d.kind == "markdown" {
		d.markdownEditor(editing, styleWidth)
	} else {
		d.textEditor(editing, styleWidth, d.kind == "html")
	}
}

func (d *DocState) headingPanelView() {
	headings := ui.NewMemoFunc(func() []headingItem {
		if d.doc == nil {
			return nil
		}
		ver := d.doc.Version()
		_ = ver
		var out []headingItem
		ord := 0
		for _, par := range d.doc.Text().Paragraphs() {
			idx := ord
			ord++
			if par.Style.Heading <= 0 {
				continue
			}
			var sb strings.Builder
			for _, run := range par.Runs {
				sb.WriteString(run.Text)
			}
			text := strings.TrimSpace(sb.String())
			if text == "" {
				text = d.w.tr("headingPanel.empty")
			}
			out = append(out, headingItem{Index: idx, Level: par.Style.Heading, Text: text})
		}
		return out
	}, headingsEqual)
	ui.Column().Style(
		s.Height(s.Fill), s.Background(s.Palette.Surface),
		s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border),
		s.Dynamic(func() s.Attr { return s.Width(s.Px(d.headingWidth.Get())) }),
		s.MinWidth(0), s.NoShrink(true),
	).Children(func() {
		ui.Row().Style(s.Padding(8, 10), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(d.w.tr("headingPanel.title")).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.Grow(1))
			closeLabel := d.w.tr("headingPanel.close")
			iconButtonSized("x", closeLabel, closeLabel, 14, iconBtn, s.Padding(1, 4)).OnClick(func() {
				d.headingOpen.Set(false)
			})
		})
		ui.Box().Style(dividerH)
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Show(func() bool { return len(headings.Get()) == 0 }, func() {
				ui.Text(d.w.tr("headingPanel.empty")).Style(mutedText, s.Padding(10, 12))
			}, func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(4, 4), s.Gap(1)).Children(func() {
					ui.For(headings, func(h headingItem) int { return h.Index }, func(h headingItem) {
						ui.Text(h.Text).Style(
							s.Radius(5), s.FontSize(13),
							s.SingleLine(true), s.Cursor(s.CursorPointer), s.MaxWidth(s.Fill),
							s.Padding(4, 6, 4, 8+float32(min(h.Level-1, 3))*10),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
						).OnClick(func() {
							if d.doc != nil {
								d.doc.ScrollToParagraph(h.Index, s.Start)
							}
						})
					})
				})
			})
		})
	})
}

type headingItem struct {
	Index int
	Level int
	Text  string
}

func headingEqual(a, b headingItem) bool {
	return a.Index == b.Index && a.Level == b.Level && a.Text == b.Text
}

func headingsEqual(a, b []headingItem) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (d *DocState) openLinkDialog() {
	url := ""
	if d.doc != nil {
		url = d.doc.Formatting().Link
	}
	d.linkURL.Set(url)
	d.linkOpen.Set(true)
}

func (d *DocState) linkDialog() {
	ui.Dialog(d.linkOpen, func(panel ui.Element) {
		panel.Style(s.Width(420), s.Padding(18)).Label(d.w.tr("editor.linkTitle"))
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Text(d.w.tr("editor.linkTitle")).Style(s.FontSize(13), s.FontWeight(s.Medium))
			ui.TextInput(d.linkURL).Placeholder("https://").Label(d.w.tr("editor.linkTitle")).AutoFocus()
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Show(func() bool { return d.doc != nil && d.doc.Formatting().Link != "" }, func() {
					ui.Button(d.w.tr("editor.linkRemove")).OnClick(func() {
						if d.doc != nil {
							d.doc.SetLink("")
							d.markDirty()
						}
						d.linkOpen.Set(false)
					})
				})
				ui.Button(d.w.tr("drop.cancel")).OnClick(func() { d.linkOpen.Set(false) })
				ui.PrimaryButton(d.w.tr("editor.linkConfirm")).OnClick(func() {
					if d.doc != nil {
						d.doc.SetLink(strings.TrimSpace(d.linkURL.Peek()))
						d.markDirty()
					}
					d.linkOpen.Set(false)
				})
			})
		})
	})
}

func (d *DocState) remoteImageDialog() {
	ui.Dialog(d.remoteOpen, func(panel ui.Element) {
		panel.Style(s.Width(440), s.Padding(18)).Label(d.w.tr("editor.importRemoteImage"))
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Text(d.w.tr("editor.remoteImagePrompt")).Style(s.FontSize(13), s.FontWeight(s.Medium))
			ui.TextInput(d.remoteURL).Placeholder("https://").Label(d.w.tr("editor.remoteImageUrl")).AutoFocus()
			ui.Show(func() bool { return d.remoteErr.Get() != "" }, func() {
				ui.Text(func() string { return d.remoteErr.Get() }).Style(s.TextColor(s.Palette.Danger), s.FontSize(12))
			})
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(d.w.tr("remoteImageCancel")).OnClick(func() { d.remoteOpen.Set(false) })
				ui.PrimaryButton(d.w.tr("remoteImageConfirm")).OnClick(func() {
					raw := strings.TrimSpace(d.remoteURL.Peek())
					if !isRemoteImageURL(raw) {
						d.remoteErr.Set(d.w.tr("editor.remoteImageInvalid"))
						return
					}
					d.remoteErr.Set("")
					d.remoteOpen.Set(false)
					d.insertRemoteImage(raw)
				})
			})
		})
	})
}

func (d *DocState) openLink(raw string) {
	target := strings.TrimSpace(raw)
	if target == "" || strings.HasPrefix(target, "#") {
		return
	}
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "mailto:") {
		_ = d.app.OpenURL(target)
		return
	}
	// 工作区内的相对链接：尝试打开对应文本文件。
	ws := d.w.workspace.Peek()
	if ws != nil && ws.target.Kind == "directory" {
		candidate := filepath.Clean(filepath.Join(filepath.Dir(d.path), filepath.FromSlash(stripImageMeta(target))))
		if files.IsSameOrInside(ws.target.Path, candidate) {
			if meta, err := d.app.Stat(candidate); err == nil && meta.Exists && !meta.IsDir {
				ws.tabs.openFile(candidate)
				return
			}
		}
	}
	_ = d.app.OpenURL(target)
}

// local helpers to avoid importing store/ui style names in many files.
func storeParseEditorWidth(v string) (float64, bool) {
	// 与 store.ParseEditorWidth 保持一致；这里用简单解析避免额外依赖循环。
	trimmed := strings.TrimSpace(strings.ToLower(v))
	percent := strings.HasSuffix(trimmed, "%")
	trimmed = strings.TrimSuffix(strings.TrimSuffix(trimmed, "%"), "px")
	n, err := strconv.ParseFloat(strings.TrimSpace(trimmed), 64)
	if err != nil {
		return 750, false
	}
	if percent {
		if n < 10 {
			n = 10
		}
		if n > 100 {
			n = 100
		}
		return n, true
	}
	if n < 200 {
		n = 200
	}
	if n > 10000 {
		n = 10000
	}
	return n, false
}

func isRemoteImageURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func remoteImageElement(rawURL string, height float32) func(float32) ui.Element {
	return func(width float32) ui.Element {
		h := height
		if h < 80 {
			h = 220
		}
		return netimage.Image(rawURL, netimage.Options{MaxSide: 1600}).Style(
			s.Width(s.Px(width)), s.Height(s.Px(h)), s.Radius(6), s.Overflow(s.Clip),
		)
	}
}

func (d *DocState) insertRemoteImage(raw string) {
	if d.doc == nil {
		return
	}
	at := &richtext.Attachment{Name: filepath.Base(strings.SplitN(raw, "?", 2)[0]), URL: raw, Width: 360, Height: 220}
	d.setAttachmentPlaceholder(at, raw)
	at.Element = remoteImageElement(raw, at.Height)
	d.doc.InsertAttachment(at)
	d.markDirty()
}

func (d *DocState) insertLocalImage(name string, data []byte) {
	if d.doc == nil || len(data) == 0 {
		return
	}
	wsPath := d.workspacePath()
	runAsync(d.w, func() *struct {
		asset *model.ImportedAsset
		img   ui.ImageSource
		err   error
	} {
		asset, err := d.app.SaveAsset(wsPath, d.path, name, http.DetectContentType(data), data)
		if err != nil {
			return &struct {
				asset *model.ImportedAsset
				img   ui.ImageSource
				err   error
			}{err: err}
		}
		img, derr := ui.DecodeImage(data)
		return &struct {
			asset *model.ImportedAsset
			img   ui.ImageSource
			err   error
		}{asset: asset, img: img, err: derr}
	}, func(res *struct {
		asset *model.ImportedAsset
		img   ui.ImageSource
		err   error
	}) {
		if d.closed || d.doc == nil {
			return
		}
		if res.err != nil || res.asset == nil {
			if res.err != nil {
				d.saveErr.Set(res.err.Error())
				d.status.Set(docStatusError)
			}
			return
		}
		if d.localAssets == nil {
			d.localAssets = map[string]struct{}{}
		}
		d.localAssets[filepath.Clean(res.asset.Path)] = struct{}{}
		at := &richtext.Attachment{Name: res.asset.Name, URL: res.asset.MarkdownPath, Image: res.img}
		d.doc.InsertAttachment(at)
		d.markDirty()
	})
}

var _ = mygo.App

package ui

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
	path     string
	tempDoc  bool
	tempKey  string
	tempName string

	// 加载状态。
	loaded     *ui.Signal[bool]
	missing    *ui.Signal[bool]
	loadErr    *ui.Signal[string]
	meta       *model.FileMeta
	kind       string // "markdown" | "text" | "html" | "media" | "unsupported"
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
	previewMode    *ui.Signal[bool]
	previewState   *ui.Signal[int]
	previewErr     *ui.Signal[string]
	webView        *ui.Signal[ui.NativeWebView]
	previewToken   string
	webViewDestroy func()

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

func (d *DocState) initTemp(name string) {
	if strings.TrimSpace(name) == "" {
		name = d.w.tr("editor.untitled")
	}
	d.tempDoc = true
	d.tempName = name
	d.kind = "markdown"
	d.isHTML = false
	d.crlf = false
	d.localAssets = nil
	d.doc = richtext.NewDocument(richtext.ParseMarkdown(""))
	d.lastSaved = ""
	d.meta = &model.FileMeta{Name: name, Kind: files.KindMarkdown, Writable: true, Exists: true}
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

func (d *DocState) baseName() string {
	if d.tempName != "" {
		return d.tempName
	}
	if name := fileBase(d.path); name != "" {
		return name
	}
	return d.w.tr("editor.untitled")
}

func (d *DocState) refreshTitle() {
	name := d.baseName()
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
	name := d.baseName()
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
	res := docLoadResult{meta: meta, kind: classifyDoc(meta)}
	switch res.kind {
	case "markdown", "text", "html":
		tf, err := d.app.ReadText(path)
		if err != nil {
			res.err = err.Error()
			return res
		}
		res.content = tf.Content
		res.crlf = strings.Contains(res.content, "\r\n")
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
	defaultName := d.baseName()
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
	oldKey := d.tempKey
	d.destroyPreview()
	d.path = abs
	d.tempDoc = false
	d.tempKey = ""
	d.tempName = ""
	d.meta = &model.FileMeta{
		Name:     filepath.Base(abs),
		Path:     abs,
		Dir:      filepath.Dir(abs),
		Kind:     files.KindMarkdown,
		Writable: true,
		Exists:   true,
	}
	if d.tabs != nil && oldKey != "" {
		d.tabs.rekey(oldKey, abs)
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
		d.tempKey = ""
		d.tempName = ""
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
	d.webView.Set(nil)
	d.previewState.Set(previewNone)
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

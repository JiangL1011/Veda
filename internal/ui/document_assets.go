package ui

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"veda/internal/files"
	"veda/internal/model"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
	"github.com/egoist/mygo/ui/richtext"
)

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
		singleAttachment := false
		var onlyAttachment *richtext.Attachment
		for _, run := range par.Runs {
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
	_, width, height := imageMeta(rawURL)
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
	clean := files.StripURLMeta(rawURL)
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

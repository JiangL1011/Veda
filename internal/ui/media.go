package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"veda/internal/files"
)

func (d *DocState) mediaView() {
	if d.mediaErr != "" {
		ui.Column().Style(centerCol).Children(func() {
			ui.Text(d.mediaErr).Style(s.TextColor(s.Palette.Danger))
		})
		return
	}
	if d.meta != nil && d.meta.Kind == files.KindVideo {
		d.videoView()
		return
	}
	src, err := ui.DecodeImage(d.mediaData)
	if err != nil || src == nil {
		ui.Column().Style(centerCol).Children(func() {
			ui.Text(d.w.tr("editor.unsupported")).Style(mutedText)
		})
		return
	}
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Padding(24)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Image(func() ui.ImageSource { return src }).Fit(ui.Contain).Style(s.MaxWidth(s.Fill), s.MaxHeight(s.Fill))
		})
	})
}

func (d *DocState) videoView() {
	player, err := video.Open(d.path)
	if err != nil {
		ui.Column().Style(centerCol).Children(func() {
			ui.Text(err.Error()).Style(s.TextColor(s.Palette.Danger))
		})
		return
	}
	ui.OnCleanup(func() { player.Close() })
	ui.Column().Style(fillCol).Children(func() {
		ui.Video(player).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Background(s.Hex("#000000")))
		ui.Row().Style(s.Padding(8, 12), s.Gap(8), s.Align(s.Center)).Children(func() {
			iconButton("player-play", "Play", "Play").OnClick(func() { player.Play() })
			iconButton("player-pause", "Pause", "Pause").OnClick(func() { player.Pause() })
			ui.Text(func() string {
				if player.Playing() {
					return "Playing"
				}
				return "Paused"
			}).Style(mutedText)
		})
	})
}

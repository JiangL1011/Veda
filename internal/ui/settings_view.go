package ui

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"veda/internal/model"
	"veda/internal/store"
)

var settingsPageNames = []string{
	"settings.nav.general",
	"settings.nav.markdown",
	"settings.nav.html",
	"settings.nav.shortcuts",
	"settings.nav.about",
}

func (w *WindowState) updateDraft(fn func(*model.AppSettings)) {
	draft := w.settingsDraft.Peek()
	fn(&draft)
	w.settingsDraft.Set(draft)
	// 主题设置即时生效，写盘仍然防抖。
	w.u.applyTheme(draft)
	w.scheduleSettingsSave()
}

func (w *WindowState) scheduleSettingsSave() {
	if w.settingsTimer != nil {
		w.settingsTimer.Stop()
	}
	w.settingsTimer = time.AfterFunc(280*time.Millisecond, func() {
		w.runOnMain(func() { w.flushSettingsSave() })
	})
}

func (w *WindowState) flushSettingsSave() {
	if w.settingsTimer != nil {
		w.settingsTimer.Stop()
		w.settingsTimer = nil
	}
	draft := w.settingsDraft.Peek()
	oldLang := w.u.settings.Peek().General.Language
	if err := w.u.SaveSettings(draft); err != nil {
		w.settingsErr.Set(err.Error())
		return
	}
	w.settingsErr.Set("")
	saved := w.u.settings.Peek()
	w.settingsDraft.Set(saved)
	if updaterReady() {
		setAutomaticChecks(saved.General.AutoCheckUpdates)
	}
	if oldLang != saved.General.Language {
		w.localeGen.Update(func(n int) int { return n + 1 })
	}
	if w.win != nil && !w.win.IsDestroyed() {
		// 语言切换后让原生菜单与 MyGo 文案跟随。
		applyMyGoLocale(saved.General.Language)
	}
}

func applyMyGoLocale(lang string) {
	defer func() { _ = recover() }()
	mygo.App.SetLocale(lang)
}

func (w *WindowState) settingsDialog() {
	ui.Watch(w.settingsOpen.Get, func(open, prev bool) {
		if prev && !open {
			w.flushSettingsSave()
		}
	})
	ui.Dialog(w.settingsOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(780), s.MaxWidth(s.Percent(94)), s.Height(580), s.MaxHeight(s.Percent(86)),
			s.Padding(0), s.Overflow(s.Clip), s.Background(s.Palette.Background),
		).Label(w.tr("settings.title"))
		ui.Column().Style(fillCol).Children(func() {
			// 顶部标题栏。
			ui.Row().Style(s.Height(46), s.NoShrink(true), s.Padding(0, 16), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border)).Children(func() {
				ui.Text(w.tr("settings.title")).Style(s.FontSize(15), s.FontWeight(s.Bold), s.Grow(1))
				closeLabel := w.tr("settings.close")
				iconButton("x", closeLabel, closeLabel, iconBtn).OnClick(func() { w.settingsOpen.Set(false) })
			})
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				// 左侧导航。
				ui.Column().Style(s.Width(170), s.NoShrink(true), s.Height(s.Fill), s.Padding(8), s.Gap(2), s.Background(s.Palette.Surface), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
					for i, key := range settingsPageNames {
						idx := i
						ui.Text(w.tr(key)).Style(s.Dynamic(func() s.Attr {
							base := s.Of(s.Padding(8, 10), s.Radius(6), s.FontSize(13), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
							if w.settingsPage.Get() == idx {
								return s.Of(base, s.Background(s.Palette.Accent.Alpha(0.16)), s.TextColor(s.Palette.Accent), s.FontWeight(s.Medium))
							}
							return base
						})).OnClick(func() { w.settingsPage.Set(idx) })
					}
				})
				// 右侧内容。
				ui.Column().Style(fillCol, s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Padding(20)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
							ui.DynamicOn(func() int { return w.settingsPage.Get() }, func(page int) {
								switch page {
								case 0:
									w.settingsGeneralPage()
								case 1:
									w.settingsMarkdownPage()
								case 2:
									w.settingsHtmlPage()
								case 3:
									w.settingsShortcutsPage()
								default:
									w.settingsAboutPage()
								}
							})
						})
					})
					ui.Box().Style(dividerH)
					ui.Row().Style(s.Width(s.Fill), s.Padding(10, 16), s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Show(func() bool { return w.settingsErr.Get() != "" }, func() {
							ui.Text(func() string { return w.settingsErr.Get() }).Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.Grow(1), s.SingleLine(true))
						})
						ui.Spacer()
						ui.Button(w.tr("settings.resetDefaults")).OnClick(func() {
							w.settingsDraft.Set(store.DefaultSettings())
							w.scheduleSettingsSave()
						})
						ui.PrimaryButton(w.tr("launch.close")).OnClick(func() { w.settingsOpen.Set(false) })
					})
				})
			})
		})
	})
}

func (w *WindowState) settingsRow(title, hint string, control func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Medium))
			if hint != "" {
				ui.Text(hint).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			}
		})
		ui.Box().Style(s.NoShrink(true)).Children(control)
	})
}

func (w *WindowState) settingsSection(title string, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold))
		body()
	})
}

func (w *WindowState) settingsGeneralPage() {
	draft := w.settingsDraft
	cur := draft.Peek()
	w.settingsSection(w.tr("settings.nav.general"), func() {
		theme := ui.NewSignal(cur.General.Theme)
		w.settingsRow(w.tr("settings.theme"), "", func() {
			ui.SelectNamed(theme, []string{"system", "light", "dark"}, func(v string) string {
				return w.tr("settings.theme." + v)
			}).Style(s.Width(150)).Label(w.tr("settings.theme")).OnChange(func() {
				w.updateDraft(func(a *model.AppSettings) { a.General.Theme = theme.Peek() })
			})
		})
		lang := ui.NewSignal(cur.General.Language)
		w.settingsRow(w.tr("settings.language"), "", func() {
			ui.SelectNamed(lang, []string{"zh-CN", "en"}, func(v string) string {
				if v == "en" {
					return w.tr("settings.language.en")
				}
				return w.tr("settings.language.zh")
			}).Style(s.Width(150)).Label(w.tr("settings.language")).OnChange(func() {
				w.updateDraft(func(a *model.AppSettings) { a.General.Language = lang.Peek() })
			})
		})
		autoRO := ui.NewSignal(cur.General.AutoReadonly)
		w.settingsRow(w.tr("settings.autoReadonly"), w.tr("settings.autoReadonlyHint"), func() {
			sw := ui.Switch(autoRO, "")
			sw.OnChange(func() {
				w.updateDraft(func(a *model.AppSettings) { a.General.AutoReadonly = autoRO.Peek() })
			})
		})
		w.settingsRow(w.tr("settings.maxDocTabs"), w.tr("settings.maxDocTabsHint"), func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				decLabel := w.tr("settings.decrease")
				iconButton("minus", decLabel, decLabel, iconBtn).OnClick(func() {
					w.updateDraft(func(a *model.AppSettings) {
						if a.General.MaxDocTabs > 1 {
							a.General.MaxDocTabs--
						}
					})
				})
				ui.Text(func() string { return strconv.Itoa(draft.Get().General.MaxDocTabs) }).Style(s.Width(30), s.TextAlign(s.Center), s.FontSize(13))
				incLabel := w.tr("settings.increase")
				iconButton("plus", incLabel, incLabel, iconBtn).OnClick(func() {
					w.updateDraft(func(a *model.AppSettings) {
						if a.General.MaxDocTabs < 100 {
							a.General.MaxDocTabs++
						}
					})
				})
			})
		})
		layout := ui.NewSignal(cur.General.DocTabsLayout)
		w.settingsRow(w.tr("settings.docTabsLayout"), "", func() {
			ui.SelectNamed(layout, []string{"single", "multi"}, func(v string) string {
				if v == "multi" {
					return w.tr("settings.docTabsLayout.multi")
				}
				return w.tr("settings.docTabsLayout.single")
			}).Style(s.Width(150)).Label(w.tr("settings.docTabsLayout")).OnChange(func() {
				w.updateDraft(func(a *model.AppSettings) { a.General.DocTabsLayout = layout.Peek() })
			})
		})
		mode := ui.NewSignal(cur.General.DragDropMode)
		w.settingsRow(w.tr("settings.dragDrop"), w.tr("settings.dragDropHint"), func() {
			ui.SelectNamed(mode, []string{"ask", "copy", "move"}, func(v string) string {
				return w.tr("settings.dragDrop." + v)
			}).Style(s.Width(150)).Label(w.tr("settings.dragDrop")).OnChange(func() {
				w.updateDraft(func(a *model.AppSettings) { a.General.DragDropMode = mode.Peek() })
			})
		})
		autoUp := ui.NewSignal(cur.General.AutoCheckUpdates)
		w.settingsRow(w.tr("settings.about.autoCheck"), "", func() {
			sw := ui.Switch(autoUp, "")
			sw.OnChange(func() {
				w.updateDraft(func(a *model.AppSettings) { a.General.AutoCheckUpdates = autoUp.Peek() })
			})
		})
	})
}

func (w *WindowState) settingsMarkdownPage() {
	cur := w.settingsDraft.Peek()
	w.settingsSection(w.tr("settings.nav.markdown"), func() {
		showHead := ui.NewSignal(cur.Markdown.ShowHeadingPanel)
		w.settingsRow(w.tr("settings.headingPanel"), w.tr("settings.headingPanelHint"), func() {
			sw := ui.Switch(showHead, "")
			sw.OnChange(func() {
				w.updateDraft(func(a *model.AppSettings) { a.Markdown.ShowHeadingPanel = showHead.Peek() })
			})
		})
		width := ui.NewSignal(cur.Markdown.EditorWidth)
		w.settingsRow(w.tr("settings.editorWidth"), w.tr("settings.editorWidthHint"), func() {
			ui.TextInput(width).Placeholder("750px").Style(s.Width(140)).Label(w.tr("settings.editorWidth")).OnChange(func() {
				w.updateDraft(func(a *model.AppSettings) { a.Markdown.EditorWidth = width.Peek() })
			})
		})
		ui.Text(w.tr("settings.editorWidthHint")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	})
}

func (w *WindowState) settingsHtmlPage() {
	cur := w.settingsDraft.Peek()
	w.settingsSection(w.tr("settings.nav.html"), func() {
		view := ui.NewSignal(cur.Html.DefaultView)
		w.settingsRow(w.tr("settings.html.defaultView"), w.tr("settings.html.defaultViewHint"), func() {
			ui.SelectNamed(view, []string{"preview", "source"}, func(v string) string {
				if v == "source" {
					return w.tr("settings.html.defaultView.source")
				}
				return w.tr("settings.html.defaultView.preview")
			}).Style(s.Width(150)).Label(w.tr("settings.html.defaultView")).OnChange(func() {
				w.updateDraft(func(a *model.AppSettings) { a.Html.DefaultView = view.Peek() })
			})
		})
	})
}

func (w *WindowState) settingsShortcutsPage() {
	cur := w.settingsDraft.Peek()
	w.settingsSection(w.tr("settings.nav.shortcuts"), func() {
		ui.Text(w.tr("settings.shortcuts.hint")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		scSearchFile := ui.NewSignal(parseShortcut(cur.Shortcuts.SearchCurrentFile))
		scSearchWS := ui.NewSignal(parseShortcut(cur.Shortcuts.SearchWorkspace))
		scCloseTab := ui.NewSignal(parseShortcut(cur.Shortcuts.CloseTab))
		updateField := func(which string, ks ui.KeyShortcut) {
			w.updateDraft(func(a *model.AppSettings) {
				val := shortcutFromKeyShortcut(ks)
				switch which {
				case "current":
					a.Shortcuts.SearchCurrentFile = val
				case "workspace":
					a.Shortcuts.SearchWorkspace = val
				case "close":
					a.Shortcuts.CloseTab = val
				}
			})
		}
		conflict := func(self *ui.Signal[ui.KeyShortcut]) func(ui.KeyShortcut) error {
			return func(ks ui.KeyShortcut) error {
				if ks.IsZero() {
					return nil
				}
				for _, other := range []*ui.Signal[ui.KeyShortcut]{scSearchFile, scSearchWS, scCloseTab} {
					if other == self {
						continue
					}
					if other.Peek() == ks {
						return errShortcutConflict{msg: w.tr("settings.shortcuts.conflict")}
					}
				}
				return nil
			}
		}
		rec := func(label string, sig *ui.Signal[ui.KeyShortcut], field string) {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Medium))
				r := ui.ShortcutRecorder(sig).Label(label).Placeholder(w.tr("settings.shortcuts.press")).Validate(conflict(sig))
				r.Style(s.Width(220))
				r.OnChange(func() { updateField(field, sig.Peek()) })
			})
		}
		rec(w.tr("settings.shortcuts.searchCurrentFile"), scSearchFile, "current")
		rec(w.tr("settings.shortcuts.searchWorkspace"), scSearchWS, "workspace")
		rec(w.tr("settings.shortcuts.closeTab"), scCloseTab, "close")
		ui.Text(w.tr("settings.shortcuts.closeTabHint")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Row().Children(func() {
			ui.Button(w.tr("settings.shortcuts.reset")).OnClick(func() {
				def := store.DefaultSettings().Shortcuts
				scSearchFile.Set(parseShortcut(def.SearchCurrentFile))
				scSearchWS.Set(parseShortcut(def.SearchWorkspace))
				scCloseTab.Set(parseShortcut(def.CloseTab))
				w.updateDraft(func(a *model.AppSettings) { a.Shortcuts = def })
			})
		})
	})
}

type errShortcutConflict struct{ msg string }

func (e errShortcutConflict) Error() string { return e.msg }

func (w *WindowState) settingsAboutPage() {
	info := w.u.App.AppInfo()
	w.settingsSection(w.tr("settings.nav.about"), func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text("VEDA").Style(s.FontSize(22), s.FontWeight(s.Bold), s.LetterSpacing(2))
			ui.Text(w.tr("settings.about.brandTagline")).Style(s.TextColor(s.Palette.TextMuted))
		})
		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.Text(w.tr("settings.about.version") + ": " + info.Version).Style(s.FontSize(13))
			ui.Text(w.tr("settings.about.platform") + ": " + info.Platform + "/" + info.Arch).Style(s.FontSize(13))
			ui.Show(func() bool { return w.u.available.Get() != "" }, func() {
				ui.Text(func() string { return w.tr("update.button") + ": " + w.u.available.Get() }).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
			})
			ui.Text(func() string {
				_ = w.u.updaterTick.Get()
				t := lastCheck()
				if t.IsZero() {
					return w.tr("settings.about.never")
				}
				return w.tf("settings.about.lastChecked", map[string]string{"time": t.Format("2006-01-02 15:04")})
			}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
		autoUp := ui.NewSignal(w.settingsDraft.Peek().General.AutoCheckUpdates)
		w.settingsRow(w.tr("settings.about.autoCheck"), "", func() {
			sw := ui.Switch(autoUp, "")
			sw.OnChange(func() {
				w.updateDraft(func(a *model.AppSettings) { a.General.AutoCheckUpdates = autoUp.Peek() })
			})
		})
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.PrimaryButton(w.tr("settings.about.check")).OnClick(func() { checkForUpdates() })
				ui.Button(w.tr("settings.about.releases")).OnClick(func() {
					_ = mygo.Shell.OpenExternal(info.ReleasesURL)
				})
			})
		})
	})
}

var _ = strings.TrimSpace

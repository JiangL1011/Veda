package ui

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

func updaterReady() (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	_ = updater.AvailableVersion()
	return true
}

func availableVersion() (version string) {
	defer func() {
		if recover() != nil {
			version = ""
		}
	}()
	return updater.AvailableVersion()
}

func automaticChecks() (on bool) {
	defer func() {
		if recover() != nil {
			on = true
		}
	}()
	return updater.AutomaticChecks()
}

func setAutomaticChecks(on bool) {
	defer func() { _ = recover() }()
	updater.SetAutomaticChecks(on)
}

func checkForUpdates() {
	defer func() { _ = recover() }()
	updater.CheckForUpdates()
}

func lastCheck() (t time.Time) {
	defer func() {
		if recover() != nil {
			t = time.Time{}
		}
	}()
	return updater.LastCheck()
}

// SetUpdaterPlugin 由 main 在 Run 前调用，安装 MyGo 更新窗口插件并映射自动检查设置。
func SetUpdaterPlugin(autoCheck bool) {
	mygo.Use(updater.New(updater.Options{DisableAutomaticChecks: true}))
	mygo.App.WhenReady(func() {
		setAutomaticChecks(autoCheck)
	})
}

func onUpdaterChange(fn func()) (off func()) {
	defer func() {
		if recover() != nil {
			off = func() {}
		}
	}()
	return updater.OnChange(fn)
}

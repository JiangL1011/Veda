package ui

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

var uiLanguage atomic.Value // string

func setUILanguage(lang string) {
	uiLanguage.Store(lang)
}

func currentUILanguage() string {
	if lang, ok := uiLanguage.Load().(string); ok && lang != "" {
		return lang
	}
	return "zh-CN"
}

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
	mygo.Use(updater.New(updater.Options{
		DisableAutomaticChecks: true,
		ErrorDetail: func(err error) string {
			if err != nil {
				log.Printf("updater: %v", err)
			}
			return updaterErrorDetail(currentUILanguage(), err)
		},
		Strings: map[string]updater.Strings{
			"zh-Hans": {
				Error:        "更新失败",
				CheckError:   "无法检查更新",
				InstallError: "无法安装更新",
			},
			"en": {
				Error:        "Update Failed",
				CheckError:   "Could not check for updates",
				InstallError: "Could not install the update",
			},
		},
	}))
	mygo.App.WhenReady(func() {
		setAutomaticChecks(autoCheck)
	})
}

// updaterErrorDetail 把 Go/网络层错误转换成用户可理解、可操作的提示，
// 原始错误由调用方记录到日志。
func updaterErrorDetail(lang string, err error) string {
	if err == nil {
		return ""
	}
	msg := strings.ToLower(err.Error())
	key := "update.error.generic"
	var uerr *url.Error
	var nerr net.Error
	switch {
	case errors.As(err, &uerr) || errors.As(err, &nerr) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, context.Canceled) ||
		containsAny(msg, "eof", "tls", "connection reset", "connection refused", "no such host",
			"network is unreachable", "no response within", "timeout", "i/o timeout", "download stalled"):
		key = "update.error.network"
	case containsAny(msg, " 403", " 429", "too many requests", "rate limit"):
		key = "update.error.rateLimit"
	case containsAny(msg, " 404", "incomplete manifest", "not found"):
		key = "update.error.notFound"
	case containsAny(msg, "signature", "verif", "checksum", "digest", "invalid size", "downloaded ", "corrupt"):
		key = "update.error.integrity"
	case containsAny(msg, "permission", "read-only", "operation not permitted", "cannot write", "access denied",
		"only app bundles", "cannot update itself"):
		key = "update.error.permission"
	}
	return Tr(lang, key)
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func onUpdaterChange(fn func()) (off func()) {
	defer func() {
		if recover() != nil {
			off = func() {}
		}
	}()
	return updater.OnChange(fn)
}

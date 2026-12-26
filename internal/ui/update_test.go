package ui

import (
	"context"
	"errors"
	"io"
	"net/url"
	"testing"

	"github.com/egoist/mygo/plugins/updater"
)

func TestUpdaterErrorDetail(t *testing.T) {
	cases := []struct {
		name string
		err  error
		key  string
	}{
		{"eof", &url.Error{Op: "Get", URL: "https://github.com", Err: io.EOF}, "update.error.network"},
		{"tls", errors.New("Get \"https://github.com\": tls: handshake failure"), "update.error.network"},
		{"timeout", context.DeadlineExceeded, "update.error.network"},
		{"rate limit", errors.New("GET https://github.com/x: 429 Too Many Requests"), "update.error.rateLimit"},
		{"not found", errors.New("GET https://github.com/x: 404 Not Found"), "update.error.notFound"},
		{"signature", errors.New("mygo: checking for updates: the manifest has no signature"), "update.error.integrity"},
		{"permission", errors.New("cannot write next to the app: permission denied"), "update.error.permission"},
		{"generic", errors.New("something else"), "update.error.generic"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, want := updaterErrorDetail("zh-CN", tc.err), Tr("zh-CN", tc.key); got != want {
				t.Fatalf("zh detail = %q, want %q", got, want)
			}
			if got, want := updaterErrorDetail("en", tc.err), Tr("en", tc.key); got != want {
				t.Fatalf("en detail = %q, want %q", got, want)
			}
		})
	}
	if got := updaterErrorDetail("zh-CN", nil); got != "" {
		t.Fatalf("nil error detail = %q, want empty", got)
	}
}

func TestApplyMyGoLocaleLocalizesBuiltIns(t *testing.T) {
	t.Cleanup(func() { applyMyGoLocale("zh-CN") })
	applyMyGoLocale("zh-CN")
	if got := updater.LocalizedStrings("zh-CN").Title; got != "软件更新" {
		t.Fatalf("zh updater title = %q", got)
	}
	applyMyGoLocale("en")
	if got := updater.LocalizedStrings("en").Title; got != "Software Update" {
		t.Fatalf("en updater title = %q", got)
	}
}

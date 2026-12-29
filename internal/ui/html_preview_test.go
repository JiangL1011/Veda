package ui

import "testing"

func TestPreviewNavigationAction(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"
	cases := []struct {
		url      string
		allow    bool
		external bool
	}{
		{"about:blank", true, false},
		{"veda-preview://localhost/" + token + "/index.html", true, false},
		{"veda-preview://localhost/" + token + "/sub/other.html#sec", true, false},
		{"http://veda-preview.localhost/" + token + "/other.html", true, false},
		{"veda-preview://localhost/__veda-key/" + token, true, false},
		{"https://example.com/", false, true},
		{"HTTP://EXAMPLE.COM/path", false, true},
		{"mailto:someone@example.com", false, true},
		{"veda-preview://localhost/other.html", false, false},
		{"veda-preview://localhost/" + token + "evil/other.html", false, false},
		{"file:///etc/passwd", false, false},
		{"javascript:void(0)", false, false},
	}
	for _, c := range cases {
		allow, external := previewNavigationAction(c.url, token)
		if allow != c.allow || external != c.external {
			t.Errorf("previewNavigationAction(%q) = (%v, %v), want (%v, %v)",
				c.url, allow, external, c.allow, c.external)
		}
	}
}

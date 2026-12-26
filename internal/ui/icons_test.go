package ui

import (
	"io/fs"
	"testing"

	"github.com/egoist/mygo/ui"

	"veda/internal/model"
)

func TestEmbeddedIconsParse(t *testing.T) {
	entries, err := fs.Glob(iconFiles, "icons/*.svg")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) < 90 {
		t.Fatalf("expected embedded icons, got %d", len(entries))
	}
	for _, path := range entries {
		data, err := iconFiles.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ui.ParseSVG(data); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
	for ext, name := range extensionIcons {
		if _, err := iconFiles.ReadFile("icons/" + name + ".svg"); err != nil {
			t.Errorf("extension icon %q references missing icon %q", ext, name)
		}
	}
	for base, name := range basenameIcons {
		if _, err := iconFiles.ReadFile("icons/" + name + ".svg"); err != nil {
			t.Errorf("basename icon %q references missing icon %q", base, name)
		}
	}
}

func TestFileTypeIcon(t *testing.T) {
	cases := []struct {
		name  string
		isDir bool
		want  string
	}{
		{"src", true, "folder"},
		{"note.md", false, "markdown"},
		{"main.go", false, "brand-golang"},
		{"package.json", false, "brand-npm"},
		{"Dockerfile", false, "brand-docker"},
		{"docker-compose.yml", false, "brand-docker"},
		{"Makefile", false, "terminal-2"},
		{".gitignore", false, "brand-git"},
		{".env", false, "file-text"},
		{"archive.tar.gz", false, "archive"},
		{"photo.png", false, "file-type-png"},
		{"clip.mp4", false, "video"},
		{"mystery.xyz", false, "file"},
		{"NOTES", false, "file-type-txt"},
		{"dir/note.md", false, "markdown"},
		{`dir\note.md`, false, "markdown"},
	}
	for _, tc := range cases {
		got := fileTypeIcon(model.FileEntry{Name: tc.name, IsDir: tc.isDir})
		if got != tc.want {
			t.Errorf("fileTypeIcon(%q, dir=%v) = %q, want %q", tc.name, tc.isDir, got, tc.want)
		}
	}
}

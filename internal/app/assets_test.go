package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAssetInWorkspaceUsesDotAssetsAndRelativePath(t *testing.T) {
	a := newTestApp(t)
	workspace := t.TempDir()
	docs := filepath.Join(workspace, "docs", "daily")
	doc := filepath.Join(docs, "note.md")
	writeFile(t, doc, "")
	png := []byte("\x89PNG\r\n\x1a\nimage")

	first, err := a.SaveAsset(workspace, doc, "pic.png", "image/png", png)
	if err != nil {
		t.Fatal(err)
	}
	second, err := a.SaveAsset(workspace, doc, "pic.png", "image/png", png)
	if err != nil {
		t.Fatal(err)
	}
	if first.Name != "pic.png" || second.Name != "pic(1).png" {
		t.Fatalf("names: %q %q", first.Name, second.Name)
	}
	if want := "../../.assets/pic.png"; first.MarkdownPath != want {
		t.Fatalf("markdown path = %q, want %q", first.MarkdownPath, want)
	}
	if want := filepath.Join(workspace, ".assets", "pic.png"); first.Path != want {
		t.Fatalf("asset path = %q, want %q", first.Path, want)
	}
	if _, err := os.Stat(first.Path); err != nil {
		t.Fatal(err)
	}
}

func TestSaveAssetNonWorkspaceUsesDocumentNamedAssetsDir(t *testing.T) {
	a := newTestApp(t)
	dir := t.TempDir()
	doc := filepath.Join(dir, "foo.md")
	writeFile(t, doc, "")
	asset, err := a.SaveAsset("", doc, "clip", "image/png", []byte("\x89PNG\r\n\x1a\nimage"))
	if err != nil {
		t.Fatal(err)
	}
	if asset.MarkdownPath != "foo.assets/clip.png" {
		t.Fatalf("markdown path = %q", asset.MarkdownPath)
	}
	if want := filepath.Join(dir, "foo.assets", "clip.png"); asset.Path != want {
		t.Fatalf("path = %q, want %q", asset.Path, want)
	}
}

func TestSaveAssetRejectsInvalidAndOversized(t *testing.T) {
	a := newTestApp(t)
	dir := t.TempDir()
	doc := filepath.Join(dir, "foo.txt")
	if _, err := a.SaveAsset("", doc, "bad.bin", "application/octet-stream", []byte("hello")); err == nil {
		t.Fatal("non-image should be rejected")
	}
	if _, err := a.SaveAsset("", doc, "big.png", "image/png", make([]byte, maxImportedAssetBytes+1)); err == nil {
		t.Fatal("oversized image should be rejected")
	}
}

func TestResolveImagePathStripsMetadataAndSearches(t *testing.T) {
	a := newTestApp(t)
	workspace := t.TempDir()
	noteDir := filepath.Join(workspace, "notes")
	asset := filepath.Join(workspace, ".assets", "pic.png")
	writeFile(t, asset, "x")
	writeFile(t, filepath.Join(workspace, "notes", "note.md"), "")

	got, err := a.ResolveImagePath(workspace, noteDir, "../.assets/pic.png?with=120&align=center#frag")
	if err != nil {
		t.Fatal(err)
	}
	if got != asset {
		t.Fatalf("resolved = %q, want %q", got, asset)
	}

	// 工作区根相对路径也可找到。
	got, err = a.ResolveImagePath(workspace, noteDir, ".assets/pic.png")
	if err != nil {
		t.Fatal(err)
	}
	if got != asset {
		t.Fatalf("root-relative resolved = %q", got)
	}

	// 非工作区窗口直接按文档相对路径解析。
	project := t.TempDir()
	assetPath := filepath.Join(project, "note.assets", "pic.png")
	writeFile(t, assetPath, "x")
	got, err = a.ResolveImagePath("", filepath.Join(project, "docs"), "../note.assets/pic.png")
	if err != nil {
		t.Fatal(err)
	}
	if got != assetPath {
		t.Fatalf("non-workspace resolved = %q, want %q", got, assetPath)
	}
}

func TestResolveImagePathLegacyUpwardAssets(t *testing.T) {
	a := newTestApp(t)
	project := t.TempDir()
	asset := filepath.Join(project, "assets", "nested", "pic.png")
	writeFile(t, asset, "x")
	from := filepath.Join(project, "docs", "daily")
	if err := os.MkdirAll(from, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := a.ResolveImagePath("", from, "assets/nested/pic.png")
	if err != nil {
		t.Fatal(err)
	}
	if got != asset {
		t.Fatalf("upward legacy = %q, want %q", got, asset)
	}
}

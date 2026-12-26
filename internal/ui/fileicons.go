package ui

import (
	"strings"

	"veda/internal/model"
)

// 文件类型图标映射与 main 分支 frontend/src/components/Icons.tsx 保持一致：
// 文件名是唯一依据，标签页与文件树对同一文件显示同一图标。

var extensionIcons = map[string]string{
	"md":       "markdown",
	"markdown": "markdown",
	"mdown":    "markdown",
	"mdx":      "markdown",

	"py":  "brand-python",
	"pyw": "brand-python",

	"js":  "file-type-js",
	"mjs": "brand-javascript",
	"cjs": "brand-nodejs",
	"jsx": "file-type-jsx",
	"ts":  "file-type-ts",
	"mts": "brand-typescript",
	"cts": "brand-typescript",
	"tsx": "file-type-tsx",

	"html": "file-type-html",
	"htm":  "file-type-html",
	"css":  "file-type-css",
	"scss": "brand-sass",
	"sass": "brand-sass",
	"less": "file-type-css",
	"vue":  "file-type-vue",

	"svelte": "brand-svelte",
	"go":     "brand-golang",
	"rs":     "file-type-rs",
	"java":   "coffee",
	"kt":     "brand-kotlin",
	"kts":    "brand-kotlin",
	"swift":  "brand-swift",
	"dart":   "brand-flutter",
	"php":    "file-type-php",
	"cs":     "brand-c-sharp",

	"c":   "brand-cpp",
	"h":   "brand-cpp",
	"cc":  "brand-cpp",
	"cpp": "brand-cpp",
	"cxx": "brand-cpp",
	"hpp": "brand-cpp",

	"rb":     "file-code",
	"lua":    "file-code",
	"r":      "file-code",
	"m":      "file-code",
	"mm":     "file-code",
	"vb":     "file-code",
	"pl":     "file-code",
	"pm":     "file-code",
	"fs":     "file-code",
	"fsx":    "file-code",
	"groovy": "file-code",
	"cr":     "file-code",
	"nim":    "file-code",
	"zig":    "file-code",
	"sol":    "file-code",
	"coffee": "coffee",
	"scala":  "file-code",
	"clj":    "file-code",
	"ex":     "file-code",
	"exs":    "file-code",
	"erl":    "file-code",
	"hs":     "file-code",
	"asm":    "file-code",
	"s":      "file-code",

	"json":  "json",
	"jsonc": "json",
	"json5": "json",
	"yaml":  "braces",
	"yml":   "braces",
	"toml":  "braces",

	"xml":   "file-type-xml",
	"plist": "file-type-xml",
	"sql":   "file-type-sql",

	"sqlite":  "database",
	"sqlite3": "database",
	"db":      "database",

	"graphql": "brand-graphql",
	"gql":     "brand-graphql",
	"proto":   "file-code",
	"cmake":   "file-code",
	"ipynb":   "json",

	"sh":   "terminal-2",
	"bash": "terminal-2",
	"zsh":  "terminal-2",
	"fish": "terminal-2",
	"ps1":  "brand-powershell",
	"bat":  "terminal-2",
	"cmd":  "terminal-2",

	"dockerfile": "brand-docker",
	"tf":         "brand-terraform",
	"tfvars":     "brand-terraform",
	"gradle":     "coffee",

	"properties":   "file-text",
	"ini":          "file-text",
	"conf":         "file-text",
	"cfg":          "file-text",
	"env":          "file-text",
	"editorconfig": "file-text",
	"diff":         "file-text",
	"patch":        "file-text",
	"lock":         "file-text",
	"mod":          "file-text",
	"sum":          "file-text",

	"log":  "file-type-txt",
	"txt":  "file-type-txt",
	"text": "file-type-txt",
	"csv":  "file-type-csv",
	"pdf":  "file-type-pdf",

	"doc":  "file-type-doc",
	"docx": "file-type-docx",
	"rtf":  "file-type-doc",

	"xls":  "file-type-xls",
	"xlsx": "file-type-xls",
	"ods":  "file-type-xls",

	"ppt":  "file-type-ppt",
	"pptx": "file-type-ppt",
	"odp":  "file-type-ppt",

	"png":  "file-type-png",
	"jpg":  "file-type-jpg",
	"jpeg": "file-type-jpg",
	"bmp":  "file-type-bmp",
	"svg":  "file-type-svg",
	"gif":  "photo",
	"webp": "photo",
	"ico":  "photo",
	"avif": "photo",
	"tif":  "photo",
	"tiff": "photo",

	"mp4":  "video",
	"webm": "video",
	"mov":  "video",
	"m4v":  "video",
	"mkv":  "video",
	"avi":  "video",
	"ogv":  "video",

	"mp3":  "file-music",
	"wav":  "file-music",
	"flac": "file-music",
	"aac":  "file-music",
	"m4a":  "file-music",
	"ogg":  "file-music",

	"zip": "file-zip",
	"tar": "archive",
	"gz":  "archive",
	"bz2": "archive",
	"xz":  "archive",
	"7z":  "archive",
	"rar": "archive",
	"tgz": "archive",
	"apk": "archive",
	"dmg": "archive",
	"jar": "archive",

	"woff":  "typography",
	"woff2": "typography",
	"ttf":   "typography",
	"otf":   "typography",

	"exe":  "binary",
	"dll":  "binary",
	"bin":  "binary",
	"wasm": "binary",
}

var basenameIcons = map[string]string{
	"dockerfile":          "brand-docker",
	"docker-compose.yml":  "brand-docker",
	"docker-compose.yaml": "brand-docker",
	"compose.yml":         "brand-docker",
	"compose.yaml":        "brand-docker",
	"package.json":        "brand-npm",
	"package-lock.json":   "brand-npm",
	"npm-shrinkwrap.json": "brand-npm",
	"angular.json":        "brand-angular",
	".gitignore":          "brand-git",
	".gitattributes":      "brand-git",
	".gitmodules":         "brand-git",
	".dockerignore":       "brand-docker",
	".editorconfig":       "file-text",
	"makefile":            "terminal-2",
	"gemfile":             "file-code",
	"rakefile":            "file-code",
	"license":             "file-text",
	"copying":             "file-text",
}

// fileTypeIcon 返回文件树与标签页共用的图标名。
func fileTypeIcon(e model.FileEntry) string {
	if e.IsDir {
		return "folder"
	}
	base := e.Name
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	base = strings.ToLower(base)
	ext := ""
	if i := strings.LastIndex(base, "."); i >= 0 {
		ext = base[i+1:]
	}
	if name, ok := basenameIcons[base]; ok {
		return name
	}
	if name, ok := extensionIcons[ext]; ok {
		return name
	}
	if ext != "" {
		return "file"
	}
	return "file-type-txt"
}

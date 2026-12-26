package model

// OpenTarget 是用户打开的文件或目录。
type OpenTarget struct {
	Kind string `json:"kind"` // "file" | "directory"
	Path string `json:"path"`
	File string `json:"file,omitempty"`
}

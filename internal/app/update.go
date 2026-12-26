package app

import "runtime"

// ReleasesURL 是 GitHub 发布页面地址。
const ReleasesURL = "https://github.com/JiangL1011/Veda/releases"

// AppInfo 是“关于”页需要的静态信息。
type AppInfo struct {
	Version     string
	Platform    string
	Arch        string
	ReleasesURL string
}

// AppInfo 返回当前版本与平台信息。
func (a *App) AppInfo() AppInfo {
	return AppInfo{
		Version:     a.version(),
		Platform:    runtime.GOOS,
		Arch:        runtime.GOARCH,
		ReleasesURL: ReleasesURL,
	}
}

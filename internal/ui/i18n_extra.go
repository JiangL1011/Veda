package ui

func init() {
	extra := map[string][2]string{
		"menu.file":         {"文件", "File"},
		"menu.newWindow":    {"新建窗口", "New Window"},
		"menu.openFile":     {"打开文件…", "Open File…"},
		"menu.openFolder":   {"打开文件夹…", "Open Folder…"},
		"menu.save":         {"保存", "Save"},
		"menu.closeWindow":  {"关闭窗口", "Close Window"},
		"menu.window":       {"窗口", "Window"},
		"editor.linkTitle":  {"链接地址", "Link URL"},
		"editor.imageTitle": {"网络图片地址", "Image URL"},
	}
	for k, v := range extra {
		zhCNMessages[k] = v[0]
		enMessages[k] = v[1]
	}
}

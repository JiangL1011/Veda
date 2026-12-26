package ui

func init() {
	extra := map[string][2]string{
		"menu.file":                        {"文件", "File"},
		"menu.newWindow":                   {"新建窗口", "New Window"},
		"menu.openFile":                    {"打开文件…", "Open File…"},
		"menu.openFolder":                  {"打开文件夹…", "Open Folder…"},
		"menu.save":                        {"保存", "Save"},
		"menu.closeWindow":                 {"关闭窗口", "Close Window"},
		"menu.window":                      {"窗口", "Window"},
		"editor.linkTitle":                 {"链接地址", "Link URL"},
		"editor.imageTitle":                {"网络图片地址", "Image URL"},
		"launch.workspaces":                {"工作区", "Workspaces"},
		"launch.open":                      {"打开", "Open"},
		"launch.newWorkspace":              {"新建工作区", "New Workspace"},
		"launch.newTempDoc":                {"新建临时文档", "New Temporary Document"},
		"launch.searchPlaceholder":         {"搜索工作区", "Search workspaces"},
		"launch.noMatches":                 {"没有匹配的工作区", "No matching workspaces"},
		"launch.openHint":                  {"选择单个文件，或打开整个文件夹。", "Open a single file or an entire folder."},
		"launch.newWorkspaceHint":          {"在指定位置创建一个空文件夹用于存放文档。", "Create an empty folder at the chosen location to hold documents."},
		"launch.name":                      {"名称：", "Name:"},
		"launch.location":                  {"位置：", "Location:"},
		"launch.chooseLocation":            {"选择位置", "Choose location"},
		"launch.workspaceWillCreate":       {"工作区将创建于：{path}", "Workspace will be created at: {path}"},
		"launch.create":                    {"创建", "Create"},
		"launch.newWorkspaceDefaultName":   {"untitled", "untitled"},
		"launch.workspaceNameRequired":     {"请输入工作区名称", "Enter a workspace name"},
		"launch.workspaceLocationRequired": {"请选择工作区位置", "Choose a workspace location"},
		"launch.createWorkspaceFailed":     {"创建失败", "Create failed"},
		"launch.removeWorkspace":           {"从列表移除", "Remove from list"},
		"editor.untitled":                  {"未命名.md", "Untitled.md"},
	}
	for k, v := range extra {
		zhCNMessages[k] = v[0]
		enMessages[k] = v[1]
	}
}

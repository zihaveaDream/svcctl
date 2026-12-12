package ui

// localizeToast translates UI feedback at render time, leaving service names,
// paths and underlying command errors unchanged.
func (a *App) localizeToast(text string) string {
	for _, message := range []struct{ en, zh string }{
		{"no service selected", "未选中服务"},
		{"no log path", "服务未配置日志路径"},
		{"no config_path; set it in ~/.config/svcctl/config.toml", "服务未配置 config_path；请在 ~/.config/svcctl/config.toml 中设置"},
		{"no path", "未指定文件路径"},
		{"no changes", "文件未修改"},
		{"no plist for service", "服务没有可用的 plist 文件"},
		{"no PID", "服务未运行，无法探测端口"},
		{"config reloaded", "配置已重新加载"},
	} {
		if text == message.en {
			return a.tr(message.zh, message.en)
		}
	}
	return text
}

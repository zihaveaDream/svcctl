package ui

import "strings"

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
	for _, prefix := range []struct{ en, zh string }{
		{"disabled and stopped ", "已禁用并停止 "},
		{"no restore point for ", "没有恢复点："},
		{"started ", "已启动 "},
		{"stopped ", "已停止 "},
		{"enabled ", "已启用 "},
		{"disabled ", "已禁用 "},
		{"restored ", "已恢复 "},
		{"restarted ", "已重启 "},
		{"save restore: ", "保存恢复点失败："},
		{"restore load: ", "读取恢复点失败："},
		{"restore cleanup: ", "清理恢复点失败："},
		{"restore: ", "恢复失败："},
		{"enable: ", "启用失败："},
		{"disable: ", "禁用失败："},
		{"start: ", "启动失败："},
		{"stop: ", "停止失败："},
		{"restart: ", "重启失败："},
		{"reload config: ", "重新加载配置失败："},
		{"tail: ", "读取日志失败："},
		{"stat: ", "读取文件信息失败："},
		{"editor: ", "编辑器运行失败："},
		{"lsof: ", "探测监听端口失败："},
	} {
		if rest, ok := strings.CutPrefix(text, prefix.en); ok {
			return a.tr(prefix.zh, prefix.en) + rest
		}
	}
	return text
}

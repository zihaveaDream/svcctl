package discover

import (
	"path/filepath"
	"strings"
)

func describeService(label, program, plistPath string) string {
	lower := strings.ToLower(label + " " + program + " " + plistPath)
	switch {
	case strings.Contains(lower, "uuremote"), strings.Contains(lower, "网易uu"):
		return "网易 UU 远程桌面后台组件；常用于远程访问，可能阻止空闲睡眠。"
	case strings.Contains(lower, "todesk"):
		return "ToDesk 远程控制后台组件；用于远程连接、无人值守和会话保活。"
	case strings.Contains(lower, "karabiner"):
		return "Karabiner 键盘/鼠标改键后台服务；提供虚拟 HID 设备和按键规则。"
	case strings.Contains(lower, "aldente"):
		return "AlDente 电池充电上限/电池保护辅助服务。"
	case strings.Contains(lower, "littlesnitch"):
		return "Little Snitch 网络防火墙后台服务；负责网络过滤和连接监控。"
	case strings.Contains(lower, "paragon"):
		return "Paragon 文件系统/NTFS 相关后台组件；用于磁盘读写支持。"
	case strings.Contains(lower, "rogueamoeba"), strings.Contains(lower, "arkaudio"), strings.Contains(lower, "aceagent"):
		return "Rogue Amoeba 音频路由/录音相关后台组件。"
	case strings.Contains(lower, "pearcleaner"):
		return "Pearcleaner 应用清理工具的后台辅助服务。"
	case strings.Contains(lower, "betterandbetter"), strings.Contains(lower, "better365"):
		return "BetterAndBetter 自动化/手势增强工具的后台服务。"
	case strings.Contains(lower, "docker"):
		return "Docker Desktop 容器运行环境后台组件。"
	case strings.Contains(lower, "hysteria"):
		return "Hysteria 代理/网络隧道服务。"
	case strings.Contains(lower, "xray"):
		return "Xray 代理/网络隧道服务。"
	}
	if app := appName(program); app != "" {
		return "来自 " + app + " 的 launchd 后台组件。"
	}
	if program != "" {
		return "运行 " + filepath.Base(program) + " 的 launchd 后台组件。"
	}
	if strings.Contains(plistPath, "/Library/LaunchDaemons/") {
		return "系统级 launchd daemon，通常用于开机自启或后台辅助任务。"
	}
	return "用户级 launchd agent，通常在登录后运行后台任务。"
}

func appName(program string) string {
	if program == "" {
		return ""
	}
	parts := strings.Split(program, "/")
	for _, part := range parts {
		if strings.HasSuffix(part, ".app") {
			return strings.TrimSuffix(part, ".app")
		}
	}
	return ""
}

func autoDisplay(label string) string {
	parts := strings.Split(label, ".")
	if len(parts) == 0 {
		return label
	}
	last := parts[len(parts)-1]
	if len(parts) >= 2 && isGenericServiceToken(last) {
		return parts[len(parts)-2] + " " + last
	}
	return last
}

func isGenericServiceToken(s string) bool {
	switch strings.ToLower(s) {
	case "agent", "daemon", "helper", "service", "desktop", "session", "loginitem", "launcher", "updater":
		return true
	default:
		return false
	}
}

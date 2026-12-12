package discover

import (
	"fmt"
	"path/filepath"
	"strings"

	"svcctl/internal/launchd"
)

type descriptionRule struct {
	patterns []string
	zh, en   string
}

var descriptions = []descriptionRule{
	{[]string{"uuremote", "网易uu"}, "网易 UU 远程桌面后台组件；常用于远程访问，可能阻止空闲睡眠。", "NetEase UU remote desktop helper. Remote sessions may prevent idle sleep."},
	{[]string{"todesk"}, "ToDesk 远程控制后台组件；用于远程连接、无人值守和会话保活。", "ToDesk helper for remote access, unattended connections and session keepalive."},
	{[]string{"karabiner"}, "Karabiner 键盘/鼠标改键后台服务；提供虚拟 HID 设备和按键规则。", "Karabiner input remapping service for virtual HID devices and key rules."},
	{[]string{"aldente"}, "AlDente 电池充电上限/电池保护辅助服务。", "AlDente helper for battery protection and charging limits."},
	{[]string{"littlesnitch"}, "Little Snitch 网络防火墙后台服务；负责网络过滤和连接监控。", "Little Snitch network filtering and connection monitoring service."},
	{[]string{"paragon"}, "Paragon 文件系统/NTFS 相关后台组件；用于磁盘读写支持。", "Paragon filesystem helper for NTFS and other disk access."},
	{[]string{"rogueamoeba", "arkaudio", "aceagent"}, "Rogue Amoeba 音频路由/录音相关后台组件。", "Rogue Amoeba audio routing and recording component."},
	{[]string{"pearcleaner"}, "Pearcleaner 应用清理工具的后台辅助服务。", "Pearcleaner application cleanup helper."},
	{[]string{"betterandbetter", "better365"}, "BetterAndBetter 自动化/手势增强工具的后台服务。", "BetterAndBetter automation and gesture helper."},
	{[]string{"docker"}, "Docker Desktop 容器运行环境后台组件。", "Docker Desktop container runtime component."},
	{[]string{"hysteria"}, "Hysteria 代理/网络隧道服务。", "Hysteria proxy and network tunnel service."},
	{[]string{"xray"}, "Xray 代理/网络隧道服务。", "Xray proxy and network tunnel service."},
}

var (
	appRule     = descriptionRule{zh: "来自 %s 的 launchd 后台组件。", en: "Launchd helper supplied by %s."}
	programRule = descriptionRule{zh: "运行 %s 的 launchd 后台组件。", en: "Launchd helper running %s."}
	daemonRule  = descriptionRule{zh: "系统级 launchd daemon，通常用于开机自启或后台辅助任务。", en: "System launchd daemon for startup or background tasks."}
	agentRule   = descriptionRule{zh: "用户级 launchd agent，通常在登录后运行后台任务。", en: "User launchd agent for background tasks after login."}
)

func descriptionFor(s *Service) (*descriptionRule, string) {
	lower := strings.ToLower(s.Label + " " + s.Program + " " + s.PlistPath)
	for i := range descriptions {
		for _, pattern := range descriptions[i].patterns {
			if strings.Contains(lower, pattern) {
				return &descriptions[i], ""
			}
		}
	}
	if app := appName(s.Program); app != "" {
		return &appRule, app
	}
	if s.Program != "" {
		return &programRule, filepath.Base(s.Program)
	}
	if s.Target.Domain == launchd.DomainSystem {
		return &daemonRule, ""
	}
	return &agentRule, ""
}

// DescriptionFor localizes built-in descriptions without translating user text.
func (s *Service) DescriptionFor(language string) string {
	if s.builtin == nil {
		return s.Description
	}
	text := s.builtin.zh
	if language == "en" {
		text = s.builtin.en
	}
	if s.detail != "" {
		return fmt.Sprintf(text, s.detail)
	}
	return text
}

func appName(program string) string {
	if program == "" {
		return ""
	}
	for part := range strings.SplitSeq(program, "/") {
		if strings.HasSuffix(part, ".app") {
			return strings.TrimSuffix(part, ".app")
		}
	}
	return ""
}

func autoDisplay(label string) string {
	i := strings.LastIndexByte(label, '.')
	last := label[i+1:]
	if i >= 0 && isGenericServiceToken(last) {
		prev := label[:i]
		return prev[strings.LastIndexByte(prev, '.')+1:] + " " + last
	}
	return last
}

func isGenericServiceToken(s string) bool {
	// Reject longer tokens without allocating a lowercase copy.
	if len(s) > len("loginitem") {
		return false
	}
	switch strings.ToLower(s) {
	case "agent", "daemon", "helper", "service", "desktop", "session", "loginitem", "launcher", "updater":
		return true
	default:
		return false
	}
}

package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const helpTextEN = `svcctl keys

Main screen (all key modes):
  j / down, k / up   next / previous service
  ?                 this help
  ctrl+c            quit
  esc               return to NORMAL
  q                 return to NORMAL; quit when already NORMAL

NORMAL mode:
  f                 enter JUMP mode
  c                 enter CONTROL mode (actions, diagnostics, logs, edit)
  P                 power / sleep assertion diagnosis
  H                 show / hide unregistered services

JUMP mode:
  A-Z               jump / cycle by initial (uppercase avoids reserved keys)
  n                 sort by service name; press again to reverse
  p                 sort by PID; press again to reverse
  enter             switch to CONTROL mode
  /                 filter by display name or label substring
  state:running     running services
  state:error       failures or missing services
  state:disabled    disabled services
  domain:user       user agents
  domain:system     system daemons
  Separate terms with spaces. Enter applies, Esc cancels.
  Type / then Enter without a query to clear the filter.

CONTROL mode:
  S                 enable and start
  s                 stop / close running process
  a                 enable launchd item
  d                 disable launchd item
  D                 disable and stop
  R                 restore the service's last saved state
  Restore points are kept until the result is verified.
  ? then End        read source paths, warnings and restore details
  r                 restart
  p                 refresh this service's listening ports (lsof)
  t                 test this service's live proxy ports: exit IP + Google
  l                 fullscreen logs
  e                 edit service config (e.g. helen.yaml)
  E                 edit svcctl config.toml
  P                 power / sleep assertion diagnosis
  H                 show / hide unregistered services
  f                 enter JUMP mode

Proxy test screen:
  r / t             retest the same service's live SOCKS5 / HTTP proxy ports
  j/k, up/down      scroll results
  pgup / pgdown     previous / next page
  home / end        first / last result line
  q / esc           back
  ctrl+c            quit
  Exit IP: https://api.ip.sb/ip
  Google HTTP: https://www.google.com
  Tries live local listeners, configured ports, then proxy URL.

Logs screen:
  f                 switch stdout / stderr
  j/k, up/down      scroll, pause following and count new lines
  pgup / pgdown     previous / next page
  home / end        beginning / resume following at the end
  Opens stderr first, then stdout if no stderr path exists.
  Retains up to 1,000 lines and 4 MiB of text.
  q / esc           back

Power screen:
  r                 refresh power / sleep assertion snapshot
  j/k, up/down      move through findings and raw text
  pgup / pgdown     previous / next page
  home / end        beginning / end
  enter             jump between a finding and its raw line
  q / esc           back

After editing service config:
  y / Y / enter     restart service now
  n / N / esc / q   skip restart

Language:
  Set language = "zh" or "en" at the top of svcctl config.toml.
  Default: "zh". CONTROL -> E opens the config; saving applies it.
  Key characters stay the same in both languages.

Help screen:
  j/k, up/down      scroll
  pgup / pgdown     previous / next page (space: next page)
  home / end        beginning / end
  q / esc / ?       back (other keys also return)
  ctrl+c            quit`

const helpTextZH = `svcctl 快捷键

主屏通用键（所有按键模式）：
  j / down, k / up   选择下一个 / 上一个服务
  ?                 打开完整帮助
  ctrl+c            退出
  esc               返回 NORMAL 常规模式
  q                 返回 NORMAL；已在 NORMAL 时退出

NORMAL 常规模式：
  f                 进入 JUMP 跳转模式
  c                 进入 CONTROL 控制模式（操作、诊断、日志、编辑）
  P                 耗电 / 睡眠断言诊断
  H                 显示 / 隐藏未登记服务

JUMP 跳转模式：
  A-Z               按首字母跳转 / 循环（大写避开保留功能键）
  n                 按服务名称排序；再次按下反转顺序
  p                 按 PID 排序；再次按下反转顺序
  enter             进入 CONTROL 控制模式
  /                 按显示名或标签子串筛选
  state:running     运行中
  state:error       异常或缺失
  state:disabled    已禁用
  domain:user       用户代理
  domain:system     系统 daemon
  多个条件用空格分隔。Enter 应用，Esc 取消。
  按 / 后直接按 Enter 清除筛选。

CONTROL 控制模式：
  S                 启用并启动
  s                 停止 / 关闭运行进程
  a                 启用 launchd 项目
  d                 禁用 launchd 项目
  D                 禁用并停止
  R                 恢复此服务最近一次保存的状态
  恢复状态核验成功后，才移除对应的恢复点。
  ? 后按 End        查看来源路径、警告和恢复点信息
  r                 重启
  p                 刷新此服务的监听端口（lsof）
  t                 测试此服务实际代理端口：出口 IP + Google
  l                 全屏日志
  e                 编辑服务配置（例如 helen.yaml）
  E                 编辑 svcctl config.toml
  P                 耗电 / 睡眠断言诊断
  H                 显示 / 隐藏未登记服务
  f                 进入 JUMP 跳转模式

代理测试屏：
  r / t             重新测试同一服务的 SOCKS5 / HTTP 代理端口
  j/k, up/down      滚动结果
  pgup / pgdown     上一页 / 下一页
  home / end        第一行 / 最后一行
  q / esc           返回
  ctrl+c            退出
  出口 IP：https://api.ip.sb/ip
  Google HTTP：https://www.google.com
  依次使用本机监听、登记端口、代理 URL。

日志屏：
  f                 切换 stdout / stderr
  j/k, up/down      向上回看时暂停跟随并统计新增行
  pgup / pgdown     上一页 / 下一页
  home / end        开头 / 回到末尾继续跟随
  优先打开 stderr，缺少路径时使用 stdout。
  最多保留 1,000 行和 4 MiB 文本。
  q / esc           返回

耗电诊断屏：
  r                 刷新耗电 / 睡眠断言快照
  j/k, up/down      逐行浏览结论与原文
  pgup / pgdown     上一页 / 下一页
  home / end        开头 / 末尾
  enter             在结论和对应原文之间定位
  q / esc           返回

编辑服务配置后：
  y / Y / enter     立即重启服务
  n / N / esc / q   跳过重启

界面语言：
  在 svcctl config.toml 顶层设置 language = "zh" 或 "en"。
  默认中文（zh）；CONTROL 中按 E 编辑配置，保存退出后生效。
  两种语言的按键字符相同。

帮助屏：
  j/k, up/down      滚动
  pgup / pgdown     上一页 / 下一页（空格也可翻至下一页）
  home / end        开头 / 末尾
  q / esc / ?       返回（其他非滚动键也可返回）
  ctrl+c            退出`

// Diagnostics remain readable even when the main view can only fit a summary.
func (a *App) helpDiagnostics() []string {
	var lines []string
	if a.toastErr && a.toast != "" {
		lines = append(lines, a.localizeToast(a.toast))
	}
	if s := a.current(); s != nil {
		lines = append(lines, serviceKey(s)+" · "+a.statusSummary(s))
		lines = append(lines, a.serviceIssues(s)...)
		lines = append(lines, a.recoveryLines(s)...)
		if text := s.DescriptionFor(a.cfg.Language); text != "" {
			lines = append(lines, text)
		}
		for _, field := range []struct{ name, value string }{
			{"plist", s.PlistPath}, {"config_path", s.ConfigPath}, {"stdout", s.StdoutLog}, {"stderr", s.StderrLog},
		} {
			if field.value != "" {
				lines = append(lines, field.name+" · "+field.value)
			}
		}
	}
	if a.cfg != nil && len(a.cfg.Warnings) > 0 {
		lines = append(lines, a.tr("配置与扫描诊断", "Configuration and scan diagnostics"))
		lines = append(lines, a.cfg.Warnings...)
	}
	for i, text := range lines {
		lines[i] = cleanProxyText(text)
	}
	return lines
}

func (a *App) helpLines() []string {
	helpText := a.tr(helpTextZH, helpTextEN)
	if diagnostics := a.helpDiagnostics(); len(diagnostics) > 0 {
		helpText += "\n\n" + a.tr("当前服务与诊断", "Service details and diagnostics") + "\n" + strings.Join(diagnostics, "\n")
	}
	width := a.width - styleApp.GetHorizontalFrameSize()
	if width <= 0 {
		return strings.Split(helpText, "\n")
	}
	return strings.Split(ansi.Hardwrap(helpText, width, true), "\n")
}

func (a *App) helpBodyHeight() int {
	if a.height <= 0 {
		return len(a.helpLines())
	}
	return max(1, a.height-styleApp.GetVerticalFrameSize()-1)
}

func (a *App) handleHelpKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	pageSize := a.helpBodyHeight()
	maxOffset := max(0, len(a.helpLines())-pageSize)
	switch msg.String() {
	case "ctrl+c":
		return a, tea.Quit
	case "j", "down":
		a.helpOffset++
	case "k", "up":
		a.helpOffset--
	case "pgdown", " ":
		a.helpOffset += pageSize
	case "pgup":
		a.helpOffset -= pageSize
	case "home":
		a.helpOffset = 0
	case "end":
		a.helpOffset = maxOffset
	default:
		a.mode = ModeMain
	}
	a.helpOffset = min(maxOffset, max(0, a.helpOffset))
	return a, nil
}

func (a *App) renderHelp() string {
	lines := a.helpLines()
	pageSize := a.helpBodyHeight()
	offset := min(max(0, len(lines)-pageSize), max(0, a.helpOffset))
	end := min(len(lines), offset+pageSize)
	body := strings.Join(lines[offset:end], "\n")
	if a.height > 0 {
		body = lipgloss.NewStyle().Height(pageSize).Render(body)
	}
	footer := fmt.Sprintf(a.tr("q/esc 返回 | j/k 滚动 | pgup/dn 翻页 | %d-%d/%d", "q/esc back | j/k scroll | pgup/dn | %d-%d/%d"), offset+1, end, len(lines))
	if a.width > 0 {
		footer = truncate(footer, max(1, a.width-styleApp.GetHorizontalFrameSize()))
	}
	return a.renderFrame(body + "\n" + footer)
}

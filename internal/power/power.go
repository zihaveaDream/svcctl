package power

import (
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strings"
)

type Severity int

const (
	SeverityInfo Severity = iota
	SeverityMedium
	SeverityHigh
)

func (s Severity) String() string {
	switch s {
	case SeverityHigh:
		return "高"
	case SeverityMedium:
		return "中"
	default:
		return "信息"
	}
}

type Item struct {
	Severity Severity
	Title    string
	Human    string
	TitleEN  string
	HumanEN  string
	Raw      string
}

type Snapshot struct {
	Items         []Item
	RawAssertions string
	RawSchedule   string
	RawSettings   string
}

func Capture() (*Snapshot, error) {
	assertions, err := runPMSet("assertions")
	if err != nil {
		return nil, err
	}
	sched, _ := runPMSet("sched")
	custom, _ := runPMSet("custom")
	s := &Snapshot{
		RawAssertions: assertions,
		RawSchedule:   sched,
		RawSettings:   custom,
	}
	s.Items = AnalyzeAssertions(assertions)
	return s, nil
}

func runPMSet(arg string) (string, error) {
	cmd := exec.Command("pmset", "-g", arg)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("pmset -g %s: %w: %s", arg, err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

var (
	reProcessAssertion = regexp.MustCompile(`pid\s+(\d+)\(([^)]+)\):\s+\[[^\]]+\]\s+(?:\S+\s+)?([A-Za-z]+)\s+named:\s+"([^"]*)"`)
	reKernelAssertion  = regexp.MustCompile(`id=\d+\s+level=\d+\s+0x[0-9a-fA-F]+=[^ ]+\s+creat=\S+\s+\S+\s+description=([^ ]+)\s+owner=(.+)$`)
	reStatusLine       = regexp.MustCompile(`^\s+([A-Za-z]+)\s+([01])\s*$`)
)

func AnalyzeAssertions(raw string) []Item {
	var items []Item
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, " \t")
		if line == "" {
			continue
		}
		if m := reStatusLine.FindStringSubmatch(line); m != nil && m[2] == "1" {
			if item, ok := statusItem(m[1], line); ok {
				items = append(items, item)
			}
			continue
		}
		if m := reProcessAssertion.FindStringSubmatch(line); m != nil {
			items = append(items, processItem(m[1], m[2], m[3], m[4], line))
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(line), "Kernel Assertions:") {
			items = append(items, kernelSummaryItem(line))
			continue
		}
		if m := reKernelAssertion.FindStringSubmatch(line); m != nil {
			items = append(items, kernelItem(strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), line))
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].Severity > items[j].Severity
	})
	if len(items) == 0 {
		items = append(items, Item{
			Severity: SeverityInfo,
			Title:    "无明显 power assertions",
			Human:    "pmset 没有发现明显会让 Mac 保持唤醒的进程或 kernel assertion。",
			TitleEN:  "No notable power assertions",
			HumanEN:  "pmset found no notable process or kernel assertions keeping this Mac awake.",
		})
	}
	return items
}

func statusItem(name, raw string) (Item, bool) {
	switch name {
	case "PreventSystemSleep":
		return Item{Severity: SeverityHigh, Title: name, TitleEN: name, Human: "有进程正在完全阻止系统睡眠。", HumanEN: "A process is preventing system sleep entirely.", Raw: raw}, true
	case "PreventUserIdleSystemSleep":
		return Item{Severity: SeverityHigh, Title: name, TitleEN: name, Human: "至少有一个进程正在阻止空闲睡眠，这是夜间掉电的重点嫌疑项。", HumanEN: "At least one process is preventing idle sleep, a likely cause of overnight battery drain.", Raw: raw}, true
	case "ExternalMedia":
		return Item{Severity: SeverityMedium, Title: name, TitleEN: name, Human: "外接存储或媒体处于活动状态，可能延迟睡眠。", HumanEN: "External storage or media is active and may delay sleep.", Raw: raw}, true
	case "NetworkClientActive":
		return Item{Severity: SeverityMedium, Title: name, TitleEN: name, Human: "有网络客户端处于活动状态，可能让机器在睡眠中保持可访问。", HumanEN: "An active network client may keep this Mac accessible during sleep.", Raw: raw}, true
	case "BackgroundTask", "ApplePushServiceTask", "SoftwareUpdateTask":
		return Item{Severity: SeverityMedium, Title: name, TitleEN: name, Human: "macOS 有后台任务正在运行或已被调度。", HumanEN: "macOS has background tasks running or scheduled.", Raw: raw}, true
	default:
		return Item{}, false
	}
}

func processItem(pid, process, assertion, name, raw string) Item {
	item := Item{
		Severity: SeverityInfo,
		Title:    fmt.Sprintf("%s pid %s", process, pid),
		Human:    fmt.Sprintf("%s 持有 %s: %s。", process, assertion, name),
		TitleEN:  fmt.Sprintf("%s pid %s", process, pid),
		HumanEN:  fmt.Sprintf("%s holds %s: %s.", process, assertion, name),
		Raw:      raw,
	}
	switch assertion {
	case "PreventSystemSleep", "PreventUserIdleSystemSleep":
		item.Severity = SeverityHigh
		item.Human = fmt.Sprintf("%s 正在阻止空闲/系统睡眠（%s）。如果这不是你有意开启的，请退出它或禁用对应后台 helper。", process, name)
		item.HumanEN = fmt.Sprintf("%s is preventing idle or system sleep (%s). If this is unintended, quit it or disable its background helper.", process, name)
	case "ExternalMedia", "NetworkClientActive", "BackgroundTask", "ApplePushServiceTask":
		item.Severity = SeverityMedium
	}
	if strings.Contains(strings.ToLower(process), "uuremote") || strings.Contains(strings.ToLower(name), "uuremote") {
		item.Severity = SeverityHigh
		item.Human = "UURemote 明确在阻止空闲睡眠；不需要远程访问时，建议禁用或停止它的 launchd helper。"
		item.HumanEN = "UURemote is preventing idle sleep. Stop or disable its launchd helper when remote access is unnecessary."
	}
	if process == "coreaudiod" {
		item.Severity = SeverityMedium
		item.Human = "音频输入/输出处于活动状态；播放器、浏览器标签页或音频 App 可能让 Mac 保持唤醒。"
		item.HumanEN = "Audio input or output is active. A player, browser tab or audio app may be keeping this Mac awake."
	}
	if process == "sharingd" || strings.Contains(name, "Handoff") {
		item.Severity = SeverityMedium
		item.Human = "Handoff/Sharing 处于活动状态。它通常是临时的，但可能参与唤醒活动。"
		item.HumanEN = "Handoff or Sharing is active. This is usually temporary, but may contribute to wake activity."
	}
	if process == "powerd" && strings.Contains(name, "display is on") {
		item.Severity = SeverityInfo
		item.Human = "当前屏幕亮着，所以 macOS 让系统保持唤醒；这在你正在使用 Mac 时属于正常现象。"
		item.HumanEN = "macOS is keeping the system awake because the display is on. This is normal while you are using your Mac."
	}
	return item
}

func kernelSummaryItem(raw string) Item {
	item := Item{
		Severity: SeverityMedium,
		Title:    "Kernel assertions",
		Human:    "kernel 报告了硬件或唤醒相关 assertion。USB 设备、网络唤醒或外接硬件都可能增加睡眠耗电。",
		TitleEN:  "Kernel assertions",
		HumanEN:  "The kernel reports hardware or wake assertions. USB devices, network wake or external hardware may increase battery drain during sleep.",
		Raw:      raw,
	}
	if strings.Contains(raw, "MAGICWAKE") {
		item.Severity = SeverityHigh
		item.Human = "kernel 层面的 Network wake 处于活动状态；这和 DarkWake/网络维护导致的睡眠耗电相吻合。"
		item.HumanEN = "Network wake is active in the kernel, consistent with sleep battery drain caused by DarkWake or network maintenance."
	}
	return item
}

func kernelItem(description, owner, raw string) Item {
	item := Item{
		Severity: SeverityMedium,
		Title:    owner,
		Human:    fmt.Sprintf("来自 %s 的 kernel assertion（%s）。", owner, description),
		TitleEN:  owner,
		HumanEN:  fmt.Sprintf("Kernel assertion from %s (%s).", owner, description),
		Raw:      raw,
	}
	lower := strings.ToLower(owner + " " + description)
	if strings.Contains(lower, "ax88179") {
		item.Severity = SeverityHigh
		item.Human = "检测到 USB Ethernet adapter。如果扩展坞失去外部供电，Mac 可能反向给它供电，也可能因网络活动被唤醒。"
		item.HumanEN = "A USB Ethernet adapter was detected. If its dock loses external power, your Mac may power it or wake due to network activity."
	}
	if strings.Contains(lower, "magicwake") || strings.Contains(lower, "ioskywalk") || strings.Contains(lower, "en0") {
		item.Severity = SeverityHigh
		item.Human = "Network wake 处于活动状态；这可能导致或解释睡眠期间反复出现的 DarkWake。"
		item.HumanEN = "Network wake is active and may cause or explain repeated DarkWake events during sleep."
	}
	if item.Severity != SeverityHigh && (strings.Contains(lower, "hub") || strings.Contains(lower, "usb")) {
		item.Human = "有 USB 设备或 hub 在 kernel 层面处于活动状态。做睡眠耗电对照测试时，建议拔掉扩展坞和接收器。"
		item.HumanEN = "A USB device or hub is active in the kernel. Disconnect docks and receivers when comparing battery drain during sleep."
	}
	return item
}

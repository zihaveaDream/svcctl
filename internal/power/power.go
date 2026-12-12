package power

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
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
	RawLine  int // One-based position in RawAssertions, even after severity sorting.
}

type Snapshot struct {
	Items         []Item
	RawAssertions string
	RawSchedule   string
	RawSettings   string
	ScheduleErr   error
	SettingsErr   error
}

func Capture() (*Snapshot, error) {
	return CaptureContext(context.Background())
}

// CaptureContext keeps the successful parts of a snapshot, even if a peer
// query fails. Only a failed assertions query is fatal to the analysis.
func CaptureContext(ctx context.Context) (*Snapshot, error) {
	return capture(ctx, 3*time.Second)
}

func capture(ctx context.Context, timeout time.Duration) (*Snapshot, error) {
	s := &Snapshot{}
	var mainErr error
	var wg sync.WaitGroup
	for _, q := range []struct {
		name   string
		output *string
		err    *error
	}{
		{"assertions", &s.RawAssertions, &mainErr},
		{"sched", &s.RawSchedule, &s.ScheduleErr},
		{"custom", &s.RawSettings, &s.SettingsErr},
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sub, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			cmd := exec.CommandContext(sub, "pmset", "-g", q.name)
			cmd.WaitDelay = 250 * time.Millisecond
			out, err := cmd.CombinedOutput()
			if sub.Err() != nil {
				err = sub.Err()
			}
			if err != nil {
				*q.err = fmt.Errorf("pmset -g %s: %w: %s", q.name, err, strings.TrimSpace(string(out)))
				return
			}
			*q.output = string(out)
		}()
	}
	wg.Wait()
	if mainErr == nil {
		s.Items = AnalyzeAssertions(s.RawAssertions)
	}
	return s, mainErr
}

var (
	reProcessAssertion = regexp.MustCompile(`^\s*pid\s+(\d+)\(([^)]+)\):\s+\[[^\]]+\]\s+(?:[0-9:]+\s+)?([A-Za-z0-9_]+)\s+named:\s+"([^"]*)"`)
	reKernelAssertion  = regexp.MustCompile(`^\s*id=\d+\s+level=(\d+)\s+0x[0-9a-fA-F]+=([^ ]+)\s+.*?description=(.+?)\s+owner=(.+)$`)
	reKernelSummary    = regexp.MustCompile(`^\s*Kernel Assertions:\s*0x([0-9A-Fa-f]+)(?:=(.*))?\s*$`)
	reStatusLine       = regexp.MustCompile(`^\s*([A-Za-z0-9_]+)(?:\s*:\s*|\s+)(\d+)\s*$`)
)

func AnalyzeAssertions(raw string) []Item {
	var items []Item
	inactive := 0
	unknown := 0
	inStatus := false
	lines := strings.Split(raw, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch trimmed {
		case "":
			continue
		case "Assertion status system-wide:":
			inStatus = true
			continue
		case "Listed by owning process:", "No kernel assertions.", "No kernel assertions":
			inStatus = false
			continue
		}
		add := func(item Item) {
			item.RawLine = i + 1
			items = append(items, item)
		}
		if m := reStatusLine.FindStringSubmatch(line); m != nil {
			item, ok := statusItem(m[1], line)
			count, err := strconv.ParseUint(m[2], 10, 64)
			if !ok || err != nil {
				unknown = i + 1
				continue
			}
			if count > 0 {
				add(item)
			} else {
				inactive = i + 1
			}
			continue
		}
		if m := reProcessAssertion.FindStringSubmatch(line); m != nil {
			add(processItem(m[1], m[2], m[3], m[4], line))
			continue
		}
		if m := reKernelSummary.FindStringSubmatch(line); m != nil {
			bits, err := strconv.ParseUint(m[1], 16, 64)
			if err != nil {
				unknown = i + 1
				continue
			}
			if bits != 0 {
				add(kernelSummaryItem(line))
			} else {
				inactive = i + 1
			}
			continue
		}
		if m := reKernelAssertion.FindStringSubmatch(line); m != nil {
			level, err := strconv.ParseUint(m[1], 10, 64)
			if err != nil {
				unknown = i + 1
				continue
			}
			if level > 0 {
				add(kernelItem(m[2], strings.TrimSpace(m[3]), strings.TrimSpace(m[4]), line))
			} else {
				inactive = i + 1
			}
			continue
		}
		// A malformed assertion must not turn a partial set of zeroes into
		// an all-clear. Also recognize broken rows in headerless samples.
		name := strings.Fields(trimmed)[0]
		if i := strings.IndexAny(name, ":="); i >= 0 {
			name = name[:i]
		}
		_, known := statusItem(name, line)
		if inStatus || known || strings.HasPrefix(trimmed, "pid ") || strings.HasPrefix(trimmed, "Kernel Assertions:") || strings.HasPrefix(trimmed, "id=") {
			unknown = i + 1
		}
	}
	if unknown > 0 || (len(items) == 0 && inactive == 0) {
		if unknown == 0 {
			unknown = 1
		}
		items = append(items, Item{
			Severity: SeverityInfo, Title: "无法判断断言状态", TitleEN: "Unknown assertion state",
			Human: "未识别部分 pmset 输出，请查看原文。", HumanEN: "Some pmset output could not be interpreted. See the raw assertions.",
			Raw: lines[unknown-1], RawLine: unknown,
		})
	} else if len(items) == 0 {
		items = append(items, Item{Severity: SeverityInfo, Title: "无活动断言", TitleEN: "No active assertions",
			Human: "当前快照中的已识别断言均未激活。", HumanEN: "All recognized assertions are inactive in this snapshot.",
			Raw: lines[inactive-1], RawLine: inactive,
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].Severity > items[j].Severity
	})
	return items
}

func statusItem(name, raw string) (Item, bool) {
	switch name {
	case "PreventSystemSleep":
		return Item{Severity: SeverityHigh, Title: name, TitleEN: name, Human: "有进程正在完全阻止系统睡眠。", HumanEN: "A process is preventing system sleep entirely.", Raw: raw}, true
	case "PreventUserIdleSystemSleep":
		return Item{Severity: SeverityHigh, Title: name, TitleEN: name, Human: "至少有一个进程正在阻止空闲睡眠。", HumanEN: "At least one process is preventing idle sleep.", Raw: raw}, true
	case "PreventUserIdleDisplaySleep", "InternalPreventDisplaySleep":
		return Item{Severity: SeverityMedium, Title: name, TitleEN: name, Human: "当前断言阻止屏幕休眠。", HumanEN: "The display is being kept awake.", Raw: raw}, true
	case "UserIsActive", "PushServiceTask", "InternalPreventSleep", "DisplayWake", "SystemIsActive", "MaintenanceActivity", "InteractivePushServiceTask", "PreventDiskIdle":
		return Item{Severity: SeverityInfo, Title: name, TitleEN: name, Human: "当前断言处于活动状态。", HumanEN: "This assertion is active.", Raw: raw}, true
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
	if status, known := statusItem(assertion, raw); known {
		item.Severity = status.Severity
		item.Human += " " + status.Human
		item.HumanEN += " " + status.HumanEN
	}
	return item
}

func kernelSummaryItem(raw string) Item {
	item := Item{
		Severity: SeverityMedium,
		Title:    "Kernel assertions",
		Human:    "内核报告了硬件或唤醒相关断言。",
		TitleEN:  "Kernel assertions",
		HumanEN:  "The kernel reports hardware or wake assertions.",
		Raw:      raw,
	}
	if strings.Contains(raw, "MAGICWAKE") {
		item.Human = "内核报告 Network wake 断言。可结合时间序列检查反复出现的 DarkWake 事件。"
		item.HumanEN = "The kernel reports a network wake assertion. Check a time series for recurring DarkWake events."
	}
	return item
}

func kernelItem(kind, description, owner, raw string) Item {
	item := Item{
		Severity: SeverityMedium,
		Title:    kind + " · " + owner,
		Human:    fmt.Sprintf("来自 %s 的 kernel assertion（%s）。", owner, description),
		TitleEN:  kind + " · " + owner,
		HumanEN:  fmt.Sprintf("Kernel assertion from %s (%s).", owner, description),
		Raw:      raw,
	}
	if kind == "MAGICWAKE" {
		item.Human += " Network wake 断言处于活动状态。"
		item.HumanEN += " A network wake assertion is active."
	} else if kind == "USB" && strings.Contains(strings.ToLower(owner), "ax88179") {
		item.Human += " 检测到 USB Ethernet adapter。"
		item.HumanEN += " A USB Ethernet adapter was detected."
	}
	return item
}

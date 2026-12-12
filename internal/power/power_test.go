package power

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnalyzeAssertions_RanksSleepDrainSuspects(t *testing.T) {
	raw := `Assertion status system-wide:
   PreventUserIdleSystemSleep     1
Listed by owning process:
   pid 14026(UURemote): [0x0002d8e1000193db] 61:42:14 PreventUserIdleSystemSleep named: "UURemote Disable Idle System Sleep"
   pid 184(coreaudiod): [0x0005230e00018078] 00:03:17 PreventUserIdleSystemSleep named: "com.apple.audio.BuiltInSpeakerDevice.context.preventuseridlesleep"
Kernel Assertions: 0x104=USB,MAGICWAKE
   id=992  level=255 0x4=USB creat=2026/6/19 11:11 description=com.apple.usb.externaldevice.02200000 owner=USB3.1 Hub
   id=999  level=255 0x4=USB creat=2026/6/19 11:04 description=com.apple.usb.externaldevice.02210000 owner=AX88179A
   id=1096  level=255 0x100=MAGICWAKE creat=2026/6/20 10:57 description=en0 owner=IOSkywalkNetworkBSDClient`

	items := AnalyzeAssertions(raw)
	require.NotEmpty(t, items)

	assert.Equal(t, SeverityHigh, items[0].Severity)

	humans := ""
	for _, item := range items {
		humans += item.Human + "\n"
	}
	assert.Contains(t, humans, "UURemote")
	assert.Contains(t, humans, "USB Ethernet adapter")
	assert.Contains(t, humans, "Network wake")
	assert.Contains(t, humans, "阻止空闲睡眠")
	assert.Contains(t, humans, "反复出现的 DarkWake")
}

func TestAssertionsDistinguishUnknownInactiveAndActive(t *testing.T) {
	for _, input := range []string{"", "unrecognized example", "Assertion status system-wide:", "UnknownType 0", "PreventSystemSleep 0\nUnknownType 1", "Kernel Assertions: broken"} {
		got := AnalyzeAssertions(input)
		require.Len(t, got, 1)
		require.Contains(t, got[0].Title, "无法判断", input)
		require.Contains(t, got[0].TitleEN, "Unknown", input)
	}
	for _, input := range []string{"PreventSystemSleep 0\n  PreventUserIdleSystemSleep 0", "Kernel Assertions: 0x0", " UserIsActive 0\nKernel Assertions: 0x0=NONE"} {
		got := AnalyzeAssertions(input)
		require.Len(t, got, 1)
		require.Contains(t, got[0].Title, "无活动", input)
	}
	for _, input := range []string{"  PreventSystemSleep 1", "PreventSystemSleep 2", "\tPreventSystemSleep\t1"} {
		got := AnalyzeAssertions(input)
		require.Len(t, got, 1)
		require.Equal(t, SeverityHigh, got[0].Severity)
		require.Equal(t, input, got[0].Raw)
	}
}

func TestProcessNameDoesNotOverrideAssertionType(t *testing.T) {
	for _, tc := range []struct {
		process, kind string
		level         Severity
	}{
		{"UURemote", "BackgroundTask", SeverityMedium},
		{"UURemote", "PreventUserIdleSystemSleep", SeverityHigh},
		{"coreaudiod", "PreventSystemSleep", SeverityHigh},
		{"sharingd", "PreventSystemSleep", SeverityHigh},
		{"powerd", "PreventUserIdleSystemSleep", SeverityHigh},
	} {
		line := " pid 42(" + tc.process + "): [0x1] 00:01:00 " + tc.kind + " named: \"display is on\""
		got := AnalyzeAssertions(line)
		require.Len(t, got, 1)
		require.Equal(t, tc.level, got[0].Severity, tc.process)
		require.Equal(t, line, got[0].Raw)
		require.Contains(t, got[0].Title, tc.process+" pid 42")
		require.Contains(t, got[0].Human, tc.kind)
		require.Contains(t, got[0].HumanEN, tc.kind)
	}
}

func TestMixedAssertionsDoNotHideMalformedValues(t *testing.T) {
	const initial = "Assertion status system-wide:\nUserIsActive 0\n"
	for _, line := range []string{"PreventSystemSleep ???", "PreventSystemSleep: unknown", "PreventSystemSleep", "PreventSystemSleep -1", "NewAssertion ?"} {
		items := AnalyzeAssertions(initial + line)
		require.Len(t, items, 1)
		require.Contains(t, items[0].Title, "无法判断", line)
		require.Equal(t, line, items[0].Raw)
		require.Equal(t, 3, items[0].RawLine)
	}
	items := AnalyzeAssertions(initial + "PreventSystemSleep: 1")
	require.Len(t, items, 1)
	require.Equal(t, SeverityHigh, items[0].Severity)
	require.Equal(t, "PreventSystemSleep: 1", items[0].Raw)
}

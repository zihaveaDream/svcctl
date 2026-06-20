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

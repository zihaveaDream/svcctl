package ui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"svcctl/internal/launchd"
)

func TestServiceOperationShowsProgressDeduplicatesAndRefreshes(t *testing.T) {
	fake := launchd.NewFake()
	app := testModeApp(t, fake, modeService{label: "Hysteria", pid: 123})
	app.cfg.Language = "zh"
	sourceFixture(t, app)
	app.keyMode = KeyModeControl

	_, cmd := app.handleMainKey(runeKey('s'))
	require.NotNil(t, cmd)
	require.NotNil(t, app.serviceOperation)
	assert.True(t, app.toastPending)
	assert.Equal(t, "正在停止 Hysteria…", app.toast)
	assert.Contains(t, app.renderDetail(20), "正在停止…")
	assert.Contains(t, app.renderList(20), "…")

	_, duplicate := app.handleMainKey(runeKey('r'))
	assert.Nil(t, duplicate, "a second service mutation must not race the active operation")
	assert.Equal(t, "正在停止 Hysteria…", app.toast)

	message, ok := cmd().(serviceOperationMsg)
	require.True(t, ok)
	assert.Equal(t, []string{"user/Hysteria"}, fake.StopLog)
	_, followup := app.Update(message)
	require.NotNil(t, followup, "completion schedules toast expiry and a targeted status refresh")
	assert.Nil(t, app.serviceOperation)
	assert.False(t, app.toastPending)
	assert.Equal(t, "已停止 Hysteria", app.toast)

	record, found, err := app.restoreStore.Get(launchd.UserTarget("Hysteria"))
	require.NoError(t, err)
	require.True(t, found)
	assert.False(t, record.WasRunning)
	assert.True(t, record.WasEnabled)
}

func TestStatusRefreshCoalescesSlowPollsAndIgnoresStaleResults(t *testing.T) {
	app := testModeApp(t, launchd.NewFake(), modeService{label: "Hysteria", pid: 123})

	first := app.requestStatusRefresh(false)
	require.NotNil(t, first)
	assert.Nil(t, app.requestStatusRefresh(false), "timer ticks must not pile up status polls")
	firstMessage := first().(statusBatchMsg)

	require.Nil(t, app.requestStatusRefresh(true))
	require.Nil(t, app.requestStatusRefresh(true))
	_, second := app.Update(firstMessage)
	require.NotNil(t, second)
	_, _ = app.Update(firstMessage)
	assert.True(t, app.statusRefreshing, "a stale poll must not clear the active refresh flag")
	_, _ = app.Update(second().(statusBatchMsg))
	assert.False(t, app.statusRefreshing)
}

func TestPortProbeFeedbackCoversPendingEmptyAndSuccess(t *testing.T) {
	app := testModeApp(t, launchd.NewFake(), modeService{label: "Hysteria", pid: 123})
	app.cfg.Language = "zh"
	defer app.cancelPortProbe()

	cmd := app.cmdProbePorts()
	require.NotNil(t, cmd)
	assert.True(t, app.toastPending)
	assert.Equal(t, "正在探测 Hysteria 的监听端口…", app.toast)
	runID := app.portProbeRunID

	_, _ = app.Update(portsMsg{
		runID: runID, key: "user/Hysteria", label: "Hysteria", display: "Hysteria", pid: 123,
	})
	assert.False(t, app.toastPending)
	assert.True(t, app.toastErr)
	assert.Contains(t, app.toast, "未发现 Hysteria 的 TCP 监听端口")
	ports, ok := app.portsByKey["user/Hysteria"]
	require.True(t, ok, "an empty result must be retained and rendered, not silently discarded")
	assert.Empty(t, ports)

	app.portProbeRunID++
	app.portProbeKey = "user/Hysteria"
	_, _ = app.Update(portsMsg{
		runID: app.portProbeRunID, key: "user/Hysteria", label: "Hysteria", display: "Hysteria", pid: 123, ports: []int{11802},
	})
	assert.False(t, app.toastErr)
	assert.True(t, strings.Contains(app.toast, "11802"))
	assert.Equal(t, []int{11802}, app.portsByKey["user/Hysteria"])
}

func TestPortProbeWithoutPIDExplainsWhyItCannotRun(t *testing.T) {
	app := testModeApp(t, launchd.NewFake(), modeService{label: "Hysteria"})
	app.cfg.Language = "zh"

	message := app.cmdProbePorts()().(toastMsg)
	_, _ = app.Update(message)
	assert.True(t, app.toastErr)
	assert.Equal(t, "服务未运行，无法探测端口", app.localizeToast(app.toast))
}

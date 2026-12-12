package ui

import (
	"context"
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
	"svcctl/internal/probe"
)

func TestBatchCannotUndoNewerStatus(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha"})
	old := a.requestStatusRefresh(false)()
	target := launchd.UserTarget("Alpha")
	a.Update(serviceStatusMsg{sample: a.sample(), key: target.Key(), status: &launchd.Status{Target: target, State: launchd.StateRunning, PID: 333}})
	a.Update(old)
	require.Equal(t, 333, a.pidFor(target.Key()))
}

func TestStoppedPIDInvalidatesProcessData(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha", pid: 123})
	target := launchd.UserTarget("Alpha")
	key := target.Key()
	a.metricsByKey[key] = &probe.ProcMetrics{Etime: "10:00"}
	a.portsByKey[key] = []int{7788}
	a.lastProxy[key] = &probe.ProxyTestResult{IP: "203.0.113.1"}
	a.Update(serviceStatusMsg{sample: a.sample(), key: target.Key(), status: &launchd.Status{Target: target, State: launchd.StateStopped}})
	require.Empty(t, a.metricsByKey)
	require.Empty(t, a.portsByKey)
	require.Empty(t, a.lastProxy)
}

func TestReloadInvalidatesOldStatusAndTimers(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha", pid: 123})
	oldTimer := a.tick()
	staleTick := tickMsg{id: a.tickID, version: a.configVersion}
	old := a.requestStatusRefresh(false)()
	cfg := config.Defaults()
	cfg.RefreshInterval = 10 * time.Second
	s := testService("Alpha")
	s.Target = launchd.SystemTarget(s.Label)
	a.Update(configReloadedMsg{cfg: cfg, services: []*discover.Service{s}})
	a.Update(old)
	require.Empty(t, a.statuses)
	require.Nil(t, oldTimer())
	_, cmd := a.Update(staleTick)
	require.Nil(t, cmd)
	require.Equal(t, 10*time.Second, a.cfg.RefreshInterval)
	require.Equal(t, "system/Alpha", serviceKey(a.current()))
}

func TestReloadAcceptsOnlyLatestRequest(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha"})
	dir := t.TempDir()
	a.cfgPath = filepath.Join(dir, "config.toml")
	cfg := config.Defaults()
	cfg.ScanDirs = []string{dir}
	require.NoError(t, config.Write(a.cfgPath, cfg))
	old := a.reloadConfig()()
	cfg.RefreshInterval = 10 * time.Second
	require.NoError(t, config.Write(a.cfgPath, cfg))
	latest := a.reloadConfig()()
	a.Update(latest)
	a.Update(old)
	require.Equal(t, 10*time.Second, a.cfg.RefreshInterval)
	require.Equal(t, uint64(1), a.configVersion)
	require.NoError(t, os.WriteFile(a.cfgPath, []byte("refresh_interval='0s'"), 0600))
	id := a.tickID
	a.Update(a.reloadConfig()())
	require.Equal(t, id, a.tickID)
	require.Equal(t, 10*time.Second, a.cfg.RefreshInterval)
}

func TestMoveCoalescesFiftyDetailRequests(t *testing.T) {
	specs := make([]modeService, 51)
	for i := range specs {
		specs[i].label = fmt.Sprintf("Item%d", i)
	}
	a := testModeApp(t, launchd.NewFake(), specs...)
	var elapsed time.Duration
	a.delay = func(ctx context.Context, d time.Duration) bool {
		require.Equal(t, 100*time.Millisecond, d)
		return ctx.Err() == nil
	}
	var work []tea.Cmd
	for i := 0; i < 50; i++ {
		elapsed += 10 * time.Millisecond
		work = append(work, a.moveSelection(1))
	}
	require.Equal(t, 500*time.Millisecond, elapsed)
	for _, cmd := range work[:49] {
		require.Nil(t, cmd())
	}
	due := work[49]().(detailDue)
	require.Equal(t, "user/Item50", due.key)
	_, cmd := a.Update(due)
	require.NotNil(t, cmd)
	msg := cmd().(tea.BatchMsg)
	require.Len(t, msg, 2)
	details := msg[0]().(metricsAndPreviewMsg)
	require.Equal(t, due.key, details.key)
	a.metricsByKey[due.key] = &probe.ProcMetrics{Etime: "old"}
	a.Update(details)
	require.Empty(t, a.metricsByKey)
}

func TestOldSingleQueryAndPIDMessagesAreIgnored(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha", pid: 1})
	target := launchd.UserTarget("Alpha")
	key := target.Key()
	single := serviceStatusMsg{sample: a.sample(), key: key, status: &launchd.Status{Target: target, State: launchd.StateRunning, PID: 333}}
	a.cmdProbePorts()
	oldPort := portsMsg{runID: a.portProbeRunID, key: key, pid: 1, ports: []int{99}}
	a.Update(a.requestStatusRefresh(false)())
	a.Update(single)
	require.Equal(t, 1, a.pidFor(key))
	a.Update(serviceStatusMsg{sample: a.sample(), key: key, status: &launchd.Status{Target: target, State: launchd.StateRunning, PID: 22}})
	a.Update(oldPort)
	require.Empty(t, a.portsByKey)
}

func TestSelectedPreviewCachedUntilRotationAndShutdown(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha"})
	path := filepath.Join(t.TempDir(), "stderr")
	a.current().StderrLog = path
	require.NoError(t, os.WriteFile(path, []byte("first\n"), 0600))
	a.Update(a.readSummary()())
	a.Update(a.fetchMetricsAndPreview()())
	first := a.caches["user/Alpha"]
	require.Equal(t, []string{"first"}, first.lines)
	a.Update(a.fetchMetricsAndPreview()())
	require.Same(t, first.info, a.caches["user/Alpha"].info)
	require.NoError(t, os.Rename(path, path+".old"))
	require.NoError(t, os.WriteFile(path, []byte("later\n"), 0600))
	a.Update(a.fetchMetricsAndPreview()())
	require.Equal(t, []string{"later"}, a.previewByKey["user/Alpha"])
	late := a.fetchMetricsAndPreview()
	a.Close()
	require.Nil(t, late())
}

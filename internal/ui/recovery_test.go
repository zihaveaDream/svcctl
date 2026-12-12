package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
	"svcctl/internal/restore"
)

func sourceFixture(t *testing.T, a *App) {
	t.Helper()
	s := a.current()
	s.PlistPath = filepath.Join(t.TempDir(), "service.plist")
	require.NoError(t, os.WriteFile(s.PlistPath, []byte(fmt.Sprintf(`<?xml version="1.0"?><plist version="1.0"><dict><key>Label</key><string>%s</string><key>Program</key><string>/usr/bin/true</string></dict></plist>`, s.Label)), 0600))
}
func operationFixture(t *testing.T) (*App, *launchd.FakeController, restore.Record) {
	t.Helper()
	f := launchd.NewFake()
	a := testModeApp(t, f, modeService{label: "Alpha"})
	sourceFixture(t, a)
	return a, f, restore.Record{Target: a.current().Target, PlistPath: a.current().PlistPath}
}

func TestChangeRequiresFreshKnownState(t *testing.T) {
	for _, kind := range []string{"state", "enabled", "save", "source", "busy"} {
		t.Run(kind, func(t *testing.T) {
			a, f, r := operationFixture(t)
			require.NoError(t, a.restoreStore.Put(r))
			before, _, err := a.restoreStore.Get(r.Target)
			require.NoError(t, err)
			switch kind {
			case "state":
				f.SetTarget(r.Target, &launchd.Status{State: launchd.StateUnknown})
			case "enabled":
				f.EnabledErr = errors.New("print-disabled failed")
			case "save":
				require.NoError(t, os.WriteFile(a.restoreStore.Path, []byte("null"), 0600))
			case "source":
				require.NoError(t, os.WriteFile(r.PlistPath, []byte("broken"), 0600))
			case "busy":
				unlock, err := a.restoreStore.LockTarget(r.Target)
				require.NoError(t, err)
				defer unlock()
			}
			msg := a.cmdDisable()().(serviceOperationMsg)
			require.True(t, msg.result.err)
			require.Empty(t, f.DisLog)
			if kind != "save" {
				after, ok, err := a.restoreStore.Get(r.Target)
				require.NoError(t, err)
				require.True(t, ok)
				require.Equal(t, before, after)
			}
		})
	}
}

func TestRestoreMustNotDeleteReplacement(t *testing.T) {
	a, f, r := operationFixture(t)
	r.WasEnabled = false
	require.NoError(t, a.restoreStore.Put(r))
	f.Before = func(step string, target launchd.Target) error {
		if step == "disable" {
			return restore.New(a.restoreStore.Path).Put(restore.Record{Target: target, WasEnabled: true, PlistPath: r.PlistPath})
		}
		return nil
	}
	msg := a.cmdRestore()().(serviceOperationMsg)
	after, ok, err := a.restoreStore.Get(r.Target)
	require.NoError(t, err)
	require.True(t, ok)
	require.True(t, after.WasEnabled)
	require.True(t, msg.result.err)
}

func TestVerifiedRecoveryAllCombinations(t *testing.T) {
	for _, running := range []bool{false, true} {
		for _, enabled := range []bool{false, true} {
			a, f, r := operationFixture(t)
			r.WasEnabled = enabled
			r.WasRunning = running
			st := &launchd.Status{State: launchd.StateStopped, Enabled: !enabled}
			if !running {
				st.State = launchd.StateRunning
				st.PID = 90
			}
			f.SetTarget(r.Target, st)
			require.NoError(t, a.restoreStore.Put(r))
			msg := a.cmdRestore()().(serviceOperationMsg)
			require.False(t, msg.result.err, msg.result.text)
			got := launchd.Query(f, r.Target)
			require.Equal(t, enabled, got.Enabled)
			require.Equal(t, running, got.State == launchd.StateRunning)
			_, ok, err := a.restoreStore.Get(r.Target)
			require.NoError(t, err)
			require.False(t, ok)
		}
	}
}

func TestReloadWhileMutatingDoesNotAdoptOldResult(t *testing.T) {
	a, _, _ := operationFixture(t)
	old := a.requestStatusRefresh(false)()
	cmd := a.cmdDisable()
	a.Update(old)
	s := testService("Alpha")
	s.Target = launchd.SystemTarget("Alpha")
	a.Update(configReloadedMsg{cfg: config.Defaults(), services: []*discover.Service{s}})
	a.Update(cmd())
	require.Nil(t, a.serviceOperation)
	require.Empty(t, a.statuses)
}

func TestRestoreMismatchPreservesRecordAndPartialActionReportsRecovery(t *testing.T) {
	a, f, r := operationFixture(t)
	r.PlistPath = ""
	require.NoError(t, a.restoreStore.Put(r))
	msg := a.cmdRestore()().(serviceOperationMsg)
	require.True(t, msg.result.err)
	require.Empty(t, f.DisLog)
	_, ok, err := a.restoreStore.Get(r.Target)
	require.NoError(t, err)
	require.True(t, ok)
	a.Update(msg)
	f.StartErr = errors.New("bootstrap rejected")
	fail := a.cmdStart()().(serviceOperationMsg)
	require.True(t, fail.result.err)
	require.Contains(t, fail.result.text, "bootstrap rejected")
	require.Contains(t, fail.result.text, "R")
	require.Contains(t, fail.result.text, "enable")
}

func TestReadbackUnknownBlocksUntilKnownAndKeepsRecovery(t *testing.T) {
	a, f, r := operationFixture(t)
	f.Before = func(action string, _ launchd.Target) error {
		if action == "disable" {
			f.StatusErr = errors.New("unavailable")
		}
		return nil
	}
	m := a.cmdDisable()().(serviceOperationMsg)
	require.True(t, m.result.err)
	a.Update(m)
	require.True(t, a.uncertain[r.Target.Key()])
	require.IsType(t, toastMsg{}, a.cmdStop()())
	require.Empty(t, f.StopLog)
	_, ok, err := a.restoreStore.Get(r.Target)
	require.NoError(t, err)
	require.True(t, ok)
	f.StatusErr = nil
	a.Update(a.requestStatusRefresh(false)())
	require.False(t, a.uncertain[r.Target.Key()])
}

func TestWaitingJobDoesNotBootoutOnRestoreButStopsOnCommand(t *testing.T) {
	a, f, r := operationFixture(t)
	r.WasEnabled = true
	f.SetTarget(r.Target, &launchd.Status{Enabled: true, Loaded: true, State: launchd.StateStopped})
	require.NoError(t, a.restoreStore.Put(r))
	msg := a.cmdRestore()().(serviceOperationMsg)
	require.False(t, msg.result.err)
	a.Update(msg)
	require.Empty(t, f.StopLog)
	m := a.cmdStop()().(serviceOperationMsg)
	require.False(t, m.result.err)
	require.Equal(t, []string{r.Target.Key()}, f.StopLog)
}

func TestOperationKeepsNewerBatchForOtherService(t *testing.T) {
	f := launchd.NewFake()
	a := testModeApp(t, f, modeService{label: "Alpha"}, modeService{label: "Beta"})
	sourceFixture(t, a)
	f.Set("Beta", &launchd.Status{State: launchd.StateRunning, Enabled: true, PID: 555})
	old := a.requestStatusRefresh(false)()
	op := a.cmdStart()
	a.Update(old)
	require.Equal(t, 555, a.pidFor("user/Beta"))
	require.True(t, a.statusUpdatedAt["user/Alpha"].IsZero())
	during := a.requestStatusRefresh(false)().(statusBatchMsg)
	require.NotContains(t, during.statuses, "user/Alpha")
	a.Update(op())
	a.Update(during)
	require.Positive(t, a.pidFor("user/Alpha"))
}

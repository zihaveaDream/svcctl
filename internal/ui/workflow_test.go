package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/require"

	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
	"svcctl/internal/probe"
	"svcctl/internal/restore"
)

// Load from a private directory so these workflows exercise the same TOML,
// plist, selection and persistence code as the TUI, without calling launchctl.
func scannedApp(t *testing.T, labels ...string) (*App, *launchd.FakeController) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Defaults()
	cfg.Language = "en"
	cfg.ScanDirs = []string{dir}
	for _, label := range labels {
		data := fmt.Sprintf(`<?xml version="1.0"?><plist version="1.0"><dict><key>Label</key><string>%s</string><key>Program</key><string>/usr/bin/true</string></dict></plist>`, label)
		require.NoError(t, os.WriteFile(filepath.Join(dir, label+".plist"), []byte(data), 0600))
	}
	path := filepath.Join(dir, "config.toml")
	require.NoError(t, config.Write(path, cfg))
	cfg, svcs, err := discover.Load(path)
	require.NoError(t, err)
	require.Len(t, svcs, len(labels))
	f := launchd.NewFake()
	a := NewApp(cfg, path, f, svcs)
	a.restoreStore = restore.New(filepath.Join(dir, "restore.json"))
	t.Cleanup(a.Close)
	return a, f
}

func TestWorkflowFirstPIDInvalidatesProxyProbe(t *testing.T) {
	for _, early := range []bool{false, true} {
		t.Run(fmt.Sprintf("resultBeforeStatus=%t", early), func(t *testing.T) {
			a, f := scannedApp(t, "org.example.first")
			s := a.current()
			s.Ports = []int{1080} // The initial request can use the configured endpoint.
			f.SetTarget(s.Target, &launchd.Status{State: launchd.StateRunning, PID: 101, Enabled: true})
			poll := a.requestStatusRefresh(false)
			a.Update(runeKey('c'))
			// Supply a synthetic result instead of running the network command.
			a.Update(runeKey('t'))
			require.True(t, a.proxyTesting)
			result := proxyTestMsg{key: s.Target.Key(), runID: a.proxyRunID, version: a.configVersion, pid: 0, result: &probe.ProxyTestResult{IP: "203.0.113.5"}}
			if early {
				a.Update(result)
			}
			a.Update(poll())
			if !early {
				a.Update(result)
			}
			require.False(t, a.proxyTesting)
			require.Nil(t, a.proxyCancel)
			require.Empty(t, a.lastProxy)
			require.Contains(t, a.View(), "Retry")
		})
	}
}

func TestWorkflowReloadKeepsSelectedRunningTarget(t *testing.T) {
	a, f := scannedApp(t, "org.example.alpha", "org.example.beta")
	for i, s := range a.services {
		f.SetTarget(s.Target, &launchd.Status{State: launchd.StateRunning, PID: 100 + i, Enabled: true})
	}
	a.Update(a.requestStatusRefresh(false)())
	a.Update(runeKey('f'))
	a.Update(runeKey('/'))
	a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("state:running")})
	a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	a.Update(runeKey('j'))
	a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	selected := launchd.UserTarget("org.example.beta")
	require.Equal(t, selected, a.current().Target)
	old := a.requestStatusRefresh(false)()
	a.Update(a.reloadConfig()())
	_, fresh := a.Update(old)
	require.NotNil(t, fresh)
	a.Update(fresh())
	require.NotNil(t, a.current())
	require.Equal(t, selected, a.current().Target)
	_, stop := a.Update(runeKey('s'))
	require.NotNil(t, stop)
	a.Update(stop())
	require.Equal(t, []string{selected.Key()}, f.StopLog)
	record, ok, err := a.restoreStore.Get(selected)
	require.NoError(t, err)
	require.True(t, ok)
	require.True(t, record.WasRunning)
}

// A suspended stop must keep its original domain and target lock even when
// a reload resolves the same label to a daemon. Model only the daemon path
// in memory; no fixture is created in a system directory.
func TestWorkflowReloadDomainDuringStop(t *testing.T) {
	a, f := scannedApp(t, "org.example.shared")
	user := a.current().Target
	system := launchd.SystemTarget(user.Label)
	f.SetTarget(user, &launchd.Status{State: launchd.StateRunning, PID: 101, Enabled: true})
	f.SetTarget(system, &launchd.Status{State: launchd.StateRunning, PID: 202, Enabled: false})
	a.Update(a.requestStatusRefresh(false)())
	a.Update(runeKey('c'))
	stale := a.requestStatusRefresh(false)()
	started, release := make(chan struct{}), make(chan struct{})
	f.Before = func(step string, target launchd.Target) error {
		if step == "stop" && target == user {
			close(started)
			select {
			case <-release:
				return nil
			case <-a.ctx.Done():
				return a.ctx.Err()
			}
		}
		return nil
	}
	_, stop := a.Update(runeKey('s'))
	require.NotNil(t, stop)
	finished := make(chan tea.Msg, 1)
	go func() { finished <- stop() }()
	select {
	case <-started:
	case msg := <-finished:
		t.Fatalf("ended before stop: %v", msg)
	case <-time.After(5 * time.Second):
		t.Fatal("stop was not issued")
	}
	other := restore.New(a.restoreStore.Path)
	_, err := other.LockTarget(user)
	require.ErrorIs(t, err, restore.ErrTargetBusy)
	rec, found, err := other.Get(user)
	require.NoError(t, err)
	require.True(t, found)
	require.True(t, rec.WasRunning)
	require.True(t, rec.WasEnabled)
	cfg := config.Defaults()
	services := discover.Merge([]*discover.Plist{{Source: "/Library/LaunchDaemons/org.example.shared.plist", Label: user.Label}}, cfg)
	a.Update(configReloadedMsg{cfg: cfg, services: services})
	require.Equal(t, system, a.current().Target)
	a.Update(stale)
	require.Empty(t, a.statuses)
	require.NotNil(t, a.serviceOperation)
	close(release)
	a.Update(<-finished)
	require.Nil(t, a.serviceOperation)
	require.Empty(t, a.statuses)
	require.Equal(t, []string{user.Key()}, f.StopLog)
	_, found, err = other.Get(system)
	require.NoError(t, err)
	require.False(t, found)
	unlock, err := other.LockTarget(user)
	require.NoError(t, err)
	unlock()
}

func TestWorkflowBlockedSelectionPreservesExistingRecord(t *testing.T) {
	a, f := scannedApp(t, "org.example.duplicate")
	svc := a.current()
	require.NoError(t, a.restoreStore.Put(restore.Record{Target: svc.Target, PlistPath: svc.PlistPath, WasEnabled: true}))
	before, err := os.ReadFile(a.restoreStore.Path)
	require.NoError(t, err)
	a.Update(runeKey('H'))
	a.Update(runeKey('c'))
	check := func() {
		t.Helper()
		for _, key := range "SsadDRrptle" {
			_, cmd := a.Update(runeKey(key))
			if cmd != nil {
				require.IsType(t, toastMsg{}, cmd())
			}
		}
		require.Empty(t, f.Calls())
		require.Nil(t, a.serviceOperation)
		after, err := os.ReadFile(a.restoreStore.Path)
		require.NoError(t, err)
		require.Equal(t, before, after)
	}
	require.Nil(t, a.current())
	check()
	data, err := os.ReadFile(svc.PlistPath)
	require.NoError(t, err)
	duplicate := filepath.Join(filepath.Dir(svc.PlistPath), "duplicate.plist")
	require.NoError(t, os.WriteFile(duplicate, data, 0600))
	a.Update(a.reloadConfig()())
	require.NotNil(t, a.current())
	require.ElementsMatch(t, []string{svc.PlistPath, duplicate}, a.current().Sources)
	check()
}

func TestWorkflowRecoveryCleanupRetryDoesNotReplayChanges(t *testing.T) {
	a, f := scannedApp(t, "org.example.retry")
	svc := a.current()
	r := restore.Record{Target: svc.Target, PlistPath: svc.PlistPath, WasEnabled: false, WasRunning: true, SavedAt: time.Unix(100, 0).UTC()}
	data, err := json.Marshal(map[string]restore.Record{r.Target.Key(): r})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(a.restoreStore.Path, data, 0600))
	// Make opening the short-lived storage lock fail after launchd verifies the
	// change. The target lock is still available for the entire operation.
	lock := a.restoreStore.Path + ".lock"
	require.NoError(t, os.Mkdir(lock, 0700))
	a.Update(runeKey('c'))
	_, run := a.Update(runeKey('R'))
	a.Update(run())
	require.True(t, a.toastErr)
	require.Contains(t, a.toast, "cleanup")
	after, err := os.ReadFile(a.restoreStore.Path)
	require.NoError(t, err)
	require.Equal(t, data, after)
	require.NoError(t, os.Rename(lock, lock+"-blocked"))
	_, retry := a.Update(runeKey('R'))
	a.Update(retry())
	require.False(t, a.toastErr)
	_, found, err := a.restoreStore.Get(r.Target)
	require.NoError(t, err)
	require.False(t, found)
	var changes []string
	for _, call := range f.Calls() {
		require.Equal(t, r.Target, call.Target)
		if call.Action != "status" && call.Action != "is-enabled" {
			changes = append(changes, call.Action)
		}
	}
	require.Equal(t, []string{"start", "disable"}, changes)
}

func TestWorkflowRecoveryRetainsRecordOnFailedStep(t *testing.T) {
	for _, tt := range []struct {
		step         string
		run, enabled bool
		failure      error
	}{
		{"status", true, true, os.ErrPermission},
		{"is-enabled", false, false, os.ErrPermission},
		{"enable", true, true, launchd.ErrAuthorizationDenied},
		{"start", true, false, context.DeadlineExceeded},
		{"stop", false, true, context.Canceled},
		{"disable", false, false, launchd.ErrAuthorizationDenied},
		{"readback", false, false, os.ErrPermission},
	} {
		t.Run(tt.step, func(t *testing.T) {
			a, f := scannedApp(t, "org.example.recover")
			s := a.current()
			r := restore.Record{Target: s.Target, PlistPath: s.PlistPath, WasRunning: tt.run, WasEnabled: tt.enabled}
			require.NoError(t, a.restoreStore.Put(r))
			before, err := os.ReadFile(a.restoreStore.Path)
			require.NoError(t, err)
			state := launchd.StateStopped
			if !tt.run {
				state = launchd.StateRunning
			}
			f.SetTarget(s.Target, &launchd.Status{State: state, Enabled: !tt.enabled})
			attempts, queries := 0, 0
			f.Before = func(action string, target launchd.Target) error {
				if action == "status" {
					queries++
				}
				if action == tt.step || (tt.step == "readback" && action == "status" && queries == 2) {
					attempts++
					return tt.failure
				}
				return nil
			}
			a.Update(runeKey('c'))
			_, run := a.Update(runeKey('R'))
			a.Update(run())
			require.ErrorIs(t, a.lastChange.err, tt.failure)
			require.True(t, a.toastErr)
			require.Nil(t, a.serviceOperation)
			require.Equal(t, 1, attempts)
			after, err := os.ReadFile(a.restoreStore.Path)
			require.NoError(t, err)
			require.Equal(t, before, after)
		})
	}
}

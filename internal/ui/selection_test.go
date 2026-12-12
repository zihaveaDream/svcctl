package ui

import (
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/require"

	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
)

func TestSelectionNeverTargetsHiddenOrMissing(t *testing.T) {
	f := launchd.NewFake()
	a := testModeApp(t, f, modeService{label: "Alpha", pid: 22})
	a.services[0].Registered = false
	a.Update(runeKey('H'))
	require.Nil(t, a.current())
	require.Equal(t, -1, a.selected)
	require.NotContains(t, a.View(), "Alpha")
	a.Update(runeKey('c'))
	for _, key := range "SsadDRrptle" {
		_, cmd := a.Update(runeKey(key))
		if cmd != nil {
			require.IsType(t, toastMsg{}, cmd())
		}
	}
	a.Update(runeKey('H'))
	require.Equal(t, "Alpha", a.current().Label)
	a.current().Missing = true
	for _, key := range "SsadDRrptle" {
		_, cmd := a.Update(runeKey(key))
		if cmd != nil {
			require.IsType(t, toastMsg{}, cmd())
		}
	}
	require.Empty(t, f.StopLog)
	require.NoFileExists(t, a.restoreStore.Path)
}

func TestInitialSelectionAndJumpSearch(t *testing.T) {
	cfg := config.Defaults()
	cfg.ShowUnregistered = false
	hidden, first, last := testService("hidden"), testService("first"), testService("org.demo.last")
	hidden.Registered = false
	last.Display = "中文名称"
	last.Target = launchd.SystemTarget(last.Label)
	a := NewApp(cfg, "", launchd.NewFake(), []*discover.Service{hidden, first, last})
	require.Same(t, first, a.current())
	a.statuses[last.Target.Key()] = &launchd.Status{State: launchd.StateRunning, EnabledKnown: true}
	a.Update(runeKey('f'))
	for _, q := range []string{"中文 domain:system state:running", "DEMO state:disabled"} {
		a.Update(runeKey('/'))
		a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(q)})
		require.Same(t, last, a.current())
		a.Update(tea.KeyMsg{Type: tea.KeyEsc})
		require.Same(t, first, a.current())
	}
	a.Update(runeKey('/'))
	a.Update(runeKey('x'))
	a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	require.Nil(t, a.current())
	require.Equal(t, KeyModeJump, a.keyMode)
	a.Update(runeKey('/'))
	a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	require.Same(t, first, a.current())
}

type gatedController struct {
	*launchd.FakeController
	entered, resume chan struct{}
}

func (c *gatedController) Status(target launchd.Target) (*launchd.Status, error) {
	select {
	case <-c.entered:
	default:
		close(c.entered)
		<-c.resume
	}
	return c.FakeController.Status(target)
}

type gatedSnapshot struct{ *gatedController }

func (c *gatedSnapshot) Snapshot(targets []launchd.Target) map[string]*launchd.Status {
	out := make(map[string]*launchd.Status)
	for _, target := range targets {
		out[target.Key()], _ = c.Status(target)
	}
	return out
}
func checkConcurrentSort(t *testing.T, bulk bool) {
	for _, field := range []SortField{SortName, SortPID} {
		specs := make([]modeService, 120)
		for i := range specs {
			specs[i] = modeService{label: fmt.Sprintf("item%03d", i), pid: 120 - i}
		}
		f := launchd.NewFake()
		a := testModeApp(t, f, specs...)
		c := &gatedController{f, make(chan struct{}), make(chan struct{})}
		a.controller = c
		if bulk {
			a.controller = &gatedSnapshot{c}
		}
		cmd := a.requestStatusRefresh(false)
		done := make(chan statusBatchMsg, 1)
		go func() { done <- cmd().(statusBatchMsg) }()
		<-c.entered
		a.applySort(field)
		close(c.resume)
		result := <-done
		require.Len(t, result.statuses, len(specs))
		for _, s := range specs {
			require.Contains(t, result.statuses, "user/"+s.label)
		}
	}
}
func TestConcurrentSnapshotSort(t *testing.T) { checkConcurrentSort(t, true) }
func TestConcurrentRefreshSort(t *testing.T)  { checkConcurrentSort(t, false) }

type domainSnapshot struct{ *launchd.FakeController }

func (c domainSnapshot) Snapshot(ts []launchd.Target) map[string]*launchd.Status {
	out := make(map[string]*launchd.Status)
	for _, t := range ts {
		out[t.Key()] = &launchd.Status{Target: t, State: launchd.StateRunning, PID: 101 + int(t.Domain)}
	}
	return out
}
func TestSameLabelSeparateDomains(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha"}, modeService{label: "Alpha"})
	a.services[1].Target = launchd.SystemTarget("Alpha")
	a.controller = domainSnapshot{launchd.NewFake()}
	batch := a.requestStatusRefresh(false)().(statusBatchMsg)
	require.Len(t, batch.statuses, 2)
	for _, s := range a.services {
		require.Equal(t, s.Target, batch.statuses[s.Target.Key()].Target)
		require.Equal(t, 101+int(s.Target.Domain), batch.statuses[s.Target.Key()].PID)
	}
}

func TestBatchedNavigationHonorsVisibilityAndDebouncesOnce(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "Alpha"}, modeService{label: "Hidden"}, modeService{label: "Beta"}, modeService{label: "Last"})
	a.services[1].Registered = false
	a.showUnregistered = false
	a.clampSelectionToVisible()
	a.keyMode = KeyModeControl
	key := func(value string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(value)} }
	_, cmd := a.Update(key("jj"))
	require.Equal(t, "Last", a.current().Label)
	require.NotNil(t, cmd)
	require.Equal(t, uint64(1), a.detailID)
	a.Update(key("jjkkj"))
	require.Equal(t, "Beta", a.current().Label)
	a.Update(key("ks"))
	require.Equal(t, "Beta", a.current().Label)
	require.Nil(t, a.serviceOperation)
	paste := key("kk")
	paste.Paste = true
	a.Update(paste)
	require.Equal(t, "Beta", a.current().Label)
}

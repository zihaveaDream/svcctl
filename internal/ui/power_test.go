package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/require"
	"svcctl/internal/launchd"
	"svcctl/internal/power"
)

func TestPowerScrollAllFindingsAndRawAtEverySize(t *testing.T) {
	for _, size := range [][2]int{{34, 12}, {60, 16}, {80, 24}, {120, 24}} {
		for _, lang := range []string{"zh", "en"} {
			a := testModeApp(t, launchd.NewFake())
			a.cfg.Language = lang
			a.mode = ModePower
			a.width, a.height = size[0], size[1]
			var raw strings.Builder
			for i := 1; i <= 12; i++ {
				fmt.Fprintf(&raw, "pid %d(Worker%02d): [0x1] 00:01:00 PreventSystemSleep named: \"%s\"\n", i, i, strings.Repeat("中文任务", 10))
			}
			a.powerSnapshot = &power.Snapshot{RawAssertions: raw.String(), Items: power.AnalyzeAssertions(raw.String()), RawSchedule: strings.Repeat("sched\n", 18) + "final schedule", RawSettings: strings.Repeat("settings\n", 20) + "final settings"}
			check := func() string {
				got := a.View()
				require.LessOrEqual(t, lipgloss.Width(got), a.width)
				require.LessOrEqual(t, lipgloss.Height(got), a.height)
				return got
			}
			require.Contains(t, check(), "Worker01")
			var pages string
			for i := 0; i < 100; i++ {
				a.Update(tea.KeyMsg{Type: tea.KeyPgDown})
				page := check()
				pages += page
				if strings.Contains(page, "final settings") {
					break
				}
			}
			require.Contains(t, pages, "Worker12 pid 12")
			require.Contains(t, pages, "final schedule")
			a.Update(tea.KeyMsg{Type: tea.KeyEnd})
			require.Contains(t, check(), "final settings")
			a.Update(tea.KeyMsg{Type: tea.KeyHome})
			require.Contains(t, check(), "Worker01")
		}
	}
}

func TestPowerEnterJumpsToSourceAfterSeveritySort(t *testing.T) {
	a := testModeApp(t, launchd.NewFake())
	a.mode = ModePower
	a.width, a.height = 60, 12
	raw := "BackgroundTask 1\n" + strings.Repeat("filler\n", 15) + "PreventSystemSleep 1\n"
	a.powerSnapshot = &power.Snapshot{RawAssertions: raw, Items: power.AnalyzeAssertions(raw), ScheduleErr: errors.New("missing schedule")}
	first := a.View()
	require.Contains(t, first, "High")
	a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	require.Contains(t, a.View(), "PreventSystemSleep 1")
	require.NotContains(t, a.View(), "High")
	a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	require.Equal(t, first, a.View())
	a.Update(tea.KeyMsg{Type: tea.KeyEnd})
	require.Contains(t, a.View(), "missing schedule")
}

func TestPowerRefreshCoalescesAndRejectsStaleResults(t *testing.T) {
	a := testModeApp(t, launchd.NewFake())
	a.mode = ModePower
	calls := 0
	a.capturePower = func(context.Context) (*power.Snapshot, error) {
		calls++
		return &power.Snapshot{RawAssertions: fmt.Sprint(calls)}, nil
	}
	first := a.fetchPowerSnapshot()
	require.NotNil(t, first)
	for range 20 {
		require.Nil(t, a.handlePowerKey(runeKey('r')))
	}
	old := first().(powerSnapshotMsg)
	follow := a.acceptPower(old)
	require.NotNil(t, follow)
	require.Nil(t, a.acceptPower(old))
	latest := follow().(powerSnapshotMsg)
	require.Nil(t, a.acceptPower(latest))
	require.Nil(t, a.acceptPower(old))
	require.Equal(t, 2, calls)
	require.Equal(t, "2", a.powerSnapshot.RawAssertions)
	a.handlePowerKey(runeKey('q'))
	require.Nil(t, a.acceptPower(latest))
	require.Equal(t, ModeMain, a.mode)
	require.Nil(t, a.powerSnapshot)
}

func TestPowerExitCancelsWorkAndDiscardsLateError(t *testing.T) {
	a := testModeApp(t, launchd.NewFake())
	a.mode = ModePower
	entered := make(chan struct{})
	completed := make(chan powerSnapshotMsg, 1)
	a.capturePower = func(ctx context.Context) (*power.Snapshot, error) {
		close(entered)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	cmd := a.fetchPowerSnapshot()
	go func() { completed <- cmd().(powerSnapshotMsg) }()
	<-entered
	a.Update(tea.KeyMsg{Type: tea.KeyEsc})
	select {
	case m := <-completed:
		require.ErrorIs(t, m.err, context.Canceled)
		a.Update(m)
		require.Empty(t, a.powerErr)
	case <-time.After(2 * time.Second):
		t.Fatal("query not canceled")
	}
}

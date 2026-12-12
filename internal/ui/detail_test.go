package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/stretchr/testify/require"

	"svcctl/internal/launchd"
	"svcctl/internal/restore"
)

func TestDetailsPrioritizeIdentityStateAndRecovery(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "demo"})
	a.width, a.height = 120, 24
	s := a.current()
	s.Description = strings.Repeat("description ", 90)
	st := a.statuses[serviceKey(s)]
	st.EnabledKnown = false
	st.EnabledErr = errors.New("print-disabled exit 1")
	a.summary = summaryMsg{detailDue: detailDue{key: serviceKey(s), version: a.configVersion},
		records: []restore.Record{{Target: s.Target, PlistPath: s.PlistPath, WasEnabled: false, WasRunning: true, SavedAt: time.Date(2026, 12, 12, 11, 20, 30, 0, time.Local)}},
	}
	got := a.renderDetail(15)
	for _, text := range []string{"user/demo", "unknown", "print-disabled exit 1", "2026-12-12", "disabled", "running", "/tmp/demo.plist"} {
		require.Contains(t, got, text)
	}
	require.NotContains(t, got, "off")
	require.Equal(t, 15, lipgloss.Height(got))
	a.summary.err = errors.New("corrupt restore.json")
	require.Contains(t, a.renderDetail(15), "corrupt restore.json")
	a.configVersion++
	require.NotContains(t, a.renderDetail(15), "corrupt restore.json")
	require.NotContains(t, a.renderDetail(15), "2026-12-12")
}

func TestEmptyListFeedbackAndConflictSources(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "demo"})
	a.width, a.height = 120, 24
	s := a.current()
	s.Sources = []string{"/first/demo.plist", "/second/demo.plist"}
	s.LoadError = "conflict"
	a.cfg.Warnings = []string{"/broken.plist: decode failure"}
	view := a.View()
	require.Contains(t, view, "conflict")
	full := strings.Join(a.helpLines(), "\n")
	for _, p := range append(s.Sources, a.cfg.Warnings...) {
		require.Contains(t, full, p)
	}
	a.filter = "empty"
	a.clampSelectionToVisible()
	require.Contains(t, a.View(), "No matching")
	require.Contains(t, a.View(), "H")
	require.NotContains(t, a.renderList(18), "demo")
	a.services = nil
	a.clampSelectionToVisible()
	require.Contains(t, a.View(), "No services")
	require.Contains(t, a.View(), "/broken.plist")
}

func TestFeedbackLeavesRawErrorsUnchanged(t *testing.T) {
	a := testModeApp(t, launchd.NewFake())
	a.cfg.Language = "zh"
	require.Equal(t, "start: /example/path", a.localizeToast("start: /example/path"))
	require.Equal(t, "服务未运行，无法探测端口", a.localizeToast("no PID"))
}

func TestMissingServiceListsBothDomainsOnlyInItsSummary(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "demo"}, modeService{label: "other"})
	a.width, a.height = 120, 24
	a.current().Missing = true
	a.summary = summaryMsg{detailDue: detailDue{key: serviceKey(a.current()), version: a.configVersion},
		records: []restore.Record{
			{Target: launchd.UserTarget("demo"), PlistPath: "/demo/user.plist", SavedAt: time.Now()},
			{Target: launchd.SystemTarget("demo"), PlistPath: "/demo/system.plist", SavedAt: time.Now()},
		}}
	view := a.View()
	for _, term := range []string{"Missing plist", "user/demo · /demo/user.plist", "system/demo · /demo/system.plist"} {
		require.Contains(t, view, term)
	}
	a.selected = 1
	require.NotContains(t, a.View(), "/demo/system.plist")
}

func TestNarrowDetailPreservesFullTargetAndModeGuide(t *testing.T) {
	a := testModeApp(t, launchd.NewFake(), modeService{label: "org.example.background.sync.agent"})
	a.width, a.height = 60, 24
	got := a.renderDetail(20)
	require.Contains(t, got, "user/org.example")
	require.Contains(t, got, "agent")
	require.Contains(t, got, "JUMP")
	require.Contains(t, strings.Join(a.helpDiagnostics(), "\n"), "user/org.example.background.sync.agent")
}

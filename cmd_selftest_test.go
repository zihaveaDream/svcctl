package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
)

func fakeDiagnosticCommands(t *testing.T, scripts map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	t.Setenv("PATH", dir)
	t.Setenv("SVCCTL_CALLS", log)
	for name, script := range scripts {
		text := "#!/bin/sh\nprintf '%s\\n' \"" + name + " $*\" >> \"$SVCCTL_CALLS\"\n" + script + "\n"
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(text), 0700))
	}
	return log
}

func TestSelftest_HundredTargetsTwoDomains(t *testing.T) {
	log := fakeDiagnosticCommands(t, map[string]string{"launchctl": `
 case "$1" in
  print-disabled) printf 'disabled services = {}\n';;
  print) printf 'state = waiting\n';;
  *) exit 2;;
 esac`, "curl": "exit 7"})
	var ps []*discover.Plist
	for i := range 50 {
		for _, dir := range []string{"/Library/LaunchDaemons", "/Library/LaunchAgents"} {
			label := fmt.Sprintf("org.example.svc%03d", i)
			ps = append(ps, &discover.Plist{Label: label, Source: filepath.Join(dir, label+".plist")})
		}
	}
	cfg := config.Defaults()
	cfg.Services = []config.Service{{Label: "missing", Proxy: "http://127.0.0.1:9999"}}
	services := discover.Merge(ps, cfg)
	var out bytes.Buffer
	reportServices(context.Background(), &out, launchd.New(), services, cfg.Language, false)
	data, err := os.ReadFile(log)
	require.NoError(t, err)
	calls := string(data)
	require.Equal(t, 102, strings.Count(calls, "\n"))
	require.Equal(t, 100, strings.Count(calls, "launchctl print "))
	require.Equal(t, 2, strings.Count(calls, "launchctl print-disabled "))
	require.NotContains(t, calls, "missing")
	require.NotContains(t, calls, "curl")
	require.Equal(t, 100, strings.Count(out.String(), "status: stopped enabled=true"))
	require.Contains(t, out.String(), "missing plist")
	offset := 0
	for _, s := range services {
		marker := fmt.Sprintf("== %s (%s) ==", s.Display, s.Label)
		i := strings.Index(out.String()[offset:], marker)
		require.GreaterOrEqual(t, i, 0)
		offset += i + len(marker)
		j := strings.Index(out.String()[offset:], "domain: "+s.Target.Domain.String())
		require.GreaterOrEqual(t, j, 0)
		require.Less(t, j, 90)
	}
}

func TestSelftest_OfflineSkipsOnlyNetwork(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "agents")
	require.NoError(t, os.Mkdir(dir, 0700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "demo.plist"), []byte(`<?xml version="1.0"?><plist><dict><key>Label</key><string>demo</string><key>Program</key><string>/bin/demo</string></dict></plist>`), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "broken.plist"), []byte("broken"), 0600))
	path, err := config.DefaultPath()
	require.NoError(t, err)
	cfg := config.Defaults()
	cfg.ScanDirs = []string{dir}
	cfg.Services = []config.Service{{Label: "demo", Proxy: "http://127.0.0.1:8080"}}
	require.NoError(t, config.Write(path, cfg))
	log := fakeDiagnosticCommands(t, map[string]string{
		"launchctl": `case "$1" in
 print-disabled) echo "permission denied" >&2;exit 1;;
 print) printf 'state = running\npid = 42\n';;
 esac`,
		"ps":   "printf '0.7 128 00:42\\n'",
		"lsof": "printf 'demo 42 user 1u IPv6 0x0 0t0 TCP [::1]:1080 (LISTEN)\\n'",
		"curl": "printf '204'",
	})
	var out bytes.Buffer
	require.NoError(t, runSelftest(&out, true))
	for _, text := range []string{"broken.plist", "scanned: 2 plist(s)", "enabled=unknown", "permission denied", "ports:  [1080]", "cpu=0.7%", "etime=00:42", "skipped (--offline)"} {
		require.Contains(t, out.String(), text)
	}
	data, err := os.ReadFile(log)
	require.NoError(t, err)
	require.NotContains(t, string(data), "curl")
	out.Reset()
	require.NoError(t, runSelftest(&out, false))
	require.Contains(t, out.String(), "curl:   HTTP 204")
	data, err = os.ReadFile(log)
	require.NoError(t, err)
	require.Equal(t, 1, strings.Count(string(data), "curl "))
	require.Contains(t, string(data), "-x http://127.0.0.1:8080 https://www.google.com")
}

func TestSelftest_ItemErrorsAndTimeout(t *testing.T) {
	fakeDiagnosticCommands(t, map[string]string{"launchctl": `case "$1" in
 print-disabled) printf '{}\n';;
 print) case "$2" in
  */broken) echo "lookup broke" >&2;exit 2;;
  */slow) exec /bin/sleep 10;;
  *) printf 'state = waiting\n';;
 esac;;
 esac`})
	ps := []*discover.Plist{{Label: "broken", Source: "/broken.plist"}, {Label: "fine", Source: "/fine.plist"}, {Label: "slow", Source: "/slow.plist"}}
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	reportServices(ctx, &out, launchd.New(), discover.Merge(ps, nil), "en", true)
	parts := strings.Split(out.String(), "== ")
	require.Len(t, parts, 4)
	require.Contains(t, parts[1], "lookup broke")
	require.NotContains(t, parts[2], "lookup broke")
	require.Contains(t, parts[2], "stopped enabled=true")
	require.Contains(t, parts[3], "deadline exceeded")
}

func TestSelftest_DiagnosticFailuresRemainIndependent(t *testing.T) {
	log := fakeDiagnosticCommands(t, map[string]string{
		"lsof": "exit 2", "ps": "echo 'invalid output'", "curl": "echo 'unavailable' >&2;exit 7",
	})
	target := launchd.UserTarget("sample")
	st := &launchd.Status{State: launchd.StateRunning, EnabledKnown: true, Enabled: false, PID: 1}
	svc := &discover.Service{Target: target, Label: target.Label, PlistPath: "/agent.plist", Registered: true, Proxy: "http://127.0.0.1:8080"}
	text := describeService(context.Background(), svc, st, "en", false)
	require.Contains(t, text, "enabled=false")
	require.Contains(t, text, "ports:  ERR lsof")
	require.Contains(t, text, "proc:   ERR ps")
	require.Contains(t, text, "curl:   ERR unavailable")
	svc.Registered = false
	text = describeService(context.Background(), svc, st, "en", false)
	require.NotContains(t, text, "curl:")
	data, err := os.ReadFile(log)
	require.NoError(t, err)
	require.Equal(t, 1, strings.Count(string(data), "curl "))
}

package launchd

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRealControllerSnapshotSharesDisabledQueries(t *testing.T) {
	binDir := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "launchctl.log")
	script := `#!/bin/sh
printf '%s\n' "$*" >> "$SVCCTL_LAUNCHCTL_LOG"
case "$1" in
  print-disabled)
    case "$2" in
      system) printf '"disabled.system" => true\n' ;;
      *) printf '"disabled.user" => true\n' ;;
    esac
    ;;
  print)
    case "$2" in
      */enabled.user) printf 'state = running\npid = 101\n' ;;
      *) printf 'state = not running\nlast exit code = 0\n' ;;
    esac
    ;;
esac
`
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "launchctl"), []byte(script), 0o700))
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SVCCTL_LAUNCHCTL_LOG", logPath)

	targets := []Target{
		UserTarget("enabled.user"),
		UserTarget("disabled.user"),
		SystemTarget("disabled.system"),
	}
	statuses := (&realController{}).Snapshot(targets)

	require.Len(t, statuses, 3)
	assert.Equal(t, StateRunning, statuses[targets[0].Key()].State)
	assert.Equal(t, 101, statuses[targets[0].Key()].PID)
	assert.True(t, statuses[targets[0].Key()].Enabled)
	assert.False(t, statuses[targets[1].Key()].Enabled)
	assert.False(t, statuses[targets[2].Key()].Enabled)

	data, err := os.ReadFile(logPath)
	require.NoError(t, err)
	var disabledQueries, statusQueries int
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		switch {
		case strings.HasPrefix(line, "print-disabled "):
			disabledQueries++
		case strings.HasPrefix(line, "print "):
			statusQueries++
		}
	}
	assert.Equal(t, 2, disabledQueries, "one print-disabled query per launchd domain")
	assert.Equal(t, 3, statusQueries, "one status query per service")
}

func TestSnapshotDoesNotInventEnabledState(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "launchctl"), []byte(`#!/bin/sh
case "$1" in
  print-disabled) echo "cannot access table" >&2; exit 1 ;;
  print) echo "state = running"; echo "pid = 12" ;;
esac
`), 0700))
	t.Setenv("PATH", dir)
	target := UserTarget("foo")
	st := New().(Snapshotter).Snapshot([]Target{target})[target.Key()]
	require.Equal(t, StateRunning, st.State)
	require.False(t, st.EnabledKnown)
	require.False(t, st.Enabled)
	require.ErrorContains(t, st.EnabledErr, "cannot access table")
}

func TestPrivilegedLaunchctlCancellationAndErrors(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
printf '%s\n' "$*" >> "$LOG"
case "$MODE" in
denied) echo 'User canceled. (-128)' >&2; exit 1;;
failure) echo 'some command failure' >&2; exit 1;;
delay) exec /bin/sleep 10;;
esac
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "osascript"), []byte(script), 0700))
	t.Setenv("PATH", dir)
	logPath := filepath.Join(dir, "invocations.log")
	t.Setenv("LOG", logPath)
	invoke := func(ctx context.Context) error {
		c := WithContext(ctx, New()).(*realController)
		return c.runPrivilegedLaunchctl("bootstrap", "system", "/test path/demo's.plist")
	}
	t.Setenv("MODE", "success")
	require.NoError(t, invoke(t.Context()))
	t.Setenv("MODE", "denied")
	require.ErrorIs(t, invoke(t.Context()), ErrAuthorizationDenied)
	t.Setenv("MODE", "failure")
	require.ErrorContains(t, invoke(t.Context()), "some command failure")
	t.Setenv("MODE", "delay")
	ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, invoke(ctx), context.DeadlineExceeded)
	canceled, stop := context.WithCancel(t.Context())
	stop()
	require.ErrorIs(t, invoke(canceled), context.Canceled)
	b, err := os.ReadFile(logPath)
	require.NoError(t, err)
	require.Equal(t, 4, strings.Count(string(b), "with administrator privileges"))
	require.Contains(t, string(b), `/bin/launchctl 'bootstrap' 'system' '/test path/demo'\\''s.plist'`)
}

func TestMutationCommandArgumentsAndTimeouts(t *testing.T) {
	var log []string
	r := &realController{run: func(_ context.Context, timeout time.Duration, name string, args ...string) ([]byte, error) {
		if name == "osascript" {
			require.Equal(t, 120*time.Second, timeout)
		} else {
			require.Equal(t, 30*time.Second, timeout)
		}
		log = append(log, name+" "+strings.Join(args, " "))
		return nil, nil
	}}
	target := UserTarget("demo")
	require.NoError(t, r.Start(target, "/path with spaces/demo.plist"))
	require.NoError(t, r.Enable(target))
	require.NoError(t, r.Restart(target))
	require.NoError(t, r.Disable(target))
	require.NoError(t, r.Stop(target))
	require.NoError(t, r.runPrivilegedLaunchctl("stop", "system/demo"))
	require.Equal(t, []string{
		"launchctl bootstrap gui/" + userID() + " /path with spaces/demo.plist",
		"launchctl enable gui/" + userID() + "/demo",
		"launchctl kickstart -k gui/" + userID() + "/demo",
		"launchctl disable gui/" + userID() + "/demo",
		"launchctl bootout gui/" + userID() + "/demo",
		`osascript -e do shell script "/bin/launchctl 'stop' 'system/demo'" with administrator privileges`,
	}, log)
}

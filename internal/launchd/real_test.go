package launchd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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

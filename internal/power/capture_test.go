package power

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCaptureIndependentFailuresAndTimeout(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
test "$1" = '-g' || exit 9
case "$2" in
  assertions) if [ "$FAIL_MAIN" = yes ]; then echo "assertions unavailable" >&2; exit 2; fi
              echo "PreventSystemSleep 1" ;;
  sched) echo "schedule unavailable" >&2; exit 1;;
  custom) if [ "$SLOW" = yes ]; then exec /bin/sleep 10; fi; echo "settings kept" ;;
  *) exit 9;;
esac`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pmset"), []byte(script), 0700))
	t.Setenv("PATH", dir)
	t.Setenv("FAIL_MAIN", "no")
	t.Setenv("SLOW", "no")
	snap, err := Capture()
	require.NoError(t, err)
	require.ErrorContains(t, snap.ScheduleErr, "schedule unavailable")
	require.Equal(t, SeverityHigh, snap.Items[0].Severity)
	require.Contains(t, snap.RawSettings, "settings kept")
	t.Setenv("FAIL_MAIN", "yes")
	snap, err = Capture()
	require.ErrorContains(t, err, "assertions unavailable")
	require.Empty(t, snap.Items)
	require.Contains(t, snap.RawSettings, "settings kept")
	t.Setenv("FAIL_MAIN", "no")
	t.Setenv("SLOW", "yes")
	snap, err = capture(t.Context(), 250*time.Millisecond)
	require.NoError(t, err)
	require.ErrorIs(t, snap.SettingsErr, context.DeadlineExceeded)
	require.ErrorContains(t, snap.ScheduleErr, "schedule unavailable")
	require.Equal(t, SeverityHigh, snap.Items[0].Severity)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	snap, err = CaptureContext(ctx)
	require.True(t, errors.Is(err, context.Canceled))
	require.ErrorIs(t, snap.ScheduleErr, context.Canceled)
	require.ErrorIs(t, snap.SettingsErr, context.Canceled)
}

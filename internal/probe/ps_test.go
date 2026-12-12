package probe

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParsePsLine(t *testing.T) {
	// `ps -p <pid> -o %cpu=,rss=,etime=` produces a single line.
	cpu, rss, etime, err := parsePsLine("  3.5  16384  01:23:45")
	require.NoError(t, err)
	assert.InDelta(t, 3.5, cpu, 0.001)
	assert.Equal(t, int64(16384*1024), rss)
	assert.Equal(t, "01:23:45", etime)
}

func TestParsePsLine_DaysFormat(t *testing.T) {
	cpu, rss, etime, err := parsePsLine("  0.1  256  2-03:04:05")
	require.NoError(t, err)
	assert.InDelta(t, 0.1, cpu, 0.001)
	assert.Equal(t, int64(256*1024), rss)
	assert.Equal(t, "2-03:04:05", etime)
}

func TestParsePsLine_Empty(t *testing.T) {
	_, _, _, err := parsePsLine("")
	require.Error(t, err)
}

func TestMetricsContext(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ps")
	t.Setenv("PATH", dir)
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n[ \"$*\" = '-p 42 -o %cpu=,rss=,etime=' ] || exit 2\nprintf '0.7 140 01:02:03\\n'\n"), 0700))
	got, err := Metrics(42)
	require.NoError(t, err)
	require.Equal(t, &ProcMetrics{0.7, 140 * 1024, "01:02:03"}, got)
	_, err = Metrics(77)
	require.ErrorContains(t, err, "ps:")
	got, err = MetricsContext(context.Background(), 0)
	require.NoError(t, err)
	require.Equal(t, &ProcMetrics{}, got)
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\nexec /bin/sleep 10\n"), 0700))
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = MetricsContext(ctx, 42)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	_, err = MetricsContext(ctx, 42)
	require.ErrorIs(t, err, context.Canceled)
}

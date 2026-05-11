package probe

import (
	"testing"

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

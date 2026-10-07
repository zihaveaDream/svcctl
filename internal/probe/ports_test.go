package probe

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseLsofPorts(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "lsof-hysteria.txt"))
	require.NoError(t, err)

	got := parseLsofPorts(string(data))
	sort.Ints(got)
	assert.Equal(t, []int{1080, 8080}, got, "only TCP LISTEN ports")
}

func TestParseLsofPorts_Empty(t *testing.T) {
	assert.Empty(t, parseLsofPorts(""))
	assert.Empty(t, parseLsofPorts("COMMAND PID USER ..."))
}

func TestPortsContext_QueriesSelectedPIDWithoutDNS(t *testing.T) {
	fakeLsof(t, `
[ "$*" = '-n -aP -iTCP -sTCP:LISTEN -p 123' ] || exit 2
printf 'hysteria 123 user 8u IPv4 0t0 TCP 127.0.0.1:11802 (LISTEN)\n'
`)
	ports, err := PortsContext(context.Background(), 123)
	require.NoError(t, err)
	assert.Equal(t, []int{11802}, ports)
}

func TestPortsContext_NoListenersVersusCommandFailure(t *testing.T) {
	for _, tc := range []struct {
		name, script string
		wantError    bool
	}{
		{"no listeners", "exit 1", false},
		{"failed with empty stderr", "exit 2", true},
		{"failed with stderr", "printf 'lsof failed' >&2; exit 1", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeLsof(t, tc.script)
			ports, err := PortsContext(context.Background(), 123)
			assert.Empty(t, ports)
			assert.Equal(t, tc.wantError, err != nil)
		})
	}
}

func TestPortsContext_CancellationIsNotNoListeners(t *testing.T) {
	fakeLsof(t, "exec sleep 10")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	start := time.Now()
	ports, err := PortsContext(ctx, 123)
	assert.Empty(t, ports)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), time.Second)
}

func fakeLsof(t *testing.T, script string) {
	t.Helper()
	binDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "lsof"), []byte("#!/bin/sh\n"+script+"\n"), 0700))
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

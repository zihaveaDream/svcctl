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

func TestParseLsofPorts_SortedAndValid(t *testing.T) {
	const sample = `a 1 u 2u IPv6 0t0 TCP [::1]:8080 (LISTEN)
a 1 u 2u IPv4 0t0 TCP *:2048 (LISTEN)
a 1 u 3u IPv6 0t0 TCP *:2048 (LISTEN)
a 1 u 3u IPv6 0t0 TCP *:65536 (LISTEN)
a 1 u 3u IPv6 0t0 TCP *:0 (LISTEN)
a 1 u 3u IPv6 0t0 TCP *:123 (ESTABLISHED)`
	require.Equal(t, []int{2048, 8080}, parseLsofPorts(sample))
}

func TestListenersContext_PreserveFamilyAndEndpoint(t *testing.T) {
	fakeLsof(t, `cat <<'END'
demo 42 demo 7u IPv6 0x0 0t0 TCP [::1]:1080 (LISTEN)
demo 42 demo 8u IPv6 0x0 0t0 TCP [::1]:1080 (LISTEN)
demo 42 demo 9u IPv6 0x0 0t0 TCP *:1080 (LISTEN)
demo 42 demo 10u IPv4 0x0 0t0 TCP *:1080 (LISTEN)
demo 42 demo 10u IPv4 0x0 0t0 TCP 127.0.0.1:900 (LISTEN)
demo 42 demo 11u IPv6 0x0 0t0 UDP [::1]:800
demo 42 demo 12u IPv6 0x0 0t0 TCP [::1]:invalid (LISTEN)
END`)
	listeners, err := ListenersContext(context.Background(), 42)
	require.NoError(t, err)
	require.Equal(t, Listeners{{"127.0.0.1", "IPv4", 900}, {"*", "IPv4", 1080}, {"*", "IPv6", 1080}, {"::1", "IPv6", 1080}}, listeners)
	require.Equal(t, []int{900, 1080}, listeners.Ports())
}

func TestLiveProxyCandidates(t *testing.T) {
	for _, tc := range []struct {
		name, sample, configured string
		want                     []string
		skipped                  bool
	}{
		{"IPv6", "TCP [::1]:1080 (LISTEN)", "", []string{"socks5h://[::1]:1080", "http://[::1]:1080"}, false},
		{"dual stack", "IPv6 TCP *:1080 (LISTEN)\nIPv4 TCP *:1080 (LISTEN)\nTCP [::1]:1080 (LISTEN)", "http://user:pass@[::1]:1080", []string{"socks5h://127.0.0.1:1080", "http://127.0.0.1:1080", "http://user:pass@[::1]:1080", "socks5h://user:pass@[::1]:1080"}, false},
		{"explicit wildcards", "TCP [::]:80 (LISTEN)\nTCP 0.0.0.0:80 (LISTEN)", "", []string{"socks5h://127.0.0.1:80", "http://127.0.0.1:80", "socks5h://[::1]:80", "http://[::1]:80"}, false},
		{"other loopback", "TCP 127.0.0.2:8080 (LISTEN)", "http://user:pass@127.0.0.1:8080", []string{"socks5h://127.0.0.2:8080", "http://127.0.0.2:8080"}, false},
		{"non-loopback", "TCP 192.0.2.1:8080 (LISTEN)", "http://user:pass@192.0.2.1:8080", nil, true},
		{"unknown family", "TCP *:8080 (LISTEN)", "", nil, true},
		{"none", "", "", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, note := LiveProxyCandidates(parseListeners(tc.sample), tc.configured)
			require.Equal(t, tc.want, got)
			require.Equal(t, tc.skipped, note != "")
		})
	}
}

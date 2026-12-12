package probe

import (
	"context"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProxyCandidates_CurrentPortsOverrideUnrelatedConfig(t *testing.T) {
	ports := []int{11802, 8080, 11802}
	assert.Equal(t, []string{
		"socks5h://127.0.0.1:8080", "http://127.0.0.1:8080",
		"socks5h://127.0.0.1:11802", "http://127.0.0.1:11802",
	}, ProxyCandidates(ports, "socks5://127.0.0.1:1080"))
	assert.Equal(t, []int{11802, 8080, 11802}, ports, "do not sort caller's ports in place")
}

func TestProxyCandidates_MatchingLocalConfigKeepsAuthentication(t *testing.T) {
	assert.Equal(t, []string{
		"http://user:secret@localhost:11802", "socks5h://user:secret@localhost:11802",
	}, ProxyCandidates([]int{11802}, "http://user:secret@localhost:11802"))
	assert.Equal(t, []string{
		"socks5h://user:secret@[::1]:11802", "http://user:secret@[::1]:11802",
	}, ProxyCandidates([]int{11802}, "socks5h://user:secret@[::1]:11802"))
}

func TestProxyCandidates_RemoteConfigDoesNotReplaceCurrentPort(t *testing.T) {
	assert.Equal(t, []string{"socks5h://127.0.0.1:11802", "http://127.0.0.1:11802"},
		ProxyCandidates([]int{11802}, "http://user:secret@remote.invalid:11802"))
}

func TestProxyCandidates_FallbackOnlyWithoutKnownPorts(t *testing.T) {
	assert.Equal(t, []string{"socks5://127.0.0.1:1080"}, ProxyCandidates(nil, "socks5://127.0.0.1:1080"))
	assert.Empty(t, ProxyCandidates(nil, ""))
	assert.Empty(t, ProxyCandidates([]int{0, -1, 65536}, ""))
}

func TestMaskProxy(t *testing.T) {
	assert.Equal(t, "http://redacted@127.0.0.1:11802", MaskProxy("http://user:secret@127.0.0.1:11802"))
	assert.Equal(t, "socks5h://127.0.0.1:11802", MaskProxy("socks5h://127.0.0.1:11802"))
	assert.NotContains(t, MaskProxy("http://user:secret@[invalid"), "secret")
}

const fakeCurlParse = `
[ "$1" = '-q' ] || exit 90
proxy=''
target=''
no_proxy_override='missing'
while [ "$#" -gt 0 ]; do
  case "$1" in
    -x) shift; proxy="$1" ;;
    --noproxy) shift; no_proxy_override="$1" ;;
  esac
  target="$1"
  shift
done
[ "$no_proxy_override" = '' ] || exit 91
`

func TestProxy_HTTPFallbackUsesSelectedPortAndSeparateTargets(t *testing.T) {
	fakeCurl(t, fakeCurlParse+`
case "$proxy" in
  socks5h://127.0.0.1:11802) exit 7 ;;
  http://127.0.0.1:11802) ;;
  *) exit 92 ;;
esac
case "$target" in
  https://api.ip.sb/ip) printf '203.0.113.8\n\n200' ;;
  https://www.google.com) printf '204' ;;
  *) exit 93 ;;
esac
`)
	result := TestProxy(context.Background(), ProxyCandidates([]int{11802}, "http://127.0.0.1:8080"), time.Second)
	require.Empty(t, result.Err)
	assert.Equal(t, "http://127.0.0.1:11802", result.Proxy)
	assert.Equal(t, "203.0.113.8", result.IP)
	assert.Equal(t, 200, result.IPCheck.HTTPCode)
	assert.Equal(t, 204, result.Google.HTTPCode)
}

func TestProxy_IPAndGoogleFailuresRemainIndependent(t *testing.T) {
	for _, tc := range []struct {
		name, ipResponse, googleResponse string
		wantIP                           string
		ipFails, googleFails, bothFail   bool
	}{
		{"html is not an IP", "<html>denied</html>\\n200", "200", "", true, false, false},
		{"IPv6 with Google failure", "2001:db8::7\\n200", "503", "2001:db8::7", false, true, false},
		{"IP HTTP failure", "203.0.113.8\\n403", "302", "", true, false, false},
		{"both fail", "error\\n502", "500", "", true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeCurl(t, fakeCurlParse+"\ncase \"$target\" in\n  https://api.ip.sb/ip) printf '"+tc.ipResponse+"' ;;\n  https://www.google.com) printf '"+tc.googleResponse+"' ;;\nesac\n")
			result := TestProxy(context.Background(), []string{"socks5h://127.0.0.1:11802"}, time.Second)
			assert.Equal(t, tc.wantIP, result.IP)
			assert.Equal(t, tc.ipFails, result.IPCheck.Err != "")
			assert.Equal(t, tc.googleFails, result.Google.Err != "")
			assert.Equal(t, tc.bothFail, result.Err != "")
		})
	}
}

func TestProxy_SelectsBestCandidateWithStableTie(t *testing.T) {
	fakeCurl(t, fakeCurlParse+`
case "$target" in
  https://api.ip.sb/ip)
    case "$proxy" in
      *:1001) printf 'unavailable\n503' ;;
      *) printf '203.0.113.8\n200' ;;
    esac ;;
  https://www.google.com) printf '200' ;;
esac
`)
	result := TestProxy(context.Background(), []string{
		"http://127.0.0.1:1001", "http://127.0.0.1:1002", "http://127.0.0.1:1003",
	}, time.Second)
	assert.Equal(t, "http://127.0.0.1:1002", result.Proxy)
	assert.Equal(t, "203.0.113.8", result.IP)
}

func TestProxy_EmptyCandidatesNeverConnectDirectly(t *testing.T) {
	result := TestProxy(context.Background(), nil, time.Second)
	assert.NotEmpty(t, result.Err)
	assert.Nil(t, result.IPCheck)
	result = TestProxy(context.Background(), []string{""}, time.Second)
	assert.NotEmpty(t, result.Err)
	assert.Nil(t, result.Google)
}

func TestProxy_ContextBoundsAllCandidates(t *testing.T) {
	fakeCurl(t, "exec sleep 10\n")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	start := time.Now()
	result := TestProxy(ctx, ProxyCandidates([]int{1001, 1002, 1003}, ""), time.Second)
	assert.NotEmpty(t, result.Err)
	assert.Contains(t, result.IPCheck.Err, "deadline exceeded")
	assert.Contains(t, result.Google.Err, "deadline exceeded")
	assert.Less(t, time.Since(start), time.Second)
}

func TestProxy_FastPreferredSuccessCancelsSlowFallback(t *testing.T) {
	fakeCurl(t, fakeCurlParse+`
case "$proxy" in
  socks5h://127.0.0.1:11802)
    case "$target" in
      https://api.ip.sb/ip) printf '203.0.113.8\n200' ;;
      https://www.google.com) printf '204' ;;
    esac
    ;;
  *) exec sleep 10 ;;
esac
`)
	start := time.Now()
	result := TestProxy(context.Background(), ProxyCandidates([]int{11802}, ""), 5*time.Second)

	assert.Equal(t, "socks5h://127.0.0.1:11802", result.Proxy)
	assert.Equal(t, "203.0.113.8", result.IP)
	assert.Less(t, time.Since(start), time.Second, "a successful preferred protocol should cancel the slow fallback")
}

func TestProxy_CancellationStopsDispatch(t *testing.T) {
	for _, mode := range []string{"cancel", "preferred", "reordered"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			candidates := make([]string, 1000)
			for i := range candidates {
				candidates[i] = strconv.Itoa(i)
			}
			started := make(chan string, 1000)
			release := make(chan struct{})
			result := make(chan *ProxyTestResult, 1)
			go func() {
				result <- testCandidates(ctx, candidates, 10*time.Second, func(ctx context.Context, key string, timeout time.Duration) *ProxyTestResult {
					assert.Equal(t, 5*time.Second, timeout)
					started <- key
					if key == "0" && mode != "cancel" || mode == "reordered" && key == "1" {
						<-release
						return &ProxyTestResult{Proxy: key, IP: "203.0.113.1", Google: &CurlResult{HTTPCode: 204}}
					}
					<-ctx.Done()
					return &ProxyTestResult{Proxy: key, Err: ctx.Err().Error()}
				})
			}()
			require.ElementsMatch(t, []string{"0", "1", "2"}, []string{<-started, <-started, <-started})
			if mode == "cancel" {
				cancel()
			}
			close(release)
			select {
			case best := <-result:
				require.Equal(t, "0", best.Proxy)
				require.Equal(t, mode == "cancel", best.Err != "")
			case <-time.After(2 * time.Second):
				t.Fatal("in-flight tasks did not finish")
			}
			require.Empty(t, started)
		})
	}
}

func TestProxy_PartialScoresUseOriginalOrder(t *testing.T) {
	candidates := make([]string, 1000)
	for i := range candidates {
		candidates[i] = strconv.Itoa(i)
	}
	var active, completed atomic.Int32
	result := testCandidates(context.Background(), candidates, time.Second, func(ctx context.Context, key string, _ time.Duration) *ProxyTestResult {
		assert.LessOrEqual(t, active.Add(1), int32(3))
		defer active.Add(-1)
		completed.Add(1)
		if key == "0" {
			return &ProxyTestResult{Proxy: key, Err: "down"}
		}
		return &ProxyTestResult{Proxy: key, IP: "203.0.113.1"}
	})
	require.Equal(t, "1", result.Proxy)
	require.Equal(t, int32(1000), completed.Load())
	require.Zero(t, active.Load())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result = testCandidates(ctx, candidates, time.Second, func(context.Context, string, time.Duration) *ProxyTestResult {
		t.Error("dispatched after cancellation")
		return nil
	})
	require.Contains(t, result.Err, "canceled")
}

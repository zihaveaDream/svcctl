package probe

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const ProxyIPURL = "https://api.ip.sb/ip"

type ProxyTestResult struct {
	Proxy   string
	IP      string
	IPCheck *CurlResult
	Google  *CurlResult
	Err     string
}

// ProxyCandidates uses the selected service's ports. A configured URL can supply
// authentication/protocol only when it names a loopback address and the same port.
// Without known ports, the configured URL remains available as a fallback.
func ProxyCandidates(ports []int, configuredProxy string) []string {
	ports = slices.Clone(ports)
	slices.Sort(ports)
	ports = slices.Compact(ports)
	ports = slices.DeleteFunc(ports, func(port int) bool { return port < 1 || port > 65535 })
	if len(ports) == 0 {
		if configuredProxy != "" {
			return []string{configuredProxy}
		}
		return nil
	}
	builder := newCandidates(configuredProxy)
	for _, port := range ports {
		builder.add("", port)
	}
	return builder.urls
}

// LiveProxyCandidates never substitutes a remote address or a different
// address family for an observed listener. The caller decides when to use
// the configuration-only fallback (no live listeners).
func LiveProxyCandidates(listeners Listeners, configuredProxy string) ([]string, string) {
	builder := newCandidates(configuredProxy)
	var unknown, remote bool
	for _, l := range listeners {
		host := l.Address
		if host == "*" || host == "0.0.0.0" || host == "::" {
			switch l.Family {
			case "IPv4":
				host = "127.0.0.1"
			case "IPv6":
				host = "::1"
			default:
				unknown = true
				continue
			}
		}
		addr, err := netip.ParseAddr(host)
		if err != nil {
			unknown = true
			continue
		}
		if !addr.IsLoopback() {
			remote = true
			continue
		}
		builder.add(host, l.Port)
	}
	var reasons []string
	if unknown {
		reasons = append(reasons, "unknown listener address or family skipped")
	}
	if remote {
		reasons = append(reasons, "non-loopback listeners skipped")
	}
	return builder.urls, strings.Join(reasons, "; ")
}

type candidateBuilder struct {
	configured *url.URL
	seen       map[string]bool
	urls       []string
}

func newCandidates(proxy string) *candidateBuilder {
	b := &candidateBuilder{seen: make(map[string]bool)}
	if u, err := url.Parse(proxy); err == nil && localHost(u.Hostname()) {
		b.configured = u
	}
	return b
}

// A configured port without live address data keeps its original local
// override behavior. On a live socket, the configured IP must match as well.
func (b *candidateBuilder) add(host string, port int) {
	portText := strconv.Itoa(port)
	endpoint := &url.URL{Host: net.JoinHostPort("127.0.0.1", portText)}
	if host != "" {
		endpoint.Host = net.JoinHostPort(host, portText)
	}
	if u := b.configured; u != nil && u.Port() == portText {
		ip, err := netip.ParseAddr(u.Hostname())
		if host == "" || err == nil && ip.String() == host {
			endpoint.Host, endpoint.User = u.Host, u.User
			scheme := u.Scheme
			if scheme == "" {
				scheme = "http"
			}
			b.append(endpoint, scheme)
		}
	}
	b.append(endpoint, "socks5h")
	b.append(endpoint, "http")
}

func (b *candidateBuilder) append(endpoint *url.URL, scheme string) {
	endpoint.Scheme = scheme
	candidate := endpoint.String()
	if !b.seen[candidate] {
		b.seen[candidate] = true
		b.urls = append(b.urls, candidate)
	}
}

func localHost(host string) bool {
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

// MaskProxy hides credentials before a proxy URL is shown in the interface.
func MaskProxy(proxy string) string {
	parsed, err := url.Parse(proxy)
	if err != nil {
		return "invalid proxy URL"
	}
	if parsed.User != nil {
		parsed.User = url.User("redacted")
	}
	return parsed.String()
}

// TestProxy checks at most three candidates concurrently. Each candidate checks
// IP and Google independently, with timeout applied to each request. Once the
// first viable candidate in priority order passes both checks, slower fallback
// attempts are cancelled. The caller's context bounds the complete operation,
// including any queued candidates.
func TestProxy(ctx context.Context, candidates []string, timeout time.Duration) *ProxyTestResult {
	return testCandidates(ctx, candidates, timeout, testProxyCandidate)
}

func testCandidates(ctx context.Context, candidates []string, timeout time.Duration,
	check func(context.Context, string, time.Duration) *ProxyTestResult) *ProxyTestResult {
	if len(candidates) == 0 {
		return &ProxyTestResult{Err: "no proxy listening port found for this service"}
	}
	if timeout <= 0 || timeout > 5*time.Second {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	const limit = 3
	type completion struct {
		index  int
		result *ProxyTestResult
	}
	done := make(chan completion, limit)
	results := make([]*ProxyTestResult, len(candidates))
	next, active, prefix := 0, 0, 0
	best, bestScore := -1, -1
	for {
		// Once a perfect result has arrived, wait only for earlier candidates.
		// No later result can win a tie.
		for active < limit && next < len(candidates) && bestScore < 2 && ctx.Err() == nil {
			i := next
			next++
			active++
			go func() {
				done <- completion{i, check(ctx, candidates[i], timeout)}
			}()
		}
		if active == 0 {
			break
		}
		completed := <-done
		active--
		i, r := completed.index, completed.result
		results[i] = r
		if score := proxyScore(r); score > bestScore || score == bestScore && i < best {
			best, bestScore = i, score
		}
		for prefix < next && results[prefix] != nil {
			prefix++
		}
		if prefix > best && bestScore == 2 {
			cancel()
		}
	}
	if best < 0 {
		return &ProxyTestResult{Err: ctx.Err().Error()}
	}
	return results[best]
}

func testProxyCandidate(ctx context.Context, proxy string, timeout time.Duration) *ProxyTestResult {
	result := &ProxyTestResult{Proxy: proxy}
	if proxy == "" {
		result.Err = "empty proxy URL"
		return result
	}
	var checks sync.WaitGroup
	checks.Add(2)
	go func() {
		defer checks.Done()
		check, body := curlRequest(ctx, proxy, ProxyIPURL, timeout, true)
		result.IPCheck = check
		if check.Err != "" {
			return
		}
		if !successfulHTTP(check) {
			check.Err = fmt.Sprintf("HTTP status %d", check.HTTPCode)
			return
		}
		if ip := net.ParseIP(strings.TrimSpace(body)); ip != nil {
			result.IP = ip.String()
		} else {
			check.Err = "IP lookup did not return a valid IP address"
		}
	}()
	go func() {
		defer checks.Done()
		result.Google = Curl(ctx, proxy, DefaultCurlURL, timeout)
		if result.Google.Err == "" && !successfulHTTP(result.Google) {
			result.Google.Err = fmt.Sprintf("HTTP status %d", result.Google.HTTPCode)
		}
	}()
	checks.Wait()
	if proxyScore(result) == 0 {
		result.Err = "proxy could not reach either IP lookup or Google"
	}
	return result
}

func successfulHTTP(result *CurlResult) bool {
	return result != nil && result.Err == "" && result.HTTPCode >= 200 && result.HTTPCode < 400
}

func proxyScore(result *ProxyTestResult) int {
	score := 0
	if result.IP != "" {
		score++
	}
	if successfulHTTP(result.Google) {
		score++
	}
	return score
}

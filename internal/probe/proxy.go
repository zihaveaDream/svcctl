package probe

import (
	"context"
	"fmt"
	"net"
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
	configured, err := url.Parse(configuredProxy)
	var candidates []string
	for _, port := range ports {
		address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
		var credentials *url.Userinfo
		if err == nil && configured != nil && localHost(configured.Hostname()) && configured.Port() == strconv.Itoa(port) {
			address = configured.Host
			credentials = configured.User
			candidate := &url.URL{Scheme: configured.Scheme, Host: address, User: credentials}
			if candidate.Scheme == "" {
				candidate.Scheme = "http"
			}
			candidates = append(candidates, candidate.String())
		}
		for _, scheme := range []string{"socks5h", "http"} {
			candidate := (&url.URL{Scheme: scheme, Host: address, User: credentials}).String()
			if !slices.Contains(candidates, candidate) {
				candidates = append(candidates, candidate)
			}
		}
	}
	return candidates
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
	if len(candidates) == 0 {
		return &ProxyTestResult{Err: "no proxy listening port found for this service"}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make([]*ProxyTestResult, len(candidates))
	completed := make([]bool, len(candidates))
	jobs := make(chan int, len(candidates))
	done := make(chan int, len(candidates))
	for index := range candidates {
		jobs <- index
	}
	close(jobs)
	var workers sync.WaitGroup
	for range min(3, len(candidates)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				results[index] = testProxyCandidate(ctx, candidates[index], timeout)
				done <- index
			}
		}()
	}
	for range candidates {
		index := <-done
		completed[index] = true
		for priority := range candidates {
			if !completed[priority] {
				break
			}
			if proxyScore(results[priority]) == 2 {
				cancel()
				break
			}
		}
	}
	workers.Wait()
	best := results[0]
	for _, result := range results[1:] {
		if proxyScore(result) > proxyScore(best) {
			best = result
		}
	}
	return best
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

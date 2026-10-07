package probe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCurlArgs(t *testing.T) {
	args := curlArgs("socks5://127.0.0.1:1080", "https://www.google.com", 5*time.Second)
	assert.Equal(t, []string{
		"-q", "-sS", "-o", "/dev/null", "-w", "%{http_code}",
		"--max-time", "5",
		"--noproxy", "", "-x", "socks5://127.0.0.1:1080",
		"https://www.google.com",
	}, args)
}

func TestCurlRequestArgs_IPBody(t *testing.T) {
	assert.Equal(t, []string{
		"-q", "-sS", "-w", "\n%{http_code}", "--max-time", "0.25",
		"--noproxy", "", "-x", "http://127.0.0.1:11802", ProxyIPURL,
	}, curlRequestArgs("http://127.0.0.1:11802", ProxyIPURL, 250*time.Millisecond, true))
}

func TestCurl_ExplicitProxyOverridesEnvironmentAndCurlrc(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("curl is not installed")
	}
	var directRequests, proxyRequests atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		directRequests.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer target.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyRequests.Add(1)
		assert.Equal(t, target.URL+"/connectivity", r.RequestURI)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer proxy.Close()
	t.Setenv("NO_PROXY", "*")
	t.Setenv("no_proxy", "*")
	t.Setenv("ALL_PROXY", target.URL)
	t.Setenv("http_proxy", target.URL)
	curlConfigDir := t.TempDir()
	t.Setenv("CURL_HOME", curlConfigDir)
	// An extra URL would contact the target even if the explicit proxy worked.
	require.NoError(t, os.WriteFile(filepath.Join(curlConfigDir, ".curlrc"), []byte("url = "+target.URL+"/from-curlrc\n"), 0600))
	result := Curl(context.Background(), proxy.URL, target.URL+"/connectivity", time.Second)
	assert.Empty(t, result.Err)
	assert.Equal(t, http.StatusNoContent, result.HTTPCode)
	assert.EqualValues(t, 1, proxyRequests.Load())
	assert.Zero(t, directRequests.Load())
}

func TestCurl_ContextCancellation(t *testing.T) {
	fakeCurl(t, "exec sleep 10\n")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	start := time.Now()
	result := Curl(ctx, "http://127.0.0.1:11802", "https://example.invalid", time.Second)
	assert.Contains(t, result.Err, "deadline exceeded")
	assert.Less(t, time.Since(start), time.Second)
}

func TestCurl_ErrorWithoutStderr(t *testing.T) {
	fakeCurl(t, "exit 7\n")
	result := Curl(context.Background(), "http://127.0.0.1:11802", "https://example.invalid", time.Second)
	assert.NotEmpty(t, result.Err)
}

func TestCurl_ErrorRedactsPassword(t *testing.T) {
	fakeCurl(t, "printf '%s' 'proxy http://user:secret@127.0.0.1:11802 rejected password secret' >&2\nexit 7\n")
	result := Curl(context.Background(), "http://user:secret@127.0.0.1:11802", "https://example.invalid", time.Second)
	assert.NotContains(t, result.Err, "secret")
	assert.Contains(t, result.Err, "****")
}

func TestRedactProxyError_EncodedCredentials(t *testing.T) {
	message := redactProxyError("authentication failed for user:sec%40ret, password sec%40ret / sec@ret", "http://user:sec%40ret@127.0.0.1:11802")
	assert.NotContains(t, message, "sec%40ret")
	assert.NotContains(t, message, "sec@ret")
}

func TestCurlRequest_RejectsOversizedBody(t *testing.T) {
	fakeCurl(t, "printf '%s\\n200' '"+strings.Repeat("a", 9*1024)+"'\n")
	result, body := curlRequest(context.Background(), "http://127.0.0.1:11802", ProxyIPURL, time.Second, true)
	assert.Contains(t, result.Err, "exceeds")
	assert.Empty(t, body)
}

func fakeCurl(t *testing.T, script string) {
	t.Helper()
	binDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "curl"), []byte("#!/bin/sh\n"+script), 0700))
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestCurlArgs_NoProxy(t *testing.T) {
	args := curlArgs("", "https://www.google.com", 3*time.Second)
	assert.NotContains(t, args, "-x", "no proxy flag when proxy empty")
	assert.Contains(t, args, "https://www.google.com")
}

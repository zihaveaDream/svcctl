package probe

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type CurlResult struct {
	HTTPCode int
	Duration time.Duration
	Err      string // empty if OK
}

const DefaultCurlURL = "https://www.google.com"

func curlArgs(proxy, url string, timeout time.Duration) []string {
	return curlRequestArgs(proxy, url, timeout, false)
}

func curlRequestArgs(proxy, url string, timeout time.Duration, body bool) []string {
	args := []string{"-q", "-sS"}
	if body {
		args = append(args, "-w", "\n%{http_code}")
	} else {
		args = append(args, "-o", "/dev/null", "-w", "%{http_code}")
	}
	args = append(args, "--max-time", strconv.FormatFloat(timeout.Seconds(), 'f', -1, 64))
	if proxy != "" {
		// Explicitly override NO_PROXY/no_proxy, which otherwise bypass -x.
		args = append(args, "--noproxy", "", "-x", proxy)
	}
	args = append(args, url)
	return args
}

// Curl runs `curl` and returns the HTTP status code (or error message).
func Curl(ctx context.Context, proxy, url string, timeout time.Duration) *CurlResult {
	res, _ := curlRequest(ctx, proxy, url, timeout, false)
	return res
}

// curlRequest captures a small body only for IP lookup. The status is written on
// its own final line so an error page can never be confused with the status.
func curlRequest(ctx context.Context, proxy, targetURL string, timeout time.Duration, body bool) (*CurlResult, string) {
	if targetURL == "" {
		targetURL = DefaultCurlURL
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	args := curlRequestArgs(proxy, targetURL, timeout, body)
	cmd := exec.CommandContext(ctx, "curl", args...)
	cmd.WaitDelay = 250 * time.Millisecond
	stdout, stderr := &limitedBuffer{}, &limitedBuffer{}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	res := &CurlResult{Duration: time.Since(start)}
	if err != nil {
		res.Err = strings.TrimSpace(stderr.String())
		if ctx.Err() != nil {
			res.Err = ctx.Err().Error()
		} else if res.Err == "" {
			res.Err = err.Error()
		}
		res.Err = redactProxyError(res.Err, proxy)
		return res, ""
	}
	if stdout.truncated {
		res.Err = "response exceeds 8 KiB"
		return res, ""
	}
	out, responseBody := stdout.String(), ""
	if body {
		index := strings.LastIndexByte(out, '\n')
		if index < 0 {
			res.Err = "missing HTTP status in curl output"
			return res, ""
		}
		responseBody, out = out[:index], out[index+1:]
	}
	code, perr := strconv.Atoi(strings.TrimSpace(out))
	if perr != nil {
		res.Err = fmt.Sprintf("non-numeric http_code: %q", out)
		return res, ""
	}
	res.HTTPCode = code
	return res, responseBody
}

type limitedBuffer struct {
	buffer    bytes.Buffer
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if remaining := 8*1024 - b.buffer.Len(); len(p) > remaining {
		p = p[:remaining]
		b.truncated = true
	}
	_, _ = b.buffer.Write(p)
	return n, nil
}

func (b *limitedBuffer) String() string {
	return b.buffer.String()
}

func redactProxyError(message, proxy string) string {
	if proxy == "" {
		return message
	}
	message = strings.ReplaceAll(message, proxy, MaskProxy(proxy))
	if parsed, err := url.Parse(proxy); err == nil && parsed.User != nil {
		message = strings.ReplaceAll(message, parsed.User.String(), "redacted")
		if _, escapedPassword, ok := strings.Cut(parsed.User.String(), ":"); ok && escapedPassword != "" {
			message = strings.ReplaceAll(message, escapedPassword, "****")
		}
		if password, ok := parsed.User.Password(); ok && password != "" {
			message = strings.ReplaceAll(message, password, "****")
		}
	}
	return message
}

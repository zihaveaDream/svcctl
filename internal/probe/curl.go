package probe

import (
	"context"
	"fmt"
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
	args := []string{
		"-sS", "-o", "/dev/null", "-w", "%{http_code}",
		"--max-time", strconv.FormatInt(int64(timeout.Seconds()), 10),
	}
	if proxy != "" {
		args = append(args, "-x", proxy)
	}
	args = append(args, url)
	return args
}

// Curl runs `curl` and returns the HTTP status code (or error message).
func Curl(ctx context.Context, proxy, url string, timeout time.Duration) *CurlResult {
	if url == "" {
		url = DefaultCurlURL
	}
	start := time.Now()
	cmd := exec.CommandContext(ctx, "curl", curlArgs(proxy, url, timeout)...)
	out, err := cmd.Output()
	dur := time.Since(start)
	res := &CurlResult{Duration: dur}
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			res.Err = strings.TrimSpace(string(ee.Stderr))
		} else {
			res.Err = err.Error()
		}
		return res
	}
	code, perr := strconv.Atoi(strings.TrimSpace(string(out)))
	if perr != nil {
		res.Err = fmt.Sprintf("non-numeric http_code: %q", string(out))
		return res
	}
	res.HTTPCode = code
	return res
}

package probe

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestCurlArgs(t *testing.T) {
	args := curlArgs("socks5://127.0.0.1:1080", "https://www.google.com", 5*time.Second)
	assert.Equal(t, []string{
		"-sS", "-o", "/dev/null", "-w", "%{http_code}",
		"--max-time", "5",
		"-x", "socks5://127.0.0.1:1080",
		"https://www.google.com",
	}, args)
}

func TestCurlArgs_NoProxy(t *testing.T) {
	args := curlArgs("", "https://www.google.com", 3*time.Second)
	assert.NotContains(t, args, "-x", "no proxy flag when proxy empty")
	assert.Contains(t, args, "https://www.google.com")
}

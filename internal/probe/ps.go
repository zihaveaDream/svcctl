package probe

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type ProcMetrics struct {
	CPUPercent float64
	RSSBytes   int64
	Etime      string // raw ps etime, e.g. "01:23:45" or "2-03:04:05"
}

// Metrics returns CPU/RSS/etime for pid. Empty values + nil error if pid 0.
func Metrics(pid int) (*ProcMetrics, error) {
	return MetricsContext(context.Background(), pid)
}

// MetricsContext limits each ps query, including when a caller has no deadline.
func MetricsContext(ctx context.Context, pid int) (*ProcMetrics, error) {
	if pid <= 0 {
		return &ProcMetrics{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps", "-p", strconv.Itoa(pid), "-o", "%cpu=,rss=,etime=")
	cmd.WaitDelay = 250 * time.Millisecond
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("ps: %w", ctx.Err())
	}
	if err != nil {
		return nil, fmt.Errorf("ps: %w", err)
	}
	cpu, rss, etime, err := parsePsLine(string(out))
	if err != nil {
		return nil, err
	}
	return &ProcMetrics{CPUPercent: cpu, RSSBytes: rss, Etime: etime}, nil
}

func parsePsLine(s string) (cpu float64, rss int64, etime string, err error) {
	fields := strings.Fields(s)
	if len(fields) < 3 {
		err = fmt.Errorf("ps line: not enough fields: %q", s)
		return
	}
	cpu, err = strconv.ParseFloat(fields[0], 64)
	if err != nil {
		err = fmt.Errorf("ps cpu: %w", err)
		return
	}
	rssKB, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		err = fmt.Errorf("ps rss: %w", err)
		return
	}
	rss = rssKB * 1024
	etime = fields[2]
	return
}

package probe

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

type ProcMetrics struct {
	CPUPercent float64
	RSSBytes   int64
	Etime      string // raw ps etime, e.g. "01:23:45" or "2-03:04:05"
}

// Metrics returns CPU/RSS/etime for pid. Empty values + nil error if pid 0.
func Metrics(pid int) (*ProcMetrics, error) {
	if pid <= 0 {
		return &ProcMetrics{}, nil
	}
	cmd := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "%cpu=,rss=,etime=")
	out, err := cmd.Output()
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

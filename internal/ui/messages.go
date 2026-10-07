package ui

import (
	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
	"svcctl/internal/power"
	"svcctl/internal/probe"
)

// Tea messages dispatched by Update.

type tickMsg struct{}

type statusBatchMsg struct {
	runID    uint64
	statuses map[string]*launchd.Status
}

type serviceStatusMsg struct {
	label  string
	status *launchd.Status
}

type configReloadedMsg struct {
	cfg      *config.Config
	services []*discover.Service
	err      error
}

type portsMsg struct {
	runID   uint64
	label   string
	display string
	pid     int
	ports   []int
	err     error
}

type metricsMsg struct {
	label   string
	metrics *probe.ProcMetrics
}

type proxyTestMsg struct {
	runID     uint64
	key       string
	label     string
	ports     []int
	livePorts bool
	note      string
	result    *probe.ProxyTestResult
}

type serviceOperationMsg struct {
	runID  uint64
	key    string
	label  string
	target launchd.Target
	result toastMsg
}

type toastMsg struct {
	text string
	err  bool
}

type clearToastMsg struct{}

type logLineMsg struct {
	label string
	line  string
}

type logStreamClosedMsg struct {
	label string
}

type metricsAndPreviewMsg struct {
	label   string
	metrics *probe.ProcMetrics
	preview []string
}

type powerSnapshotMsg struct {
	snapshot *power.Snapshot
	err      error
}

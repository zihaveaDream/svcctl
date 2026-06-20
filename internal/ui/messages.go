package ui

import (
	"svcctl/internal/launchd"
	"svcctl/internal/power"
	"svcctl/internal/probe"
)

// Tea messages dispatched by Update.

type tickMsg struct{}

type statusBatchMsg struct {
	statuses map[string]*launchd.Status
}

type portsMsg struct {
	label string
	ports []int
}

type metricsMsg struct {
	label   string
	metrics *probe.ProcMetrics
}

type curlMsg struct {
	label  string
	result *probe.CurlResult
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

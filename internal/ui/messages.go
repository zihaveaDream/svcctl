package ui

import (
	"svcctl/internal/config"
	"svcctl/internal/discover"
	"svcctl/internal/launchd"
	"svcctl/internal/probe"
)

// Tea messages dispatched by Update.

type tickMsg struct{ id, version uint64 }

type statusBatchMsg struct {
	sample
	runID    uint64
	statuses map[string]*launchd.Status
}

type serviceStatusMsg struct {
	sample
	key    string
	status *launchd.Status
}

type configReloadedMsg struct {
	runID    uint64
	cfg      *config.Config
	services []*discover.Service
	err      error
}

type portsMsg struct {
	version uint64
	key     string
	runID   uint64
	label   string
	display string
	pid     int
	ports   []int
	err     error
}

type proxyTestMsg struct {
	lookupFailed bool
	version      uint64
	pid          int
	runID        uint64
	key          string
	label        string
	ports        []int
	livePorts    bool
	note         string
	result       *probe.ProxyTestResult
}

type serviceOperationMsg struct {
	sample
	change changeResult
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

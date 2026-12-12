package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"svcctl/internal/power"
)

func TestPowerCommandKeepsPartialResultsAndFullRawOutput(t *testing.T) {
	snapshot := &power.Snapshot{RawAssertions: "PreventSystemSleep 1", RawSettings: strings.Repeat("x\n", 30) + "last setting", ScheduleErr: errors.New("schedule missing")}
	snapshot.Items = power.AnalyzeAssertions(snapshot.RawAssertions)
	var b bytes.Buffer
	printPower(&b, snapshot)
	require.Contains(t, b.String(), "PreventSystemSleep 1")
	require.Contains(t, b.String(), "schedule missing")
	require.Contains(t, b.String(), "last setting")
}

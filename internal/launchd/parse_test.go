package launchd

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loadFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	return string(data)
}

func TestParsePrint_Running(t *testing.T) {
	st := parsePrint("com.r3d.hysteria", loadFixture(t, "print-running.txt"))
	assert.Equal(t, StateRunning, st.State)
	assert.Equal(t, 12345, st.PID)
	assert.Equal(t, 0, st.LastExitCode)
}

func TestParsePrint_Stopped(t *testing.T) {
	st := parsePrint("com.r3d.hysteria", loadFixture(t, "print-stopped.txt"))
	assert.Equal(t, StateStopped, st.State)
	assert.Equal(t, 0, st.PID)
}

func TestParsePrint_Crashed(t *testing.T) {
	st := parsePrint("com.r3d.hysteria", loadFixture(t, "print-crashed.txt"))
	assert.Equal(t, StateCrashed, st.State)
	assert.Equal(t, 137, st.LastExitCode)
}

func enabledFromOutput(t *testing.T, label, out string) bool {
	t.Helper()
	c := &realController{run: func(context.Context, time.Duration, string, ...string) ([]byte, error) { return []byte(out), nil }}
	enabled, err := c.IsEnabled(UserTarget(label))
	require.NoError(t, err)
	return enabled
}

func TestParseEnabled(t *testing.T) {
	out := `disabled services = {
	"com.r3d.enabled" => false
	"com.r3d.disabled" => true
	"com.r3d.enabled-word" => enabled
	"com.r3d.disabled-word" => disabled
}`

	assert.True(t, enabledFromOutput(t, "com.r3d.enabled", out))
	assert.False(t, enabledFromOutput(t, "com.r3d.disabled", out))
	assert.True(t, enabledFromOutput(t, "com.r3d.enabled-word", out))
	assert.False(t, enabledFromOutput(t, "com.r3d.disabled-word", out))
	assert.True(t, enabledFromOutput(t, "com.r3d.absent", out), "absent labels are enabled by launchd default")
}

func TestEnabledLabelMatchesWholeKey(t *testing.T) {
	require.True(t, enabledFromOutput(t, "foo", "bar.foo => disabled\nfoo => enabled\n"))
}

func TestPrintDistinguishesWaitingAndExit(t *testing.T) {
	st := parsePrint("demo", "state = waiting\n")
	require.True(t, st.Loaded)
	require.Equal(t, StateStopped, st.State)
	require.False(t, st.ExitKnown)
	st = parsePrint("demo", loadFixture(t, "print-stopped.txt"))
	require.True(t, st.Loaded)
	require.True(t, st.ExitKnown)
	require.False(t, st.EnabledKnown)
}

func TestDisabledTableCompleteOrUnknown(t *testing.T) {
	for _, input := range []string{"", "unrecognized", "disabled services = {\nfoo => true", "disabled services = {\nbroken\n}", "\"x => false", "x => enabled\nx => disabled", "x => bogus", "foo => true\n}"} {
		_, err := parseDisabled(input)
		require.Error(t, err, input)
	}
	for _, input := range []string{"disabled services = {\n}", "disabled services = {}", "disabled services = { }", "{}"} {
		table, err := parseDisabled(input)
		require.NoError(t, err, input)
		require.Empty(t, table)
	}
	table, err := parseDisabled("disabled services = {\n\t\"abc.x\" => disabled\n x => false\n 'ab' => true\n xyz => enabled\n}")
	require.NoError(t, err)
	require.Equal(t, map[string]bool{"abc.x": true, "x": false, "ab": true, "xyz": false}, table)
}

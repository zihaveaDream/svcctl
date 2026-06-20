package launchd

import (
	"os"
	"path/filepath"
	"testing"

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

func TestParseEnabled(t *testing.T) {
	out := `disabled services = {
	"com.r3d.enabled" => false
	"com.r3d.disabled" => true
	"com.r3d.enabled-word" => enabled
	"com.r3d.disabled-word" => disabled
}`

	assert.True(t, parseEnabled("com.r3d.enabled", out))
	assert.False(t, parseEnabled("com.r3d.disabled", out))
	assert.True(t, parseEnabled("com.r3d.enabled-word", out))
	assert.False(t, parseEnabled("com.r3d.disabled-word", out))
	assert.True(t, parseEnabled("com.r3d.absent", out), "absent labels are enabled by launchd default")
}

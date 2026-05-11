package discover

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParsePlist_Hysteria(t *testing.T) {
	p, err := ParsePlist(filepath.Join("testdata", "com.r3d.hysteria.plist"))
	require.NoError(t, err)
	assert.Equal(t, "com.r3d.hysteria", p.Label)
	assert.Equal(t, "/Users/r3d/App/hysteria/hysteria", p.Program)
	assert.Equal(t, []string{"client", "-c", "/Users/r3d/App/hysteria/helen.yaml"}, p.Args)
	assert.Equal(t, "/Users/r3d/App/hysteria", p.WorkDir)
	assert.Equal(t, "/Users/r3d/Library/Logs/hysteria.log", p.StdoutLog)
	assert.Equal(t, "/Users/r3d/Library/Logs/hysteria.err.log", p.StderrLog)
	assert.Equal(t, "/Users/r3d/App/hysteria/helen.yaml", p.ConfigPath, "auto-detect -c")
}

func TestParsePlist_XrayLongFlag(t *testing.T) {
	p, err := ParsePlist(filepath.Join("testdata", "com.r3d.xray.plist"))
	require.NoError(t, err)
	assert.Equal(t, "/Users/r3d/App/Xray/config.json", p.ConfigPath, "auto-detect --config")
}

func TestParsePlist_NoConfigArg(t *testing.T) {
	p, err := ParsePlist(filepath.Join("testdata", "com.r3d.no-config.plist"))
	require.NoError(t, err)
	assert.Empty(t, p.ConfigPath)
}

func TestParsePlist_Broken(t *testing.T) {
	_, err := ParsePlist(filepath.Join("testdata", "broken.plist"))
	require.Error(t, err)
}

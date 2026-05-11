package discover

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"svcctl/internal/config"
)

// fakeLAGDir creates a temp dir mimicking ~/Library/LaunchAgents with the
// given plist filenames copied from testdata.
func fakeLAGDir(t *testing.T, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range files {
		src := filepath.Join("testdata", name)
		dst := filepath.Join(dir, name)
		data, err := os.ReadFile(src)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(dst, data, 0o644))
	}
	return dir
}

func TestScan_OnlyMatchingPrefix(t *testing.T) {
	dir := fakeLAGDir(t, "com.r3d.hysteria.plist", "com.r3d.xray.plist")
	// Drop in a non-r3d plist that should be ignored.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "com.apple.foo.plist"), []byte(`<?xml version="1.0"?><plist><dict></dict></plist>`), 0o644))

	plists, err := Scan(dir, "com.r3d.")
	require.NoError(t, err)
	require.Len(t, plists, 2)

	labels := []string{plists[0].Label, plists[1].Label}
	sort.Strings(labels)
	assert.Equal(t, []string{"com.r3d.hysteria", "com.r3d.xray"}, labels)
}

func TestMerge_OverridesFromConfig(t *testing.T) {
	plists := []*Plist{
		{
			Label:      "com.r3d.hysteria",
			Program:    "/Users/r3d/App/hysteria/hysteria",
			Args:       []string{"client", "-c", "/Users/r3d/App/hysteria/helen.yaml"},
			StdoutLog:  "/Users/r3d/Library/Logs/hysteria.log",
			StderrLog:  "/Users/r3d/Library/Logs/hysteria.err.log",
			ConfigPath: "/Users/r3d/App/hysteria/helen.yaml",
			Source:     "/fake/com.r3d.hysteria.plist",
		},
	}
	cfg := &config.Config{
		Services: []config.Service{
			{
				Label:      "com.r3d.hysteria",
				Display:    "Hysteria",
				Ports:      []int{1080},
				Proxy:      "socks5://127.0.0.1:1080",
				ConfigPath: "/override/path.yaml",
			},
		},
	}

	svcs := Merge(plists, cfg)
	require.Len(t, svcs, 1)
	s := svcs[0]
	assert.Equal(t, "Hysteria", s.Display)
	assert.Equal(t, []int{1080}, s.Ports)
	assert.Equal(t, "socks5://127.0.0.1:1080", s.Proxy)
	assert.Equal(t, "/override/path.yaml", s.ConfigPath, "config override wins")
}

func TestMerge_PlistOnly_AutoDisplay(t *testing.T) {
	plists := []*Plist{{Label: "com.r3d.foo", Program: "/x"}}
	cfg := &config.Config{}

	svcs := Merge(plists, cfg)
	require.Len(t, svcs, 1)
	assert.Equal(t, "foo", svcs[0].Display, "auto display from last label segment")
}

func TestMerge_ConfigOnly_MarksMissing(t *testing.T) {
	cfg := &config.Config{
		Services: []config.Service{{Label: "com.r3d.gone", Display: "Gone"}},
	}
	svcs := Merge(nil, cfg)
	require.Len(t, svcs, 1)
	assert.True(t, svcs[0].Missing)
}

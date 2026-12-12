package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"svcctl/internal/buildinfo"
)

func TestReadmeAndHelpDescribeSearchAndOfflineMode(t *testing.T) {
	for _, file := range []string{"README.md", "README.en.md"} {
		body, err := os.ReadFile(filepath.Join("..", "..", file))
		require.NoError(t, err)
		for _, term := range []string{buildinfo.Short(), "--selftest --offline", "--init", "--power", "--help", "--version", "state:running", "state:error", "state:disabled", "domain:user", "domain:system", "Home/End", "4 MiB", "Enter"} {
			require.Contains(t, string(body), term, file)
		}
	}
	for _, body := range []string{helpTextZH, helpTextEN} {
		for _, term := range []string{"state:running", "state:error", "state:disabled", "domain:user", "domain:system"} {
			require.Contains(t, body, term)
		}
	}
}

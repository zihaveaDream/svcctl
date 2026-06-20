package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTailLines_ReadsOnlyRecentLines(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "large.log")
	f, err := os.Create(path)
	require.NoError(t, err)
	for i := 0; i < 2000; i++ {
		_, err := fmt.Fprintf(f, "line-%04d\n", i)
		require.NoError(t, err)
	}
	require.NoError(t, f.Close())

	assert.Equal(t, []string{"line-1997", "line-1998", "line-1999"}, tailLines(path, 3))
}

func TestTailLines_EmptyPathOrLimit(t *testing.T) {
	assert.Nil(t, tailLines("", 3))
	assert.Nil(t, tailLines("/no/such/file", 0))
}

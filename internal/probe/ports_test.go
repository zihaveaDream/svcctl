package probe

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseLsofPorts(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "lsof-hysteria.txt"))
	require.NoError(t, err)

	got := parseLsofPorts(string(data))
	sort.Ints(got)
	assert.Equal(t, []int{1080, 8080}, got, "only TCP LISTEN ports")
}

func TestParseLsofPorts_Empty(t *testing.T) {
	assert.Empty(t, parseLsofPorts(""))
	assert.Empty(t, parseLsofPorts("COMMAND PID USER ..."))
}

package ui

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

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

func TestTailLinesBoundaries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preview.log")
	for _, tc := range []struct {
		name, content string
		count         int
		want          []string
	}{
		{"empty", "", 1, nil},
		{"no final newline", "one\ntwo\nthree", 2, []string{"two", "three"}},
		{"final newline", "one\ntwo\nthree\n", 2, []string{"two", "three"}},
		{"empty last line", "one\ntwo\n\n", 2, []string{"two", ""}},
		{"exact block", "one\n" + strings.Repeat("a", tailChunkSize-1) + "\n", 1, []string{strings.Repeat("a", tailChunkSize-1)}},
		{"utf8 split", "one\n中" + strings.Repeat("a", tailChunkSize-1), 1, []string{"中" + strings.Repeat("a", tailChunkSize-1)}},
		{"utf8 limit", "中" + strings.Repeat("a", tailMaxBytes-1), 1, []string{strings.Repeat("a", tailMaxBytes-1)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(path, []byte(tc.content), 0600))
			got := tailLines(path, tc.count)
			for _, line := range got {
				require.True(t, utf8.ValidString(line))
			}
			require.Equal(t, tc.want, got)
		})
	}
}

func BenchmarkReviewTail(b *testing.B) {
	for _, c := range []struct {
		name string
		line []byte
	}{{"short", []byte("abc\n")}, {"long", []byte("x")}} {
		b.Run(c.name, func(b *testing.B) {
			path := filepath.Join(b.TempDir(), "preview.log")
			require.NoError(b, os.WriteFile(path, bytes.Repeat(c.line, tailMaxBytes/len(c.line)), 0600))
			f, err := os.Open(path)
			require.NoError(b, err)
			defer f.Close()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, err := readTailBytes(f, tailMaxBytes, 5)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestPreviewCacheUsesIdentitySizeTimeAndLineCount(t *testing.T) {
	dir := t.TempDir()
	stderr, stdout := filepath.Join(dir, "stderr"), filepath.Join(dir, "stdout")
	require.NoError(t, os.WriteFile(stdout, []byte("aa\nbb\n"), 0600))
	var cache previewCache
	original := cache.read(stderr, stdout, 2)
	require.Equal(t, []string{"aa", "bb"}, original)
	copyOfCache := cache
	require.Same(t, &original[0], &copyOfCache.read(stderr, stdout, 2)[0])
	require.Equal(t, []string{"bb"}, cache.read(stderr, stdout, 1))
	info, err := os.Stat(stdout)
	require.NoError(t, err)
	require.NoError(t, os.Rename(stdout, stdout+".1"))
	require.NoError(t, os.WriteFile(stdout, []byte("cc\ndd\n"), 0600))
	require.NoError(t, os.Chtimes(stdout, info.ModTime(), info.ModTime()))
	require.Equal(t, []string{"dd"}, cache.read(stderr, stdout, 1))
	require.NoError(t, os.WriteFile(stdout, []byte("ee\nff\n"), 0600))
	newTime := info.ModTime().Add(time.Second)
	require.NoError(t, os.Chtimes(stdout, newTime, newTime))
	require.Equal(t, []string{"ff"}, cache.read(stderr, stdout, 1))
	require.NoError(t, os.WriteFile(stdout, []byte("ggg\n"), 0600))
	require.NoError(t, os.Chtimes(stdout, newTime, newTime))
	require.Equal(t, []string{"ggg"}, cache.read(stderr, stdout, 1))
	require.NoError(t, os.WriteFile(stderr, []byte("priority\n"), 0600))
	require.Equal(t, []string{"priority"}, cache.read(stderr, stdout, 1))
	require.Equal(t, []string{"aa", "bb"}, original)
}

func TestPreviewRejectsFileRotatedDuringRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	require.NoError(t, os.WriteFile(path, []byte("old\n"), 0600))
	var cache previewCache
	lines, changed := cache.readFile(path, 1, func(f *os.File, size int64, n int) ([]byte, error) {
		require.NoError(t, os.Rename(path, path+".1"))
		require.NoError(t, os.WriteFile(path, []byte("new\n"), 0600))
		return readTailBytes(f, size, n)
	})
	require.True(t, changed)
	require.Empty(t, lines)
	require.Equal(t, []string{"new"}, cache.read(path, "", 1))
}

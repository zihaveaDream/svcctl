package ui

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
)

const (
	tailChunkSize = 4096
	tailMaxBytes  = 256 * 1024
)

func readTailBytes(f *os.File, size int64, lines int) ([]byte, error) {
	if size <= 0 || lines <= 0 {
		return nil, nil
	}
	pos := size
	buf := make([]byte, 0, minInt64(size, tailMaxBytes))
	for pos > 0 && len(buf) < tailMaxBytes {
		readSize := tailChunkSize
		if pos < int64(readSize) {
			readSize = int(pos)
		}
		if len(buf)+readSize > tailMaxBytes {
			readSize = tailMaxBytes - len(buf)
		}
		pos -= int64(readSize)
		chunk := make([]byte, readSize)
		n, err := f.ReadAt(chunk, pos)
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		if n == 0 {
			break
		}
		buf = append(chunk[:n], buf...)
		if bytes.Count(buf, []byte{'\n'}) > lines {
			break
		}
	}
	return buf, nil
}

func minInt64(a int64, b int) int {
	if a < int64(b) {
		return int(a)
	}
	return b
}

func tailLines(path string, n int) []string {
	if path == "" || n <= 0 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() <= 0 {
		return nil
	}
	data, err := readTailBytes(f, st.Size(), n)
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

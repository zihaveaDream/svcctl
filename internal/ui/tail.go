package ui

import (
	"bytes"
	"os"
	"strings"
	"syscall"
	"unicode/utf8"
)

const (
	tailChunkSize = 4096
	tailMaxBytes  = 256 * 1024
)

func readTailBytes(f *os.File, size int64, lines int) ([]byte, error) {
	if size <= 0 || lines <= 0 {
		return nil, nil
	}
	// Read backwards and search only new bytes. The common short-log case
	// returns a slice of the first block, even for a multi-gigabyte file.
	var chunks [tailMaxBytes / tailChunkSize][]byte
	pos := size
	count, total := 0, 0
	for pos > 0 && count < len(chunks) {
		n := min(pos, int64(tailChunkSize))
		pos -= n
		block := make([]byte, n)
		if _, err := f.ReadAt(block, pos); err != nil {
			return nil, err
		}
		end := len(block)
		if count == 0 && block[end-1] == '\n' {
			end--
		}
		for end > 0 {
			newline := bytes.LastIndexByte(block[:end], '\n')
			if newline < 0 {
				break
			}
			lines--
			if lines == 0 {
				block = block[newline+1:]
				break
			}
			end = newline
		}
		if count == len(chunks)-1 && pos > 0 && lines > 0 {
			for len(block) > 0 && !utf8.RuneStart(block[0]) {
				block = block[1:]
			}
		}
		chunks[count] = block
		total += len(block)
		count++
		if lines == 0 {
			break
		}
	}
	if count == 1 {
		return chunks[0], nil
	}
	result := make([]byte, 0, total)
	for i := count - 1; i >= 0; i-- {
		result = append(result, chunks[i]...)
	}
	return result, nil
}

// A cache is copied by value into a background command. Once published,
// neither the file identity nor the retained lines are mutated.
type previewCache struct {
	path  string
	limit int
	info  os.FileInfo
	lines []string
}

func (p *previewCache) read(stderr, stdout string, n int) []string {
	for _, path := range []string{stderr, stdout} {
		if path == "" || n <= 0 {
			continue
		}
		for attempt := 0; attempt < 2; attempt++ {
			preview, changed := p.readFile(path, n, readTailBytes)
			if changed {
				continue
			}
			if len(preview) > 0 {
				return preview
			}
			break
		}
	}
	*p = previewCache{}
	return nil
}

func sameLog(a, b os.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func (p *previewCache) readFile(path string, n int, read func(*os.File, int64, int) ([]byte, error)) ([]string, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, false
	}
	if p.path == path && p.limit == n && sameLog(p.info, info) {
		return p.lines, false
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, false
	}
	data, err := read(f, info.Size(), n)
	after, statErr := os.Stat(path)
	if statErr != nil || !os.SameFile(info, after) || after.Size() < info.Size() {
		return nil, true
	}
	if err != nil {
		return nil, false
	}
	// Only remove the terminating newline. A second newline denotes an
	// actual empty line and must count towards the requested line count.
	lines := strings.Split(string(bytes.TrimSuffix(data, []byte{'\n'})), "\n")
	for i, line := range lines {
		lines[i] = cleanProxyText(strings.TrimSuffix(line, "\r"))
	}
	*p = previewCache{path: path, info: info, limit: n, lines: lines}
	return lines, false
}

func tailLines(path string, n int) []string {
	var cache previewCache
	return cache.read(path, "", n)
}

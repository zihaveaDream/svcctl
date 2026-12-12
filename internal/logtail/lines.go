package logtail

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"unicode/utf8"
)

const (
	maxLineBytes    = 1 << 20
	TruncatedSuffix = "… [truncated]"
)

// Once the retained prefix is full, discard fragments up to the next LF.
// A large line must not end the stream or hide subsequent messages.
func readLines(ctx context.Context, src io.Reader, out chan<- string) error {
	reader := bufio.NewReaderSize(src, 32*1024)
	var line []byte
	truncated := false
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		part, err := reader.ReadSlice('\n')
		if err == nil {
			part = part[:len(part)-1]
		}
		room := maxLineBytes - len(line)
		if len(part) > room {
			truncated = true
			part = part[:room]
		}
		line = append(line, part...)
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if err == nil || len(line) > 0 {
			line = bytes.TrimSuffix(line, []byte{'\r'})
			if truncated {
				n := maxLineBytes - len(TruncatedSuffix)
				for n > 0 && !utf8.RuneStart(line[n]) {
					n--
				}
				line = append(line[:n], TruncatedSuffix...)
			}
			select {
			case out <- string(line):
			case <-ctx.Done():
				return ctx.Err()
			}
			line = line[:0]
			truncated = false
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

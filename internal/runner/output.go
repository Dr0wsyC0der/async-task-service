package runner

import (
	"bytes"
	"errors"
)

const maxOutputBytes = 1024 * 1024

var ErrOutputLimit = errors.New("output limit exceeded")

type limitedBuffer struct {
	buffer    bytes.Buffer
	remaining *int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if len(p) > *b.remaining {
		return 0, ErrOutputLimit
	}

	n, err := b.buffer.Write(p)

	*b.remaining -= n

	return n, err
}

package sqlbuilder

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxCompileBufferCapacity     = 64 << 10
	maxCompileBufferHintCapacity = 1 << 20
)

type compileBuffer struct {
	large        strings.Builder
	data         []byte
	capacityHint int
	direct       bool
}

func (buf *compileBuffer) WriteString(s string) {
	if buf.large.Len() > 0 {
		buf.large.WriteString(s)
		return
	}

	if len(s)+len(buf.data) > maxCompileBufferCapacity && !buf.direct {
		buf.large.Grow(max(len(buf.data)+len(s), buf.capacityHint))
		buf.large.Write(buf.data)
		buf.large.WriteString(s)
		buf.data = buf.data[:0]
		return
	}

	buf.reserve(len(s))
	buf.data = append(buf.data, s...)
}

func (buf *compileBuffer) reserve(size int) {
	if cap(buf.data)-len(buf.data) >= size {
		return
	}

	capacity := max(len(buf.data)+size, 2*cap(buf.data))
	if !buf.direct {
		capacity = min(maxCompileBufferCapacity, capacity)
	}

	data := make([]byte, len(buf.data), capacity)
	copy(data, buf.data)
	buf.data = data
}

func (buf *compileBuffer) WriteRune(r rune) {
	if r >= 0 && r < utf8.RuneSelf && buf.large.Len() == 0 && (len(buf.data) < maxCompileBufferCapacity || buf.direct) {
		buf.reserve(1)
		buf.data = append(buf.data, byte(r))
		return
	}

	var scratch [utf8.UTFMax]byte
	buf.WriteString(string(utf8.AppendRune(scratch[:0], r)))
}

func (buf *compileBuffer) WriteInt(value int) {
	if buf.large.Len() == 0 && cap(buf.data)-len(buf.data) >= 20 && (len(buf.data)+20 <= maxCompileBufferCapacity || buf.direct) {
		buf.data = strconv.AppendInt(buf.data, int64(value), 10)
		return
	}

	var scratch [20]byte
	buf.WriteString(string(strconv.AppendInt(scratch[:0], int64(value), 10)))
}

func (buf *compileBuffer) String() string {
	if buf.large.Len() > 0 {
		return buf.large.String()
	}

	return string(buf.data)
}

func (buf *compileBuffer) Cap() int {
	return cap(buf.data)
}

func (buf *compileBuffer) Reset() {
	buf.large.Reset()
	buf.capacityHint = 0
	if cap(buf.data) > maxCompileBufferCapacity {
		buf.data = nil
		return
	}

	buf.data = buf.data[:0]
}

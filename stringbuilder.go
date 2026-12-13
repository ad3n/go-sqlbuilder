// Copyright 2023 Huan Du. All rights reserved.
// Licensed under the MIT license that can be found in the LICENSE file.

package sqlbuilder

import (
	"bytes"
	"io"
	"slices"
	"strconv"
	"sync"
	"unicode/utf8"
	"unsafe"
)

type stringBuilder struct {
	data []byte
}

var (
	_                 io.Writer = new(stringBuilder)
	stringBuilderPool           = sync.Pool{New: func() any { return new(stringBuilder) }}
)

func newStringBuilder() *stringBuilder {
	return &stringBuilder{}
}

func acquireStringBuilder() *stringBuilder {
	return stringBuilderPool.Get().(*stringBuilder)
}

func releaseStringBuilder(sb *stringBuilder) {
	if cap(sb.data) > maxCompileBufferCapacity {
		sb.Reset()
	}

	sb.data = sb.data[:0]
	stringBuilderPool.Put(sb)
}

func (sb *stringBuilder) compile(args *Args, flavor Flavor, initial ...any) (string, []any) {
	idx := bytes.IndexByte(sb.data, '$')
	if idx < 0 {
		return args.compileWithFlavor(sb.result(), idx, flavor, initial)
	}

	return args.compileWithFlavor(sb.String(), idx, flavor, initial)
}

func (sb *stringBuilder) result() string {
	if cap(sb.data) <= maxCompileBufferCapacity {
		return string(sb.data)
	}

	result := sb.String()
	sb.Reset()
	return result
}

func (sb *stringBuilder) WriteLeadingString(s string) {
	if len(sb.data) > 0 {
		sb.data = append(sb.data, ' ')
	}

	sb.data = append(sb.data, s...)
}

func (sb *stringBuilder) WriteString(s string) {
	sb.data = append(sb.data, s...)
}

func (sb *stringBuilder) WriteStrings(ss []string, sep string) {
	if len(ss) == 0 {
		return
	}

	size, count := 0, 0
	for _, s := range ss {
		if s == "" {
			continue
		}

		size += len(s)
		count++
	}

	if count > 0 {
		sb.Grow(size + (count-1)*len(sep))
	}

	firstAdded := false
	if len(ss[0]) != 0 {
		sb.WriteString(ss[0])
		firstAdded = true
	}

	for _, s := range ss[1:] {
		if len(s) != 0 {
			if firstAdded {
				sb.WriteString(sep)
			}

			sb.WriteString(s)
			firstAdded = true
		}
	}
}

func (sb *stringBuilder) WriteStringsPrefixed(prefix string, ss []string, sep string) {
	size, count := 0, 0
	for _, s := range ss {
		if prefix == "" && s == "" {
			continue
		}

		size += len(prefix) + len(s)
		count++
	}

	if count > 0 {
		sb.Grow(size + (count-1)*len(sep))
	}

	firstAdded := false
	for _, s := range ss {
		if len(prefix) == 0 && len(s) == 0 {
			continue
		}

		if firstAdded {
			sb.WriteString(sep)
		}

		sb.WriteString(prefix)
		sb.WriteString(s)
		firstAdded = true
	}
}

func (sb *stringBuilder) WriteInt(value int) {
	sb.data = strconv.AppendInt(sb.data, int64(value), 10)
}

func (sb *stringBuilder) WriteRune(r rune) {
	sb.data = utf8.AppendRune(sb.data, r)
}

func (sb *stringBuilder) Write(data []byte) (int, error) {
	sb.data = append(sb.data, data...)
	return len(data), nil
}

func (sb *stringBuilder) Len() int {
	return len(sb.data)
}

func (sb *stringBuilder) String() string {
	return unsafe.String(unsafe.SliceData(sb.data), len(sb.data))
}

func (sb *stringBuilder) Reset() {
	sb.data = nil
}

func (sb *stringBuilder) Grow(n int) {
	sb.data = slices.Grow(sb.data, n)
}

func filterEmptyStrings(ss []string) []string {
	emptyStrings := 0

	for _, s := range ss {
		if len(s) == 0 {
			emptyStrings++
		}
	}

	if emptyStrings == 0 {
		return ss
	}

	filtered := make([]string, 0, len(ss)-emptyStrings)

	for _, s := range ss {
		if len(s) != 0 {
			filtered = append(filtered, s)
		}
	}

	return filtered
}

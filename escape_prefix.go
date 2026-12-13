package sqlbuilder

import "strings"

func stringEscapePrefixGo(s string) int {
	index := strings.IndexAny(s, "\x00\b\t\n\r\x1a'\"\\")
	if index < 0 {
		return len(s)
	}

	return index
}

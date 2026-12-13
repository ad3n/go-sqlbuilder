//go:build !purego && !race

package sqlbuilder

func stringEscapePrefix(s string) int {
	prefix := 0
	for len(s)-prefix >= 16 {
		size := min((len(s)-prefix)&^15, 64<<10)
		n := scanEscapeBlocks(s[prefix : prefix+size])
		prefix += n
		if n != size {
			return prefix
		}
	}

	return prefix + stringEscapePrefixGo(s[prefix:])
}

//go:noescape
func scanEscapeBlocks(s string) int

//go:build !amd64 || purego || race

package sqlbuilder

func stringEscapePrefix(s string) int {
	return stringEscapePrefixGo(s)
}

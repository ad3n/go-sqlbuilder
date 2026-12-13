package sqlbuilder

import (
	"strings"
	"testing"
)

func TestStringEscapePrefix(t *testing.T) {
	input := []byte(strings.Repeat("a", 69))
	for pos := range input {
		for value := range 256 {
			input[pos] = byte(value)
			s := string(input)
			want := strings.IndexAny(s, "\x00\b\t\n\r\x1a'\"\\")
			if want < 0 {
				want = len(s)
			}

			if got := stringEscapePrefix(s); got != want {
				t.Fatalf("byte %#02x at %d: got prefix %d, want %d", value, pos, got, want)
			}
		}

		input[pos] = 'a'
	}
}

func TestLongInterpolatedStringEscapes(t *testing.T) {
	for _, size := range []int{63, 64, 65, 65535, 65536, 65537} {
		prefix := strings.Repeat("a", size) + "東京\xff"
		args := []any{prefix + "\x1a\x00'\\\"\n"}
		for _, tc := range []struct {
			flavor Flavor
			query  string
			open   string
			tail   string
		}{
			{PostgreSQL, "SELECT $1", "SELECT E'", "\\x1a\\0\\'\\\\\\\"\\n'"},
			{MySQL, "SELECT ?", "SELECT '", "\\Z\\0\\'\\\\\\\"\\n'"},
			{SQLite, "SELECT ?", "SELECT '", "\x1a'||char(0)||'''\\\"\n'"},
			{CQL, "SELECT ?", "SELECT '", "\x1a\x00''\\\"\n'"},
		} {
			want := tc.open + prefix + tc.tail
			dst := make([]byte, 0, len(want))
			got, err := tc.flavor.AppendInterpolated(dst, tc.query, args)
			if err != nil || string(got) != want || &got[0] != &dst[:1][0] {
				t.Fatalf("%v: incorrect escaping or buffer reuse at size %d (err = %v)", tc.flavor, size, err)
			}
		}
	}
}

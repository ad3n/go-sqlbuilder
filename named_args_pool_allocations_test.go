//go:build !race

package sqlbuilder

import (
	"database/sql"
	"fmt"
	"testing"
)

func TestCompileSQLNamedArgsZeroAllocations(t *testing.T) {
	for _, count := range []int{1, 64, 65, 256} {
		args := &Args{}
		for i := range count {
			args.Add(sql.Named(fmt.Sprintf("n%d", i), i))
		}

		const query = "SELECT 1"
		dst := make([]any, 0, count)
		allocations := testing.AllocsPerRun(100, func() {
			gotQuery, got := args.CompileWithFlavor(query, SQLServer, dst...)
			if gotQuery != query || len(got) != count || got[count-1].(sql.NamedArg).Value != count-1 {
				panic("invalid named arguments")
			}
		})
		if allocations != 0 {
			t.Errorf("%d named arguments: got %v allocs/op, want 0", count, allocations)
		}
	}
}

//go:build !race

package sqlbuilder

import (
	"database/sql"
	"fmt"
	"strings"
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

func TestArgsAppendWithFlavorZeroAllocations(t *testing.T) {
	var args Args
	args.Add(17)
	args.Add(sql.Named("n", 23))
	for _, prefix := range []string{"SELECT ", strings.Repeat("x", maxCompileBufferCapacity+1)} {
		for _, flavor := range []Flavor{MySQL, PostgreSQL, SQLServer, Oracle} {
			format := prefix + "$0, $1"
			want, _ := args.CompileWithFlavor(format, flavor)
			dst := make([]byte, 0, len(want))
			values := make([]any, 0, 2)
			allocations := testing.AllocsPerRun(100, func() {
				got, gotValues := args.AppendWithFlavor(dst, format, flavor, values...)
				if string(got) != want || len(gotValues) != 2 || gotValues[0] != 17 || gotValues[1] != sql.Named("n", 23) {
					panic("invalid appended query")
				}
			})
			if allocations != 0 {
				t.Errorf("%v, SQL length %d: got %v allocs/op, want 0", flavor, len(want), allocations)
			}
		}
	}
}

func TestInterpolatorAppendWithConfigZeroAllocations(t *testing.T) {
	in := NewInterpolator(&InterpolateConfig{
		Placeholder:    InterpolateQuestionMark,
		DollarQuote:    true,
		DollarQuoteTag: true,
	})
	dst := make([]byte, 0, 64)
	args := []any{42}
	allocations := testing.AllocsPerRun(100, func() {
		got, err := in.AppendInterpolated(dst, "SELECT $tag$a?$tag$, ?", args, MySQL)
		if err != nil || string(got) != "SELECT $tag$a?$tag$, 42" {
			panic("invalid appended SQL")
		}
	})
	if allocations != 0 {
		t.Errorf("got %v allocs/op, want 0", allocations)
	}
}

func TestInsertAppendWithFlavorZeroAllocations(t *testing.T) {
	for _, flavor := range []Flavor{MySQL, PostgreSQL, Oracle} {
		insert := flavor.NewInsertBuilder().InsertInto("items").Cols("id", "active")
		for i := range 100 {
			insert.Values(i, true)
		}

		want, wantValues := insert.Build()
		dst := make([]byte, 0, len(want))
		values := make([]any, 0, len(wantValues))
		allocations := testing.AllocsPerRun(100, func() {
			got, gotValues := insert.AppendWithFlavor(dst, flavor, values...)
			if string(got) != want || len(gotValues) != 200 || gotValues[198] != 99 || gotValues[199] != true {
				panic("invalid appended insert")
			}
		})
		if allocations != 0 {
			t.Errorf("%v: got %v allocs/op, want 0", flavor, allocations)
		}
	}
}

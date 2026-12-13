package sqlbuilder

import (
	"database/sql"
	"reflect"
	"strings"
	"testing"
)

func TestArgsAppendWithFlavor(t *testing.T) {
	var args Args
	args.Add(17)
	args.Add(Named("filter", 23))
	args.Add(sql.Named("nested", 99))
	args.Add(Build("($0, $1)", 42, sql.Named("nested", 7)))
	args.Add(Raw(strings.Repeat("x", maxCompileBufferCapacity+1)))

	const prefix = "prefix:"
	for flavor := MySQL; flavor <= Doris; flavor++ {
		for _, format := range []string{"SELECT 1", "界 $$ $${filter} ${filter} $3 $999", "$4 $0", "$"} {
			wantSQL, wantValues := args.CompileWithFlavor(format, flavor, "initial")
			dst := make([]byte, len(prefix), len(prefix)+len(wantSQL))
			copy(dst, prefix)
			initial := make([]any, 1, len(wantValues))
			initial[0] = "initial"
			got, values := args.AppendWithFlavor(dst, format, flavor, initial...)

			if string(got) != prefix+wantSQL || !reflect.DeepEqual(values, wantValues) {
				t.Fatalf("%v: append and compile produced different results", flavor)
			}

			if &got[0] != &dst[0] || &values[0] != &initial[0] {
				t.Fatalf("%v: buffers with sufficient capacity were replaced", flavor)
			}

			args.AppendWithFlavor(nil, "$1", flavor)
			if string(got) != prefix+wantSQL || !reflect.DeepEqual(values, wantValues) {
				t.Fatalf("%v: later compilation changed earlier output", flavor)
			}
		}
	}
}

func TestPooledBuilderResultOwnership(t *testing.T) {
	for _, size := range []int{1, maxCompileBufferCapacity - 1, maxCompileBufferCapacity, maxCompileBufferCapacity + 1} {
		column := strings.Repeat("x", size)
		literal := Select(column)
		withArgs := PostgreSQL.NewSelectBuilder().Select(column).From("items").OrderBy("id").Offset(5)
		withArgs.SQL("FETCH NEXT " + withArgs.Var(10) + " ROWS ONLY")
		sqlLiteral, _ := literal.Build()
		sqlOffset, values := withArgs.Build()

		other := Select(strings.Repeat("z", size))
		other.Where(other.Equal("id", 7))
		for range 5 {
			other.Build()
		}

		if sqlLiteral != "SELECT "+column ||
			sqlOffset != "SELECT "+column+" FROM items ORDER BY id OFFSET $1 FETCH NEXT $2 ROWS ONLY" ||
			!reflect.DeepEqual(values, []any{5, 10}) {
			t.Fatalf("retained builder results changed at size %d", size)
		}
	}
}

func TestInsertAppendWithFlavor(t *testing.T) {
	insert := InsertInto("items").Cols("id", "label")
	insert.SQL("/* columns */").Values(1, "one").Values(2, "two").Returning("id")

	const prefix = "prefix:"
	for flavor := MySQL; flavor <= Doris; flavor++ {
		want, wantValues := insert.BuildWithFlavor(flavor, "initial")
		dst := make([]byte, len(prefix), len(prefix)+len(want))
		copy(dst, prefix)
		values := make([]any, 1, len(wantValues))
		values[0] = "initial"

		got, gotValues := insert.AppendWithFlavor(dst, flavor, values...)
		if string(got) != prefix+want || !reflect.DeepEqual(gotValues, wantValues) ||
			&got[0] != &dst[0] || &gotValues[0] != &values[0] {
			t.Fatalf("%v: append = %q %#v", flavor, got, gotValues)
		}
	}
}

func TestInterpolatorAppendWithConfig(t *testing.T) {
	in := NewInterpolator(&InterpolateConfig{
		Placeholder:             InterpolateQuestionMark,
		BracketIdent:            true,
		BracketIdentDoubleClose: true,
		DollarQuote:             true,
		DollarQuoteTag:          true,
	})
	const query = "SELECT [a]]b?], $tag$a?$tag$, ?"
	const want = "prefix:SELECT [a]]b?], $tag$a?$tag$, 'a\\b''c'"
	dst := make([]byte, len("prefix:"), len(want))
	copy(dst, "prefix:")
	got, err := in.AppendInterpolated(dst, query, []any{`a\b'c`}, CQL)
	if err != nil || string(got) != want || &got[0] != &dst[0] {
		t.Fatalf("append = %q, %v", got, err)
	}

	got, err = in.AppendInterpolated(dst, query+", ?", []any{42}, CQL)
	if err != ErrInterpolateMissingArgs || string(got) != "prefix:" || &got[0] != &dst[0] {
		t.Fatalf("append with missing arguments = %q, %v", got, err)
	}

	var nilInterpolator *Interpolator
	got, err = nilInterpolator.AppendInterpolated(dst, query, nil, CQL)
	if err != ErrInterpolateNotImplemented || string(got) != "prefix:" || &got[0] != &dst[0] {
		t.Fatalf("append on nil interpolator = %q, %v", got, err)
	}
}

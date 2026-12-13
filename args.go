// Copyright 2018 Huan Du. All rights reserved.
// Licensed under the MIT license that can be found in the LICENSE file.

package sqlbuilder

import (
	"database/sql"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/huandu/go-clone"
)

const (
	maxPredefinedArgs           = 64
	maxCompileNamedArgsCapacity = 256
)

type (
	Args struct {
		Flavor Flavor

		indexBase    int
		argValues    *valueStore
		namedArgs    map[string]int
		sqlNamedArgs map[string]int
		onlyNamed    bool
	}

	argsCompileContext struct {
		namedNames   map[string]struct{}
		Values       []any
		NamedArgs    []any
		namedIndexes []int
		compileBuffer

		Flavor Flavor
	}

	valueStore struct {
		Values []any
	}
)

var (
	predefinedArgs         []string
	argsCompileContextPool = sync.Pool{
		New: func() any {
			return new(argsCompileContext{compileBuffer: compileBuffer{data: make([]byte, 0, 64)}})
		},
	}
)

func init() {
	predefinedArgs = make([]string, 0, maxPredefinedArgs)

	for i := range maxPredefinedArgs {
		predefinedArgs = append(predefinedArgs, fmt.Sprintf("$%v", i))
	}
}

func (args *Args) Add(arg any) string {
	idx := args.add(arg)

	if idx < maxPredefinedArgs {
		return predefinedArgs[idx]
	}

	var scratch [21]byte
	scratch[0] = '$'
	return string(strconv.AppendInt(scratch[:1], int64(idx), 10))
}

func (args *Args) add(arg any) int {
	idx := args.argValues.Len() + args.indexBase

	switch a := arg.(type) {
	case sql.NamedArg:
		if args.sqlNamedArgs == nil {
			args.sqlNamedArgs = map[string]int{}
		}

		if p, ok := args.sqlNamedArgs[a.Name]; ok {
			arg = args.argValues.Load(p - args.indexBase)
			break
		}

		args.sqlNamedArgs[a.Name] = idx
	case namedArgs:
		if args.namedArgs == nil {
			args.namedArgs = map[string]int{}
		}

		if p, ok := args.namedArgs[a.name]; ok {
			arg = args.argValues.Load(p - args.indexBase)
			break
		}

		idx = args.add(a.arg)
		args.namedArgs[a.name] = idx
		return idx
	}

	if args.argValues == nil {
		args.argValues = &valueStore{}
	}

	args.argValues.Add(arg)
	return idx
}

func (args *Args) Replace(placeholder string, arg any) {
	dollar := strings.IndexRune(placeholder, '$')

	if dollar != 0 {
		return
	}

	if i, err := strconv.Atoi(placeholder[1:]); err == nil {
		i -= args.indexBase
		args.argValues.Set(i, arg)
	}
}

func (args *Args) Compile(format string, initialValue ...any) (query string, values []any) {
	return args.CompileWithFlavor(format, args.Flavor, initialValue...)
}

func (args *Args) CompileWithFlavor(format string, flavor Flavor, initialValue ...any) (query string, values []any) {
	return args.compileWithFlavor(format, strings.IndexByte(format, '$'), flavor, initialValue)
}

func (args *Args) AppendWithFlavor(dst []byte, format string, flavor Flavor, initialValue ...any) ([]byte, []any) {
	idx := strings.IndexByte(format, '$')
	if idx < 0 && len(args.sqlNamedArgs) == 0 {
		return append(dst, format...), initialValue
	}

	ctx := argsCompileContextPool.Get().(*argsCompileContext)
	scratch := ctx.data
	ctx.data = dst
	ctx.direct = true
	defer func() {
		ctx.data = scratch
		ctx.direct = false
		releaseArgsCompileContext(ctx)
	}()

	args.compile(ctx, format, idx, flavor, initialValue)
	if idx < 0 {
		return append(dst, format...), args.mergeSQLNamedArgs(ctx)
	}

	return ctx.data, args.mergeSQLNamedArgs(ctx)
}

func (args *Args) compileWithFlavor(format string, idx int, flavor Flavor, initialValue []any) (string, []any) {
	if idx < 0 && len(args.sqlNamedArgs) == 0 {
		return format, initialValue
	}

	ctx := argsCompileContextPool.Get().(*argsCompileContext)
	defer releaseArgsCompileContext(ctx)

	args.compile(ctx, format, idx, flavor, initialValue)
	if idx < 0 {
		return format, args.mergeSQLNamedArgs(ctx)
	}

	return ctx.String(), args.mergeSQLNamedArgs(ctx)
}

func (args *Args) compile(ctx *argsCompileContext, format string, idx int, flavor Flavor, initialValue []any) {
	ctx.Flavor = flavor
	ctx.Values = initialValue
	if idx < 0 {
		return
	}

	if ctx.Flavor == invalidFlavor {
		ctx.Flavor = DefaultFlavor
	}

	if (ctx.Flavor == PostgreSQL || ctx.Flavor == Oracle) && len(format) > maxCompileBufferCapacity && len(format) <= maxCompileBufferHintCapacity {
		ctx.capacityHint = len(format)
	}

	offset := 0
	for idx >= 0 && len(format) > 0 {
		if idx > 0 {
			ctx.WriteString(format[:idx])
		}

		format = format[idx+1:]

		if len(format) == 0 {
			ctx.WriteRune('$')
			break
		}

		r := format[0]
		switch {
		case r == '$':
			ctx.WriteRune('$')
			format = format[1:]
		case r == '{':
			format = args.compileNamed(ctx, format)
		case !args.onlyNamed && '0' <= r && r <= '9':
			format, offset = args.compileDigits(ctx, format, offset)
		case !args.onlyNamed && r == '?':
			format, offset = args.compileSuccessive(ctx, format[1:], offset)
		default:
			ctx.WriteRune('$')
		}

		idx = strings.IndexByte(format, '$')
	}

	if len(format) > 0 {
		ctx.WriteString(format)
	}
}

func (args *Args) Value(arg string) any {
	_, values := args.Compile(arg)

	if len(values) == 0 {
		return nil
	}

	return values[0]
}

func (args *Args) compileNamed(ctx *argsCompileContext, format string) string {
	i := 1

	for ; i < len(format) && format[i] != '}'; i++ {
	}

	if i == len(format) {
		return format
	}

	name := format[1:i]
	format = format[i+1:]

	if p, ok := args.namedArgs[name]; ok {
		format, _ = args.compileSuccessive(ctx, format, p-args.indexBase)
	}

	return format
}

func (args *Args) compileDigits(ctx *argsCompileContext, format string, offset int) (string, int) {
	i := 1

	for ; i < len(format) && '0' <= format[i] && format[i] <= '9'; i++ {
	}

	digits := format[:i]
	format = format[i:]

	if pointer, err := strconv.Atoi(digits); err == nil {
		return args.compileSuccessive(ctx, format, pointer-args.indexBase)
	}

	return format, offset
}

func (args *Args) compileSuccessive(ctx *argsCompileContext, format string, offset int) (string, int) {
	if offset < 0 || offset >= args.argValues.Len() {
		ctx.WriteString("/* INVALID ARG $")
		ctx.WriteInt(offset)
		ctx.WriteString(" */")
		return format, offset
	}

	arg := args.argValues.Load(offset)
	ctx.WriteValue(arg)

	return format, offset + 1
}

func (args *Args) mergeSQLNamedArgs(ctx *argsCompileContext) []any {
	if len(args.sqlNamedArgs) == 0 && len(ctx.NamedArgs) == 0 {
		return ctx.Values
	}

	values := ctx.Values
	var existingNames map[string]struct{}
	count := len(ctx.NamedArgs)
	switch {
	case count > 8 && count <= maxCompileNamedArgsCapacity:
		if ctx.namedNames == nil {
			ctx.namedNames = make(map[string]struct{}, count)
		}

		existingNames = ctx.namedNames
	default:
		existingNames = make(map[string]struct{}, count)
	}

	for _, arg := range ctx.NamedArgs {
		name := arg.(sql.NamedArg).Name
		if _, ok := existingNames[name]; !ok {
			existingNames[name] = struct{}{}
			values = append(values, arg)
		}
	}

	var scratch [64]int
	ints := scratch[:0]
	count = len(args.sqlNamedArgs)
	switch {
	case count > maxCompileNamedArgsCapacity:
		ints = make([]int, 0, count)
	case count > len(scratch):
		if ctx.namedIndexes == nil {
			ctx.namedIndexes = make([]int, 0, maxCompileNamedArgsCapacity)
		}

		ints = ctx.namedIndexes
	}

	for n, p := range args.sqlNamedArgs {
		if _, ok := existingNames[n]; ok {
			continue
		}

		ints = append(ints, p)
	}

	slices.Sort(ints)

	for _, i := range ints {
		values = append(values, args.argValues.Load(i-args.indexBase))
	}

	return values
}

func parseNamedArgs(initialValue, namedValues []any) ([]any, []any) {
	if len(initialValue) == 0 {
		return initialValue, namedValues
	}

	size := len(initialValue)
	i := size

	for ; i > 0; i-- {
		switch initialValue[i-1].(type) {
		case sql.NamedArg:
			continue
		}

		break
	}

	if i == size {
		return initialValue, namedValues
	}

	values := initialValue[:i]
	namedValues = append(namedValues, initialValue[i:]...)

	return values, namedValues
}

func releaseArgsCompileContext(ctx *argsCompileContext) {
	ctx.Reset()
	ctx.Values = nil
	clear(ctx.namedNames)
	clear(ctx.NamedArgs)
	if cap(ctx.NamedArgs) > maxCompileNamedArgsCapacity {
		ctx.NamedArgs = nil
	}

	ctx.NamedArgs = ctx.NamedArgs[:0]
	ctx.Flavor = invalidFlavor
	argsCompileContextPool.Put(ctx)
}

func (ctx *argsCompileContext) WriteValue(arg any) {
	switch a := arg.(type) {
	case Builder:
		s, values := a.BuildWithFlavor(ctx.Flavor, ctx.Values...)
		ctx.WriteString(s)

		ctx.Values, ctx.NamedArgs = parseNamedArgs(values, ctx.NamedArgs)

	case sql.NamedArg:
		ctx.WriteRune('@')
		ctx.WriteString(a.Name)
		ctx.NamedArgs = append(ctx.NamedArgs, arg)

	case rawArgs:
		ctx.WriteString(a.expr)

	case listArgs:
		if a.isTuple {
			ctx.WriteRune('(')
		}

		if len(a.args) > 0 {
			ctx.WriteValue(a.args[0])
		}

		for i := 1; i < len(a.args); i++ {
			ctx.WriteString(", ")
			ctx.WriteValue(a.args[i])
		}

		if a.isTuple {
			ctx.WriteRune(')')
		}

	case condBuilder:
		a.Builder(ctx)

	default:
		switch ctx.Flavor {
		case MySQL, SQLite, CQL, ClickHouse, Presto, Informix, Doris:
			ctx.WriteRune('?')
		case PostgreSQL:
			ctx.WriteString("$")
			ctx.WriteInt(len(ctx.Values) + 1)
		case SQLServer:
			ctx.WriteString("@p")
			ctx.WriteInt(len(ctx.Values) + 1)
		case Oracle:
			ctx.WriteString(":")
			ctx.WriteInt(len(ctx.Values) + 1)
		default:
			panic(fmt.Errorf("Args.CompileWithFlavor: invalid flavor %v (%v)", ctx.Flavor, int(ctx.Flavor)))
		}

		ctx.Values = append(ctx.Values, arg)
	}
}

func (ctx *argsCompileContext) WriteValues(values []any, sep string) {
	if len(values) == 0 {
		return
	}

	ctx.WriteValue(values[0])

	for _, v := range values[1:] {
		ctx.WriteString(sep)
		ctx.WriteValue(v)
	}
}

func init() {
	t := reflect.TypeFor[valueStore]()
	clone.SetCustomFunc(t, func(allocator *clone.Allocator, old, new reflect.Value) {
		values := old.FieldByName("Values")
		newValues := allocator.Clone(values)
		new.FieldByName("Values").Set(newValues)
	})
}

func (as *valueStore) Len() int {
	if as == nil {
		return 0
	}

	return len(as.Values)
}

func (as *valueStore) Add(arg any) int {
	as.Values = append(as.Values, arg)
	return len(as.Values) - 1
}

func (as *valueStore) Set(index int, arg any) {
	if as == nil || index < 0 || index >= len(as.Values) {
		return
	}

	as.Values[index] = arg
}

func (as *valueStore) Load(index int) any {
	if as == nil || index < 0 || index >= len(as.Values) {
		return nil
	}

	return as.Values[index]
}

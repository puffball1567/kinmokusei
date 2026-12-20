package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

// Keep the selected value alive across the switch. An assertion based on
// the branch number alone would miss a repeated subject, a lost dynamic
// type, or a closure capturing the initializer instead of the local copy.
func TestUpstreamGo123TypeSwitchDispatch(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "dispatch.km")
	const source = `
export function Dispatch(mode: int, source: () => interface{}, visit: (id: int, value: interface{}) => void): () => interface{} {
  if (mode === 0) {
    switch (source()) {
      default const v { visit(0, v); return (): interface{} => v; }
      case const v as int { visit(1, v); return (): interface{} => v; }
      case const v as *int { visit(2, v); return (): interface{} => v; }
      case const v as error { visit(3, v); return (): interface{} => v; }
      case const v as nil { visit(4, v); return (): interface{} => v; }
    }
  }
  if (mode === 1) {
    switch (const v = source(); v) {
      case let v as int, *int, nil {
        visit(5, v);
        const get = (): interface{} => v;
        v = 51;
        return get;
      }
      default let v {
        visit(6, v);
        const get = (): interface{} => v;
        v = 61;
        return get;
      }
    }
  }
  if (mode === 2) {
    switch (source()) {
      case const v as int[] { visit(7, v); return (): interface{} => v; }
      case const v as Map<int,int> { visit(8, v); return (): interface{} => v; }
      case const v as GoChannel<int> { visit(9, v); return (): interface{} => v; }
      // Group callbacks so typed nil stays boxed in the original interface.
      case const v as (n: int) => int, () => int { visit(10, v); return (): interface{} => v; }
      case const v as [2]int { visit(11, v); return (): interface{} => v; }
      default const v { visit(12, v); return (): interface{} => v; }
    }
  }
  if (mode === 3) {
    switch (source()) {
      case const v as interface{} { visit(13, v); return (): interface{} => v; }
      case const v as int { visit(14, v); return (): interface{} => v; }
      default const v { visit(15, v); return (): interface{} => v; }
    }
  }
  let v: interface{} = 99;
  switch (source()) {
    case let v as error { v = nil; }
    default let v { v = 100; }
  }
  visit(16, v);
  return (): interface{} => v;
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{path}, "dispatch")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	const reference = `package reference

func Dispatch(mode int, next func() any, record func(int, any)) func() any {
	save := func(id int, x any) func() any { record(id, x); return func() any { return x } }
	switch mode {
	case 0:
		switch x := next().(type) {
		default:
			return save(0, x)
		case int:
			return save(1, x)
		case *int:
			return save(2, x)
		case error:
			return save(3, x)
		case nil:
			return save(4, x)
		}
	case 1:
		switch x := next(); x := x.(type) {
		case int, *int, nil:
			record(5, x)
			get := func() any { return x }
			x = 51
			return get
		default:
			record(6, x)
			get := func() any { return x }
			x = 61
			return get
		}
	case 2:
		switch x := next().(type) {
		case []int:
			return save(7, x)
		case map[int]int:
			return save(8, x)
		case chan int:
			return save(9, x)
		case func(int) int, func() int:
			return save(10, x)
		case [2]int:
			return save(11, x)
		default:
			return save(12, x)
		}
	case 3:
		switch x := next().(type) {
		case any:
			return save(13, x)
		case int:
			return save(14, x)
		default:
			return save(15, x)
		}
	default:
		var x any = 99
		switch x := next().(type) {
		case error:
			x = nil
			_ = x
		default:
			x = 100
			_ = x
		}
		return save(16, x)
	}
}
`
	const comparison = `package dispatch_test

import (
	"errors"
	"reflect"
	"testing"
	g "upstream-go-type-switch.test"
	r "upstream-go-type-switch.test/reference"
)

type count int
type nullableError struct{}

func (*nullableError) Error() string { return "typed nil" }

type event struct {
	id    int
	value any
}
type observation struct {
	reads   int
	events  []event
	result  any
	failure any
}

func observe(run func(int, func() any, func(int, any)) func() any, mode int, input any, stop int) (o observation) {
	defer func() { o.failure = recover() }()
	read := func() any {
		o.reads++
		if stop == 1 {
			panic("subject")
		}
		return input
	}
	visit := func(id int, v any) {
		o.events = append(o.events, event{id, v})
		if stop == 2 {
			panic("body")
		}
	}
	get := run(mode, read, visit)
	o.result = get()
	return
}
func TestDispatch(t *testing.T) {
	n := 8
	inputs := []any{nil, 0, 42, int32(7), count(7), (*int)(nil), &n, (*nullableError)(nil), errors.New("text"), "raw", true,
		[]int(nil), []int{}, []int{7}, map[int]int(nil), map[int]int{1: 2}, (chan int)(nil), make(chan int), make(<-chan int), (func(int) int)(nil), (func() int)(nil), [2]int{3, 4}}
	for mode := 0; mode < 5; mode++ {
		for i, x := range inputs {
			for _, stop := range []int{0, 2} {
				got, want := observe(g.Dispatch, mode, x, stop), observe(r.Dispatch, mode, x, stop)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("mode=%d input=%d %T stop=%d got %#v want %#v", mode, i, x, stop, got, want)
				}
			}
		}
		got, want := observe(g.Dispatch, mode, nil, 1), observe(r.Dispatch, mode, nil, 1)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("mode=%d subject panic got %#v want %#v", mode, got, want)
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "upstream-go-type-switch.test", generated, reference, comparison)
}

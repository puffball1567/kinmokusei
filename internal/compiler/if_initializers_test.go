package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestIfInitializersMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "entry.km")
	input := `import go errors from "errors";

export function Trace(input: int): int[] {
  let trace = 0;
  let value = 7;
  const mark = (digit: int): int => { trace = trace*10 + digit; return digit; };
  if (let value = mark(input); mark(1) === value) {
    value += 10;
    mark(value);
  } else if (mark(2) === value) {
    mark(value + 20);
  } else if (const branch = mark(value + 4); branch > 0) {
    mark(branch + value);
  } else {
    mark(branch - value);
  }
  if (value++; value === 8) { mark(9); }
  return [trace, value];
}

class Item { constructor(public value: int) {} }
export function Lookup(present: boolean): int {
  const items = makeMap<int, Item>();
  if (present) { items[0] = new Item(42); }
  if (const [item, found] = items[0]; !found) {
    return -1;
  } else {
    return item.value;
  }
}

function load(ready: boolean): Result<int> {
  if (!ready) { return fail(errors.New("unavailable")); }
  return ok(42);
}
export function Propagated(ready: boolean): Result<int> {
  if (const value = load(ready)?; value === 42) {
    return ok(value + 1);
  } else {
    return ok(value);
  }
}
`
	if err := os.WriteFile(path, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "ifinitializers")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	mapped, diagnostics, err := EmitGoWithSourceMap([]string{path}, "ifinitializers")
	if err != nil || len(diagnostics) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("mapped emit: %v %v", err, diagnostics)
	}
	validateSourceMap(t, mapped, map[string]string{"entry.km": input})

	reference := `package reference
import "errors"
func Trace(input int) []int {
	trace, value := 0, 7
	mark := func(digit int) int { trace = trace*10 + digit; return digit }
	if value := mark(input); mark(1) == value {
		value += 10
		mark(value)
	} else if mark(2) == value {
		mark(value + 20)
	} else if branch := mark(value + 4); branch > 0 {
		mark(branch + value)
	} else {
		mark(branch - value)
	}
	if value++; value == 8 { mark(9) }
	return []int{trace, value}
}
func Lookup(present bool) int {
	items := make(map[int]*int)
	if present { value := 42; items[0] = &value }
	if item, found := items[0]; !found { return -1 } else { return *item }
}
func Propagated(ready bool) (int, error) {
	load := func() (int, error) {
		if !ready { return 0, errors.New("unavailable") }
		return 42, nil
	}
	value, err := load()
	if err != nil { return 0, err }
	if value == 42 { return value + 1, nil } else { return value, nil }
}
`
	comparison := `package ifinitializers_test
import (
	"fmt"
	"reflect"
	"testing"
	g "if-initializers.test"
	r "if-initializers.test/reference"
)
func TestInitializers(t *testing.T) {
	for _, input := range []int{-5, 0, 1, 2, 3} {
		if got, want := g.Trace(input), r.Trace(input); !reflect.DeepEqual(got, want) {
			t.Fatalf("trace %d: got %v, want %v", input, got, want)
		}
	}
	for _, ready := range []bool{true, false} {
		if got, want := g.Lookup(ready), r.Lookup(ready); got != want {
			t.Fatalf("lookup %v: got %d, want %d", ready, got, want)
		}
		got, gotErr := g.Propagated(ready)
		want, wantErr := r.Propagated(ready)
		if got != want || fmt.Sprint(gotErr) != fmt.Sprint(wantErr) {
			t.Fatalf("propagation %v: got (%d, %v), want (%d, %v)", ready, got, gotErr, want, wantErr)
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "if-initializers.test", generated, reference, comparison)
}

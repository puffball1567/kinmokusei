package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSwitchInitializersMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]string{
		"numbers.km": `export function fallback(): int { return 7; }`,
		"entry.km": `import { fallback } from "./numbers";
import go errors from "errors";
import go reflect from "reflect";

export function Dispatch(next: int): int[] {
  let trace = 0;
  let result = 0;
  const mark = (digit: int): int => { trace = trace*10 + digit; return digit; };
  const key = (value: int): int => { mark(value+4); return value; };
  retry: switch (let index: int = mark(next); key(index)) {
    case 1 { next = 2; goto retry; }
    case 2 { switch { default { result = index; break retry; } } }
    default { result = -1; }
  }
  switch (trace++; trace > 0) {
    case true: result += 10; break;
    default: result = 0;
  }
  switch (const fallback = mark(3);) {
    case fallback === 3 { result += 100; }
  }
  switch (mark(4);) {}
  return [trace, result, fallback()];
}

export function Typed(input: reflect.Value): int {
  let result = -1;
  dispatch: switch (const value = input.Interface(); value) {
    case const n as int { result = n; break dispatch; }
    case nil { result = 0; }
  }
  return result;
}

class Item { constructor(public value: int) {} }
export function Checked(present: boolean): int {
  const items = makeMap<int, Item>();
  if (present) { items[0] = new Item(42); }
  switch (const [item, found] = items[0]; found) {
    case true { return item.value; }
    default { return -1; }
  }
}

function load(ready: boolean): Result<int> {
  if (!ready) { return fail(errors.New("unavailable")); }
  return ok(42);
}
export function Propagated(ready: boolean): Result<int> {
  switch (const value = load(ready)?; value) {
    case 42 { return ok(value + 1); }
    default { return ok(0); }
  }
}
`,
	}
	for name, input := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(input), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	paths := []string{filepath.Join(root, "entry.km")}
	generated, diagnostics, err := EmitGo(paths, "switchinitializers")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	mapped, diagnostics, err := EmitGoWithSourceMap(paths, "switchinitializers")
	if err != nil || len(diagnostics) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("mapped emit: %v %v", err, diagnostics)
	}
	validateSourceMap(t, mapped, files)
	initializerOffset := strings.Index(files["entry.km"], "let index: int")
	mappedInitializer := false
	for _, mapping := range mapped.SourceMap.Mappings {
		mappedInitializer = mappedInitializer || mapping.Source.Start.Offset == initializerOffset
	}
	if !mappedInitializer {
		t.Fatal("missing initializer origin in the Go source map")
	}

	reference := `package reference
import ("errors"; "reflect")

func Dispatch(next int) []int {
	trace, result := 0, 0
	mark := func(digit int) int { trace = trace*10 + digit; return digit }
	key := func(value int) int { mark(value+4); return value }
retry:
	switch index := mark(next); key(index) {
	case 1:
		next = 2
		goto retry
	case 2:
		switch { default: result = index; break retry }
	default:
		result = -1
	}
	switch trace++; trace > 0 { case true: result += 10; default: result = 0 }
	switch fallback := mark(3); { case fallback == 3: result += 100 }
	switch mark(4); {}
	return []int{trace, result, 7}
}

func Typed(input reflect.Value) int {
	result := -1
dispatch:
	switch value := input.Interface(); n := value.(type) {
	case int: result = n; break dispatch
	case nil: result = 0
	}
	return result
}

func Checked(present bool) int {
	items := make(map[int]*int)
	if present { value := 42; items[0] = &value }
	switch item, found := items[0]; found { case true: return *item; default: return -1 }
}

func Propagated(ready bool) (int, error) {
	load := func() (int, error) {
		if !ready { return 0, errors.New("unavailable") }
		return 42, nil
	}
	value, err := load()
	if err != nil { return 0, err }
	switch value { case 42: return value + 1, nil; default: return 0, nil }
}
`
	comparison := `package switchinitializers_test
import (
	"fmt"
	"reflect"
	"testing"
	g "switch-initializers.test"
	r "switch-initializers.test/reference"
)
func TestInitializers(t *testing.T) {
	for _, input := range []int{0, 1, 2, 3} {
		if got, want := g.Dispatch(input), r.Dispatch(input); !reflect.DeepEqual(got, want) {
			t.Fatalf("dispatch %d: got %v, want %v", input, got, want)
		}
	}
	for _, input := range []any{42, "unmatched", nil} {
		value := reflect.ValueOf(&input).Elem()
		if got, want := g.Typed(value), r.Typed(value); got != want {
			t.Fatalf("type switch %v: got %d, want %d", input, got, want)
		}
	}
	for _, ready := range []bool{true, false} {
		if got, want := g.Checked(ready), r.Checked(ready); got != want {
			t.Fatalf("checked binding %v: got %d, want %d", ready, got, want)
		}
		got, gotErr := g.Propagated(ready)
		want, wantErr := r.Propagated(ready)
		if got != want || fmt.Sprint(gotErr) != fmt.Sprint(wantErr) {
			t.Fatalf("propagation %v: got (%d, %v), want (%d, %v)", ready, got, gotErr, want, wantErr)
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "switch-initializers.test", generated, reference, comparison)
}

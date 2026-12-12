package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSelectReceiveFieldWritesMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "fields.km")
	const source = `
import go sql from "database/sql";
struct Counter { public amount: int; }
struct Status { public present: boolean; }
struct ValueStatus { Status; }
struct PointerStatus { *Status; }
struct Layer { PointerStatus; }
struct ImportedStatus { *sql.NullBool; }
struct CounterLink { *Counter; }

export function Fields(input: GoReceiveChannel<int>, primary: *int, flag: *boolean, kind: int, missing: int, note: (n: int) => void): int {
  const counter = (): *Counter => {
    note(1);
    if (missing === 1) { return nil; }
    return new[Counter](Counter{amount: *primary});
  };
  const status = (): *Status => {
    note(2);
    if (missing === 2) { return nil; }
    return new[Status](Status{present: *flag});
  };
  const slots = [*primary];
  const first = (): int => { note(1); return 0; };
  const save = (): void => { *primary = slots[0]; };
  defer save();
  switch (kind) {
    case 0 {
      select {
        case [slots[first()], status().present] = <-input { note(3); return 1; }
        default { return 0; }
      }
    }
    case 1 {
      const receiver = (): *ValueStatus => {
        note(2);
        if (missing === 2) { return nil; }
        return new[ValueStatus](ValueStatus{Status: Status{present: *flag}});
      };
      select {
        case [slots[first()], receiver().present] = <-input { note(3); return 1; }
        default { return 0; }
      }
    }
    case 2 {
      const receiver = (): Layer => { return Layer{PointerStatus: PointerStatus{Status: status()}}; };
      select {
        case [slots[first()], receiver().present] = <-input { note(3); return 1; }
        default { return 0; }
      }
    }
    case 3 {
      const receiver = (): ImportedStatus => {
        note(2);
        if (missing === 2) { return ImportedStatus{NullBool: nil}; }
        return ImportedStatus{NullBool: new[sql.NullBool](sql.NullBool{Valid: *flag})};
      };
      select {
        case [slots[first()], receiver().Valid] = <-input { note(3); return 1; }
        default { return 0; }
      }
    }
    case 5 {
      const receiver = (): *Layer => {
        if (missing === 1) { note(2); return nil; }
        return new[Layer](Layer{PointerStatus: PointerStatus{Status: status()}});
      };
      select {
        case [slots[first()], receiver().present] = <-input { note(3); return 1; }
        default { return 0; }
      }
    }
    default {
      select {
        case [counter().amount, status().present] = <-input { note(3); return 1; }
        default { return 0; }
      }
    }
  }
}

export function Retarget(input: GoReceiveChannel<int>, clear: boolean, note: (n: int) => void): [3]int {
  let original = Counter{amount: -1};
  let replacement = Counter{amount: -2};
  let link = CounterLink{Counter: &original};
  const flags = [false];
  const target = (): *CounterLink => { note(1); return &link; };
  const offset = (): int => {
    note(2);
    if (clear) { link.Counter = nil; } else { link.Counter = &replacement; }
    return 0;
  };
  select { case [target().amount, flags[offset()]] = <-input {} default {} }
  let received = 0;
  if (flags[0]) { received = 1; }
  return [original.amount, replacement.amount, received];
}
`
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{entry}, "selectfields")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("compile selected field targets: %v %v", err, diagnostics)
	}

	const reference = `package reference

import "database/sql"

type counter struct { value int }
type status struct { active bool }
type valueStatus struct { status }
type pointerStatus struct { *status }
type layer struct { pointerStatus }
type foreign struct { *sql.NullBool }
type counterLink struct { *counter }

func Fields(input <-chan int, output *int, flag *bool, kind, missing int, visit func(int)) int {
	arr := []int{*output}
	defer func() { *output = arr[0] }()
	offset := func() int { visit(1); return 0 }
	left := func() *counter {
		visit(1)
		if missing == 1 {
			return nil
		}
		return &counter{*output}
	}
	right := func() *status {
		visit(2)
		if missing == 2 {
			return nil
		}
		return &status{*flag}
	}
	switch kind {
	case 0:
		select {
		case arr[offset()], right().active = <-input:
		default: return 0
		}
	case 1:
		wrap := func() *valueStatus {
			visit(2)
			if missing == 2 {
				return nil
			}
			return &valueStatus{status{*flag}}
		}
		select {
		case arr[offset()], wrap().active = <-input:
		default: return 0
		}
	case 2:
		wrap := func() layer { return layer{pointerStatus{right()}} }
		select {
		case arr[offset()], wrap().active = <-input:
		default: return 0
		}
	case 3:
		wrap := func() foreign {
			visit(2)
			if missing == 2 {
				return foreign{}
			}
			return foreign{&sql.NullBool{Valid: *flag}}
		}
		select {
		case arr[offset()], wrap().Valid = <-input:
		default: return 0
		}
	case 5:
		wrap := func() *layer {
			if missing == 1 {
				visit(2)
				return nil
			}
			return &layer{pointerStatus{right()}}
		}
		select {
		case arr[offset()], wrap().active = <-input:
		default: return 0
		}
	default:
		select {
		case left().value, right().active = <-input:
		default: return 0
		}
	}
	visit(3)
	return 1
}

func Retarget(input <-chan int, clear bool, visit func(int)) [3]int {
	old, next := counter{-1}, counter{-2}
	link := counterLink{&old}
	target := func() *counterLink { visit(1); return &link }
	change := func() int {
		visit(2)
		link.counter = &next
		if clear { link.counter = nil }
		return 0
	}
	var flags [1]bool
	select {
	case value, open := <-input:
		// Kinmokusei fixes the earlier destination before subsequent calls.
		destination := target().counter
		index := change()
		destination.value, flags[index] = value, open
	default:
	}
	received := 0
	if flags[0] { received = 1 }
	return [3]int{old.value, next.value, received}
}
`

	const comparison = `package selectfields_test

import (
	"reflect"
	"testing"

	g "select-receive-fields.test"
	r "select-receive-fields.test/reference"
)

type result struct {
	trace []int
	stored, branch, unread int
	panicked bool
}

func observe(ready, closed bool, kind, missing int, run func(<-chan int, *int, *bool, int, int, func(int)) int) (out result) {
	input := make(chan int, 1)
	if ready {
		input <- 47
	}
	if closed {
		close(input)
	}
	out.stored = -1
	active := false
	defer func() {
		out.panicked = recover() != nil
		out.unread = len(input)
	}()
	out.branch = run(input, &out.stored, &active, kind, missing, func(phase int) {
		out.trace = append(out.trace, phase)
	})
	return
}

func TestFieldWrites(t *testing.T) {
	for _, ready := range []bool{false, true} {
		for _, closed := range []bool{false, true} {
			for kind := 0; kind < 6; kind++ {
				for missing := 0; missing < 3; missing++ {
					if kind < 4 && missing == 1 {
						continue
					}
					got := observe(ready, closed, kind, missing, g.Fields)
					want := observe(ready, closed, kind, missing, r.Fields)
					if !reflect.DeepEqual(got, want) {
						t.Errorf("Fields(ready %t, closed %t, kind %d, nil slot %d) = %+v, want %+v", ready, closed, kind, missing, got, want)
					}
				}
			}
		}
	}
}

func fieldRetarget(ready, clear bool, run func(<-chan int, bool, func(int)) [3]int) ([3]int, []int) {
	input := make(chan int, 1)
	if ready { input <- 47 }
	var trace []int
	values := run(input, clear, func(phase int) { trace = append(trace, phase) })
	return values, trace
}

func TestEmbeddedPointerCapture(t *testing.T) {
	for _, ready := range []bool{false, true} {
		for _, clear := range []bool{false, true} {
			got, trace := fieldRetarget(ready, clear, g.Retarget)
			want, expectedTrace := fieldRetarget(ready, clear, r.Retarget)
			if got != want || !reflect.DeepEqual(trace, expectedTrace) {
				t.Errorf("Retarget(ready %t, clear %t) = %v, %v; want %v, %v", ready, clear, got, trace, want, expectedTrace)
			}
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "select-receive-fields.test", generated, reference, comparison)
}

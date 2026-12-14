package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

// An assignment needs storage even when the binding has no source reads.
// An omitted declaration can leave valid Go that mutates an outer variable.
func TestScopedAssignmentsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "scope.km")
	const input = `
function pair(x: int): (int,int) { return x, x + 1; }
export function Probe(form: int, initial: int, input: interface{}, note: (v: int) => int): int {
  let x = initial;
  let ok = false;
  switch (form) {
    case 0 {
      switch (input) {
        case let x as int { x = note(10); }
        default {}
      }
    }
    case 1 {
      switch (input) {
        case let x as int { [x, _] = pair(note(11)); }
        default {}
      }
    }
    case 2 {
      switch (input) {
        case let x as int {
          const change = (): void => { x = note(12); };
          change();
        }
        default {}
      }
    }
    case 3 {
      const q = goChannel<int>(1);
      q <- 1;
      select { case let x = <-q { x = note(13); } }
    }
    case 4 {
      const q = goChannel<int>(1);
      q <- 1;
      select { case let [x, ok] = <-q { x = note(14); ok = true; } }
    }
    case 5 {
      for (let x = note(1);;) { x = note(15); break; }
    }
    case 6 {
      for (let [x, i] = pair(note(1)); i < 5; i++) { x = note(16); }
    }
    case 7 {
      let i = 0;
      for (let x = note(1); i < 2; x = note(17)) { i++; }
    }
    case 8 {
      for (let x of [1, 2]) { x = note(18); }
    }
  }
  if (ok) { return x + 1; }
  return x;
}
`
	if err := os.WriteFile(path, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{path}, "scope")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	const reference = `package reference

func pair(x int) (int, int) { return x, x + 1 }
func Probe(form, initial int, input any, note func(int) int) int {
	x, ok := initial, false
	switch form {
	case 0:
		switch x := input.(type) {
		case int:
			x = note(10)
			_ = x
		}
	case 1:
		switch x := input.(type) {
		case int:
			x, _ = pair(note(11))
			_ = x
		}
	case 2:
		switch x := input.(type) {
		case int:
			change := func() { x = note(12) }
			change()
			_ = x
		}
	case 3:
		q := make(chan int, 1)
		q <- 1
		select {
		case x := <-q:
			x = note(13)
			_ = x
		}
	case 4:
		q := make(chan int, 1)
		q <- 1
		select {
		case x, ok := <-q:
			x = note(14)
			ok = true
			_, _ = x, ok
		}
	case 5:
		for x := note(1); ; {
			x = note(15)
			_ = x
			break
		}
	case 6:
		for x, i := pair(note(1)); i < 5; i++ {
			x = note(16)
			_ = x
		}
	case 7:
		i := 0
		for x := note(1); i < 2; x = note(17) {
			_ = x
			i++
		}
	case 8:
		for _, x := range []int{1, 2} {
			x = note(18)
			_ = x
		}
	}
	if ok {
		return x + 1
	}
	return x
}
`
	const comparison = `package scope_test

import (
	g "scoped-assignment.test"
	r "scoped-assignment.test/reference"
	"slices"
	"testing"
)

func observe(probe func(int, int, any, func(int) int) int, form, n int, input any) (int, []int) {
	var calls []int
	out := probe(form, n, input, func(v int) int { calls = append(calls, v); return v })
	return out, calls
}
func TestOuterBindings(t *testing.T) {
	for form := 0; form < 9; form++ {
		inputs := []any{3}
		if form < 3 {
			inputs = append(inputs, nil, int32(3))
		}
		for _, input := range inputs {
			for _, n := range []int{-1, 0, 42} {
				got, log := observe(g.Probe, form, n, input)
				want, trace := observe(r.Probe, form, n, input)
				if got != want || !slices.Equal(log, trace) {
					t.Errorf("form=%d input=%T initial=%d got (%d,%v) want (%d,%v)", form, input, n, got, log, want, trace)
				}
			}
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "scoped-assignment.test", generated, reference, comparison)
}

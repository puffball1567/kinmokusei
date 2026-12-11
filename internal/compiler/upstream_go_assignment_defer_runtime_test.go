package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123AssignmentDeferRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "control.km")
	const source = `
export function Assign(layout: int, stop: int, note: (n: int) => void, fail: () => void): int {
  let a = 4;
  let b = 5;
  let c = 6;
  const snapshot = (x: int, y: int, z: int): void => { note(x); note(y); note(z); };
  const readStorage = (): void => snapshot(a, b, c);
  const evaluate = (stage: int): int => {
    note(stage);
    if (stop === stage) { fail(); }
    return 10 * stage;
  };
  const produce = (): (int, int, int) => {
    return evaluate(1), evaluate(2), evaluate(3);
  };
  defer snapshot(a, b, c);
  defer readStorage();
  switch (layout) {
    case 0 { [a, b, c] = produce(); }
    case 1 { [a, a, c] = produce(); }
    case 2 { [a, _, c] = produce(); }
    default { [_, _, _] = produce(); }
  }
  return 100 * a + 10 * b + c;
}

export function Deferred(stop: int, scoped: boolean, note: (n: int) => void, fail: () => void, recoverer: () => void): int {
  const track = (stage: int): void => {
    note(stage);
    if (stop === stage) { fail(); }
  };
  const argument = (stage: int): int => { track(stage); return stage * 10; };
  const capture = (): (left: int, right: int) => void => {
    track(1);
    return (left: int, right: int): void => {
      note(left); note(right); track(6);
    };
  };
  defer recoverer();
  defer note(90);
  if (scoped) {
    try {
      defer capture()(argument(2), argument(3));
      track(4);
    } finally {
      note(9);
    }
  } else {
    defer capture()(argument(2), argument(3));
    track(4);
  }
  note(5);
  return 17;
}

export function Selected(input: GoReceiveChannel<int>, values: int[], present: Map<int, boolean>, note: (n: int) => void): int {
  const index = (): int => { note(1); return 0; };
  const key = (): int => { note(2); return 7; };
  select {
    case [values[index()], present[key()]] = <-input { note(3); return 12; }
    default { note(4); return 13; }
  }
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "upstreamcontrol")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("compile assignment and defer comparison: %v %v", err, diagnostics)
	}

	const reference = `package reference

func Assign(layout, stop int, note func(int), fail func()) int {
	x, y, z := 4, 5, 6
	record := func(a, b, c int) {
		for _, value := range [3]int{a, b, c} {
			note(value)
		}
	}
	prepare := func(step int) int {
		note(step)
		if step == stop {
			fail()
		}
		return step * 10
	}
	results := func() (int, int, int) {
		a := prepare(1)
		b := prepare(2)
		return a, b, prepare(3)
	}
	defer record(x, y, z)
	defer func() { record(x, y, z) }()
	switch layout {
	case 0:
		x, y, z = results()
	case 1:
		x, x, z = results()
	case 2:
		x, _, z = results()
	default:
		_, _, _ = results()
	}
	return x*100 + y*10 + z
}

func Deferred(stop int, scoped bool, note func(int), fail, recoverer func()) int {
	step := func(n int) {
		note(n)
		if stop == n {
			fail()
		}
	}
	factory := func() func(int, int) {
		step(1)
		return func(first, second int) {
			note(first)
			note(second)
			step(6)
		}
	}
	arg := func(n int) int {
		step(n)
		return n * 10
	}
	defer recoverer()
	defer note(90)
	if scoped {
		var saved func()
		defer func() {
			if saved != nil {
				saved()
			}
		}()
		func() {
			defer note(9)
			run := factory()
			first, second := arg(2), arg(3)
			saved = func() { run(first, second) }
			step(4)
		}()
	} else {
		defer factory()(arg(2), arg(3))
		step(4)
	}
	note(5)
	return 17
}

func Selected(input <-chan int, values []int, present map[int]bool, note func(int)) int {
	offset := func() int { note(1); return 0 }
	mapKey := func() int { note(2); return 7 }
	select {
	case values[offset()], present[mapKey()] = <-input:
		note(3)
		return 12
	default:
		note(4)
		return 13
	}
}
`

	const comparison = `package upstreamcontrol_test

import (
	"errors"
	"reflect"
	"testing"

	g "upstream-go-control.test"
	r "upstream-go-control.test/reference"
)

type outcome struct {
	trace []int
	result int
	recovered, escaped any
}

func run(probe func(func(int), func(), func()) int, token error, intercept bool) (observed outcome) {
	defer func() { observed.escaped = recover() }()
	mark := func(n int) { observed.trace = append(observed.trace, n) }
	raise := func() { panic(token) }
	recoverer := func() {
		mark(80)
		if intercept {
			observed.recovered = recover()
		}
	}
	observed.result = probe(mark, raise, recoverer)
	return
}

func TestMultipleAssignment(t *testing.T) {
	token := errors.New("producer")
	for _, layout := range []int{0, 1, 2, 3} {
		for _, stop := range []int{0, 1, 2, 3} {
			got := run(func(note func(int), fail, _ func()) int { return g.Assign(layout, stop, note, fail) }, token, false)
			want := run(func(note func(int), fail, _ func()) int { return r.Assign(layout, stop, note, fail) }, token, false)
			if !reflect.DeepEqual(got, want) || got.escaped != want.escaped {
				t.Errorf("Assign(%d, %d) = %+v, want %+v", layout, stop, got, want)
			}
		}
	}
}

func TestDeferredRegistration(t *testing.T) {
	token := errors.New("defer stage")
	for _, scoped := range []bool{false, true} {
		for _, intercept := range []bool{false, true} {
			for _, stop := range []int{0, 1, 2, 3, 4, 6} {
				got := run(func(note func(int), fail, catch func()) int {
					return g.Deferred(stop, scoped, note, fail, catch)
				}, token, intercept)
				want := run(func(note func(int), fail, catch func()) int {
					return r.Deferred(stop, scoped, note, fail, catch)
				}, token, intercept)
				if !reflect.DeepEqual(got, want) || got.recovered != want.recovered || got.escaped != want.escaped {
					t.Errorf("Deferred(%d, scoped %t, recover %t) = %+v, want %+v", stop, scoped, intercept, got, want)
				}
			}
		}
	}
}

type selection struct {
	trace []int
	value, result, unread int
	present, hasKey, panicked bool
}

func selectInto(probe func(<-chan int, []int, map[int]bool, func(int)) int, buffered, closed, nilMap bool) (got selection) {
	channel := make(chan int, 1)
	if buffered {
		channel <- 23
	}
	if closed {
		close(channel)
	}
	values := []int{-1}
	var present map[int]bool
	if !nilMap {
		present = map[int]bool{8: true}
	}
	defer func() {
		got.panicked = recover() != nil
		got.value = values[0]
		got.present, got.hasKey = present[7]
		got.unread = len(channel)
	}()
	got.result = probe(channel, values, present, func(n int) { got.trace = append(got.trace, n) })
	return
}

func TestSelectedWrites(t *testing.T) {
	for _, buffered := range []bool{false, true} {
		for _, closed := range []bool{false, true} {
			for _, nilMap := range []bool{false, true} {
				got := selectInto(g.Selected, buffered, closed, nilMap)
				want := selectInto(r.Selected, buffered, closed, nilMap)
				if !reflect.DeepEqual(got, want) {
					t.Errorf("Selected(buffered %t, closed %t, nil map %t) = %+v, want %+v", buffered, closed, nilMap, got, want)
				}
			}
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "upstream-go-control.test", generated, reference, comparison)
}

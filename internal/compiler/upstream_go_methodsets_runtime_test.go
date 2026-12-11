package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123MethodSetRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "receivers.km")
	const source = `
struct Counter {
  public count: int;
  public function Read(): int { return this.count; }
  public pointer function Add(step: int): void { this.count += step; }
  public pointer function Missing(): boolean { return this === nil; }
}
struct Link { *Counter; }

export function Captures(start: int, replacement: int, step: int, replace: boolean): [5]int {
  let first = Counter{count: start};
  let second = Counter{count: replacement};
  let link = Link{Counter: &first};
  const read = link.Read;
  const write = link.Add;
  if (replace) { link.Counter = &second; }
  write(step);
  const current = Link.Read;
  return [read(), current(link), first.count, second.count, link.Read()];
}

export function Deferred(start: int, replacement: int, step: int): [2]int {
  let first = Counter{count: start};
  let second = Counter{count: replacement};
  const update = (): void => {
    let link = Link{Counter: &first};
    defer link.Add(step);
    link.Counter = &second;
  };
  update();
  return [first.count, second.count];
}

export function BindingPhase(missing: boolean, form: int, trace: *int): int {
  let value = Counter{count: 9};
  let link = Link{Counter: &value};
  if (missing) { link.Counter = nil; }
  *trace = 1;
  if (form === 0) {
    const bound = link.Read;
    *trace = 2;
    return bound();
  }
  if (form === 1) {
    const read = Link.Read;
    *trace = 2;
    return read(link);
  }
  const check = link.Missing;
  *trace = 2;
  if (check()) { return 1; }
  return 0;
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "upstreamreceivers")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("compile receiver comparison: %v %v", err, diagnostics)
	}

	const reference = `package reference

type counter struct { n int }
func (c counter) value() int { return c.n }
func (c *counter) change(by int) { c.n += by }
func (c *counter) isNil() bool { return c == nil }
type holder struct { *counter }

func Captures(start, replacement, step int, replace bool) [5]int {
	original, next := counter{start}, counter{replacement}
	current := holder{&original}
	frozen, mutate := current.value, current.change
	if replace {
		current.counter = &next
	}
	mutate(step)
	return [5]int{frozen(), holder.value(current), original.n, next.n, current.value()}
}

func Deferred(start, replacement, by int) [2]int {
	original, next := counter{start}, counter{replacement}
	func() {
		current := holder{&original}
		defer current.change(by)
		current.counter = &next
	}()
	return [2]int{original.n, next.n}
}

func BindingPhase(absent bool, form int, phase *int) int {
	var current holder
	if !absent {
		current.counter = &counter{9}
	}
	*phase = 1
	switch form {
	case 0:
		callback := current.value
		*phase = 2
		return callback()
	case 1:
		callback := holder.value
		*phase = 2
		return callback(current)
	default:
		callback := current.isNil
		*phase = 2
		if callback() {
			return 1
		}
		return 0
	}
}
`

	const comparison = `package upstreamreceivers_test

import (
	"testing"

	g "upstream-go-receivers.test"
	r "upstream-go-receivers.test/reference"
)

func TestReceiverCapture(t *testing.T) {
	for _, start := range []int{-3, 0, 5} {
		for _, replacement := range []int{0, 8} {
			for _, step := range []int{-2, 0, 4} {
				for _, replace := range []bool{false, true} {
					got := g.Captures(start, replacement, step, replace)
					want := r.Captures(start, replacement, step, replace)
					if got != want {
						t.Errorf("Captures(%d, %d, %d, %t) = %v, want %v", start, replacement, step, replace, got, want)
					}
				}
				got := g.Deferred(start, replacement, step)
				want := r.Deferred(start, replacement, step)
				if got != want {
					t.Errorf("Deferred(%d, %d, %d) = %v, want %v", start, replacement, step, got, want)
				}
			}
		}
	}
}

func bindingResult(probe func(bool, int, *int) int, absent bool, form int) (value, trace int, panicked bool) {
	defer func() { panicked = recover() != nil }()
	value = probe(absent, form, &trace)
	return
}

func TestBindingPhase(t *testing.T) {
	for _, absent := range []bool{false, true} {
		for _, form := range []int{0, 1, 2} {
			got, gotTrace, gotPanic := bindingResult(g.BindingPhase, absent, form)
			want, wantTrace, wantPanic := bindingResult(r.BindingPhase, absent, form)
			if got != want || gotTrace != wantTrace || gotPanic != wantPanic {
				t.Errorf("BindingPhase(%t, %d) = %d, trace %d, panic %t; want %d, trace %d, panic %t", absent, form, got, gotTrace, gotPanic, want, wantTrace, wantPanic)
			}
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "upstream-go-receivers.test", generated, reference, comparison)
}

package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

// Exercise nested rangefunc exits with defers in both the caller and
// the iterators. An equal sum alone would miss a late yield or cleanup.
func TestUpstreamGo123RangeControl(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "control.km")
	const source = `
function pairs(xs: int[], tag: int, note: (n: int) => void): (yield: (i: int, x: int) => boolean) => void {
  note(tag);
  return (yield: (i: int, x: int) => boolean): void => {
    defer note(tag + 1);
    for (const [i, x] of xs) {
      note(tag + 2);
      if (!yield(i, x)) { note(tag + 3); return; }
    }
  };
}
export function Run(xs: int[], trigger: int, mode: int, note: (n: int) => void, fail: () => void): int {
  let sum = 0;
  defer note(1);
  outer: for (const [i, x] of pairs(xs, 10, note)) {
    defer note(100 + i);
    for (const [j, y] of pairs(xs, 20, note)) {
      defer note(200 + i * 10 + j);
      sum += x + y;
      if (i * len(xs) + j === trigger) {
        if (mode === 0) { break; }
        if (mode === 1) { continue; }
        if (mode === 2) { break outer; }
        if (mode === 3) { continue outer; }
        if (mode === 4) { return sum; }
        if (mode === 5) { fail(); }
        if (mode === 6) { goto done; }
      }
      note(30);
    }
    note(40);
  }
  note(50);
  done: note(60);
  return sum;
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{path}, "control")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	const reference = `package reference

import "iter"

func sequence(xs []int, tag int, log func(int)) iter.Seq2[int, int] {
	log(tag)
	return func(yield func(int, int) bool) {
		defer log(tag + 1)
		for i := range xs {
			log(tag + 2)
			if !yield(i, xs[i]) {
				log(tag + 3)
				break
			}
		}
	}
}
func Run(xs []int, trigger, mode int, log func(int), fail func()) int {
	total := 0
	defer log(1)
	pos := 0
outer:
	for i, x := range sequence(xs, 10, log) {
		defer log(100 + i)
		for j, y := range sequence(xs, 20, log) {
			defer log(200 + i*10 + j)
			total += x + y
			pos++
			if pos == trigger+1 {
				if mode == 0 {
					break
				}
				if mode == 1 {
					continue
				}
				if mode == 2 {
					break outer
				}
				if mode == 3 {
					continue outer
				}
				if mode == 4 {
					return total
				}
				if mode == 5 {
					fail()
				}
				if mode == 6 {
					goto done
				}
			}
			log(30)
		}
		log(40)
	}
	log(50)
done:
	log(60)
	return total
}
`
	const comparison = `package control_test

import (
	"reflect"
	"slices"
	"testing"
	g "upstream-go-range-control.test"
	r "upstream-go-range-control.test/reference"
)

type result struct {
	value   int
	failure any
	trace   []int
}

func observe(run func([]int, int, int, func(int), func()) int, xs []int, trigger, mode int) (o result) {
	defer func() { o.failure = recover() }()
	log := func(n int) { o.trace = append(o.trace, n) }
	o.value = run(slices.Clone(xs), trigger, mode, log, func() { panic("stop") })
	return
}
func TestExits(t *testing.T) {
	modes := []string{"break", "continue", "break outer", "continue outer", "return", "panic", "goto"}
	values := []int{5, -7, 0, 11}
	for n := 0; n <= len(values); n++ {
		xs := values[:n]
		check := func(pos, mode int, name string) {
			t.Helper()
			got := observe(g.Run, xs, pos, mode)
			want := observe(r.Run, xs, pos, mode)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("xs=%v trigger=%d exit=%s got %+v want %+v", xs, pos, name, got, want)
			}
		}
		check(-1, -1, "exhaust")
		for pos := 0; pos < n*n; pos++ {
			for mode, name := range modes {
				check(pos, mode, name)
			}
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "upstream-go-range-control.test", generated, reference, comparison)
}

package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

// Entering the next body bypasses its tests, even if the jump is labeled
// or the intervening body is default. Trace every test and cleanup, then
// interrupt each reachable evaluation to compare panic timing as well.
func TestUpstreamGo123SwitchTransfers(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "transfers.km")
	const source = `
export function Braces(n: int, mode: int, visit: (id: int) => int): int {
  defer visit(-1);
  let sum = 0;
  switch (visit(n)) {
    case visit(1), visit(2) {
      defer visit(-2);
      if (mode === 1) { goto first; }
      sum += visit(10);
      if (mode === 2) { goto second; }
      if (mode === 3) { break; }
      sum += visit(11);
      first: second: fallthrough;
    }
    default {
      sum += visit(20);
      if (mode === 1) { goto last; }
      if (mode === 2) { return sum; }
      sum += visit(21);
      last: fallthrough;
    }
    case visit(3), visit(4) {
      sum += visit(30);
    }
  }
  return sum + visit(40);
}

export function Colons(n: int, mode: int, visit: (id: int) => int): int {
  defer visit(-1);
  let sum = 0;
  switch (visit(n)) {
    case visit(1), visit(2):
      defer visit(-2);
      if (mode === 1) { goto first; }
      sum += visit(10);
      if (mode === 2) { goto second; }
      if (mode === 3) { break; }
      sum += visit(11);
      first: second: fallthrough;
    default:
      sum += visit(20);
      if (mode !== 1) {
        if (mode === 2) { return sum; }
        sum += visit(21);
      }
      // The colon form falls through here without an explicit branch.
    case visit(3), visit(4):
      sum += visit(30);
  }
  return sum + visit(40);
}

export function Classified(n: int): int {
  switch (n) {
    case 0 { goto next; next: fallthrough; }
    case 1 { return 7; }
    default { return 8; }
  }
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{path}, "transfers")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	const reference = `package reference

func Run(n, mode int, mark func(int) int) int {
	defer mark(-1)
	var total int
	switch mark(n) {
	case mark(1), mark(2):
		defer mark(-2)
		if mode == 1 {
			goto early
		}
		total += mark(10)
		if mode == 2 {
			goto late
		}
		if mode == 3 {
			break
		}
		total += mark(11)
	early:
	late:
		fallthrough
	default:
		total += mark(20)
		if mode == 1 {
			goto finish
		}
		if mode == 2 {
			return total
		}
		total += mark(21)
	finish:
		fallthrough
	case mark(3), mark(4):
		total += mark(30)
	}
	return total + mark(40)
}
func Classified(n int) int {
	switch n {
	case 0:
		goto enter
	enter:
		fallthrough
	case 1:
		return 7
	default:
		return 8
	}
}
`
	const comparison = `package transfers_test

import (
	"reflect"
	"testing"
	g "upstream-go-switch.test"
	r "upstream-go-switch.test/reference"
)

type observation struct {
	value   int
	trace   []int
	failure any
}
type run func(int, int, func(int) int) int

func observe(f run, n, mode, stop int) (o observation) {
	defer func() { o.failure = recover() }()
	o.value = f(n, mode, func(id int) int {
		o.trace = append(o.trace, id)
		if len(o.trace) == stop {
			panic(id)
		}
		return id
	})
	return
}
func TestTransfers(t *testing.T) {
	for n := 0; n <= 4; n++ {
		if got, want := g.Classified(n), r.Classified(n); got != want {
			t.Fatalf("classified(%d)=%d want %d", n, got, want)
		}
		modes := 4
		if n == 0 {
			modes = 3 // default without visiting the first body
		}
		if n > 2 {
			modes = 1 // last case does not inspect mode
		}
		for mode := 0; mode < modes; mode++ {
			normal := observe(r.Run, n, mode, 0)
			if normal.failure != nil {
				t.Fatalf("reference failed: %+v", normal)
			}
			for stop := 0; stop <= len(normal.trace); stop++ {
				want := observe(r.Run, n, mode, stop)
				for _, test := range []struct {
					name string
					f    run
				}{{"braces", g.Braces}, {"colons", g.Colons}} {
					got := observe(test.f, n, mode, stop)
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("%s tag=%d mode=%d stop=%d got %+v want %+v", test.name, n, mode, stop, got, want)
					}
				}
			}
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "upstream-go-switch.test", generated, reference, comparison)
}

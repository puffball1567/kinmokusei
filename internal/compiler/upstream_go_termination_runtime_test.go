package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

// Exercise terminating statements with finite inputs. Inject a panic at
// every position in the normal trace, including while unwinding defers.
func TestUpstreamGo123TerminationRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "terminal.km")
	const input = `function finish(n:int, note:(id:int)=>void):void {
  if (n <= 0) { goto done; }
  note(90);
  done:
}

export function Run(n:int, mode:int, note:(id:int)=>void):int {
  let sum = 0;
  defer note(-1);
  defer finish(n, note);
  if (mode === 0) {
    for {
      if (n <= 0) { return sum; }
      defer note(100 + n);
      sum += n;
      n--;
      note(n);
    }
  }
  if (mode === 1) {
    outer: for (let i = 0; ; i++) {
      if (i >= n) { return sum; }
      note(i);
      switch (i % 3) {
        case 0 { continue outer; }
        case 1 { break; }
        default { sum += i; }
      }
      note(20 + i);
      sum++;
    }
  }
  if (mode === 2) {
    again: if (n <= 0) { return sum; }
    note(n);
    sum += n;
    n--;
    goto again;
  }
  if (mode === 3) {
    retry: switch {
      case n <= 0 { return sum; }
      default { note(n); sum += n; n--; goto retry; }
    }
  }
  if (mode === 4) {
    waiting: select {
      default {
        if (n <= 0) { return sum; }
        note(n);
        sum += n;
        n--;
        goto waiting;
      }
    }
  }
  for (;;) {
    if (n <= 0) { return sum; }
    if (n % 2 === 0) { goto next; }
    sum += n;
    next:;
    note(sum);
    n--;
  }
}
`
	if err := os.WriteFile(path, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{path}, "terminal")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	const reference = `package reference

func finish(n int, note func(int)) {
	if n > 0 {
		note(90)
	}
}

func Run(n, mode int, note func(int)) int {
	defer note(-1)
	defer finish(n, note)
	sum := 0
	switch mode {
	case 0:
		for ; n > 0; n-- {
			defer note(100 + n)
			sum += n
			note(n - 1)
		}
	case 1:
		for i := 0; i < n; i++ {
			note(i)
			if i%3 == 0 {
				continue
			}
			if i%3 == 2 {
				sum += i
			}
			note(20 + i)
			sum++
		}
	case 2, 3, 4:
		for ; n > 0; n-- {
			note(n)
			sum += n
		}
	default:
		for ; n > 0; n-- {
			if n%2 != 0 {
				sum += n
			}
			note(sum)
		}
	}
	return sum
}
`
	const comparison = `package terminal_test

import (
	"reflect"
	"testing"

	g "upstream-go-termination.test"
	r "upstream-go-termination.test/reference"
)

type observation struct {
	value   int
	trace   []int
	failure any
}

func observe(run func(int, int, func(int)) int, n, mode, stop int) (o observation) {
	defer func() { o.failure = recover() }()
	o.value = run(n, mode, func(id int) {
		o.trace = append(o.trace, id)
		if len(o.trace) == stop {
			panic(id)
		}
		if len(o.trace) > 500 {
			panic("runaway loop")
		}
	})
	return
}

func TestTraces(t *testing.T) {
	for n := -1; n <= 8; n++ {
		for mode := 0; mode < 6; mode++ {
			normal := observe(r.Run, n, mode, 0)
			if normal.failure != nil {
				t.Fatalf("reference failed: %+v", normal)
			}
			for stop := 0; stop <= len(normal.trace); stop++ {
				got, want := observe(g.Run, n, mode, stop), observe(r.Run, n, mode, stop)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("n=%d mode=%d stop=%d: got %+v want %+v", n, mode, stop, got, want)
				}
			}
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "upstream-go-termination.test", generated, reference, comparison)
}

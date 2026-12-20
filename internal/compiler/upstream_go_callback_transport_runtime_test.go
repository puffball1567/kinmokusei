package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

// Exercise channel direction inference from examples/functions.go with
// real operations. A single communication and default make every outcome
// deterministic, including on nil and unbuffered channels.
func TestUpstreamGo123CallbackTransportParity(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "transport.km")
	const source = `
function offer<T>(ch: GoSendChannel<T>, value: T, out: int[]): void {
  out[0]++;
  select {
    case ch <- value { out[1] = 1; }
    default { out[1] = 2; }
  }
}

function poll<T>(ch: GoReceiveChannel<T>, fallback: T, out: int[], save: (v: T) => void): void {
  out[0]++;
  select {
    case const [value, open] = <-ch {
      if (open) { out[1] = 3; save(value); }
      else { out[1] = 4; save(fallback); }
    }
    default { out[1] = 5; }
  }
}

function writeWith<T>(dest: GoSendChannel<T>, x: T, out: int[],
                      send: (c: GoSendChannel<T>, v: T, log: int[]) => void): void {
  send(dest, x, out);
}

function readWith<T>(source: GoReceiveChannel<T>, x: T, out: int[], save: (v: T) => void,
                     read: (c: GoReceiveChannel<T>, v: T, log: int[], store: (v: T) => void) => void): void {
  read(source, x, out, save);
}

export function Probe(ch: GoChannel<int>, n: int, send: boolean, form: int, out: int[]): void {
  const save = (value: int): void => { out[2] = value; };
  const argument = (): int => { out[3]++; return n; };
  if (form === 0) {
    if (send) { writeWith(ch, argument(), out, offer); }
    else { readWith(ch, argument(), out, save, poll); }
  } else if (form === 1) {
    if (send) { defer writeWith(ch, argument(), out, offer); }
    else { defer readWith(ch, argument(), out, save, poll); }
    out[4] = 1;
  } else {
    if (send) {
      const task = go writeWith(ch, argument(), out, offer);
      out[4] = 2;
      await task;
    } else {
      const task = go readWith(ch, argument(), out, save, poll);
      out[4] = 2;
      await task;
    }
  }
  out[5] = out[0];
  out[4] = 3;
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{path}, "transport")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	const reference = `package reference

func trySend[T any](target chan<- T, x T, trace []int) {
	trace[0]++
	select {
	case target <- x:
		trace[1] = 1
	default:
		trace[1] = 2
	}
}

func tryRead[T any](source <-chan T, missing T, trace []int, save func(T)) {
	trace[0]++
	select {
	case v, ok := <-source:
		if !ok {
			trace[1] = 4
			save(missing)
			return
		}
		trace[1] = 3
		save(v)
	default:
		trace[1] = 5
	}
}

func Probe(ch chan int, n int, send bool, form int, trace []int) {
	value := func() int { trace[3]++; return n }
	work := func(x int) {
		if send {
			trySend(ch, x, trace)
			return
		}
		tryRead(ch, x, trace, func(v int) { trace[2] = v })
	}
	switch form {
	case 0:
		work(value())
	case 1:
		defer work(value())
		trace[4] = 1
	default:
		done := make(chan any, 1)
		go func(x int) {
			defer func() { done <- recover() }()
			work(x)
		}(value())
		trace[4] = 2
		if failure := <-done; failure != nil {
			panic(failure)
		}
	}
	trace[5] = trace[0]
	trace[4] = 3
}
`
	const comparison = `package transport_test

import (
	"fmt"
	"testing"
	g "upstream-go-callback-transport.test"
	r "upstream-go-callback-transport.test/reference"
)

type observation struct {
	trace   [6]int
	failure string
	buffer  [2]int
	count   int
	closed  bool
}

func observe(f func(chan int, int, bool, int, []int), capacity, initial int, closed, send bool, form, n int) (o observation) {
	var ch chan int
	if capacity >= 0 {
		ch = make(chan int, capacity)
		for i := 0; i < initial; i++ {
			ch <- 40 + i
		}
		if closed {
			close(ch)
		}
	}
	defer func() {
		if p := recover(); p != nil {
			o.failure = fmt.Sprintf("%T: %v", p, p)
		}
		for {
			select {
			case v, ok := <-ch:
				if !ok {
					o.closed = true
					return
				}
				o.buffer[o.count] = v
				o.count++
			default:
				return
			}
		}
	}()
	f(ch, n, send, form, o.trace[:])
	return
}

func TestTransport(t *testing.T) {
	var cases, closedSends int
	for capacity := -1; capacity <= 2; capacity++ {
		for initial := 0; initial <= max(0, capacity); initial++ {
			for _, closed := range []bool{false, true} {
				if capacity < 0 && closed {
					continue
				}
				for _, send := range []bool{false, true} {
					for form := 0; form < 3; form++ {
						for _, n := range []int{-3, 0, 11} {
							got := observe(g.Probe, capacity, initial, closed, send, form, n)
							want := observe(r.Probe, capacity, initial, closed, send, form, n)
							cases++
							if want.failure != "" {
								closedSends++
							}
							if (want.failure != "") != (send && closed) {
								t.Fatalf("unexpected reference outcome: %+v", want)
							}
							if got != want {
								t.Fatalf("capacity=%d initial=%d closed=%v send=%v form=%d n=%d: got %+v want %+v", capacity, initial, closed, send, form, n, got, want)
							}
						}
					}
				}
			}
		}
	}
	// 13 channel states, 6 of them closed. Only sends on closed channels panic.
	if cases != 234 || closedSends != 54 {
		t.Fatalf("ran %d cases, %d closed sends", cases, closedSends)
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "upstream-go-callback-transport.test", generated, reference, comparison)
}

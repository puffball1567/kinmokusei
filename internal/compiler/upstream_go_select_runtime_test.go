package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123SelectRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "selection.km")
	const source = `
export function SelectProbe(input: GoReceiveChannel<int>, output: GoSendChannel<int>, target: int[], trace: *int): int {
  const mark = (digit: int): void => { *trace = *trace * 10 + digit; };
  const receiveFrom = (): GoReceiveChannel<int> => { mark(1); return input; };
  const sendTo = (): GoSendChannel<int> => { mark(2); return output; };
  const payload = (): int => { mark(3); return 27; };
  const index = (): int => { mark(4); return 0; };
  let open = false;
  select {
    case [target[index()], open] = <-receiveFrom() {
      mark(5);
      if (open) { return 1; }
      return 2;
    }
    case sendTo() <- payload() {
      mark(6);
      return 3;
    }
    default {
      mark(7);
      return 4;
    }
  }
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "upstreamselect")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("compile select comparison: %v %v", err, diagnostics)
	}

	const reference = `package reference

func SelectProbe(input <-chan int, output chan<- int, target []int, trace *int) int {
	record := func(digit int) { *trace = 10 * *trace + digit }
	receiver := func() <-chan int {
		record(1)
		return input
	}
	sender := func() chan<- int {
		record(2)
		return output
	}
	value := func() int {
		record(3)
		return 27
	}
	offset := func() int {
		record(4)
		return 0
	}
	var ok bool
	select {
	case target[offset()], ok = <-receiver():
		record(5)
		if !ok {
			return 2
		}
		return 1
	case sender() <- value():
		record(6)
		return 3
	default:
		record(7)
		return 4
	}
}
`

	const comparison = `package upstreamselect_test

import (
	"slices"
	"testing"

	g "upstream-go-select.test"
	r "upstream-go-select.test/reference"
)

type queueState string

const (
	absent queueState = "nil"
	empty queueState = "empty"
	buffered queueState = "buffered"
	closed queueState = "closed empty"
	closedBuffered queueState = "closed with data"
)

func queue(state queueState, value int) chan int {
	if state == absent {
		return nil
	}
	ch := make(chan int, 1)
	if state == buffered || state == closedBuffered {
		ch <- value
	}
	if state == closed || state == closedBuffered {
		close(ch)
	}
	return ch
}

type observation struct {
	branch, trace, stored int
	panicked bool
	unreadInput, pendingOutput int
	hasInput, hasOutput bool
}

type probe func(<-chan int, chan<- int, []int, *int) int

func run(test probe, in, out queueState, canStore, disableRecv, disableSend bool) (result observation) {
	input := queue(in, 13)
	output := queue(out, 19)
	receiveFrom, sendTo := input, output
	if disableRecv {
		receiveFrom = nil
	}
	if disableSend {
		sendTo = nil
	}
	var target []int
	if canStore {
		target = []int{-1}
	}
	defer func() {
		result.panicked = recover() != nil
		if canStore {
			result.stored = target[0]
		}
		if len(input) != 0 {
			result.unreadInput, result.hasInput = <-input
		}
		if len(output) != 0 {
			result.pendingOutput, result.hasOutput = <-output
		}
	}()
	result.branch = test(receiveFrom, sendTo, target, &result.trace)
	return
}

func TestSelection(t *testing.T) {
	for _, in := range []queueState{absent, empty, buffered, closed, closedBuffered} {
		for _, out := range []queueState{absent, empty, buffered, closed} {
			for _, canStore := range []bool{false, true} {
				got := run(g.SelectProbe, in, out, canStore, false, false)
				canReceive := in == buffered || in == closed || in == closedBuffered
				canSend := out == empty || out == closed
				var want []observation
				if canReceive && canSend {
					// Force each ready case independently in Go while preserving the
					// state of both backing channels. A closed send is ready to panic.
					want = []observation{
						run(r.SelectProbe, in, out, canStore, false, true),
						run(r.SelectProbe, in, out, canStore, true, false),
					}
				} else {
					want = []observation{run(r.SelectProbe, in, out, canStore, false, false)}
				}
				if !slices.Contains(want, got) {
					t.Errorf("input %s, output %s, valid target %t: got %+v, want one of %+v", in, out, canStore, got, want)
				}
			}
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "upstream-go-select.test", generated, reference, comparison)
}

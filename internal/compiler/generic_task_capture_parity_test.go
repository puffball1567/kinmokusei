package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

// Compare the phase of a panic as well as its value. A negative shift
// fails before launch. A callback or worker panic is observed at await.
// The caller and worker write disjoint slots until synchronization.
func TestGenericTaskCaptureParity(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "ops"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod": "module generic-task-capture.test\n\ngo 1.23\n",
		"ops/work.go": `package ops

type delta int8

func Input(n int) delta  { return delta(n) }
func Number(v delta) int { return int(v) }
func Step[T ~int8](v T) T {
	if v == -128 {
		panic("callback")
	}
	return v + 1
}
func Compute[T ~int8](log []int, x, change T, mode int, f func(T) T) T {
	log[2] = int(change)
	if mode == 1 {
		panic(int(x))
	}
	value := f(x + change)
	log[3] = int(value)
	if mode == 2 {
		panic("after write")
	}
	return value
}
func Store[T ~int8](log []int, x, change T, mode int, f func(T) T) {
	Compute(log, x, change, mode, f)
}
`,
		"entry.km": `import go ops from "generic-task-capture.test/ops";

export function Run(n: int, count: int, mode: int, store: boolean, log: int[]): int {
  let bits = count;
  const input = (): int => { log[0] = 10 * log[0] + 1; return n; };
  const shift = (): int => { log[0] = 10 * log[0] + 2; return bits; };
  if (store) {
    const write = go ops.Store(log, ops.Input(input()), 1 << shift(), mode, ops.Step);
    bits = 0;
    log[1] = 1;
    await write;
    log[1] = 2;
    return log[3];
  }
  const work = go ops.Compute(log, ops.Input(input()), 1 << shift(), mode, ops.Step);
  bits = 0;
  log[1] = 1;
  const result = await work;
  log[1] = 2;
  return ops.Number(result);
}
`,
	}
	for name, source := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	generated, diagnostics, err := EmitGo([]string{filepath.Join(root, "entry.km")}, "capture")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	const reference = `package reference

type amount int8
type outcome struct {
	value   amount
	failure any
}

func advance[T ~int8](x T) T {
	if x == -128 {
		panic("callback")
	}
	return x + 1
}

func launch[T ~int8](done chan<- outcome, trace []int, x, step T, mode int, next func(T) T) {
	var result outcome
	defer func() {
		result.failure = recover()
		done <- result
	}()
	trace[2] = int(step)
	if mode == 1 {
		panic(int(x))
	}
	result.value = amount(next(x + step))
	trace[3] = int(result.value)
	if mode == 2 {
		panic("after write")
	}
}

func Run(n, bits, mode int, store bool, trace []int) int {
	done := make(chan outcome, 1)
	read := func() amount { trace[0] = 10*trace[0] + 1; return amount(n) }
	shift := func() int { trace[0] = 10*trace[0] + 2; return bits }
	go launch(done, trace, read(), 1<<shift(), mode, advance)
	trace[1] = 1
	result := <-done
	if result.failure != nil {
		panic(result.failure)
	}
	trace[1] = 2
	if store {
		return trace[3]
	}
	return int(result.value)
}
`
	const comparison = `package capture_test

import (
	"fmt"
	g "generic-task-capture.test"
	r "generic-task-capture.test/reference"
	"testing"
)

type observation struct {
	trace   [4]int
	value   int
	failure string
}

func observe(run func(int, int, int, bool, []int) int, n, bits, mode int, store bool) (o observation) {
	o.trace = [4]int{0, 0, 999, 999}
	defer func() {
		if p := recover(); p != nil {
			o.failure = fmt.Sprintf("%T: %v", p, p)
		}
	}()
	o.value = run(n, bits, mode, store, o.trace[:])
	return
}

func TestCapture(t *testing.T) {
	var phases [3]int
	for _, n := range []int{-129, -128, -1, 0, 1, 126, 127, 128} {
		for _, bits := range []int{-1, 0, 1, 6, 7, 8, 9, 63, 64} {
			for mode := 0; mode < 3; mode++ {
				for _, store := range []bool{false, true} {
					got := observe(g.Run, n, bits, mode, store)
					want := observe(r.Run, n, bits, mode, store)
					// Synchronization records launch (1) and successful await (2).
					// Check the reference covers each phase independently.
					phase := want.trace[1]
					if (phase == 0) != (bits < 0) || (phase == 2) != (want.failure == "") || want.trace[0] != 12 {
						t.Fatalf("unexpected reference phase: n=%d bits=%d mode=%d store=%v: %+v", n, bits, mode, store, want)
					}
					phases[phase]++
					if got != want {
						t.Fatalf("n=%d shift=%d mode=%d store=%v: got %+v want %+v", n, bits, mode, store, got, want)
					}
				}
			}
		}
	}
	if phases[0] != 48 || phases[1] == 0 || phases[2] == 0 || phases[0]+phases[1]+phases[2] != 432 {
		t.Fatalf("incomplete launch, worker panic and success matrix: %v", phases)
	}
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "generic-task-capture.test", generated, reference, comparison, nil, nil)
}

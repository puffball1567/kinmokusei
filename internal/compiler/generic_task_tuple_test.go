package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// A multi-result producer must run once, synchronously. Only the generic
// consumer runs in the worker. Neither side exports the inferred types.
func TestGenericGoTaskTupleMatchesIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]string{
		"go.mod":         "module task-tuples.test\n\ngo 1.23\n",
		"units/units.go": "package units\n\ntype Count int\n",
		"lib/input.go": `package lib

import "task-tuples.test/units"

type amount int
type weight int
type receipt[T any] struct{ value T }

func Pair(n int) (amount, amount)          { return amount(n), amount(n + 1) }
func Three(n int) (amount, amount, amount) { return amount(n), 3, -4 }
func Mixed(n int) (amount, weight)         { return amount(n), 5 }
func Prefix(n int) (int, amount)           { return n, amount(n + 1) }
func External(n int) (units.Count, amount) { return units.Count(n), -2 }
func Add[T ~int](a, b T) T                 { return a + b }
func Wrap[T ~int](a, b T) receipt[T]       { return receipt[T]{a - b} }
func Merge[A, B ~int](a A, b B) receipt[B] { return receipt[B]{B(a)*2 + b} }
func Sum[T ~int](xs ...T) T {
	var s T
	for _, v := range xs {
		s += v
	}
	return s
}
func Tail[T ~int](a, b T, xs ...T) T {
	if xs == nil {
		return a - b
	}
	return a + b + Sum(xs...)
}
func Read[T ~int](v receipt[T]) int { return int(v.value) }
func Int(a amount) int              { return int(a) }

type Source struct{ base int }

func New(n int) Source { return Source{n} }
func (s Source) Values(note func(int)) (amount, amount) {
	note(1)
	return Pair(s.base)
}
func FailInput() (amount, amount) { panic(71) }
func FailWorker[T ~int](x, y T) T { panic(int(x + y)) }
func Publish[T ~int](x, y T) T    { messages <- int(x + y); return x }

var messages = make(chan int, 1)

func Receive() int { return <-messages }
`,
		"entry.km": `import go lib from "task-tuples.test/lib";

export function Values(n:int):int[] {
  const sum = go lib.Add(lib.Pair(n));
  const diff = go lib.Wrap(lib.Pair(n));
  const mixed = go lib.Merge(lib.Mixed(n));
  const prefix = go lib.Merge<int>(lib.Prefix(n));
  // Inferring the first type must not force an import of units.
  const external = go lib.Merge(lib.External(n));
  const pair = go lib.Sum(lib.Pair(n));
  const three = go lib.Sum(lib.Three(n));
  const none = go lib.Tail(lib.Pair(n));
  const tail = go lib.Tail(lib.Three(n));
  return [lib.Int(await sum),lib.Read(await diff),lib.Read(await mixed),
          lib.Read(await prefix),lib.Int(await pair),lib.Int(await three),
          lib.Int(await none),lib.Int(await tail),lib.Read(await external)];
}
export function Capture(n:int):int[] {
  let count=0;
  const source=():lib.Source=>{count++;return lib.New(n+count);};
  const task=go lib.Add(source().Values((step:int):void=>{count+=step;}));
  const snapshot=count;
  return [snapshot,lib.Int(await task),count];
}
export function Detached(n:int):int {
  const task=go lib.Publish(lib.Pair(n));
  detach task;
  return lib.Receive();
}
export function Failure(n:int, input:boolean, note:(id:int)=>void):int {
  note(0);
  if(input){
    const t=go lib.Add(lib.FailInput());
    note(1);
    return lib.Int(await t);
  }
  const t=go lib.FailWorker(lib.Pair(n));
  note(2);
  return lib.Int(await t);
}
`,
	}
	for name, contents := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	entry := []string{filepath.Join(root, "entry.km")}
	generated, ds, err := EmitGo(entry, "tuples")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap(entry, "tuples")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("mapped emission: %v %v", err, ds)
	}
	if bytes.Contains(generated, []byte("task-tuples.test/units")) {
		t.Fatal("tuple capture should not require the producer's transitive import")
	}
	for _, name := range []string{".amount", ".weight", ".receipt"} {
		if bytes.Contains(generated, []byte(name)) {
			t.Fatalf("private name %s in generated Go:\n%s", name, generated)
		}
	}
	const reference = `package reference

type amount int

func pair(n int) (amount, amount) { return amount(n), amount(n + 1) }
func sum[T ~int](values ...T) (s T) {
	for _, x := range values {
		s += x
	}
	return
}
func tail[T ~int](a, b T, xs ...T) T {
	if xs == nil {
		return a - b
	}
	return a + b + sum(xs...)
}
func Values(n int) []int {
	a, b := pair(n)
	return []int{int(a + b), int(a - b), 2*n + 5, 3*n + 1, int(sum(a, b)), sum(n, 3, -4), int(tail(a, b)), tail(n, 3, -4), 2*n - 2}
}
func Capture(n int) []int {
	count := 0
	source := func() int { count++; return n + count }
	values := func(base int) (amount, amount) { count++; return pair(base) }
	result := make(chan int, 1)
	go func(x, y amount) { result <- int(x + y) }(values(source()))
	snapshot := count
	return []int{snapshot, <-result, count}
}
func Detached(n int) int {
	messages := make(chan int, 1)
	go func(x, y amount) { messages <- int(x + y) }(pair(n))
	return <-messages
}
func Failure(n int, input bool, note func(int)) int {
	note(0)
	if input {
		panic(71)
	}
	failed := make(chan any, 1)
	go func(x, y amount) { defer func() { failed <- recover() }(); panic(int(x + y)) }(pair(n))
	note(2)
	panic(<-failed)
}
`
	const comparison = `package tuples_test

import (
	"reflect"
	g "task-tuples.test"
	r "task-tuples.test/reference"
	"testing"
)

func failure(f func(int, bool, func(int)) int, n int, input bool) (trace []int, cause any) {
	defer func() { cause = recover() }()
	f(n, input, func(id int) { trace = append(trace, id) })
	return
}
func TestForward(t *testing.T) {
	for n := -32; n <= 32; n++ {
		if got, want := g.Values(n), r.Values(n); !reflect.DeepEqual(got, want) {
			t.Fatalf("values %d: %v want %v", n, got, want)
		}
		if got, want := g.Capture(n), r.Capture(n); !reflect.DeepEqual(got, want) {
			t.Fatalf("capture %d: %v want %v", n, got, want)
		}
		if got, want := g.Detached(n), r.Detached(n); got != want {
			t.Fatalf("detach %d: %v want %v", n, got, want)
		}
		for _, input := range []bool{false, true} {
			events, got := failure(g.Failure, n, input)
			expected, want := failure(r.Failure, n, input)
			if want == nil || got != want || !reflect.DeepEqual(events, expected) {
				t.Fatalf("failure %d %t: %v %v want %v %v", n, input, events, got, expected, want)
			}
		}
	}
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "task-tuples.test", generated, reference, comparison, nil, nil)
}

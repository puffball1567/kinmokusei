package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Go converts arguments to the chosen interface before the worker starts.
// The dynamic value, including a typed nil, must survive that conversion.
func TestGenericGoTaskInterfaceInputsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]string{
		"go.mod": "module task-interfaces.test\n\ngo 1.23\n",
		"lib/input.go": `package lib

type amount int
type Reading interface{ Value() int }

func (a amount) Value() int              { return int(a) }
func Secret(n int) amount                { return amount(n) }
func Number(n amount) int                { return int(n) }
func Pair(n int) (amount, amount)        { return amount(n), amount(n + 1) }
func Triple(n int) (amount, amount, int) { return amount(n), amount(n + 1), n - 3 }
func Missing(n int) (amount, *amount)    { return amount(n), nil }

type failure struct{}

func (*failure) Error() string       { return "failed" }
func Issue(n int) (amount, *failure) { return amount(n), nil }
func Status[T ~int](x T, err error) T {
	if err == nil {
		return x
	}
	if v, ok := err.(*failure); ok && v == nil {
		return x - 1
	}
	panic("unexpected error")
}
func Inspect[T ~int](x T, item interface{ Value() int }) T { return x - T(item.Value()) }
func Plain[T ~int](x, y T) T                               { return x + y }
func Apply[T ~int](x T, y any) T {
	switch v := y.(type) {
	case nil:
		return x + 1
	case *amount:
		if v == nil {
			return x + 2
		}
	case amount:
		return x + T(v)*3
	case int:
		return x + T(v)*4
	}
	panic("unexpected dynamic type")
}
func Before[T ~int](v Reading, x T) T                 { return x - T(v.Value()) }
func After[T ~int](x T, v Reading) T                  { return x + T(v.Value()) }
func Around[T ~int](before Reading, x T, after any) T { return x + T(before.Value()) - T(after.(int)) }
func Many[T ~int](x T, vs ...any) T {
	for _, v := range vs {
		x = Apply(x, v)
	}
	return x
}
func Prefix[A, B ~int](x A, y B, v any) B   { return B(x) + Apply(y, v) }
func Twice[T ~int](x T) T                   { return x * 2 }
func Use[T ~int](x T, f func(T) T, v any) T { return Apply(f(x), v) }
`,
		"entry.km": `import go lib from "task-interfaces.test/lib";
export function Run(n:int):int[] {
  const x=lib.Secret(n);
  const a=go lib.Apply(lib.Pair(n));
  const b=go lib.Before(lib.Pair(n));
  const c=go lib.After(lib.Pair(n));
  const d=go lib.Around(lib.Triple(n));
  const e=go lib.Many(lib.Triple(n));
  const f=go lib.Apply(lib.Missing(n));
  const g=go lib.Apply(x,n);
  const h=go lib.Apply(x,nil);
  const i=go lib.Before(x,x);
  const j=go lib.Many(x,n,x,nil);
  const k=go lib.Prefix<int>(n,x,x);
  const l=go lib.Use(x,lib.Twice,n);
  const m=go lib.Plain(lib.Pair(n));
  const status=go lib.Status(lib.Issue(n));
  const inspect=go lib.Inspect(lib.Pair(n));
  const raw=go lib.Inspect(x,lib.Secret(n+2));
  return [lib.Number(await a),lib.Number(await b),lib.Number(await c),
    lib.Number(await d),lib.Number(await e),lib.Number(await f),
    lib.Number(await g),lib.Number(await h),lib.Number(await i),
    lib.Number(await j),lib.Number(await k),lib.Number(await l),lib.Number(await m),
    lib.Number(await status),lib.Number(await inspect),lib.Number(await raw)];
}
export function Order(n:int):int[] {
  let count=0;
  const next=():int=>{count++;return n+count;};
  const pair=go lib.Apply(lib.Pair(next()));
  const direct=go lib.Apply(lib.Secret(next()),next());
  const snapshot=count;
  return [snapshot,lib.Number(await pair),lib.Number(await direct),count];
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
	generated, ds, err := EmitGo(entry, "inputs")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap(entry, "inputs")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("mapped emission: %v %v", err, ds)
	}
	if bytes.Contains(generated, []byte(".amount")) {
		t.Fatalf("private type leaked into generated Go:\n%s", generated)
	}
	const reference = `package reference

type count int

func (c count) Value() int { return int(c) }

type reading interface{ Value() int }

func pair(n int) (count, count) { return count(n), count(n + 1) }
func delta(v any) int {
	switch n := v.(type) {
	case nil:
		return 1
	case *count:
		if n == nil {
			return 2
		}
	case count:
		return 3 * int(n)
	case int:
		return 4 * n
	}
	panic("unexpected input")
}
func apply[T ~int](x T, v any) T      { return x + T(delta(v)) }
func before[T ~int](a reading, b T) T { return b - T(a.Value()) }
func after[T ~int](a T, b reading) T  { return a + T(b.Value()) }
func sum[T ~int](x T, vs ...any) T {
	for _, v := range vs {
		x += T(delta(v))
	}
	return x
}

type problem struct{}

func (*problem) Error() string { return "problem" }
func status[T ~int](x T, err error) T {
	if err != nil {
		return x - 1
	}
	return x
}
func Run(n int) []int {
	x, y := pair(n)
	var ptr *count
	return []int{int(apply(pair(n))), int(before(pair(n))), int(after(pair(n))),
		int(y) + x.Value() - (n - 3), int(sum(x, y, n-3)), int(apply(x, ptr)),
		int(apply(x, n)), int(apply(x, nil)), int(before(x, x)),
		int(sum(x, n, x, nil)), n + int(apply(x, x)), int(apply(2*x, n)), int(x + y),
		int(status(x, (*problem)(nil))), int(before(y, x)), int(before(count(n+2), x))}
}
func Order(n int) []int {
	calls := 0
	next := func() int { calls++; return n + calls }
	first, second := make(chan int, 1), make(chan int, 1)
	go func(x count, v any) { first <- int(apply(x, v)) }(pair(next()))
	go func(x count, v any) { second <- int(apply(x, v)) }(count(next()), next())
	atLaunch := calls
	return []int{atLaunch, <-first, <-second, calls}
}
`
	const comparison = `package inputs_test

import (
	"reflect"
	g "task-interfaces.test"
	r "task-interfaces.test/reference"
	"testing"
)

func TestInputs(t *testing.T) {
	for n := -32; n <= 32; n++ {
		got, want := g.Run(n), r.Run(n)
		if len(got) != len(want) {
			t.Fatalf("n=%d: %v want %v", n, got, want)
		}
		for i, v := range got {
			if v != want[i] {
				t.Fatalf("n=%d case=%d: %d want %d", n, i, v, want[i])
			}
		}
		if got, want := g.Order(n), r.Order(n); !reflect.DeepEqual(got, want) {
			t.Fatalf("n=%d: %v want %v", n, got, want)
		}
	}
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "task-interfaces.test", generated, reference, comparison, nil, nil)
}

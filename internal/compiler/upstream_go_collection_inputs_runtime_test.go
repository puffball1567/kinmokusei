package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123CollectionInputsRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "inputs.km")
	const km = `
type Buffer = distinct byte[];
alias Transform = (n:int)=>int;
function id<T>(x:T):T { return x; }
constraint Slice<E> = ~E[];

function extend<E,S extends Slice<E>>(dst:S, v:E):S {
  const base = append(dst, nil...);
  return append(base, [v, v]...);
}

export function Grow(input:byte[], mode:int, shift:int, trace:(v:int)=>void):byte[] {
  const dst = ():Buffer => { trace(0); return Buffer(input); };
  const next = (x:int):byte => { trace(x); return byte(x); };
  if (mode == 0) { return append(dst(), nil...); }
  if (mode == 1) { return append(dst(), []...); }
  if (mode == 2) { return append(dst(), [next(1), next(2), 1 << shift, 255]...); }
  return extend<byte,Buffer>(dst(), next(3));
}

export function Write(input:byte[], mode:int, shift:int, trace:(v:int)=>void):int {
  const dst = ():Buffer => { trace(0); return Buffer(input); };
  const next = (x:int):byte => { trace(x); return byte(x); };
  if (mode == 0) { return copy(dst(), []); }
  if (mode == 1) { return copy(dst(), [next(1), 1 << shift, next(2), 255]); }
  return copy(dst(), [0, 128, 255]);
}

class Reading {
  constructor(public value:int) {}
  public virtual function read():int { return this.value; }
}
class Double extends Reading {
  constructor(n:int) { super(n); }
  public override function read():int { return this.value*2; }
}
export function Objects(n:int):int[] {
  const base:Reading[] = [];
  const shared = new Double(n);
  const rows = append(base, [shared, new Reading(n)]...);
  const first = rows[0].read();
  copy(rows, [new Reading(n+1), shared]);
  shared.value = n+2;
  return [first,rows[0].read(),rows[1].read()];
}

export function Mixed(n:int):interface{}[] {
  const xs:interface{}[] = [];
  const items = append(xs,[nil, n, n < 0, byte(255)]...);
  copy(items,[n > 0, nil]);
  return items;
}

export function Call(n:int):int[] {
  const fs:Transform[] = [];
  const more = append(fs,[id, (x)=>x+n]...);
  const first = more[0](n);
  const second = more[1](n);
  copy(more,[(x)=>x-1,id]);
  return [first,second,more[0](n),more[1](n)];
}
`
	if err := os.WriteFile(path, []byte(km), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{path}, "inputs")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap([]string{path}, "inputs")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("mapped emission: %v %v", err, ds)
	}

	const reference = `package reference

type buffer []byte

func extend[S ~[]E, E any](s S, x E) S { return append(append(s, nil...), []E{x, x}...) }

func Grow(input []byte, mode, shift int, trace func(int)) []byte {
	dst := func() buffer { trace(0); return buffer(input) }
	next := func(x int) byte { trace(x); return byte(x) }
	switch mode {
	case 0:
		return append(dst(), nil...)
	case 1:
		return append(dst(), []byte{}...)
	case 2:
		return append(dst(), []byte{next(1), next(2), 1 << shift, 255}...)
	}
	return extend(dst(), next(3))
}

func Write(input []byte, mode, shift int, trace func(int)) int {
	dst := func() buffer { trace(0); return buffer(input) }
	next := func(x int) byte { trace(x); return byte(x) }
	switch mode {
	case 0:
		return copy(dst(), []byte{})
	case 1:
		// Sequence the shift explicitly. Go may run the next function
		// call before a negative shift panics in a composite literal.
		out := dst()
		first := next(1)
		var shifted byte = 1 << shift
		return copy(out, []byte{first, shifted, next(2), 255})
	}
	return copy(dst(), []byte{0, 128, 255})
}

type reading interface{ read() int }
type scalar int
type double int

func (x scalar) read() int  { return int(x) }
func (x *double) read() int { return 2 * int(*x) }

func Objects(n int) []int {
	x := double(n)
	rows := append([]reading{}, []reading{&x, scalar(n)}...)
	first := rows[0].read()
	copy(rows, []reading{scalar(n + 1), &x})
	x += 2
	return []int{first, rows[0].read(), rows[1].read()}
}

func Mixed(n int) []any {
	values := append([]any{}, []any{nil, n, n < 0, byte(255)}...)
	copy(values, []any{n > 0, nil})
	return values
}
func id[T any](x T) T { return x }
func Call(n int) []int {
	funcs := append([]func(int) int{}, []func(int) int{id[int], func(x int) int { return x + n }}...)
	a, b := funcs[0](n), funcs[1](n)
	copy(funcs, []func(int) int{func(x int) int { return x - 1 }, id[int]})
	return []int{a, b, funcs[0](n), funcs[1](n)}
}
`
	const comparison = `package inputs_test

import (
	g "collection-inputs.test"
	r "collection-inputs.test/reference"
	"reflect"
	"testing"
)

type outcome struct {
	result   []byte
	storage  []byte
	capacity int
	written  int
	trace    []int
	failure  string
}

func observe(grow func([]byte, int, int, func(int)) []byte, write func([]byte, int, int, func(int)) int, size, spare, mode, shift int) (out outcome) {
	var input []byte
	if size >= 0 {
		input = make([]byte, size, size+spare)
		for i := range input {
			input[i] = byte(i + 11)
		}
	}
	out.storage = input[:cap(input)]
	defer func() {
		if cause := recover(); cause != nil {
			out.failure = cause.(error).Error()
		}
	}()
	note := func(x int) { out.trace = append(out.trace, x) }
	if mode < 4 {
		out.result = grow(input, mode, shift, note)
		out.capacity = cap(out.result)
		if len(out.result) > 0 {
			out.result[0] ^= 0x80
		}
	} else {
		out.written = write(input, mode-4, shift, note)
	}
	return
}
func TestTransfers(t *testing.T) {
	for _, size := range []int{-1, 0, 1, 3, 4, 7} {
		for _, spare := range []int{0, 2, 5} {
			if size < 0 && spare != 0 {
				continue
			}
			for mode := 0; mode < 7; mode++ {
				shifts := []int{0}
				if mode == 2 || mode == 5 {
					shifts = []int{-1, 0, 1, 7, 8, 63, 64}
				}
				for _, shift := range shifts {
					got := observe(g.Grow, g.Write, size, spare, mode, shift)
					want := observe(r.Grow, r.Write, size, spare, mode, shift)
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("size=%d spare=%d mode=%d shift=%d: %#v want %#v", size, spare, mode, shift, got, want)
					}
				}
			}
		}
	}
}
func TestElements(t *testing.T) {
	for n := -32; n <= 32; n++ {
		if got, want := g.Objects(n), r.Objects(n); !reflect.DeepEqual(got, want) {
			t.Fatalf("objects %d: %v want %v", n, got, want)
		}
		if got, want := g.Mixed(n), r.Mixed(n); !reflect.DeepEqual(got, want) {
			t.Fatalf("mixed %d: %v want %v", n, got, want)
		}
		if got, want := g.Call(n), r.Call(n); !reflect.DeepEqual(got, want) {
			t.Fatalf("callbacks %d: %v want %v", n, got, want)
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "collection-inputs.test", generated, reference, comparison)
}

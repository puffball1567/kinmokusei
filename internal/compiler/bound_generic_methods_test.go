package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBoundGenericMethodValuesMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	sources := map[string]string{
		"models.km": `
import go errors from "errors";

export struct Counter<T> {
  public value: T;
  public function read<U>(marker: U): (T, U) { return this.value, marker; }
  public pointer function set<U>(value: T, marker: U): U {
    this.value = value;
    return marker;
  }
}

export struct Plain {
  public value: int;
  public function read<U>(ignored: U): int { return this.value; }
}

export class Base<T> {
  constructor(protected value: T) {}
  public function read<U>(ignored: U): T { return this.value; }
  public function first<U>(...values: U[]): Result<U> {
    if (len(values) == 0) { return fail(errors.New("empty")); }
    return ok(values[0]);
  }
  public function identity<U>(value: U): U { return value; }
}
`,
		"entry.km": `
import { Base, Counter, Plain } from "./models";

class Child extends Base<int> {
  constructor(value: int) { super(value); }
  public function handler(): (...values: int[]) => Result<int> { return super.first<int>; }
}

export class Item { constructor(public amount: int) {} }
struct Envelope { *Counter<int>; }

export function Capture(): int[] {
  let counter = Counter<int>{value: 3};
  const read = counter.read[int];
  const pointer = &counter;
  const copied = pointer.read<int>;
  const set: (value: int, marker: int) => int = counter.set;
  const marker = set(7, 11);
  const [before, first] = read(13);
  const [alsoBefore, second] = copied(17);
  const wrapper = Envelope{Counter: pointer};
  const fromEmbedded = wrapper.set<int>;
  const promoted = fromEmbedded(19, counter.value);
  return [before, first, alsoBefore, second, marker, promoted, counter.value];
}

export function Inherited(): int[] {
  let count = 0;
  const make = (): Child => { count++; return new Child(5); };
  const same = make().read<int>;
  return [count, same(0), same(1), count];
}

export function Handler(): (...values: int[]) => Result<int> {
  return new Child(5).handler();
}

export function Callback(): (value: Item) => Item {
  return new Child(5).identity<Item>;
}

export function FromPointer(input: *Plain): (value: int) => int {
  return input.read<int>;
}

alias Read = (value: int) => int;
export function CapturedLength(input: *Plain): int {
  const width = len(copyArray[[1]Read]([input.read<int>]));
  const stored = &width;
  return *stored;
}

export function Expressions(): int[] {
  let counter = Counter<int>{value: 3};
  const read = Counter<int>.read<int>;
  const set: (receiver: *Counter<int>, value: int, marker: int) => int = (*Counter<int>).set;
  const p = &counter;
  const marker = set(p, 7, 11);
  const [current, returned] = read(counter, 13);
  const wrapped = Envelope{Counter: p};
  const changed = Envelope.set<int>(wrapped, 19, 17);
  const [finalValue, finalMarker] = Counter<int>.read(counter, 23);
  return [marker, current, returned, changed, finalValue, finalMarker];
}

export function InheritedExpression(): int {
  const read: (receiver: Child, ignored: int) => int = Child.read;
  return read(new Child(7), 0) + Child.read<int>(new Child(11), 0);
}

export function ExpressionFromPointer(): (receiver: *Plain, value: int) => int {
  return (*Plain).read<int>;
}

export function ExpandedExpression(values: int[]): Result<int> {
  return Base<int>.first(new Base<int>(0), values...);
}

export function ForwardExpression(): (int, int) {
  const arguments = (): (Counter<int>, int) => { return Counter<int>{value: 7}, 9; };
  return Counter<int>.read(arguments());
}
`,
	}
	for name, source := range sources {
		if err := os.WriteFile(filepath.Join(root, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	generated, diagnostics, err := EmitGo([]string{filepath.Join(root, "entry.km")}, "boundmethods")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	const reference = `package reference

import "errors"

type counter struct{ value int }
type envelope struct{ *counter }

func (c counter) read(marker int) (int, int) { return c.value, marker }
func (c *counter) set(value, marker int) int { c.value = value; return marker }

func Capture() []int {
	current := counter{value: 3}
	read := current.read
	pointer := &current
	copyRead := pointer.read
	set := current.set
	marker := set(7, 11)
	before, first := read(13)
	copyBefore, second := copyRead(17)
	promoted := (envelope{pointer}).set
	prior := promoted(19, current.value)
	return []int{before, first, copyBefore, second, marker, prior, current.value}
}

type base struct{ value int }
func (b *base) read(int) int { return b.value }
type child struct{ base }
func Inherited() []int {
	count := 0
	makeChild := func() *child { count++; return &child{base{value: 5}} }
	read := makeChild().read
	return []int{count, read(0), read(1), count}
}

func (b *base) first(values ...int) (int, error) {
	if len(values) == 0 { return 0, errors.New("empty") }
	return values[0], nil
}
func Handler() func(...int) (int, error) { return (&child{}).base.first }

type Item struct{ Amount int }
func Callback() func(*Item) *Item {
	return func(item *Item) *Item {
		if item == nil { panic("invalid item") }
		return item
	}
}

type Plain struct{ Value int }
func (p Plain) read(int) int { return p.Value }
func FromPointer(input *Plain) func(int) int { return input.read }
func CapturedLength(input *Plain) int {
	read := FromPointer(input)
	return len([1]func(int) int{read})
}

func Expressions() []int {
	current := counter{value: 3}
	read, set := counter.read, (*counter).set
	p := &current
	marker := set(p, 7, 11)
	readValue, returned := read(current, 13)
	changed := envelope.set(envelope{p}, 19, 17)
	finalValue, finalMarker := counter.read(current, 23)
	return []int{marker, readValue, returned, changed, finalValue, finalMarker}
}
func InheritedExpression() int {
	read := (*child).read
	return read(&child{base{value: 7}}, 0) + (*child).read(&child{base{value: 11}}, 0)
}
func ExpressionFromPointer() func(*Plain, int) int { return (*Plain).read }
func ExpandedExpression(values []int) (int, error) { return (*base).first(&base{}, values...) }
func ForwardExpression() (int, int) {
	makeArguments := func() (counter, int) { return counter{value: 7}, 9 }
	return counter.read(makeArguments())
}
`
	const comparison = `package boundmethods_test

import (
	"slices"
	"testing"

	g "bound-generic-methods.test"
	r "bound-generic-methods.test/reference"
)

func panics(call func()) (failed bool) {
	defer func() { failed = recover() != nil }()
	call()
	return false
}

func TestCaptures(t *testing.T) {
	if got, want := g.Capture(), r.Capture(); !slices.Equal(got, want) {
		t.Errorf("value snapshot and pointer sharing = %v, want %v", got, want)
	}
	if got, want := g.Inherited(), r.Inherited(); !slices.Equal(got, want) {
		t.Errorf("inherited receiver evaluation = %v, want %v", got, want)
	}
	value, reference := &g.Plain{Value: 4}, &r.Plain{Value: 4}
	got, want := g.FromPointer(value), r.FromPointer(reference)
	value.Value, reference.Value = 9, 9
	if got(0) != want(0) {
		t.Errorf("value receiver through pointer = %d, want %d", got(0), want(0))
	}
	if got, want := panics(func() { _ = g.FromPointer(nil) }), panics(func() { _ = r.FromPointer(nil) }); !got || got != want {
		t.Fatal("nil value-method receiver must panic at binding")
	}
	if got, want := g.CapturedLength(value), r.CapturedLength(reference); got != want {
		t.Errorf("length after capture = %d, want %d", got, want)
	}
	if got, want := panics(func() { g.CapturedLength(nil) }), panics(func() { r.CapturedLength(nil) }); !got || got != want {
		t.Fatal("a capture inside len must preserve receiver evaluation")
	}
}

func TestResultsAndBoundaries(t *testing.T) {
	got, want := g.Handler(), r.Handler()
	for _, values := range [][]int{nil, {7}, {12, 13}} {
		gotValue, gotErr := got(values...)
		wantValue, wantErr := want(values...)
		if gotValue != wantValue || (gotErr == nil) != (wantErr == nil) ||
			(gotErr != nil && wantErr != nil && gotErr.Error() != wantErr.Error()) {
			t.Fatalf("handler(%v) = %v, %v, want %v, %v", values, gotValue, gotErr, wantValue, wantErr)
		}
	}
	gotCallback, wantCallback := g.Callback(), r.Callback()
	a, b := g.NewItem(4), &r.Item{Amount: 4}
	if gotCallback(a) != a || wantCallback(b) != b {
		t.Fatal("bound callback lost identity")
	}
	if got, want := panics(func() { gotCallback(nil) }), panics(func() { wantCallback(nil) }); !got || got != want {
		t.Fatal("non-null contract must be checked on invocation")
	}
}

func TestMethodExpressions(t *testing.T) {
	if got, want := g.Expressions(), r.Expressions(); !slices.Equal(got, want) {
		t.Fatalf("receiver choice and mutation = %v, want %v", got, want)
	}
	if got, want := g.InheritedExpression(), r.InheritedExpression(); got != want {
		t.Fatalf("inherited expression = %d, want %d", got, want)
	}
	plain, reference := &g.Plain{Value: 4}, &r.Plain{Value: 4}
	read, wantRead := g.ExpressionFromPointer(), r.ExpressionFromPointer()
	plain.Value, reference.Value = 9, 9
	if got, want := read(plain, 0), wantRead(reference, 0); got != want {
		t.Fatalf("pointer projection = %d, want %d", got, want)
	}
	if got, want := panics(func(){ read(nil, 0) }), panics(func(){ wantRead(nil, 0) }); !got || got != want {
		t.Fatal("nil pointer should panic at invocation")
	}
	for _, values := range [][]int{nil, {7}, {12, 13}} {
		got, gotErr := g.ExpandedExpression(values)
		want, wantErr := r.ExpandedExpression(values)
		if got != want || (gotErr == nil) != (wantErr == nil) ||
			(gotErr != nil && wantErr != nil && gotErr.Error() != wantErr.Error()) {
			t.Fatalf("spread call = %d, %v, want %d, %v", got, gotErr, want, wantErr)
		}
	}
	gotValue, gotMarker := g.ForwardExpression()
	wantValue, wantMarker := r.ForwardExpression()
	if gotValue != wantValue || gotMarker != wantMarker {
		t.Fatalf("forwarded arguments = (%d, %d), want (%d, %d)", gotValue, gotMarker, wantValue, wantMarker)
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "bound-generic-methods.test", generated, reference, comparison)
}

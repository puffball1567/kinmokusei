package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecursiveComparableBoundsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "entry.km")
	input := `constraint Pointer<E> = comparable & ~*E;
constraint Array<E> = comparable & ~[1]E;
constraint Record<E> = comparable & Holder<E>;
constraint Wrapped<E> = comparable & Holder<*E>;
constraint SharedPointer<E,F> = comparable & ~*E & ~*F;
constraint SharedChannel<E,F> = comparable & ~GoChannel<E> & ~GoChannel<F>;
constraint SharedHolder<E,F> = comparable & Holder<*E> & Holder<*F>;
constraint SharedArray<E,F> = comparable & ~[2]E & ~[2]F;
constraint SharedRecord<E,F> = comparable & Holder<Holder<E>> & Holder<Holder<F>>;
constraint OrderedArray<E extends comparable> = SharedArray<E,E> & ~[2]E;
constraint OrderedRecord<E extends comparable> = SharedRecord<E,E>;
constraint ArrayOrInt<E> = ~[2]E | int;
constraint SharedArrayOrInt<E,F> = comparable & ArrayOrInt<E> & ArrayOrInt<F>;
constraint OnlyInt<E extends comparable> = SharedArrayOrInt<E,E> & int;
constraint IntThroughAlias<E extends comparable> = OnlyInt<E>;
constraint PointerChoices<E> = ~[2]E | ~*E;
constraint CheckedChoices<E> = comparable & PointerChoices<E>;
constraint NarrowPointer<E> = CheckedChoices<E> & ~*E;
constraint NestedPointer<E,F> = NarrowPointer<E> & ~*F;
constraint ComparablePointer<E> = comparable & ~*E;
constraint OpenPointer<E,F> = ComparablePointer<E> & ~*F;

export type Node = distinct *Nodes;
export type Nodes = distinct [1]Node;
export struct Holder<E> { public value: E; }
export type RecordNode = distinct *Holder<RecordNode>;
export struct Pair<P extends Pointer<S>, S extends Record<P>> { public value: S; }
export struct ValuePair<E extends comparable, A extends SharedArray<E,E>> {
  public value: A;
  public function same(other: A): boolean { return this.value === other; }
}
export type WrappedNode = distinct [1]Holder<*WrappedNode>;
export struct Nested<A extends Wrapped<B>, B extends Array<A>> {
  public value: B;
  public function same(other: B): boolean { return this.value === other; }
}

export function Equal<A extends Pointer<B>, B extends Array<A>>(a: B, b: B): boolean {
  return a === b;
}
export function Local(a: Nodes, b: Nodes): boolean {
  return Equal<Node>(a, b);
}
export function EqualRecord<P extends Pointer<S>, S extends Record<P>>(a: Pair<P, S>, b: Pair<P, S>): boolean {
  return a.value === b.value;
}
export function EqualSharedPointer<P extends SharedPointer<E,E>, E>(a: P, b: P): boolean {
  return a === b;
}
export function EqualSharedChannel<C extends SharedChannel<E,E>, E>(a: C, b: C): boolean {
  return a === b;
}
export function EqualSharedHolder<H extends SharedHolder<E,E>, E>(a: H, b: H): boolean {
  return a === b;
}
export function EqualSharedRecursive<P extends SharedPointer<S,S>, S extends Array<P>>(a: S, b: S): boolean {
  return a === b;
}
export function EqualSharedArray<E extends comparable, A extends SharedArray<E,E>>(a: A, b: A): boolean {
  return a === b;
}
export function EqualSharedRecord<E extends comparable, R extends SharedRecord<E,E>>(a: R, b: R): boolean {
  return a === b;
}
export function EqualOrderedArray<E extends comparable, A extends OrderedArray<E>>(a: A, b: A): boolean {
  return a === b;
}
export function EqualOrderedRecord<E extends comparable, R extends OrderedRecord<E>>(a: R, b: R): boolean {
  return a === b;
}
export function EqualOrderedPointerArray<A extends OrderedArray<*E>, E>(a: A, b: A): boolean {
  return a === b;
}
export function TwiceAfterComposition<E extends comparable, N extends IntThroughAlias<E>>(a: N): N {
  return a * 2;
}
export function EqualNestedPointer<E extends comparable, P extends NestedPointer<E,E>>(a: P, b: P): boolean {
  return a === b;
}
export function EqualOpenPointer<P extends OpenPointer<E,E>, E>(a: P, b: P): boolean {
  return a === b;
}
`
	if err := os.WriteFile(path, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "recursivebounds")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}

	reference := `package reference
type Pointer[E any] interface { comparable; ~*E }
type Array[E any] interface { comparable; ~[1]E }
type Record[E any] interface { comparable; Holder[E] }
type Wrapped[E any] interface { comparable; Holder[*E] }
type SharedPointer[E,F any] interface { comparable; ~*E; ~*F }
type SharedChannel[E,F any] interface { comparable; ~chan E; ~chan F }
type SharedHolder[E,F any] interface { comparable; Holder[*E]; Holder[*F] }
type SharedArray[E,F any] interface { comparable; ~[2]E; ~[2]F }
type SharedRecord[E,F any] interface { comparable; Holder[Holder[E]]; Holder[Holder[F]] }
type OrderedArray[E comparable] interface { SharedArray[E,E]; ~[2]E }
type OrderedRecord[E comparable] interface { SharedRecord[E,E] }
type ArrayOrInt[E any] interface { ~[2]E | int }
type SharedArrayOrInt[E,F any] interface { comparable; ArrayOrInt[E]; ArrayOrInt[F] }
type OnlyInt[E comparable] interface { SharedArrayOrInt[E,E]; int }
type IntThroughAlias[E comparable] interface { OnlyInt[E] }
type PointerChoices[E any] interface { ~[2]E | ~*E }
type CheckedChoices[E any] interface { comparable; PointerChoices[E] }
type NarrowPointer[E any] interface { CheckedChoices[E]; ~*E }
type NestedPointer[E,F any] interface { NarrowPointer[E]; ~*F }
type ComparablePointer[E any] interface { comparable; ~*E }
type OpenPointer[E,F any] interface { ComparablePointer[E]; ~*F }

type Node *Nodes
type Nodes [1]Node
type Holder[E any] struct { Value E }
type RecordNode *Holder[RecordNode]
type Pair[P Pointer[S], S Record[P]] struct { Value S }
type ValuePair[E comparable, A SharedArray[E,E]] struct { Value A }
type WrappedNode [1]Holder[*WrappedNode]
type Nested[A Wrapped[B], B Array[A]] struct { Value B }

func Equal[A Pointer[B], B Array[A]](a, b B) bool { return a == b }
func Local(a, b Nodes) bool { return Equal[Node](a, b) }
func EqualRecord[P Pointer[S], S Record[P]](a, b Pair[P, S]) bool {
	return a.Value == b.Value
}
func (value Nested[A, B]) Same(other B) bool { return value.Value == other }
func EqualSharedPointer[P SharedPointer[E,E], E any](a,b P) bool { return a==b }
func EqualSharedChannel[C SharedChannel[E,E], E any](a,b C) bool { return a==b }
func EqualSharedHolder[H SharedHolder[E,E], E any](a,b H) bool { return a==b }
func EqualSharedRecursive[P SharedPointer[S,S], S Array[P]](a,b S) bool { return a==b }
func EqualSharedArray[E comparable, A SharedArray[E,E]](a,b A) bool { return a==b }
func EqualSharedRecord[E comparable, R SharedRecord[E,E]](a,b R) bool { return a==b }
func EqualOrderedArray[E comparable, A OrderedArray[E]](a,b A) bool { return a==b }
func EqualOrderedRecord[E comparable, R OrderedRecord[E]](a,b R) bool { return a==b }
func EqualOrderedPointerArray[A OrderedArray[*E], E any](a,b A) bool { return a==b }
func TwiceAfterComposition[E comparable, N IntThroughAlias[E]](a N) N { return a*2 }
func EqualNestedPointer[E comparable, P NestedPointer[E,E]](a,b P) bool { return a==b }
func EqualOpenPointer[P OpenPointer[E,E], E any](a,b P) bool { return a==b }
func (pair ValuePair[E,A]) Same(other A) bool { return pair.Value==other }
`
	comparison := `package recursivebounds_test
import (
	"testing"
	g "recursive-comparable-bounds.test"
	r "recursive-comparable-bounds.test/reference"
)

func TestArray(t *testing.T) {
	generated := []g.Nodes{{nil}, {new(g.Nodes)}, {new(g.Nodes)}}
	reference := []r.Nodes{{nil}, {new(r.Nodes)}, {new(r.Nodes)}}
	for i := range generated {
		for j := range generated {
			want := r.Equal[r.Node](reference[i], reference[j])
			if got := g.Equal[g.Node](generated[i], generated[j]); got != want {
				t.Fatalf("exported comparison (%d, %d): got %v, want %v", i, j, got, want)
			}
			if got := g.Local(generated[i], generated[j]); got != r.Local(reference[i], reference[j]) {
				t.Fatalf("local comparison (%d, %d): got %v, want %v", i, j, got, want)
			}
		}
	}
}

func TestRecord(t *testing.T) {
	var left g.Pair[g.RecordNode, g.Holder[g.RecordNode]]
	var expectedLeft r.Pair[r.RecordNode, r.Holder[r.RecordNode]]
	right, expectedRight := left, expectedLeft
	right.Value.Value = new(g.Holder[g.RecordNode])
	expectedRight.Value.Value = new(r.Holder[r.RecordNode])
	if got, want := g.EqualRecord(left, right), r.EqualRecord(expectedLeft, expectedRight); got != want {
		t.Fatalf("distinct records: got %v, want %v", got, want)
	}
	if got, want := g.EqualRecord(right, right), r.EqualRecord(expectedRight, expectedRight); got != want {
		t.Fatalf("same record: got %v, want %v", got, want)
	}
}

func TestNestedRecord(t *testing.T) {
	left := g.Nested[g.Holder[*g.WrappedNode], g.WrappedNode]{}
	expectedLeft := r.Nested[r.Holder[*r.WrappedNode], r.WrappedNode]{}
	right := g.WrappedNode{{Value: new(g.WrappedNode)}}
	expectedRight := r.WrappedNode{{Value: new(r.WrappedNode)}}
	if got, want := left.Same(right), expectedLeft.Same(expectedRight); got != want {
		t.Fatalf("nested records: got %v, want %v", got, want)
	}
	left.Value, expectedLeft.Value = right, expectedRight
	if got, want := left.Same(right), expectedLeft.Same(expectedRight); got != want {
		t.Fatalf("same nested record: got %v, want %v", got, want)
	}
}

func TestSharedTypeParameters(t *testing.T) {
	left, right := []int{1}, []int{1}
	for _, candidate := range []*[]int{nil, &left, &right} {
		if got, want := g.EqualSharedPointer(&left, candidate), r.EqualSharedPointer(&left, candidate); got != want {
			t.Fatalf("pointer: got %v, want %v", got, want)
		}
		holder, other := g.Holder[*[]int]{Value: &left}, g.Holder[*[]int]{Value: candidate}
		expected, expectedOther := r.Holder[*[]int]{Value: &left}, r.Holder[*[]int]{Value: candidate}
		if got, want := g.EqualSharedHolder[g.Holder[*[]int], []int](holder, other), r.EqualSharedHolder[r.Holder[*[]int], []int](expected, expectedOther); got != want {
			t.Fatalf("pointer field: got %v, want %v", got, want)
		}
	}
	channel := make(chan []int)
	for _, candidate := range []chan []int{nil, channel, make(chan []int)} {
		if got, want := g.EqualSharedChannel(channel, candidate), r.EqualSharedChannel(channel, candidate); got != want {
			t.Fatalf("channel: got %v, want %v", got, want)
		}
	}
	var first g.Nodes
	var expectedFirst r.Nodes
	second, expectedSecond := g.Nodes{&first}, r.Nodes{&expectedFirst}
	if got, want := g.EqualSharedRecursive[g.Node](first, second), r.EqualSharedRecursive[r.Node](expectedFirst, expectedSecond); got != want {
		t.Fatalf("recursive array: got %v, want %v", got, want)
	}
}

func TestSharedValueParameters(t *testing.T) {
	type Named [2]int
	left := Named{1,2}
	for _, right := range []Named{{1,2}, {2,1}, {}} {
		if got, want := g.EqualSharedArray[int](left, right), r.EqualSharedArray[int](left, right); got != want {
			t.Fatalf("array: got %v, want %v", got, want)
		}
		if got, want := g.EqualOrderedArray[int](left, right), r.EqualOrderedArray[int](left, right); got != want {
			t.Fatalf("composed array: got %v, want %v", got, want)
		}
		gotPair := g.ValuePair[int,Named]{Value: left}
		wantPair := r.ValuePair[int,Named]{Value: left}
		if got, want := gotPair.Same(right), wantPair.Same(right); got != want {
			t.Fatalf("array field: got %v, want %v", got, want)
		}
	}
	record := g.Holder[g.Holder[int]]{Value: g.Holder[int]{Value: 7}}
	expected := r.Holder[r.Holder[int]]{Value: r.Holder[int]{Value: 7}}
	for _, value := range []int{0, 7, 9} {
		other := g.Holder[g.Holder[int]]{Value: g.Holder[int]{Value: value}}
		wantOther := r.Holder[r.Holder[int]]{Value: r.Holder[int]{Value: value}}
		if got, want := g.EqualSharedRecord[int](record, other), r.EqualSharedRecord[int](expected, wantOther); got != want {
			t.Fatalf("nested record: got %v, want %v", got, want)
		}
		if got, want := g.EqualOrderedRecord[int](record, other), r.EqualOrderedRecord[int](expected, wantOther); got != want {
			t.Fatalf("composed record: got %v, want %v", got, want)
		}
		if got, want := g.TwiceAfterComposition[int](value), r.TwiceAfterComposition[int](value); got != want {
			t.Fatalf("composed scalar: got %v, want %v", got, want)
		}
	}
	slice := []int{1}
	pointers := [2]*[]int{&slice, nil}
	otherPointers := [2]*[]int{nil, &slice}
	if got, want := g.EqualOrderedPointerArray(pointers, otherPointers), r.EqualOrderedPointerArray(pointers, otherPointers); got != want {
		t.Fatalf("array of pointers: got %v, want %v", got, want)
	}
}

func TestNestedComparableOperands(t *testing.T) {
	first, second := 1, 2
	for _, candidate := range []*int{nil, &first, &second} {
		if got, want := g.EqualNestedPointer[int](&first, candidate), r.EqualNestedPointer[int](&first, candidate); got != want {
			t.Fatalf("nested comparable pointer: got %v, want %v", got, want)
		}
	}
	firstSlice, secondSlice := []int{1}, []int{2}
	for _, candidate := range []*[]int{nil, &firstSlice, &secondSlice} {
		if got, want := g.EqualOpenPointer(&firstSlice, candidate), r.EqualOpenPointer(&firstSlice, candidate); got != want {
			t.Fatalf("open comparable pointer: got %v, want %v", got, want)
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "recursive-comparable-bounds.test", generated, reference, comparison)
}

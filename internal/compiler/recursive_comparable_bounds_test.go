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

export type Node = distinct *Nodes;
export type Nodes = distinct [1]Node;
export struct Holder<E> { public value: E; }
export type RecordNode = distinct *Holder<RecordNode>;
export struct Pair<P extends Pointer<S>, S extends Record<P>> { public value: S; }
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

type Node *Nodes
type Nodes [1]Node
type Holder[E any] struct { Value E }
type RecordNode *Holder[RecordNode]
type Pair[P Pointer[S], S Record[P]] struct { Value S }
type WrappedNode [1]Holder[*WrappedNode]
type Nested[A Wrapped[B], B Array[A]] struct { Value B }

func Equal[A Pointer[B], B Array[A]](a, b B) bool { return a == b }
func Local(a, b Nodes) bool { return Equal[Node](a, b) }
func EqualRecord[P Pointer[S], S Record[P]](a, b Pair[P, S]) bool {
	return a.Value == b.Value
}
func (value Nested[A, B]) Same(other B) bool { return value.Value == other }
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
`
	runGeneratedGoDifferentialTest(t, root, "recursive-comparable-bounds.test", generated, reference, comparison)
}

package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecursiveArrayNominalConstraintsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "entry.km")
	input := `
export struct Node<E extends comparable> { public next:*E; public stamp:int; }
export struct Level<E extends comparable> { public item:Node<E>; }
constraint Alternatives<E extends comparable> = ~[1]E | ~[2]Level<E>;
constraint Slots<E extends comparable> = comparable & Alternatives<E>;
export function EqualSlots<T extends Slots<T>>(left:T,right:T):boolean {
  return left===right;
}
export function StampAt<T extends Slots<T>>(value:T,index:int):int {
  return value[index].item.stamp;
}
export function PointsAt<T extends Slots<T>>(value:T,target:*T):boolean {
  return value[1].item.next===target;
}
export struct Saved<T extends Slots<T>> {
  public value:T;
  public function equal(other:T):boolean { return EqualSlots(this.value,other); }
}
`
	if err := os.WriteFile(path, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "recursivearraynominal")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	reference := `package reference
type Node[E comparable] struct { Next *E; Stamp int }
type Level[E comparable] struct { Item Node[E] }
type Slots[E comparable] interface { ~[2]Level[E] }
func EqualSlots[T Slots[T]](left,right T) bool { return left==right }
func StampAt[T Slots[T]](value T,index int) int { return value[index].Item.Stamp }
func PointsAt[T Slots[T]](value T,target *T) bool { return value[1].Item.Next==target }
type Saved[T Slots[T]] struct { Value T }
func (s Saved[T]) Equal(other T) bool { return EqualSlots(s.Value,other) }
`
	comparison := `package recursivearraynominal_test
import (
  "testing"
  g "recursive-array-struct.test"
  r "recursive-array-struct.test/reference"
)
type Generated [2]g.Level[Generated]
type Reference [2]r.Level[Reference]

func TestExternalGoCaller(t *testing.T) {
  var left, right Generated
  var wantLeft, wantRight Reference
  left[1].Item = g.Node[Generated]{Next:&right,Stamp:7}
  wantLeft[1].Item = r.Node[Reference]{Next:&wantRight,Stamp:7}
  for index := range left {
    if got, want := g.StampAt(left,index), r.StampAt(wantLeft,index); got != want {
      t.Fatalf("StampAt(%d) = %v, want %v",index,got,want)
    }
  }
  targets, referenceTargets := []*Generated{nil,&right,&left}, []*Reference{nil,&wantRight,&wantLeft}
  for i, target := range targets {
    if got, want := g.PointsAt(left,target), r.PointsAt(wantLeft,referenceTargets[i]); got != want {
      t.Fatalf("case %d: PointsAt = %v, want %v",i,got,want)
    }
  }
  values, referenceValues := []Generated{left,right}, []Reference{wantLeft,wantRight}
  for i, value := range values {
    if got, want := g.EqualSlots(left,value), r.EqualSlots(wantLeft,referenceValues[i]); got != want {
      t.Fatalf("case %d: EqualSlots = %v, want %v",i,got,want)
    }
    if got, want := (g.Saved[Generated]{Value:left}).Equal(value), (r.Saved[Reference]{Value:wantLeft}).Equal(referenceValues[i]); got != want {
      t.Fatalf("case %d: Saved.Equal = %v, want %v",i,got,want)
    }
  }
}
`
	runGeneratedGoDifferentialTest(t, root, "recursive-array-struct.test", generated, reference, comparison)
}

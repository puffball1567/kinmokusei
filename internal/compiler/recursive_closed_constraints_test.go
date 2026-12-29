package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecursiveClosedConstraintsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "entry.km")
	input := `
constraint ChannelKinds = ~GoChannel<int> | ~GoSendChannel<int> | ~GoReceiveChannel<int>;
constraint Alternatives<E> = ~[0]E | [1]uint32 | ~[2][3]boolean | ~*int | ChannelKinds;
constraint ComparableKey<E> = comparable & Alternatives<E>;
constraint FlagsOnly<E> = ~[1]E | ~[2][3]boolean;
constraint ComparableFlags<E> = comparable & FlagsOnly<E>;
export function Equal<T extends ComparableKey<T>>(left:T,right:T):boolean { return left===right; }
export struct Key<T extends ComparableKey<T>> {
  public value:T;
  public function matches(other:T):boolean { return this.value===other; }
}
export function Exact(left:[1]uint32,right:[1]uint32):boolean { return Equal(left,right); }
export function IsSet<T extends ComparableFlags<T>>(value:T):boolean { return value[1][2]; }
export function Retain<bool,T extends ComparableFlags<T>>(ignored:bool,value:T):T { return value; }
`
	if err := os.WriteFile(path, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "recursiveclosed")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	reference := `package reference
type ComparableKey interface { [1]uint32 | ~[2][3]bool | ~*int | ~chan int | ~chan<- int | ~<-chan int }
type ComparableFlags interface { ~[2][3]bool }
func Equal[T ComparableKey](left,right T) bool { return left==right }
type Key[T ComparableKey] struct { Value T }
func (key Key[T]) Matches(other T) bool { return key.Value==other }
func Exact(left,right [1]uint32) bool { return Equal(left,right) }
func IsSet[T ComparableFlags](value T) bool { return value[1][2] }
func Retain[Ignored any,T ComparableFlags](_ Ignored,value T) T { return value }
`
	comparison := `package recursiveclosed_test
import (
  "testing"
  g "recursive-closed-constraints.test"
  r "recursive-closed-constraints.test/reference"
)
type Flags [2][3]bool
type Pointer *int
type Send chan<- int
type Receive <-chan int

func check[T r.ComparableKey](t *testing.T, left, right T) {
  t.Helper()
  if got, want := g.Equal(left, right), r.Equal(left, right); got != want {
    t.Fatalf("Equal(%v, %v) = %v, want %v", left, right, got, want)
  }
  key, reference := g.Key[T]{Value: left}, r.Key[T]{Value: left}
  if got, want := key.Matches(right), reference.Matches(right); got != want {
    t.Fatalf("Matches(%v, %v) = %v, want %v", left, right, got, want)
  }
}

func TestExternalCaller(t *testing.T) {
  first, second := [1]uint32{3}, [1]uint32{5}
  check(t, first, second)
  check(t, first, first)
  if got, want := g.Exact(first, second), r.Exact(first, second); got != want {
    t.Fatalf("Exact = %v, want %v", got, want)
  }
  var zero, set Flags
  set[1][2] = true
  check(t, set, zero)
  check(t, set, set)
  for _, flags := range []Flags{zero, set} {
    if got, want := g.IsSet(flags), r.IsSet(flags); got != want {
      t.Fatalf("IsSet(%v) = %v, want %v", flags, got, want)
    }
    if got, want := g.Retain("ignored", flags), r.Retain("ignored", flags); got != want {
      t.Fatalf("Retain(%v) = %v, want %v", flags, got, want)
    }
  }
  value, otherValue := 17, 17
  check(t, Pointer(&value), Pointer(&otherValue))
  check(t, Pointer(&value), Pointer(&value))
  check(t, Pointer(nil), Pointer(nil))
  ch, other := make(chan int), make(chan int)
  check(t, ch, other)
  check(t, ch, ch)
  check(t, Send(ch), Send(other))
  check(t, Send(ch), Send(ch))
  check(t, Receive(ch), Receive(other))
  check(t, Receive(ch), Receive(ch))
  check(t, Receive(nil), Receive(nil))
}
`
	runGeneratedGoDifferentialTest(t, root, "recursive-closed-constraints.test", generated, reference, comparison)
}

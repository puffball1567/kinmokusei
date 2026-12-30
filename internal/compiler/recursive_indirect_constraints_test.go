package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecursiveIndirectConstraintsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "entry.km")
	input := `
constraint Channels<E> = ~GoChannel<E> | ~GoSendChannel<E> | ~GoReceiveChannel<E>;
constraint Alternatives<E> = ~[1]E | ~int | ~*E | ~[2]*E | Channels<E>;
constraint ComparableKey<E> = comparable & Alternatives<E>;
constraint Pipe<E> = ~[1]E | ~GoChannel<E>;
constraint ComparablePipe<E> = comparable & Pipe<E>;
interface Peer<E> { function same(other:E):boolean; }
constraint ComparablePeer<E> = ComparableKey<E> & Peer<E>;

export function Equal<T extends ComparableKey<T>>(left:T, right:T):boolean {
  return left===right;
}
export struct Key<S extends ComparableKey<S>> {
  public value:S;
  public function equal(other:S):boolean { return Equal(this.value, other); }
}
export function Exchange<T extends ComparablePipe<T>>(pipe:T, sent:T):boolean {
  pipe <- sent;
  const [received, open] = <-pipe;
  return open && received===sent;
}
export function Match<T extends ComparablePeer<T>>(left:T, right:T):boolean {
  return left.same(right);
}
export type Link = distinct *Link;
export function EqualLinks(left:Link, right:Link):boolean { return Equal(left,right); }
`
	if err := os.WriteFile(path, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "recursiveindirect")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	reference := `package reference
type ComparableKey[E any] interface { ~int | ~*E | ~[2]*E | ~chan E | ~chan<- E | ~<-chan E }
type ComparablePipe[E any] interface { ~chan E }
type ComparablePeer[E any] interface { ComparableKey[E]; Same(E) bool }
func Equal[T ComparableKey[T]](left,right T) bool { return left==right }
type Key[S ComparableKey[S]] struct { Value S }
func (key Key[S]) Equal(other S) bool { return Equal(key.Value, other) }
func Exchange[T ComparablePipe[T]](pipe,sent T) bool {
  pipe <- sent
  received, open := <-pipe
  return open && received == sent
}
func Match[T ComparablePeer[T]](left,right T) bool { return left.Same(right) }
type Link *Link
func EqualLinks(left,right Link) bool { return Equal(left,right) }
`
	comparison := `package recursiveindirect_test
import (
  "testing"
  g "recursive-indirect-constraints.test"
  r "recursive-indirect-constraints.test/reference"
)
type Link *Link
type Pair [2]*Pair
type Pipe chan Pipe
type Send chan<- Send
type Receive <-chan Receive
type Score int
func (s Score) Same(other Score) bool { return s == other }

func compare[T r.ComparableKey[T]](t *testing.T, left,right T) {
  t.Helper()
  if got, want := g.Equal(left,right), r.Equal(left,right); got != want {
    t.Fatalf("Equal(%T) = %v, Go = %v", left, got, want)
  }
  generated, reference := g.Key[T]{Value:left}, r.Key[T]{Value:left}
  if got, want := generated.Equal(right), reference.Equal(right); got != want {
    t.Fatalf("Key[%T].Equal = %v, Go = %v", left, got, want)
  }
}

func TestExternalCaller(t *testing.T) {
  var link Link
  compare(t, Link(&link), Link(new(Link)))
  compare(t, Link(&link), Link(&link))
  compare(t, link, link)
  var pair Pair
  compare(t, Pair{&pair}, Pair{new(Pair)})
  compare(t, Pair{&pair}, Pair{&pair})
  compare(t, make(Pipe), make(Pipe))
  send, receive := make(chan Send), make(chan Receive)
  compare(t, Send(send), Send(send))
  compare(t, Receive(receive), Receive(nil))
  var gLink g.Link
  var rLink r.Link
  if got, want := g.EqualLinks(&gLink, &gLink), r.EqualLinks(&rLink, &rLink); got != want {
    t.Fatalf("EqualLinks = %v, Go = %v", got, want)
  }
  for _, value := range []Pipe{nil, make(Pipe)} {
    if got, want := g.Exchange(make(Pipe, 1), value), r.Exchange(make(Pipe, 1), value); got != want {
      t.Fatalf("Exchange = %v, Go = %v", got, want)
    }
  }
  for _, other := range []Score{2, 3} {
    if got, want := g.Match(Score(2), other), r.Match(Score(2), other); got != want {
      t.Fatalf("Match = %v, Go = %v", got, want)
    }
  }
}
`
	runGeneratedGoDifferentialTest(t, root, "recursive-indirect-constraints.test", generated, reference, comparison)
}

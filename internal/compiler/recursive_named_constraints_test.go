package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRecursiveNamedConstraintsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "model"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":       "module recursive-named-constraints.test\n\ngo 1.23\n\nrequire example.com/keymodel v0.0.0\nreplace example.com/keymodel => ./model\n",
		"model/go.mod": "module example.com/keymodel\n\ngo 1.23\n",
		"model/key.go": "package model\n\ntype privateKey int\ntype PublicKey = privateKey\n",
	}
	for path, content := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	definitions := `
import go clock from "time";
import go model from "example.com/keymodel";
export struct Tag<V> { public value: V; }
alias Duration = clock.Duration;
constraint Alternatives<E> = ~[1]E | Tag<int> | Duration | ~[2]Tag<byte> | ~*clock.Time | model.PublicKey;
export constraint Key<E> = comparable & Alternatives<E>;
constraint FilterAlternatives<E,F> = ~[1]E | Tag<F> | ~int;
export constraint Filter<E,F> = comparable & FilterAlternatives<E,F>;
export struct Frame<E extends comparable> { public value:E; }
constraint LinkedAlternatives<E extends comparable> = ~[1]E | ~*Tag<E> | ~GoChannel<Frame<E>>;
export constraint Linked<E extends comparable> = comparable & LinkedAlternatives<E>;
`
	if err := os.WriteFile(filepath.Join(root, "keys.km"), []byte(definitions), 0o644); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(root, "entry.km")
	input := `
import { Key, Filter, Linked, Tag } from "./keys";
import go timer from "time";
export function Equal<T extends Key<T>>(left:T,right:T):boolean { return left===right; }
export function SameDuration(left:timer.Duration,right:timer.Duration):boolean { return Equal(left,right); }
export function Double<T extends Filter<T,int[]>>(value:T):T { return value+value; }
export function LinkedEqual<T extends Linked<T>>(left:T,right:T):boolean { return left===right; }
export type Link = distinct *Tag<Link>;
export function EqualLink(left:Link,right:Link):boolean { return LinkedEqual(left,right); }
export struct LinkedBox<T extends Linked<T>> {
  public value:T;
  public function equal(other:T):boolean { return LinkedEqual(this.value,other); }
}
`
	if err := os.WriteFile(entry, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{entry}, "recursivenamed")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	mapped, diagnostics, err := EmitGoWithSourceMap([]string{entry}, "recursivenamed")
	if err != nil || len(diagnostics) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("source-mapped emit: %v %v", err, diagnostics)
	}
	reference := `package reference
import (
  "time"
  "example.com/keymodel"
)
type Tag[V any] struct { Value V }
type Key interface { Tag[int] | time.Duration | ~[2]Tag[byte] | ~*time.Time | model.PublicKey }
func Equal[T Key](left,right T) bool { return left==right }
func SameDuration(left,right time.Duration) bool { return Equal(left,right) }
func Double[T ~int](value T) T { return value+value }
type Frame[E comparable] struct { Value E }
type Linked[E comparable] interface { ~*Tag[E] | ~chan Frame[E] }
func LinkedEqual[T Linked[T]](left,right T) bool { return left==right }
type Link *Tag[Link]
func EqualLink(left,right Link) bool { return LinkedEqual(left,right) }
type LinkedBox[T Linked[T]] struct { Value T }
func (box LinkedBox[T]) Equal(other T) bool { return LinkedEqual(box.Value,other) }
`
	comparison := `package recursivenamed_test
import (
  "testing"
  "time"
  "example.com/keymodel"
  g "recursive-named-constraints.test"
  r "recursive-named-constraints.test/reference"
)
type Tags [2]g.Tag[byte]
type ReferenceTags [2]r.Tag[byte]
type TimePointer *time.Time
type Score int
type GeneratedStream chan g.Frame[GeneratedStream]
type ReferenceStream chan r.Frame[ReferenceStream]

func TestExternalGoCaller(t *testing.T) {
  for _, pair := range [][2]int{{1,1}, {1,2}} {
    a, b := pair[0], pair[1]
    if got, want := g.Equal(g.Tag[int]{Value: a}, g.Tag[int]{Value: b}), r.Equal(r.Tag[int]{Value: a}, r.Tag[int]{Value: b}); got != want {
      t.Fatalf("Equal(Tag(%d), Tag(%d)) = %v, want %v", a,b,got,want)
    }
    if got, want := g.SameDuration(time.Duration(a), time.Duration(b)), r.SameDuration(time.Duration(a), time.Duration(b)); got != want {
      t.Fatalf("SameDuration(%d, %d) = %v, want %v", a,b,got,want)
    }
    if got, want := g.Double(Score(a)), r.Double(Score(a)); got != want {
      t.Fatalf("Double(%d) = %v, want %v", a,got,want)
    }
    if got, want := g.Equal(model.PublicKey(a), model.PublicKey(b)), r.Equal(model.PublicKey(a), model.PublicKey(b)); got != want {
      t.Fatalf("Equal(PublicKey(%d), PublicKey(%d)) = %v, want %v", a,b,got,want)
    }
    left, right := Tags{{Value: byte(a)}}, Tags{{Value: byte(b)}}
    referenceLeft, referenceRight := ReferenceTags{{Value: byte(a)}}, ReferenceTags{{Value: byte(b)}}
    if got, want := g.Equal(left, right), r.Equal(referenceLeft, referenceRight); got != want {
      t.Fatalf("Equal(Tags(%d), Tags(%d)) = %v, want %v", a,b,got,want)
    }
  }
  var instant, other time.Time
  for _, pair := range [][2]TimePointer{{&instant,&instant}, {&instant,&other}, {nil,nil}} {
    if got, want := g.Equal(pair[0], pair[1]), r.Equal(pair[0], pair[1]); got != want {
      t.Fatalf("Equal(TimePointer, TimePointer) = %v, want %v", got,want)
    }
  }
}

func TestRecursiveGoCaller(t *testing.T) {
  var generatedLeft, generatedRight g.Tag[g.Link]
  var referenceLeft, referenceRight r.Tag[r.Link]
  gotCases := [][2]g.Link{{nil,nil}, {&generatedLeft,nil}, {&generatedLeft,&generatedRight}, {&generatedLeft,&generatedLeft}}
  wantCases := [][2]r.Link{{nil,nil}, {&referenceLeft,nil}, {&referenceLeft,&referenceRight}, {&referenceLeft,&referenceLeft}}
  for i, pair := range gotCases {
    expected := wantCases[i]
    if got, want := g.EqualLink(pair[0],pair[1]), r.EqualLink(expected[0],expected[1]); got != want {
      t.Fatalf("case %d: EqualLink = %v, want %v",i,got,want)
    }
    if got, want := (g.LinkedBox[g.Link]{Value:pair[0]}).Equal(pair[1]), (r.LinkedBox[r.Link]{Value:expected[0]}).Equal(expected[1]); got != want {
      t.Fatalf("case %d: LinkedBox.Equal = %v, want %v",i,got,want)
    }
  }
  stream, reference := make(GeneratedStream), make(ReferenceStream)
  channels, referenceChannels := []GeneratedStream{nil, stream, make(GeneratedStream)}, []ReferenceStream{nil, reference, make(ReferenceStream)}
  for i, channel := range channels {
    if got, want := g.LinkedEqual(stream,channel), r.LinkedEqual(reference,referenceChannels[i]); got != want {
      t.Fatalf("case %d: LinkedEqual(stream, channel) = %v, want %v",i,got,want)
    }
  }
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "recursive-named-constraints.test", generated, reference, comparison, nil, nil)
}

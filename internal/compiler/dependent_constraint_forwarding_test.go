package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDependentConstraintForwardingMatchesIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	source := `
constraint Left<E> = ~E[] | ~[2]E;
constraint Right<F> = ~F[] | ~[2]F;
constraint Shared<E,F> = Left<E> & Right<F>;
constraint Reverse<E> = ~[2]E | ~E[];
constraint Reordered<B,A> = Reverse<B> & Reverse<A>;
type Values = distinct int[];
type Pair = distinct [2]int;
function keep<A,B,T extends Shared<A,B>>(values:T):T { return values; }
function tagged<A,B,T extends Shared<A,B>>(tag:byte,values:T):(byte,T) { return tag,values; }
function pair<T>(tag:byte,values:T):(byte,T) { return tag,values; }
function relay<E,F,S extends Shared<E,F>>(values:S):S {
  return keep(values);
}
function relayReordered<E,F,S extends Reordered<F,E>>(values:S):S {
  return keep<E,F>(values);
}
function relayTagged<E,F,S extends Shared<E,F>>(tag:byte,values:S):(byte,S) {
  return tagged(pair(tag,relay<E,F,S>(values)));
}
class Keeper<E> {
  public function retain<F,S extends Reordered<F,E>>(values:S):S { return keep<E,F>(values); }
}
export function Run(n:int):int[] {
  const values=Values([n,n+1]);
  const [tag,fromTuple]=relayTagged(127,values);
  const fromMethod=new Keeper<int>().retain(fromTuple);
  const fixed=relayReordered(Pair([n+2,n+3]));
  fromMethod[0]=n-1;
  return [int(tag),values[0],fromTuple[1],fixed[1]];
}
`
	path := filepath.Join(root, "entry.km")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "dependentforward")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	reference := `package reference
type left[E any] interface{ ~[]E | ~[2]E }
type right[F any] interface{ ~[]F | ~[2]F }
type shared[E,F any] interface{ left[E]; right[F] }
type reverse[E any] interface{ ~[2]E | ~[]E }
type reordered[B,A any] interface{ reverse[B]; reverse[A] }
type values []int
type fixedPair [2]int
type keeper[E any] struct{}
func keep[A,B any,T shared[A,B]](values T) T { return values }
func tagged[A,B any,T shared[A,B]](tag byte,values T) (byte,T) { return tag,values }
func pair[T any](tag byte,values T) (byte,T) { return tag,values }
func relay[E,F any,S shared[E,F]](values S) S { return keep[E,F,S](values) }
func relayReordered[E,F any,S reordered[F,E]](values S) S { return keep[E,F,S](values) }
func relayTagged[E,F any,S shared[E,F]](tag byte,values S) (byte,S) {
	return tagged[E,F,S](pair(tag,relay[E,F,S](values)))
}
func retain[E,F any,S reordered[F,E]](_ *keeper[E],values S) S { return keep[E,F,S](values) }
func Run(n int) []int {
	original:=values{n,n+1}
	tag,fromTuple:=relayTagged[int,int,values](127,original)
	fromMethod:=retain[int,int,values](&keeper[int]{},fromTuple)
	fixed:=relayReordered[int,int,fixedPair](fixedPair{n+2,n+3})
	fromMethod[0]=n-1
	return []int{int(tag),original[0],fromTuple[1],fixed[1]}
}
`
	comparison := `package dependentforward_test
import (
	"reflect"
	"testing"
	g "dependent-forward.test"
	r "dependent-forward.test/reference"
)
func TestForward(t *testing.T) {
	for _, n := range []int{-128, -1, 0, 1, 127} {
		if got,want:=g.Run(n),r.Run(n);!reflect.DeepEqual(got,want) {
			t.Fatalf("Run(%d): got %v, want %v", n, got, want)
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "dependent-forward.test", generated, reference, comparison)
}

func TestDependentConstraintForwardingRejectsUnprovedContracts(t *testing.T) {
	t.Parallel()
	const shared = `constraint Shared<E,F> = ~E[] & ~F[];`
	for _, test := range []struct{ name, body string }{
		{"different bound", `
constraint Bytes<E> = ~E[] & ~byte[];
function keep<E,S extends Bytes<E>>(xs:S):S { return xs; }
function relay<E,S extends Shared<E,int>>(xs:S):S { return keep<E,S>(xs); }
`},
		{"wrong open argument", `
function keep<A,B,T extends Shared<A,B>>(xs:T):T { return xs; }
function relay<E,F,S extends Shared<E,F>>(xs:S):S { return keep<byte,F,S>(xs); }
`},
		{"erased nullable contract", `
class User{}
alias Maybe=User|null;
function keep<E,S extends Shared<E,User>>(xs:S):S { return xs; }
function relay<E,S extends Shared<E,Maybe>>(xs:S):S { return keep<E,S>(xs); }
`},
		{"erased text contract", `
constraint Reordered<E,F> = ~F[] & ~E[];
function keep<E,S extends Shared<E,string>>(xs:S):S { return xs; }
function relay<E,S extends Reordered<E,bstring>>(xs:S):S { return keep<E,S>(xs); }
`},
		{"extra Go method requirement", `
interface Tagged { function tag():int; }
constraint TaggedShared<E,F> = Tagged & ~E[] & ~F[];
function keep<E,F,S extends TaggedShared<E,F>>(xs:S):S { return xs; }
function relay<E,F,S extends Shared<E,F>>(xs:S):S { return keep<E,F,S>(xs); }
`},
		{"different union grouping", `
constraint Choice<E,F> = ~E[] | ~F[];
constraint Source<A,B,C,D> = Choice<A,B> & Choice<C,D>;
constraint Target<A,B,C,D> = Choice<A,C> & Choice<B,D>;
function keep<A,B,C,D,S extends Target<A,B,C,D>>(xs:S):S { return xs; }
function relay<A,B,C,D,S extends Source<A,B,C,D>>(xs:S):S { return keep<A,B,C,D,S>(xs); }
`},
		{"erased callback Result contract", `
alias Checked=()=>Result<int>;
alias Raw=()=>(int,error);
function keep<E,S extends Shared<E,Checked>>(xs:S):S { return xs; }
function relay<E,S extends Shared<E,Raw>>(xs:S):S { return keep<E,S>(xs); }
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "entry.km")
			if err := os.WriteFile(path, []byte(shared+test.body), 0o644); err != nil {
				t.Fatal(err)
			}
			result, err := CheckFiles([]string{path})
			if err != nil {
				t.Fatal(err)
			}
			for _, diagnostic := range result.Diagnostics {
				if strings.Contains(diagnostic.Message, "cannot verify source contracts for an unresolved dependent type parameter") {
					return
				}
			}
			t.Fatalf("expected a constraint diagnostic: %v", result.Diagnostics)
		})
	}
}

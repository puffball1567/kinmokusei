package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDependentUnionInferenceMatchesIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "entry.km")
	source := `
constraint Variable<E> = ~E[] | ~[2]E;
constraint Fixed = ~int[] | ~[2]int;
constraint Shared<E> = Variable<E> & Fixed;
constraint Options<E,F> = ~{A:E,B:F} | ~{A:F,B:E};
constraint Selected<F> = ~{A:F,B:int} | boolean;
constraint Pair<E,F> = Options<E,F> & Selected<F>;
constraint PairReversed<E,F> = Selected<F> & Options<E,F>;
constraint Either<E,F> = ~E[] | ~F[];
constraint WithFixed<E,F> = Either<E,F> & Fixed;
type Values = distinct int[];
type PairOfInts = distinct [2]int;
class User {}
alias MaybeUser = User | null;
constraint Objects<E> = ~E[] | ~[2]E;
constraint NullableObjects<E> = ~E[] | boolean;
constraint Users<E,F> = Objects<E> & NullableObjects<F>;
export function Keep<E,S extends Shared<E>>(xs:S):S { return xs; }
function tagged<E,S extends Shared<E>>(tag:byte,xs:S):(byte,S) { return tag,xs; }
function choose<E,F,S extends Pair<E,F>>(value:S):S { return value; }
function chooseReversed<E,F,S extends PairReversed<E,F>>(value:S):S { return value; }
function explicit<E,F,S extends WithFixed<E,F>>(value:S):S { return value; }
function keepUsers<E,F,S extends Users<E,F>>(value:S):S { return value; }
function inputs(n:int):(byte,Values) { return 127,Values([n,n+1]); }
export function Run(n:int):int[] {
  const xs=Keep(Values([n,n+1]));
  const a=Keep(PairOfInts([n+2,n+3]));
  const x=choose({A:"x",B:n+4});
  const y=chooseReversed({A:"y",B:n+5});
  const equal=choose({A:n+6,B:n+7});
  const users:MaybeUser[]=[null,new User()];
  const kept=keepUsers(users);
  let missing=0;
  for (const item of kept) { if (item===null) { missing+=1; } }
  const [tag,out]=tagged(inputs(n));
  const given=explicit<int,byte>(xs);
  given[0]=n-1;
  return [xs[0],a[1],x.B,y.B,equal.B,missing,int(tag),out[1]];
}
`
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{entry}, "dependentunion")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	reference := `package reference
type variable[E any] interface{ ~[]E | ~[2]E }
type fixed interface{ ~[]int | ~[2]int }
type shared[E any] interface{ variable[E]; fixed }
type options[E,F any] interface{ ~struct{A E;B F} | ~struct{A F;B E} }
type selected[F any] interface{ ~struct{A F;B int} | bool }
type pair[E,F any] interface{ options[E,F]; selected[F] }
type pairReversed[E,F any] interface{ selected[F]; options[E,F] }
type either[E,F any] interface{ ~[]E | ~[]F }
type withFixed[E,F any] interface{ either[E,F]; fixed }
type values []int
type pairOfInts [2]int
type user struct{}
type nullableObjects[E any] interface{ ~[]E | bool }
type users[E,F any] interface{ variable[E]; nullableObjects[F] }
func Keep[E any,S shared[E]](xs S) S { return xs }
func tagged[E any,S shared[E]](tag byte,xs S) (byte,S) { return tag,xs }
func choose[E,F any,S pair[E,F]](value S) S { return value }
func chooseReversed[E,F any,S pairReversed[E,F]](value S) S { return value }
func explicit[E,F any,S withFixed[E,F]](value S) S { return value }
func keepUsers[E,F any,S users[E,F]](value S) S { return value }
func inputs(n int) (byte,values) { return 127,values{n,n+1} }
func Run(n int) []int {
	xs:=Keep[int](values{n,n+1})
	a:=Keep[int](pairOfInts{n+2,n+3})
	x:=choose[int,string](struct{A string; B int}{"x",n+4})
	y:=chooseReversed[int,string](struct{A string; B int}{"y",n+5})
	equal:=choose[int,int](struct{A int; B int}{n+6,n+7})
	kept:=keepUsers[*user,*user]([]*user{nil,&user{}})
	missing:=0
	for _, item:=range kept { if item==nil { missing++ } }
	tag,out:=tagged[int](inputs(n))
	given:=explicit[int,byte](xs)
	given[0]=n-1
	return []int{xs[0],a[1],x.B,y.B,equal.B,missing,int(tag),out[1]}
}
`
	comparison := `package dependentunion_test
import (
	"reflect"
	"testing"
	g "dependent-union.test"
	r "dependent-union.test/reference"
)
type externalPair [2]int
func TestDependentUnion(t *testing.T) {
	for _, n := range []int{-128, -1, 0, 1, 127} {
		if got,want:=g.Run(n),r.Run(n);!reflect.DeepEqual(got,want) {
			t.Fatalf("Run(%d): got %v, want %v", n, got, want)
		}
	}
	input:=externalPair{-1,127}
	got,want:=g.Keep[int,externalPair](input),r.Keep[int,externalPair](input)
	if got!=want {
		t.Fatalf("external Keep: got %v, want %v", got, want)
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "dependent-union.test", generated, reference, comparison)
}

func TestDependentUnionRejectionsMatchGo(t *testing.T) {
	t.Parallel()
	const goBase = `package baseline
type Either[E,F any] interface{ ~[]E | ~[]F }
type Fixed interface{ ~[]int | bool }
type Shared[E,F any] interface{ Either[E,F]; Fixed }
func keep[E,F any,S Shared[E,F]](xs S) S { return xs }
`
	const kmBase = `
constraint Either<E,F> = ~E[] | ~F[];
constraint Fixed = ~int[] | boolean;
constraint Shared<E,F> = Either<E,F> & Fixed;
function keep<E,F,S extends Shared<E,F>>(xs:S):S { return xs; }
`
	t.Run("ambiguous alternatives", func(t *testing.T) {
		checkUpstreamGoTypeCase(t,
			goBase+"func bad(xs []int) []int { return keep(xs) } // want-error\n",
			kmBase+"function bad(xs:int[]):int[] { return keep(xs); } // want-error\n",
			"cannot infer E", "cannot infer type arguments E, F", "", nil)
	})
	t.Run("unmatched alternative", func(t *testing.T) {
		checkUpstreamGoTypeCase(t,
			goBase+"func bad(xs []int) []int { return keep[byte,int8,[]int](xs) } // want-error\n",
			kmBase+"function bad(xs:int[]):int[] { return keep<byte,int8,int[]>(xs); } // want-error\n",
			"cannot satisfy\ndoes not satisfy", "does not satisfy", "", nil)
	})
}

func TestDependentUnionPreservesSourceContracts(t *testing.T) {
	t.Parallel()
	const definitions = `
constraint Left<E> = ~E[] | ~[2]E;
constraint Right<F> = ~F[] | boolean;
constraint Shared<E,F> = Left<E> & Right<F>;
function keep<E,F,S extends Shared<E,F>>(xs:S):S { return xs; }
`
	for _, test := range []struct{ name, source, diagnostic string }{
		{"nullable elements", definitions + `class User{} alias Maybe=User|null;
function bad(xs:User[]):User[] { return keep<User,Maybe>(xs); }`, "nullable type information"},
		{"overlapping source contracts in one union", `
class User{}
alias Maybe=User|null;
constraint Left<E> = ~E[] | ~Maybe[];
constraint Right<F> = ~F[] | boolean;
constraint Shared<E,F> = Left<E> & Right<F>;
function keep<E,F,S extends Shared<E,F>>(xs:S):S { return xs; }
function bad(xs:User[]):User[] { return keep<User,User>(xs); }
`, "nullable type information"},
		{"raw text elements", definitions + `
function bad(xs:string[]):string[] { return keep<string,bstring>(xs); }`, "type parameter constraint"},
		{"mixed symbolic overlap", `
constraint Left<E> = ~E[] | int;
constraint Right = ~int[] | int;
constraint Shared<E> = Left<E> & Right;
function add<E,S extends Shared<E>>(value:S):S { return value+1; }
`, "type-set overlap still depends on unresolved type arguments"},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "entry.km")
			if err := os.WriteFile(path, []byte(test.source), 0o644); err != nil {
				t.Fatal(err)
			}
			result, err := CheckFiles([]string{path})
			if err != nil {
				t.Fatal(err)
			}
			for _, diagnostic := range result.Diagnostics {
				if strings.Contains(diagnostic.Message, test.diagnostic) {
					return
				}
			}
			t.Fatalf("expected %q: %v", test.diagnostic, result.Diagnostics)
		})
	}
}

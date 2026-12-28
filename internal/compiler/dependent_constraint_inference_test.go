package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const dependentIntersectionSource = `
constraint Shared<E,F> = ~E[] & ~F[];
constraint CrossRecord<E,F> = ~{ Value: E, Pair: [2]F } & ~{ Value: F, Pair: [2]E };
constraint OneInt = int;
export function Keep<E,F,S extends Shared<E,F>>(values:S):S { return values; }
function Exact<E extends OneInt,S extends Shared<E,int>>(values:S):S { return values; }
function Record<E,F,S extends CrossRecord<E,F>>(value:S):S { return value; }
function Forward<E,F,S extends Shared<E,F>>(tag:byte,values:S):(byte,S) { return tag,values; }
type Values=distinct int[];
class User {}
alias MaybeUser=User|null;
function Inputs(n:int):(byte,Values) { return 127,Values([n,n+1]); }
export function Run(n:int):int[]{
  const a=Keep([n,n+1]);
  const b=Keep<int>(a);
  const c=Exact(b);
  const retain:(xs:int[])=>int[]=Keep;
  const nullable:MaybeUser[]=[null,new User()];
  const keptNullable=Keep(nullable);
  let nullableCount=0;
  for (const item of keptNullable) { if (item===null) { nullableCount+=1; } }
  const pair:[2]int=[n+3,n+4];
  const record=Record({Value:n+2,Pair:pair});
  const [tag,values]=Forward(Inputs(n));
  const extended=append(values, int(tag));
  return [a[0],b[1],c[0],retain(c)[1],nullableCount,record.Value,record.Pair[1],extended[0],extended[2]];
}
`

func TestDependentConstraintInferenceMatchesIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "entry.km")
	if err := os.WriteFile(entry, []byte(dependentIntersectionSource), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{entry}, "dependentconstraint")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	reference := `package reference
type shared[E,F any] interface{ ~[]E; ~[]F }
type crossRecord[E,F any] interface {
	~struct{ Value E; Pair [2]F }
	~struct{ Value F; Pair [2]E }
}
type oneInt interface{ int }
func Keep[E,F any,S shared[E,F]](values S) S { return values }
func exact[E oneInt,S shared[E,int]](values S) S { return values }
func record[E,F any,S crossRecord[E,F]](value S) S { return value }
func forward[E,F any,S shared[E,F]](tag byte, values S) (byte,S) { return tag,values }
type values []int
type user struct{}
func inputs(n int) (byte,values) { return 127, values{n,n+1} }
func Run(n int) []int {
	a := Keep[int,int]([]int{n,n+1})
	b := Keep[int,int](a)
	c := exact(b)
	retain := Keep[int,int,[]int]
	nullable := []*user{nil,&user{}}
	nullableCount := 0
	for _, item := range Keep[*user,*user](nullable) {
		if item == nil { nullableCount++ }
	}
	r := record[int,int](struct{Value int; Pair [2]int}{n+2,[2]int{n+3,n+4}})
	tag,v := forward[int,int](inputs(n))
	extended := append(v,int(tag))
	return []int{a[0],b[1],c[0],retain(c)[1],nullableCount,r.Value,r.Pair[1],extended[0],extended[2]}
}

`
	comparison := `package dependentconstraint_test
import (
	"reflect"
	"testing"
	g "dependent-constraint.test"
	r "dependent-constraint.test/reference"
)
type scores []int
func TestDependentConstraint(t *testing.T) {
	for _, n := range []int{-128, -1, 0, 1, 127} {
		if got,want:=g.Run(n),r.Run(n);!reflect.DeepEqual(got,want) {
			t.Fatalf("Run(%d): got %v, want %v", n, got, want)
		}
	}
	original:=scores{4,7}
	got,want:=g.Keep[int,int](original),r.Keep[int,int](original)
	if &got[0]!=&want[0] || !reflect.DeepEqual(got,want) {
		t.Fatalf("cross-package Keep: got %v, want %v", got, want)
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "dependent-constraint.test", generated, reference, comparison)
}

func TestDependentConstraintIntersectionRejectionsMatchGo(t *testing.T) {
	t.Parallel()
	const goBase = "package baseline\ntype Shared[E,F any] interface { ~[]E; ~[]F }\n"
	const kmBase = "constraint Shared<E,F> = ~E[] & ~F[];\n"
	t.Run("incompatible type arguments", func(t *testing.T) {
		checkUpstreamGoTypeCase(t, goBase+`
func keep[E,F any,S Shared[E,F]](xs S) S { return xs }
func bad(xs []int) []int { return keep[int,int8,[]int](xs) } // want-error
`, kmBase+`
function keep<E,F,S extends Shared<E,F>>(xs:S):S { return xs; }
function bad(xs:int[]):int[] { return keep<int,int8,int[]>(xs); } // want-error
`, "cannot satisfy\ndoes not satisfy", "does not satisfy", "", nil)
	})
	t.Run("unproved body operation", func(t *testing.T) {
		checkUpstreamGoTypeCase(t, goBase+`
func first[E,F any,S Shared[E,F]](xs S) E { return xs[0] } // want-error
`, kmBase+`
function first<E,F,S extends Shared<E,F>>(xs:S):E { return xs[0]; } // want-error
`, "cannot index", "cannot be indexed", "", nil)
	})
}

func TestDependentConstraintInferenceRejectsMismatchedGroups(t *testing.T) {
	t.Parallel()
	const base = `
constraint Shared<E,F> = ~E[] & ~F[];
function keep<E,F,S extends Shared<E,F>>(values:S):S { return values; }
`
	for _, test := range []struct{ name, extra, diagnostic string }{
		{"incompatible storage with partial inference", `function bad(xs:int[]):int[]{return keep<int,int8>(xs);}`, "does not satisfy"},
		{"nullable element types", `class User{} alias Maybe=User|null; function bad(xs:User[]):User[]{return keep<User,Maybe>(xs);}`, "nullable type information"},
		{"raw and verified text", `function bad(xs:string[]):string[]{return keep<string,bstring>(xs);}`, "type parameter constraint"},
	} {
		t.Run(test.name, func(t *testing.T) {
			entry := filepath.Join(t.TempDir(), "entry.km")
			if err := os.WriteFile(entry, []byte(base+test.extra), 0o644); err != nil {
				t.Fatal(err)
			}
			result, err := CheckFiles([]string{entry})
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range result.Diagnostics {
				if strings.Contains(d.Message, test.diagnostic) {
					return
				}
			}
			t.Fatalf("expected %q: %v", test.diagnostic, result.Diagnostics)
		})
	}
}

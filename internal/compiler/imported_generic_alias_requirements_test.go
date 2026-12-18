package compiler

import (
	"go/version"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestImportedGenericAliasRequirements(t *testing.T) {
	if version.Compare(runtime.Version(), "go1.24") < 0 {
		t.Skip("importing Go generic aliases requires Go 1.24")
	}
	t.Parallel()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "fixture"), 0o755); err != nil {
		t.Fatal(err)
	}
	const goMod = "module generic-alias-interop.test\n\ngo 1.24\n"
	for path, source := range map[string]string{
		"go.mod": goMod,
		"fixture/api.go": `package fixture

type Item[V any,N ~int] struct {
 Value V
 Count N
}

func (i Item[V,N]) Get() V { return i.Value }
func (i *Item[V,N]) Bump(delta N) N { i.Count += delta; return i.Count }

type Value[V any] = Item[V,int]
type Reordered[N ~int,V any] = Item[V,N]
type Batch[V any] = []V
type Transform[V any] = func(V) V
type Reader[V any] = interface { Get() V }
type Lookup[K comparable,V any] = map[K]V
type Fixed = Value[int]

func Build[V any](value V) Value[V] { return Value[V]{Value:value, Count:2} }
`,
		"entry.km": `
import go api from "generic-alias-interop.test/fixture";

constraint Integer = ~int;
alias Linked<V extends Integer> = api.Value<V>;

export function Values(n:int):int[]{
 let item = api.Value<int>{Value:n,Count:2};
 const built = api.Build(n+1);
 const getter = api.Value<int>.Get;
 const increment = (*api.Value<int>).Bump;
 const after = increment(&item,n);
 const alternate:api.Reordered<int,int> = item;
 const reader:api.Reader<int> = alternate;
 const aliases:Linked<int> = built;
 const fixed:api.Fixed = item;
 return [getter(item),after,item.Count,reader.Get(),aliases.Get(),fixed.Get()];
}

export function Collections(n:int):int[]{
 const batch:api.Batch<int>=[n,n+1];
 const lookup:api.Lookup<int,int>={0:n};
 const transform:api.Transform<int>=(v:int):int=>v+2;
 batch[0]=transform(batch[0]);
 lookup[0]=transform(lookup[0]);
 return [len(batch),batch[0],lookup[0]];
}
`,
	} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	entry := filepath.Join(root, "entry.km")
	generated, diagnostics, err := EmitGo([]string{entry}, "genericinterop")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}

	const reference = `package reference

type item[V any,N ~int] struct { value V; count N }
func (v item[V,N]) Read() V { return v.value }
func (v *item[V,N]) Bump(delta N) N { v.count += delta; return v.count }

func Values(n int) []int {
 constructed := item[int,int]{value:n,count:2}
 other := item[int,int]{value:n+1,count:2}
 after := (*item[int,int]).Bump(&constructed,n)
 var reader interface{Read() int} = constructed
 copy := constructed
 return []int{item[int,int].Read(constructed),after,constructed.count,reader.Read(),other.Read(),copy.Read()}
}

func Collections(n int) []int {
 values := []int{n,n+1}
 byIndex := map[int]int{0:n}
 var transform func(int)int = func(v int)int {return v+2}
 values[0] = transform(values[0])
 byIndex[0] = transform(byIndex[0])
 return []int{len(values),values[0],byIndex[0]}
}
`
	const comparison = `package genericinterop_test

import (
 "slices"
 "testing"

 g "generic-alias-interop.test"
 r "generic-alias-interop.test/reference"
)

func TestImportedAliases(t *testing.T) {
 for _, n := range []int{-10,0,9} {
  if got,want:=g.Values(n),r.Values(n);!slices.Equal(got,want){
   t.Errorf("value and pointer methods, field state and interface dispatch for %d: got %v, want %v",n,got,want)
  }
  if got,want:=g.Collections(n),r.Collections(n);!slices.Equal(got,want){
   t.Errorf("collections and callback for %d: got %v, want %v",n,got,want)
  }
 }
}
`
	runGeneratedGoDifferentialTestWithModule(t, root, "generic-alias-interop.test", goMod, generated, reference, comparison)

	for _, tc := range []struct{ name, input, want string }{
		{"missing argument", `function read(v:api.Value):void {}`, "type arguments"},
		{"too many arguments", `function read(v:api.Value<int,byte>):void {}`, "expects 1 type arguments"},
		{"wrong bound", `function read(v:api.Reordered<byte,int>):void {}`, "cannot instantiate Go type"},
		{"incomparable map key", `function read(v:api.Lookup<int[],int>):void {}`, "cannot instantiate Go type"},
		{"verified text type argument", `function read(v:api.Batch<string>):void {}`, "UTF-8 contract"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := `import go api from "generic-alias-interop.test/fixture";` + "\n" + tc.input
			result, err := CheckFilesWithOverlay([]string{entry}, map[string]string{entry: input})
			if err != nil {
				t.Fatal(err)
			}
			for _, diag := range result.Diagnostics {
				if diag.Span.Start.Line == 2 && strings.Contains(diag.Message, tc.want) {
					return
				}
			}
			t.Fatalf("diagnostics = %v, want %q on line 2", result.Diagnostics, tc.want)
		})
	}
}

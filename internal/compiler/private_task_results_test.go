package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Private storage must retain Go identity, including a nil pointer, shared
// slice storage and a named callable that itself crosses the Task boundary.
func TestPrivateTaskResultsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]string{
		"go.mod": "module private-task-results.test\n\ngo 1.23\n",
		"library/opaque.go": `package library
type item struct{n int}
type op func(*item)*item
func Make(n int)*item{if n<0{return nil};return &item{n}}
func Factory() func(op,*item)*item{return func(f op,x *item)*item{return f(x)}}
func Same(a,b *item)int{
 if a!=b{return -2}
 if a==nil{return -1}
 a.n++
 return b.n
}
func Items(x *item)[]*item{return []*item{x}}
func Set(xs []*item,n int)[]*item{xs[0]=Make(n);return xs}
func Read(xs []*item)int{if xs[0]==nil{return -1};return xs[0].n}
func Increment()op{return func(x *item)*item{if x!=nil{x.n++};return x}}
`,
		"entry.km": `import go lib from "private-task-results.test/library";
class Keep {public function id<T>(value:T):T{return value;}}
export function Run(n:int):int[]{
 const first=go lib.Make(n);
 const original=await first;
 const apply=lib.Factory();
 const same=go apply(new Keep().id,original);
 const check=lib.Same(original,await same);
 const fn=go lib.Increment();
 const increment=await fn;
 const updated=go increment(original);
 const other=lib.Same(original,await updated);
 const list=go lib.Items(original);
 const items=await list;
 const before=lib.Read(items);
 const changed=go lib.Set(items,n+3);
 const after=lib.Read(await changed);
 return [check,other,before,after,lib.Read(items)];
}
`,
	}
	for name, contents := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	entry := []string{filepath.Join(root, "entry.km")}
	generated, ds, err := EmitGo(entry, "opaque")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap(entry, "opaque")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("mapped emission: %v %v", err, ds)
	}
	if bytes.Contains(generated, []byte(".item")) || bytes.Contains(generated, []byte(".op")) {
		t.Fatalf("private names escaped into generated Go:\n%s", generated)
	}
	reference := `package reference
type item struct{n int}
func makeItem(n int)*item{if n<0{return nil};return &item{n}}
func read(x *item)int{if x==nil{return -1};return x.n}
func run[T any](work func()T)T{
 ch:=make(chan T,1)
 go func(){ch<-work()}()
 return <-ch
}
func Run(n int)[]int{
 x:=run(func()*item{return makeItem(n)})
 alias:=run(func()*item{return x})
 if x!=nil{x.n++}
 check:=read(alias)
 increment:=run(func()func(*item)*item{return func(v *item)*item{if v!=nil{v.n++};return v}})
 y:=run(func()*item{return increment(x)})
 if x!=nil{x.n++}
 other:=read(y)
 xs:=run(func()[]*item{return []*item{x}})
 before:=read(xs[0])
 ys:=run(func()[]*item{xs[0]=makeItem(n+3);return xs})
 return []int{check,other,before,read(ys[0]),read(xs[0])}
}
`
	comparison := `package opaque_test
import ("reflect";"testing";g "private-task-results.test";r "private-task-results.test/reference")
func TestPrivate(t *testing.T){
 for _,n:=range []int{-4,-3,-1,0,1,71}{
  if got,want:=g.Run(n),r.Run(n);!reflect.DeepEqual(got,want){t.Fatalf("input %d: got %v want %v",n,got,want)}
 }
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "private-task-results.test", generated, reference, comparison, nil, nil)
}

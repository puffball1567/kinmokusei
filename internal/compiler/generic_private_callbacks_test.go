package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Both the receiving function and its callbacks must infer a type that
// cannot appear in source or in a generated capture declaration.
func TestGenericPrivateCallbacksMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]string{
		"go.mod": "module generic-private-callbacks.test\n\ngo 1.23\n",
		"library/input.go": `package library
type hidden int
type other int
type transform[T any] func(T)T
func Other(x int)other{return other(x)}
func Both[A,B ~int](x A,y B,f func(A)A,g func(B)B)int{return int(f(x))-int(g(y))}
func Named[T any](x T,f transform[T])T{return f(x)}
func Secret(x int)hidden{return hidden(x)}
func Read(x hidden)int{return int(x)}
func Twice[T ~int](x T)T{return 2*x}
func Add[A,B ~int](a A,b B)B{return B(a)+b}
func Apply[T any](x T,f func(T)T)T{return f(x)}
func Before[T ~int](f func(T)T,x T)int{return int(f(x))}
func Chain[T any](x T,fs ...func(T)T)T{for _,f:=range fs{x=f(x)};return x}
func With[A,B ~int](a A,b B,f func(A,B)B)B{return f(a,b)}
func Write[T ~int](out []int,x T,f func(T)T){out[0]=int(f(x))}
func WriteOffset[T ~int](out []int,x,delta T,f func(T)T){out[0]=int(f(x+delta))}
func Offset[T ~int](x,delta T,p *T,f func(T)T)int{if p!=nil{return -1};return int(f(x+delta))}
`,
		"entry.km": `import go lib from "generic-private-callbacks.test/library";
function identity<T>(v:T):T{return v;}
constraint Integer=~int;
function inc<T extends Integer>(v:T):T{return v+1;}
export function Run(n:int):int[]{
 const x=lib.Secret(n);
 const first=lib.Apply(x,lib.Twice);
 const second=lib.Apply(x,identity);
 const partial=lib.With<int>(3,x,lib.Add<int>);
 const chain=lib.Chain(x,lib.Twice,inc,lib.Twice);
 const early=lib.Before(inc,x);
 const named=lib.Named(x,lib.Twice);
 const both=lib.Both(x,lib.Other(n+1),lib.Twice,lib.Twice);
 let count=0;
 const next=():int=>{count++;return n+count;};
 const task=go lib.Apply(lib.Secret(next()),lib.Twice);
 const snap=count;
 const publicTask=go lib.Before(lib.Twice,x);
 const offset=go lib.Offset(x,3,nil,lib.Twice);
 let bits=2;
 const shifted=go lib.Offset(x,1<<bits,nil,lib.Twice);
 const extra=[0];
 const voidShift=go lib.WriteOffset(extra,x,1<<bits,inc);
 bits++;
 await voidShift;
 const many=go lib.Chain(x,inc,lib.Twice);
 const partialTask=go lib.With<int>(4,x,lib.Add<int>);
 const out=[0];
 const write=go lib.Write(out,x,inc);
 await write;
 const saved=[0];
 const register=():void=>{defer lib.Write(saved,lib.Secret(next()),lib.Twice);};
 register();
 return [lib.Read(first),lib.Read(second),lib.Read(partial),lib.Read(chain),early,
  snap,lib.Read(await task),await publicTask,lib.Read(await many),lib.Read(await partialTask),
  out[0],saved[0],count,await offset,lib.Read(named),both,await shifted,bits,extra[0]];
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
	generated, ds, err := EmitGo(entry, "callbacks")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap(entry, "callbacks")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("mapped emission: %v %v", err, ds)
	}
	if bytes.Contains(generated, []byte(".hidden")) || bytes.Contains(generated, []byte(".other")) || bytes.Contains(generated, []byte(".transform")) {
		t.Fatalf("private name in generated Go:\n%s", generated)
	}
	reference := `package reference
type hidden int
func twice[T ~int](v T)T{return v+v}
func inc[T ~int](v T)T{return v+1}
func identity[T any](v T)T{return v}
func apply[T any](v T,f func(T)T)T{return f(v)}
func save[T ~int](out []int,v T,f func(T)T){out[0]=int(f(v))}
func shift[T ~int](out chan T,v,delta T,f func(T)T){out<-f(v+delta)}
func Run(n int)[]int{
 x:=hidden(n)
 count:=0
 next:=func()hidden{count++;return hidden(n+count)}
 c:=make(chan hidden,1)
 go func(v hidden){c<-apply(v,twice)}(next())
 snap:=count
 bits:=2
 shifted,extra:=make(chan hidden,1),make(chan hidden,1)
 go shift(shifted,x,1<<bits,twice)
 go shift(extra,x,1<<bits,inc)
 bits++
 out:=[]int{0}
 done:=make(chan struct{})
 go func(){save(out,x,inc);close(done)}()
 <-done
 saved:=[]int{0}
 func(){defer save(saved,next(),twice)}()
 return []int{int(apply(x,twice)),int(apply(x,identity)),n+3,int(twice(inc(twice(x)))),n+1,
  snap,int(<-c),2*n,int(twice(inc(x))),n+4,out[0],saved[0],count,2*(n+3),2*n,-2,int(<-shifted),bits,int(<-extra)}
}
`
	comparison := `package callbacks_test
import("testing";"reflect";g "generic-private-callbacks.test"; r "generic-private-callbacks.test/reference")
func TestResults(t *testing.T){
 for _,n:=range []int{-1<<31,-7,0,11,1<<31-1}{
  if got,want:=g.Run(n),r.Run(n);!reflect.DeepEqual(got,want){t.Fatalf("n=%d: got %v want %v",n,got,want)}
 }
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "generic-private-callbacks.test", generated, reference, comparison, nil, nil)
}

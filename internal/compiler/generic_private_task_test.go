package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestGenericPrivateTaskResultsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]string{
		"go.mod": "module generic-private-tasks.test\n\ngo 1.23\n",
		"library/receipt.go": `package library
type receipt[T any] struct{ value T }
type amount int
type Numbers []int
func Secret(n int)amount{return amount(n)}
func HiddenPair(n int)(amount,amount){return amount(n),3}
func Secrets(n int)[]amount{return []amount{amount(n),4}}
func Number(x amount)int{return int(x)}
func Wrap[T any](x T)receipt[T]{return receipt[T]{x}}
func Read[T any](x receipt[T])T{return x.value}
func Zero[T any]()receipt[T]{return receipt[T]{}}
func Last[A,B any](a A,b B)receipt[B]{return Wrap(b)}
func Pair(n int)(int,int){return n,n+2}
func Add[T ~int](a,b T)receipt[T]{return Wrap(a+b)}
func Sum[T ~int](xs ...T)receipt[T]{var n T;for _,x:=range xs{n+=x};return Wrap(n)}
func Length[S ~[]E,E any](s S)receipt[int]{return Wrap(len(s))}
func Values(n int)Numbers{return Numbers{n,2}}
func Count(values Numbers)int{return len(values)}
func Elem[T any](v T,xs []T)receipt[T]{return Wrap(xs[0])}
func Ignore[T any](v T,x any)receipt[T]{return Wrap(v)}
func Choose[T any](v T,p *T)receipt[T]{if p!=nil{return Wrap(*p)};return Wrap(v)}
func Pass(v amount)amount{return v+5}
func Identity[T any](v T)T{return v}
func Apply[T any](v T,f func(T)T)receipt[T]{return Wrap(f(v))}
func Panic[T ~int](v T)receipt[T]{panic(int(v))}
`,
		"entry.km": `import go lib from "generic-private-tasks.test/library";
function wrap<T extends Integer>(v:T):T{
 const t=go lib.Wrap(v);
 return lib.Read(await t);
}
constraint Integer=~int;
export function Run(n:int):int[]{
 let x=n;
 const next=():int=>{x++;return x;};
 const one=go lib.Wrap(next());
 const snap=x;
 const two=go lib.Last<int>(next(),lib.Secret(next()));
 const after=x;
 const secret=lib.Secret(n);
 const three=go lib.Add(secret,2);
 const four=go lib.Add(lib.Pair(n));
 const five=go lib.Sum(n,2,3);
 const values=[n,4,5];
 const six=go lib.Sum(values...);
 const seven=go lib.Length(lib.Values(n));
 const eight=go lib.Choose(n,nil);
 const nine=go lib.Ignore(n,x);
 const ten=go lib.Elem(n,lib.Values(x));
 const zero=go lib.Zero<int>();
 const empty=go lib.Sum<int>();
 const literal=go lib.Wrap(23);
 const exact=go lib.Wrap<int>(n);
 const [left,right]=lib.HiddenPair(n);
 const hidden=go lib.Add(left,right);
 const spread=go lib.Sum(lib.Secrets(n)...);
 const applied=go lib.Apply(n,(v:int):int=>v+1);
 const identity=go lib.Apply(n,lib.Identity);
 const passed=go lib.Apply(secret,lib.Pass);
 const named=go lib.Ignore(lib.Values(n),x);
 return [snap,after,lib.Read(await one),lib.Number(lib.Read(await two)),
  lib.Number(lib.Read(await three)),lib.Read(await four),lib.Read(await five),
  lib.Read(await six),lib.Read(await seven),lib.Read(await eight),
  lib.Read(await nine),lib.Read(await ten),lib.Read(await zero),
  lib.Read(await empty),lib.Read(await literal),lib.Read(await exact),wrap(n),
  lib.Number(lib.Read(await hidden)),lib.Number(lib.Read(await spread)),
  lib.Read(await applied),lib.Read(await identity),lib.Number(lib.Read(await passed)),
  lib.Count(lib.Read(await named))];
}
export function Failed():int{
 const t=go lib.Panic(lib.Secret(17));
 return lib.Number(lib.Read(await t));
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
	generated, ds, err := EmitGo(entry, "tasks")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap(entry, "tasks")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("mapped emission: %v %v", err, ds)
	}
	if bytes.Contains(generated, []byte(".receipt")) || bytes.Contains(generated, []byte(".amount")) {
		t.Fatalf("private names escaped into generated Go:\n%s", generated)
	}
	reference := `package reference
type amount int
type receipt[T any] struct{v T}
func start[T any](x T)<-chan receipt[T]{
 c:=make(chan receipt[T],1)
 go func(value T){c<-receipt[T]{value}}(x)
 return c
}
func sum[T ~int](xs ...T)(total T){for _,x:=range xs{total+=x};return}
func pair(n int)(int,int){return n,n+2}
func Run(n int)[]int{
 x:=n
 next:=func()int{x++;return x}
 first:=start(next())
 snap:=x
 next()
 second:=start(amount(next()))
 after:=x
 third:=start(sum(amount(n),2))
 fourth:=start(sum(pair(n)))
 fifth:=start(sum(n,2,3))
 sixth:=start(sum([]int{n,4,5}...))
 return []int{snap,after,(<-first).v,int((<-second).v),int((<-third).v),(<-fourth).v,
  (<-fifth).v,(<-sixth).v,len([]int{n,2}),n,n,x,0,sum[int](),23,n,n,
  int(sum(amount(n),3)),int(sum([]amount{amount(n),4}...)),n+1,n,n+5,2}
}
func Failed()int{
 c:=make(chan any,1)
 go func(){defer func(){c<-recover()}();panic(17)}()
 panic(<-c)
}
`
	comparison := `package tasks_test
import ("reflect";"testing";g "generic-private-tasks.test";r "generic-private-tasks.test/reference")
func caught(f func()int)(v any){defer func(){v=recover()}();f();return nil}
func TestGeneric(t *testing.T){
 for _,n:=range []int{-1<<31,-7,0,13,1<<31-1}{
  if got,want:=g.Run(n),r.Run(n);!reflect.DeepEqual(got,want){t.Fatalf("input %d: got %v want %v",n,got,want)}
 }
 if got,want:=caught(g.Failed),caught(r.Failed);got!=want||want!=17{t.Fatalf("panic: got %v want %v",got,want)}
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "generic-private-tasks.test", generated, reference, comparison, nil, nil)
}

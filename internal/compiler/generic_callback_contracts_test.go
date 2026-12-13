package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenericCallbackCapturesEnclosingContract(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]string{
		"go.mod":        "module callback-contracts.test\n\ngo 1.23\n\nrequire example.com/native v0.0.0\nreplace example.com/native => ./native\n",
		"native/go.mod": "module example.com/native\n\ngo 1.23\n",
		"native/native.go": `package native
type hidden int
type predicate func(hidden) bool
func WithInput[T any]()func(func(T,hidden)bool,T,int)bool{
 return func(f func(T,hidden)bool,x T,n int)bool{return f(x,hidden(n))}
}
func WithReceiver[R any]()func(func(R,hidden)int,R,int)int{
 return func(f func(R,hidden)int,r R,n int)int{return f(r,hidden(n))}
}
func WithValue(f func(hidden)int,n int)int{return f(hidden(n))}
func Check(f predicate,n int)bool{return f(hidden(n))}
func Factory(calls []int)func(predicate,int)bool{calls[0]++;return Check}
func Store(out []bool,f predicate,n int){out[0]=Check(f,n)}
func Both(n int,fs ...predicate)bool{return Check(fs[0],n)&&Check(fs[1],n)}
`,
		"predicates.km": `
class Base{}
class Box<T> extends Base{constructor(public value:T){super();}}
function box<T>(value:T):Base{return new Box<T>(value);}
constraint Integer=~int;
export function matches<Marker,N extends Integer>(n:N):boolean{
 const [_,same]=box<string>("ok") as? Box<Marker>;
 return same && n>0;
}
export function inspect<M,N extends Integer>(value:M,n:N):boolean{
 const [_,same]=box<M>(value) as? Box<int>;
 return same && n>0;
}
export function nested<Marker,N extends Integer>(n:N):boolean{
 const [_,same]=box<string[]>(["ok"]) as? Box<Marker>;
 return same && n>0;
}
`,
		"entry.km": `import go native from "example.com/native";
import {matches as check,nested,inspect} from "./predicates";

constraint Integer=~int;
struct Counter{
 public amount:int;
 public function add<N extends Integer>(n:N):int{this.amount+=int(n);return this.amount;}
 public pointer function change<N extends Integer>(n:N):int{this.amount+=int(n);return this.amount;}
}
struct Holder<V>{
 public value:V;
 public function read<N>(unused:N):V{return this.value;}
}
export function FromNil():int{
 return native.WithReceiver<*Counter>()((*Counter).add,nil,1);
}
export function Explicit(n:int):int[]{
 let counter=Counter{amount:5};
 const direct=native.WithReceiver<Counter>()(Counter.add,counter,n);
 const changed=native.WithReceiver<*Counter>()((*Counter).change,&counter,n);
 const bound=native.WithValue(counter.add,n);
 const copied=native.WithReceiver<*Counter>()((*Counter).add,&counter,n);
 const holder=Holder<int>{value:n};
 const read=native.WithReceiver<Holder<int>>()(Holder<int>.read,holder,n);
 return [direct,changed,counter.amount,bound,read,copied];
}
export function Apply<T>(n:int):boolean[]{
 const calls=[0];
 const direct=native.Check(check<T>,n);
 const dynamic=native.Factory(calls)(check[T],n);
 const combined=native.Both(n,check<T>,nested<T[]>);
 const out=[false];
 const register=():void=>{defer native.Store(out,check<T>,n);};
 register();
 const task=go native.Factory(calls)(nested<T[]>,n);
 const launched=calls[0]==2;
 const result=await task;
 return [direct,dynamic,combined,out[0],result,launched];
}
type Count=distinct int;
function testInput<T extends Integer>(x:T,n:int):boolean{
 return native.WithInput<T>()(inspect,x,n);
}
export function Input(n:int):boolean[]{return [testInput<int>(1,n),testInput<Count>(Count(1),n)];}
export function Verified(n:int):boolean[]{return Apply<string>(n);}
export function Raw(n:int):boolean[]{return Apply<bstring>(n);}
`,
	}
	for name, contents := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	entry := filepath.Join(root, "entry.km")
	generated, ds, err := EmitGo([]string{entry}, "callbacks")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap([]string{entry}, "callbacks")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("mapped emission: %v %v", err, ds)
	}
	// Capturing a source contract cannot make a raw Go generic API
	// preserve UTF-8 or synthesize a method receiver conversion.
	for _, test := range []struct{ name, source, want string }{
		{"unrestricted text", `function unsafeInput<T>(x:T):boolean{return native.WithInput<T>()(inspect,x,1);}`, "cannot preserve a verified native text contract"},
		{"promoted receiver", `struct Item{public function value<T>(n:T):int{return 1;}}
struct Outer{Item;}
function invoke(x:Outer):int{return native.WithReceiver<Outer>()(Outer.value,x,1);}`, "contains a private Go type"},
		{"wrong bound", `constraint Text=~bstring;
function bad<M,N extends Text>(n:N):boolean{return true;}
function use<T>():boolean{return native.Check(bad<T>,1);}`, "constraint"},
	} {
		t.Run(test.name, func(t *testing.T) {
			src := `import go native from "example.com/native";
import {inspect} from "./predicates";
` + test.source
			path := filepath.Join(root, "invalid.km")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			_, ds, err := EmitGo([]string{path}, "callbacks")
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range ds {
				if strings.Contains(d.Message, test.want) {
					return
				}
			}
			t.Fatalf("expected %q, got %v", test.want, ds)
		})
	}
	reference := `package reference
type hidden int
type predicate func(hidden)bool
type holder[V any] struct{value V}
func(h holder[V])read(_ hidden)V{return h.value}
type counter struct{amount int}
func(c counter)add(n hidden)int{c.amount+=int(n);return c.amount}
func(c *counter)change(n hidden)int{c.amount+=int(n);return c.amount}
func withReceiver[R any](f func(R,hidden)int,r R,n int)int{return f(r,hidden(n))}
func FromNil()int{return withReceiver((*counter).add,nil,1)}
func Explicit(n int)[]int{
 c:=counter{5}
 direct:=withReceiver(counter.add,c,n)
 changed:=withReceiver((*counter).change,&c,n)
 bound:=c.add
 read:=withReceiver(holder[int].read,holder[int]{n},n)
 return []int{direct,changed,c.amount,bound(hidden(n)),read,withReceiver((*counter).add,&c,n)}
}
func apply(f predicate,n int)bool{return f(hidden(n))}
func withInput[T any](f func(T,hidden)bool,x T,n int)bool{return f(x,hidden(n))}
func isInt[T ~int](x T,n hidden)bool{_,ok:=any(x).(int);return ok&&n>0}
func Input(n int)[]bool{
 type count int
 return []bool{withInput(isInt[int],1,n),withInput(isInt[count],count(1),n)}
}
func Run(n int,verified bool)[]bool{
 calls:=0
 factory:=func()func(predicate,int)bool{calls++;return apply}
 test:=func(x hidden)bool{return verified && x>0}
 direct:=apply(test,n)
 dynamic:=factory()(test,n)
 both:=func(fs ...predicate)bool{return apply(fs[0],n)&&apply(fs[1],n)}
 combined:=both(test,test)
 var saved bool
 func(){defer func(f predicate){saved=apply(f,n)}(test)}()
 ch:=make(chan bool,1)
 fn:=factory()
 go func(){ch<-fn(test,n)}()
 return []bool{direct,dynamic,combined,saved,<-ch,calls==2}
}
`
	comparison := `package callbacks_test
import ("reflect";"testing";g "callback-contracts.test";r "callback-contracts.test/reference")
func panics(fn func()int)(result bool){defer func(){result=recover()!=nil}();fn();return false}
func TestContracts(t *testing.T){
 if got,want:=panics(g.FromNil),panics(r.FromNil);got!=want||!want{t.Fatalf("nil method expression: got %v want %v",got,want)}
 for _,n:=range []int{-1,0,1,17}{
  if got,want:=g.Explicit(n),r.Explicit(n);!reflect.DeepEqual(got,want){t.Fatalf("method %d: got %v want %v",n,got,want)}
  if got,want:=g.Input(n),r.Input(n);!reflect.DeepEqual(got,want){t.Fatalf("inferred %d: got %v want %v",n,got,want)}
  if got,want:=g.Verified(n),r.Run(n,true);!reflect.DeepEqual(got,want){t.Fatalf("text %d: got %v want %v",n,got,want)}
  if got,want:=g.Raw(n),r.Run(n,false);!reflect.DeepEqual(got,want){t.Fatalf("raw %d: got %v want %v",n,got,want)}
  if got,want:=g.Apply[string](n),r.Run(n,false);!reflect.DeepEqual(got,want){t.Fatalf("Go caller %d: got %v want %v",n,got,want)}
 }
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "callback-contracts.test", generated, reference, comparison, nil, nil)
}

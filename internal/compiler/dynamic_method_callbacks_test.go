package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestDynamicMethodCallbacksMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]string{
		"go.mod":        "module dynamic-method-callbacks.test\n\ngo 1.23\n\nrequire example.com/native v0.0.0\nreplace example.com/native => ./native\n",
		"native/go.mod": "module example.com/native\n\ngo 1.23\n",
		"native/native.go": `package native
type hidden int
type callback func(hidden)int
type runner func(callback,int)int
func apply(f callback,n int)int{return f(hidden(n))}
var Mutable runner=apply
func Reset(){Mutable=apply}
func Change(){Mutable=func(f callback,n int)int{return 100+apply(f,n)}}
func Factory(trace []int)runner{
 trace[0]++
 return apply
}
func Spread()func(callback,...int)int{
 return func(f callback,ns ...int)int{return apply(f,ns[0]+ns[1])}
}
func Discard(out []int)func(callback)hidden{
 return func(f callback)hidden{out[0]=apply(f,5);return hidden(out[0])}
}
func Both()func(callback,int)(int,int){
 return func(f callback,n int)(int,int){return apply(f,n),apply(f,n+1)}
}
func Many()func(int,...callback)int{
 return func(n int,fs ...callback)int{for _,f:=range fs{n=apply(f,n)};return n}
}
func Store(out []int)func(callback,int){
 out[0]++
 return func(f callback,n int){out[1]=apply(f,n)}
}
func Send(trace []int,ch chan int)func(callback,int){
 trace[0]++
 return func(f callback,n int){ch<-apply(f,n)}
}
type privateRunner func(callback,int)hidden
func original(f callback,n int)hidden{return hidden(apply(f,n))}
var Current privateRunner=original
func ResetPrivate(){Current=original}
func ReplacePrivate(){Current=func(f callback,n int)hidden{return hidden(100+apply(f,n))}}
func Existing()callback{return func(x hidden)int{return int(x)+1}}
func Nullable()func(*hidden,callback,hidden)hidden{
 return func(p *hidden,f callback,n hidden)hidden{if p!=nil{panic("expected nil")};return hidden(f(n))}
}
func Hide(n int)hidden{return hidden(n)}
func Signal(done chan int,n int)hidden{done<-n;return hidden(n)}
func Fail()func(callback)hidden{return func(f callback)hidden{panic(apply(f,9))}}
func Read(x hidden)int{return int(x)}
func Private(trace []int)func(int,callback,int)hidden{
 trace[0]++
 return func(a int,f callback,b int)hidden{return hidden(a+apply(f,b))}
}
func Pair()func(callback,int,callback)(hidden,hidden){
 return func(f callback,n int,g callback)(hidden,hidden){return hidden(apply(f,n)),hidden(apply(g,n))}
}
func Chain()func(int,...callback)hidden{
 return func(n int,fs ...callback)hidden{for _,f:=range fs{n=apply(f,n)};return hidden(n)}
}
func Sum()func(callback,...int)hidden{
 return func(f callback,ns ...int)hidden{n:=0;for _,x:=range ns{n+=x};return hidden(apply(f,n))}
}
func Recovery()func(callback,[]int){
 return func(f callback,out []int){if recover()!=nil{out[1]=apply(f,9)}}
}
`,
		"entry.km": `import go native from "example.com/native";
constraint Number=~int;
class Offset {
 constructor(public amount:int){}
 public function add<T extends Number>(value:T):int{return int(value)+this.amount;}
 public static function plain<T extends Number>(value:T):int{return int(value);}
}
export function Run(n:int):int[]{
 const trace=[0,0];
 const next=():Offset=>{trace[1]++;return new Offset(trace[0]*10+trace[1]);};
 const direct=native.Factory(trace)(next().add,n);
 const local=native.Factory(trace);
 const nested=local(next().add,native.Factory(trace)(next().add,n));
 native.Reset();
 const change=():Offset=>{native.Change();return next();};
 const original=native.Mutable(change().add,n);
 const changed=native.Mutable(Offset.plain,n);
 const [a,b]=native.Both()(next().add,n);
 const many=native.Many()(n,next().add,next().add);
 const out=[0,0];
 native.Store(out)(next().add,n);
 const early=out[1];
 const schedule=():void=>{
  try {
   defer native.Store(out)(next().add,n);
  } finally {out[1]+=100;}
 };
 schedule();
 const task=go native.Factory(trace)(next().add,n);
 const atLaunch=trace[0]*100+trace[1];
 const result=await task;
 const ch=goChannel<int>(1);
 go native.Send(trace,ch)(next().add,n);
 const sent=<-ch;
 const discard=():void=>{defer native.Discard(out)(new Offset(3).add);};
 const stores=out[0];
 discard();
 const spread=native.Spread()(new Offset(7).add,[n,2]...);
 return [direct,nested,original,changed,a,b,many,early,stores,out[1],atLaunch,result,sent,trace[0],trace[1],out[0],spread];
}
export function Private(n:int):int[]{
 const trace=[0,0];
 const next=():Offset=>{trace[1]++;return new Offset(trace[0]*10+trace[1]);};
 const value=native.Private(trace)(trace[1],next().add,n);
 const [a,b]=native.Pair()(next().add,native.Read(value),next().add);
 const link=native.Chain();
 const chain=link(n,native.Existing(),next().add,Offset.plain,next().add);
 const nullable=native.Nullable()(nil,new Offset(5).add,7);
 native.ResetPrivate();
 const change=():Offset=>{native.ReplacePrivate();return new Offset(1);};
 const saved=native.Current(change().add,n);
 const changed=native.Current(Offset.plain,n);
 const spread=native.Read(native.Sum()(next().add,[n,2]...));
 const nested=native.Private(trace)(trace[1],next().add,native.Read(native.Private(trace)(trace[1],next().add,n)));
 return [native.Read(value),native.Read(a),native.Read(b),native.Read(chain),spread,native.Read(nested),trace[0],trace[1],native.Read(nullable),native.Read(saved),native.Read(changed)];
}
export function Tasks(n:int):int[]{
 const trace=[0,0];
 const next=():Offset=>{trace[1]++;return new Offset(trace[0]*10+trace[1]);};
 let x=n;
 const task=go native.Private(trace)(trace[1],next().add,x);
 const atLaunch=trace[0]*100+trace[1];
 x++;
 const pair=go native.Chain()(x,next().add,Offset.plain);
 const spread=go native.Sum()(next().add,[x,2]...);
 const plain=go native.Hide(x);
 const done=goChannel<int>(1);
 const signal=go native.Signal(done,n);
 detach signal;
 const sent=<-done;
 const first=await task;
 return [atLaunch,native.Read(first),native.Read(await pair),native.Read(await spread),native.Read(await plain),sent];
}
export function Failed():int{
 const task=go native.Fail()(new Offset(3).add);
 return native.Read(await task);
}
export function Recovery():int{
 const out=[0,0];
 const run=():void=>{
  defer native.Recovery()(new Offset(4).add,out);
  throw new Exception("recover");
 };
 run();
 return out[1];
}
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
	generated, ds, err := EmitGo([]string{entry}, "dynamic")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	for _, private := range []string{"native.hidden", "native.callback", "native.privateRunner"} {
		if bytes.Contains(generated, []byte(private)) {
			t.Fatalf("generated code spells private name %s", private)
		}
	}
	mapped, ds, err := EmitGoWithSourceMap([]string{entry}, "dynamic")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("mapped emission: %v %v", err, ds)
	}
	reference := `package reference
type hidden int
type callback func(hidden)int
type offset int
func (x offset) add(n hidden)int{return int(x)+int(n)}
func apply(f callback,n int)int{return f(hidden(n))}
func Run(n int)[]int{
 factories,receivers:=0,0
 factory:=func()func(callback,int)int{factories++;return apply}
 next:=func()offset{receivers++;return offset(factories*10+receivers)}
 direct:=factory()(next().add,n)
 local:=factory()
 nested:=local(next().add,factory()(next().add,n))
 mutable:=apply
 change:=func()offset{mutable=func(f callback,n int)int{return 100+apply(f,n)};return next()}
 saved:=mutable
 original:=saved(change().add,n)
 changed:=mutable(func(x hidden)int{return int(x)},n)
 pair:=next().add
 a,b:=apply(pair,n),apply(pair,n+1)
 many:=n
 for _,f:=range []callback{next().add,next().add}{many=apply(f,many)}
 out:=[2]int{}
 store:=func()func(callback,int){out[0]++;return func(f callback,n int){out[1]=apply(f,n)}}
 store()(next().add,n)
 early:=out[1]
 func(){defer store()(next().add,n);out[1]+=100}()
 task:=make(chan int,1)
 fn,f:=factory(),next().add
 go func(){task<-fn(f,n)}()
 atLaunch:=factories*100+receivers
 result:=<-task
 ch:=make(chan int,1)
 send:=func()func(callback,int){factories++;return func(f callback,n int){ch<-apply(f,n)}}
 go send()(next().add,n)
 sent:=<-ch
 stores:=out[0]
 func(){defer func(f callback)hidden{out[0]=apply(f,5);return hidden(out[0])}(offset(3).add)}()
 spread:=func(f callback,ns ...int)int{return apply(f,ns[0]+ns[1])}
 return []int{direct,nested,original,changed,a,b,many,early,stores,out[1],atLaunch,result,sent,factories,receivers,out[0],spread(offset(7).add,[]int{n,2}...)}
}
func Private(n int)[]int{
 factories,receivers:=0,0
 next:=func()offset{receivers++;return offset(factories*10+receivers)}
 factory:=func()func(int,callback,int)hidden{
  factories++
  return func(a int,f callback,b int)hidden{return hidden(a+apply(f,b))}
 }
 fn:=factory()
 before:=receivers
 value:=fn(before,next().add,n)
 first,second:=next().add,next().add
 a,b:=first(value),second(value)
 chain:=n+1
 for _,f:=range []callback{next().add,func(x hidden)int{return int(x)},next().add}{chain=apply(f,chain)}
 spread:=apply(next().add,n+2)
 outer:=factory()
 left:=receivers
 receiver:=next().add
 inner:=factory()
 right:=receivers
 nested:=outer(left,receiver,int(inner(right,next().add,n)))
 nullable:=func(p *hidden,f callback,n hidden)hidden{if p!=nil{panic("expected nil")};return hidden(f(n))}
 current:=apply
 saved:=current
 change:=func()offset{current=func(f callback,n int)int{return 100+apply(f,n)};return 1}
 previous:=saved(change().add,n)
 changed:=current(offset(0).add,n)
 return []int{int(value),a,b,chain,spread,int(nested),factories,receivers,int(nullable(nil,offset(5).add,7)),previous,changed}
}
func Tasks(n int)[]int{
 factories,receivers:=0,0
 next:=func()offset{receivers++;return offset(factories*10+receivers)}
 x:=n
 factories++
 first:=make(chan hidden,1)
 before:=receivers
 go func(a int,f callback,b int){first<-hidden(a+apply(f,b))}(before,next().add,x)
 atLaunch:=factories*100+receivers
 x++
 second,third:=make(chan hidden,1),make(chan hidden,1)
 go func(f callback){second<-hidden(apply(f,x))}(next().add)
 go func(f callback,ns ...int){third<-hidden(apply(f,ns[0]+ns[1]))}(next().add,[]int{x,2}...)
 done:=make(chan int,1)
 go func(){done<-n}()
 return []int{atLaunch,int(<-first),int(<-second),int(<-third),x,<-done}
}
func Failed()int{
 caught:=make(chan any,1)
 go func(){defer func(){caught<-recover()}();panic(apply(offset(3).add,9))}()
 panic(<-caught)
}
func Recovery()(result int){
 defer func(f callback){if recover()!=nil{result=apply(f,9)}}(offset(4).add)
 panic("recover")
}
`
	comparison := `package dynamic_test
import ("reflect";"testing";g "dynamic-method-callbacks.test";r "dynamic-method-callbacks.test/reference")
func recoverValue(f func()int)(v any){defer func(){v=recover()}();f();return nil}
func TestMethods(t *testing.T){
 if got,want:=recoverValue(g.Failed),recoverValue(r.Failed);got!=want||want!=12{t.Fatalf("panic: got %v want %v",got,want)}
 for _,n:=range []int{-1<<31,-13,-1,0,1,19,1<<31-1}{
  if got,want:=g.Tasks(n),r.Tasks(n);!reflect.DeepEqual(got,want){t.Fatalf("tasks %d: got %v, want %v",n,got,want)}
  if got,want:=g.Private(n),r.Private(n);!reflect.DeepEqual(got,want){t.Fatalf("private %d: got %v, want %v",n,got,want)}
  if got,want:=g.Run(n),r.Run(n);!reflect.DeepEqual(got,want){t.Fatalf("n=%d: got %v, want %v",n,got,want)}
 }
 if got,want:=g.Recovery(),r.Recovery();got!=want{t.Fatalf("recover: got %d want %d",got,want)}
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "dynamic-method-callbacks.test", generated, reference, comparison, nil, nil)
}

package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContextualFunctionValuesMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]string{
		"models.km": `import go errors from "errors";
export function Identity<T>(v:T):T{return v;}
export function Pair<T,U>(a:T,b:U):(T,U){return a,b;}
export function First<T>(...values:T[]):T{return values[0];}
export function Checked<T>(v:T,success:boolean):Result<T>{if(!success){return fail(errors.New("failure"));}return ok(v);}
export class Item{constructor(public value:int){}}
export interface View{function read():int;}
export function Produce<T>(produce:()=>T):T{return produce();}
export function CheckedProduce<T>(produce:()=>T,success:boolean):Result<T>{if(!success){return fail(errors.New("failure"));}return ok(produce());}
export function PairProduce<T>(produce:()=>T):(T,int){return produce(),7;}
export function Forward<T>(produce:()=>Result<T>):Result<T>{return produce();}
`,
		"entry.km": `import {Identity as Id,Pair,First,Checked,Item,Produce,CheckedProduce,PairProduce,Forward,View} from "./models";
import go slices from "slices";
import go {Compare as compare} from "cmp";
alias Callback=(value:int)=>int;
const global:Callback=Id;
constraint Mixed=Callback|int;
function mixed<T extends Mixed>(value:T):T{const f:(v:T)=>T=Id;return f(value);}
export function MixedInt(value:int):int{return mixed(value);}
export function MixedCallback():int{const f:Callback=(v)=>v+7;return mixed(f)(0);}
class Box{public callback:Callback=Id;}
function make():Callback{return Id;}
function apply<T>(callback:(value:T)=>T,value:T):T{return callback(value);}
function applyLast<T>(value:T,callback:(value:T)=>T):T{return callback(value);}
let trace=0;
function tick(value:int):int{trace=trace*10+value;return value;}
function outer<T>(value:T):T{const f:(v:T)=>T=Id;return f(value);}
export function Run(n:int):int[]{
 trace=0;
 let local:Callback=(value)=>value+100;local=Id;
 const callbacks:Callback[]=[Id,Id];const holder:{f:Callback}={f:Id};
 const pair:(a:int,b:bstring)=>(int,bstring)=Pair<int>;const [a,b]=pair(n,b"raw");
 const factory:()=>Callback=()=>Id;const first:(...values:int[])=>int=First;
 const values=[n+3,n,n+1];const clone:(values:int[])=>int[]=slices.Clone<int[]>;
 const copied=clone(values);copied[0]+=10;slices.SortFunc(values,compare);
 const x=apply(Id,tick(1));const y=applyLast(tick(2),Id);
 const task=go global(n+6);
 return [global(n),local(n),callbacks[1](n+1),holder.f(n+2),a,len(b),factory()(n+3),first(n+4,n+5),make()(n+5),new Box().callback(n+7),copied[0],values[0],x,y,trace,outer(n+8),await task];
}

export function Text(value:string):string{const f:(v:string)=>string=Id;return f(value);}
export function ResultValue(value:int,success:boolean):Result<int>{const f:(v:int,success:boolean)=>Result<int>=Checked;return f(value,success);}
export function Nullable(value:Item|null):Item|null{const f:(v:Item|null)=>Item|null=Id;return f(value);}
export function MakeIdentity():(value:Item)=>Item{return Id;}
export function MakeExplicit():(value:Item)=>Item{return Id<Item>;}
export function MakeProducer():(produce:()=>Item)=>Item{return Produce;}
export function MakeCheckedProducer():(produce:()=>Item,success:boolean)=>Result<Item>{return CheckedProduce;}
export function MakePairProducer():(produce:()=>Item)=>(Item,int){return PairProduce;}
export function MakeFirst():(...values:Item[])=>Item{return First;}
export function MakeForwarder():(produce:()=>Result<Item>)=>Result<Item>{return Forward;}
export function MakeViewIdentity():(value:View)=>View{return Id;}
`,
	}
	for name, input := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(input), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	entry := []string{filepath.Join(root, "entry.km")}
	generated, ds, err := EmitGo(entry, "contextual")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap(entry, "contextual")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("source map: %v %v", err, ds)
	}
	reference := `package reference
import("errors";"slices";"cmp")
func id[T any](v T)T{return v}
func pair[T,U any](a T,b U)(T,U){return a,b}
func first[T any](vs ...T)T{return vs[0]}
func checked[T any](v T,success bool)(T,error){if !success{var zero T;return zero,errors.New("failure")};return v,nil}
func MixedInt(v int)int{return id(v)}
func MixedCallback()int{return id(func(v int)int{return v+7})(0)}
type callback=func(int)int
var global callback=id
type box struct{callback callback}
func makeCallback()callback{return id}
func apply[T any](callback func(T)T,value T)T{return callback(value)}
func applyLast[T any](value T,callback func(T)T)T{return callback(value)}
var trace int
func tick(v int)int{trace=trace*10+v;return v}
func outer[T any](v T)T{var f func(T)T=id;return f(v)}
func Run(n int)[]int{trace=0;local:=func(v int)int{return v+100};local=id;callbacks:=[]callback{id[int],id[int]};holder:=struct{f callback}{id[int]};var p func(int,string)(int,string)=pair[int];a,b:=p(n,"raw");var factory func()callback=func()callback{return id};var f func(...int)int=first;values:=[]int{n+3,n,n+1};var clone func([]int)[]int=slices.Clone[[]int];copied:=clone(values);copied[0]+=10;slices.SortFunc(values,cmp.Compare);x:=apply(id,tick(1));y:=applyLast(tick(2),id);task:=make(chan int,1);go func(){task<-global(n+6)}();return []int{global(n),local(n),callbacks[1](n+1),holder.f(n+2),a,len(b),factory()(n+3),f(n+4,n+5),makeCallback()(n+5),box{id[int]}.callback(n+7),copied[0],values[0],x,y,trace,outer(n+8),<-task}}
func Text(v string)string{var f func(string)string=id;return f(v)}
func ResultValue(v int,success bool)(int,error){var f func(int,bool)(int,error)=checked;return f(v,success)}
type Item struct{Value int}
type View interface{Read()int}
func MakeViewIdentity()func(View)View{return func(v View)View{if v==nil{panic("non-null")};return id(v)}}
func Nullable(v *Item)*Item{var f func(*Item)*Item=id;return f(v)}
func MakeIdentity()func(*Item)*Item{return func(v *Item)*Item{if v==nil{panic("non-null")};return id(v)}}
func MakeForwarder()func(func()(*Item,error))(*Item,error){return func(produce func()(*Item,error))(*Item,error){if produce==nil{panic("non-null")};v,e:=produce();if e==nil&&v==nil{panic("non-null")};return v,e}}
func MakeProducer()func(func()*Item)*Item{return func(produce func()*Item)*Item{if produce==nil{panic("non-null")};v:=produce();if v==nil{panic("non-null")};return v}}
func MakeCheckedProducer()func(func()*Item,bool)(*Item,error){return func(produce func()*Item,success bool)(*Item,error){if produce==nil{panic("non-null")};if !success{return nil,errors.New("failure")};return MakeProducer()(produce),nil}}
func MakePairProducer()func(func()*Item)(*Item,int){return func(produce func()*Item)(*Item,int){return MakeProducer()(produce),7}}
func MakeFirst()func(...*Item)*Item{return func(values ...*Item)*Item{for _,v:=range values{if v==nil{panic("non-null")}};return values[0]}}
`
	comparison := `package contextual_test
import("reflect";"testing";g "contextual-functions.test";r "contextual-functions.test/reference")
type view struct{}
func(*view)Read()int{return 7}
type typedError struct{}
func(*typedError)Error()string{return "typed error"}
func panics(f func())(yes bool){defer func(){yes=recover()!=nil}();f();return false}
func TestValues(t *testing.T){
 for _,n:=range []int{-12,0,31}{if a,b:=g.Run(n),r.Run(n);!reflect.DeepEqual(a,b){t.Fatal(n,a,b)};for _,success:=range []bool{false,true}{a,ae:=g.ResultValue(n,success);b,be:=r.ResultValue(n,success);if a!=b||(ae==nil)!=(be==nil){t.Fatal(a,ae,b,be)};if ae!=nil&&ae.Error()!=be.Error(){t.Fatal(ae,be)}}}
 for _,s:=range []string{"","hello","金木犀🍊"}{if g.Text(s)!=r.Text(s){t.Fatal(s)}}
 if g.MixedInt(0)!=r.MixedInt(0)||g.MixedInt(9)!=r.MixedInt(9)||g.MixedCallback()!=r.MixedCallback(){t.Fatal("mixed bounds")}
 if g.Nullable(nil)!=nil||r.Nullable(nil)!=nil{t.Fatal("absence")}
 a,b:=g.NewItem(7),&r.Item{Value:7};if g.Nullable(a)!=a||r.Nullable(b)!=b||g.MakeIdentity()(a)!=a||r.MakeIdentity()(b)!=b{t.Fatal("identity")}
 if a,b:=panics(func(){g.MakeIdentity()(nil)}),panics(func(){r.MakeIdentity()(nil)});a!=b||!a{t.Fatal("native contract",a,b)}
 checks:=[]struct{got,want func()}{
 {func(){g.MakeExplicit()(nil)},func(){r.MakeIdentity()(nil)}},
 {func(){g.MakeViewIdentity()(nil)},func(){r.MakeViewIdentity()(nil)}},
 {func(){g.MakeProducer()(nil)},func(){r.MakeProducer()(nil)}},
 {func(){g.MakeProducer()(func()*g.Item{return nil})},func(){r.MakeProducer()(func()*r.Item{return nil})}},
 {func(){g.MakeCheckedProducer()(func()*g.Item{return nil},true)},func(){r.MakeCheckedProducer()(func()*r.Item{return nil},true)}},
 {func(){g.MakePairProducer()(func()*g.Item{return nil})},func(){r.MakePairProducer()(func()*r.Item{return nil})}},
 {func(){g.MakeFirst()(a,nil)},func(){r.MakeFirst()(b,nil)}},
 {func(){g.MakeForwarder()(func()(*g.Item,error){return nil,nil})},func(){r.MakeForwarder()(func()(*r.Item,error){return nil,nil})}},
 }
 for i,c:=range checks{if x,y:=panics(c.got),panics(c.want);x!=y||!x{t.Fatal("boundary",i,x,y)}}
 if x,y:=g.MakeProducer()(func()*g.Item{return a}),r.MakeProducer()(func()*r.Item{return b});x!=a||y!=b{t.Fatal("producer identity")}
 if x,xe:=g.MakeCheckedProducer()(func()*g.Item{return nil},false);x!=nil||xe==nil{t.Fatal("failure zero",x,xe)}
 if y,ye:=r.MakeCheckedProducer()(func()*r.Item{return nil},false);y!=nil||ye==nil{t.Fatal("reference failure zero",y,ye)}
 if x,xn:=g.MakePairProducer()(func()*g.Item{return a});x!=a||xn!=7{t.Fatal("pair")}
 if x,y:=g.MakeFirst()(a),r.MakeFirst()(b);x!=a||y!=b{t.Fatal("rest")}
 v:=(*view)(nil);if g.MakeViewIdentity()(v)!=v||r.MakeViewIdentity()(v)!=v{t.Fatal("typed nil interface")}
 x,xe:=g.MakeForwarder()(func()(*g.Item,error){return nil,(*typedError)(nil)});y,ye:=r.MakeForwarder()(func()(*r.Item,error){return nil,(*typedError)(nil)});if x!=nil||y!=nil||xe==nil||ye==nil||xe.Error()!=ye.Error(){t.Fatal("typed nil error",x,xe,y,ye)}
}
`
	runGeneratedGoDifferentialTest(t, root, "contextual-functions.test", generated, reference, comparison)
}

func TestContextualFunctionValuePrivateMethodDiagnostics(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]string{
		"go.mod":        "module contextual-private.test\n\ngo 1.23\nrequire example.com/native v0.0.0\nreplace example.com/native => ./native\n",
		"native/go.mod": "module example.com/native\n\ngo 1.23\n",
		"native/native.go": `package native
type hidden int
type hiddenShift int
func Accept(f func(hidden)hidden)int{return int(f(7))}
func Factory()func(func(hidden)hidden)int{return Accept}
func Generic[T ~int](v T)hidden{return 7}
func HiddenPair()(hidden,hidden){return 1,2}
func Combine[T ~int](x,y T)hidden{return hidden(x+y)}
type privateView interface{ Value() int }
type View interface{ Value() int }
func (v hidden) Value()int{return int(v)}
func WithPrivate[T ~int](x T,y privateView)hidden{return hidden(x)}
func WithView[T ~int](x T,y View)hidden{return hidden(x)}
func WithMany[T ~int](x T,ys ...View)hidden{return hidden(x)}
func MixedPair()(hidden,int){return 1,2}
func TextPair[T ~string](x,y T)T{return x+y}
func Identity[T any](v T)T{return v}
func TextOnly[T ~string](v T)T{return v}
func LogPrivate[T any](x T,f func(T)T,extra privateView,shift hiddenShift){}
func Apply[T any](v T,f func(T)T)hidden{return 7}
func Private()func(func(hidden)hidden)hidden{return func(f func(hidden)hidden)hidden{return f(1)}}
`,
	}
	for name, input := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(input), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const prefix = `import go native from "example.com/native";
constraint Text = ~string;
class Keeper{
 public function id<T>(v:T):T{return v;}
 public function text<T extends Text>(v:T):T{return v;}
}
const k=new Keeper();
const value=`
	for _, test := range []struct{ name, call, want string }{
		{"private result constraint", "native.Private()(k.text)", "constraint"},
		{"generic Task constraint", "():void=>{const task=go native.Generic(true);detach task;}", "cannot infer Go type arguments"},
		{"untyped nil", "():void=>{const task=go native.Generic(nil);detach task;}", "cannot infer Go type arguments"},
		{"deferred callback with an unnameable runtime shift context", "():void=>{let n=1;const v=native.Generic(n);try{defer native.LogPrivate(v,native.Identity,v,1.0<<n);}finally{}}", "cannot preserve private callback inference"},
		{"private generic callback constraint", "():void=>{const task=go native.Apply(native.Generic(1),native.TextOnly);detach task;}", "inferred generic function type argument contains a private Go type"},
		{"private tuple arity", "():void=>{const task=go native.Generic(native.HiddenPair());detach task;}", "too many arguments"},
		{"private tuple conflict", "():void=>{const task=go native.Combine(native.MixedPair());detach task;}", "cannot infer Go type arguments"},
		{"private tuple constraint", "():void=>{const task=go native.TextPair(native.HiddenPair());detach task;}", "does not satisfy"},
		{"unnameable interface target", "():void=>{const task=go native.WithPrivate(native.HiddenPair());detach task;}", "cannot preserve the inferred private Go type argument"},
		{"tuple missing interface method", "():void=>{const task=go native.WithView(native.MixedPair());detach task;}", "does not implement"},
		{"direct missing interface method", "():void=>{const task=go native.WithView(native.Generic(1),2);detach task;}", "does not implement"},
		{"variadic missing interface method", "():void=>{const task=go native.WithMany(native.Generic(1),native.Generic(2),3);detach task;}", "does not implement"},
		{"private Task constraint", "():void=>{const task=go native.Private()(k.text);const n=await task;}", "constraint"},
		{"dynamic constraint", "native.Factory()(k.text)", "constraint"},
		{"constraint", "native.Accept(k.text)", "constraint"},
	} {
		t.Run(test.name, func(t *testing.T) {
			entry := filepath.Join(root, "entry.km")
			if err := os.WriteFile(entry, []byte(prefix+test.call+";"), 0o644); err != nil {
				t.Fatal(err)
			}
			_, ds, err := EmitGo([]string{entry}, "contextual")
			if err != nil {
				t.Fatal(err)
			}
			for _, diagnostic := range ds {
				if strings.Contains(diagnostic.Message, test.want) {
					return
				}
			}
			t.Fatalf("missing source diagnostic %q: %v", test.want, ds)
		})
	}
}

func TestContextualGoCallbackInfersPrivateType(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]string{
		"go.mod":        "module contextual-go-private.test\n\ngo 1.23\nrequire example.com/native v0.0.0\nreplace example.com/native => ./native\n",
		"native/go.mod": "module example.com/native\n\ngo 1.23\n",
		"native/internal/detail/detail.go": `package detail
type hidden int
type Comparator func(hidden,hidden)int
func Compare(c Comparator,n int)int{return c(hidden(n),4)}
`,
		"native/native.go": `package native
import "example.com/native/internal/detail"
type hidden int
type comparator func(hidden,hidden)int
func Accept(f func(hidden)hidden)int{return int(f(7))}
func Save(out []int,c comparator,n int){out[0]=c(hidden(n),4)}
func Offset(delta int)comparator{return func(a,b hidden)int{return int(a-b)+delta}}
func CompareUsing(c comparator,left,right int)int{return c(hidden(left),hidden(right))}
func Factory()func(comparator,int,int)int{return CompareUsing}
func Writer(out []int,index int)func(comparator,int,int){
 return func(c comparator,left,right int){out[index]=out[index]*10+CompareUsing(c,left,right)+2}
}
func Recover(c comparator,out []int){
 if recover()!=nil{out[0]=CompareUsing(c,3,4)}
}
func Pair[A,B any](a A,b B)(A,B){return a,b}
func PairUsing(f func(int,hidden)(int,hidden),n int)int{a,b:=f(n,hidden(n+2));return a+int(b)}
func Check(f func(hidden)bool,n int)bool{return f(hidden(n))}
func WriteCheck(f func(hidden)bool,out []bool,n int){out[0]=Check(f,n)}
func Foreign(c detail.Comparator,n int)int{return detail.Compare(c,n)}
func Variadic(n int,callbacks ...func(hidden,hidden)int)int{
 for _,callback:=range callbacks{n+=callback(hidden(n),hidden(4))}
 return n
}
func Spread(c comparator,values ...int)int{return CompareUsing(c,values[0],values[1])}
`,
		"callbacks.km": `class Base{}
class Box<T> extends Base{constructor(public value:T){super();}}
function box<T>(value:T):Base{return new Box<T>(value);}
export function checked<T>(value:T):boolean{const [_,ok]=box(value) as? Box<T>;return ok;}
export constraint Ints=~int;
export function pair<A,B extends Ints>(a:A,b:B):(A,B){return a,b+1;}
`,
		"entry.km": `import {checked,pair as sourcePair} from "./callbacks";
import go cmp from "cmp";
import go {Compare as compare} from "cmp";
import go native from "example.com/native";
import go {CompareUsing as use} from "example.com/native";
constraint Integer=~int;
class Keeper {
 constructor(public delta:int){}
 public function id<T>(value:T):T{return value;}
 public static function same<T>(value:T):T{return value;}
 public function compare<T extends Integer>(a:T,b:T):int{return int(a-b)+this.delta;}
 public function pair<A,B extends Integer>(a:A,b:B):(A,B){return a,b+1;}
}
struct Counter<V>{
 public value:V;
 public function read<T>(a:T,b:T):V{return this.value;}
 public calls:int;
 public pointer function count<T>(a:T,b:T):int{this.calls++;return this.calls;}
}
function viaPointer<V>(counter:*Counter<V>,n:int):int{
 return native.Variadic(n,counter.count,counter.count);
}
const initial=native.Accept(new Keeper(1).id);
export function Methods(n:int):int[]{
 let order=0;
 const next=(digit:int):Keeper=>{order=10*order+digit;return new Keeper(digit);};
 const direct=use(next(1).compare,n,4);
 const multiple=native.PairUsing(next(2).pair<int>,n);
 const variable=native.Variadic(n,next(3).compare,next(4).compare);
 const out=[0];
 let atDefer=0;
 const schedule=():void=>{
  defer native.Save(out,next(5).compare,n);
  atDefer=order;
 };
 schedule();
 const task=go native.CompareUsing(next(6).compare,n,4);
 const atLaunch=order;
 const result=await task;
 let counter=Counter<int>{value:n,calls:0};
 const capture=():void=>{
  defer native.Save(out,counter.read,n);
  counter.value=99;
 };
 const saved=out[0];
 capture();
 const count=viaPointer(&counter,n);
 const same=native.Accept(Keeper.same);
 const foreign=native.Foreign(new Keeper(7).compare,n);
 return [initial,direct,multiple,variable,saved,atDefer,atLaunch,result,out[0],order,count,counter.calls,same,foreign];
}
export function Apply(n:int):int[]{
 let order=0;
 const next=(digit:int,value:int):int=>{order=10*order+digit;return value;};
 const direct=use(cmp.Compare,next(1,n),next(2,4));
 const dynamic=native.Factory()(compare,next(3,4),next(4,n));
 const pair=native.PairUsing(native.Pair<int>,next(5,n));
 const callbacks=native.Variadic(n,cmp.Compare,compare);
 const spread=native.Spread(cmp.Compare,[next(6,n),next(7,4)]...);
 return [direct,dynamic,pair,callbacks,spread,order];
}
export function Capture(n:int):int[]{
 let order=0;
 const next=(digit:int,value:int):int=>{order=10*order+digit;return value;};
 const out=[0,0];
 const schedule=():void=>{
  defer native.Writer(out,next(1,0))(compare,next(2,n),next(3,4));
  defer native.Writer(out,next(4,0))(cmp.Compare,next(5,4),next(6,n));
  out[1]=order;
 };
 schedule();
 const task=go native.Spread(cmp.Compare,[next(7,n),next(8,4)]...);
 const atLaunch=order;
 const pair=go native.PairUsing(native.Pair<int>,next(9,n));
 const foreign=go native.Foreign(compare,n);
 const actual=await task;
 const paired=await pair;
 return [out[0],out[1],atLaunch,actual,paired,await foreign,order];
}
export function Recovery():int{
 const out=[0];
 const recoverPanic=():void=>{defer native.Recover(cmp.Compare,out);throw new Exception("callback");};
 recoverPanic();
 return out[0];
}
export function SourceCallbacks(n:int):(int,boolean,boolean,boolean){
 const pair=native.PairUsing(sourcePair<int>,n);
 const direct=native.Check(checked,n);
 const out=[false];
 const schedule=():void=>{defer native.WriteCheck(checked,out,n);};
 schedule();
 const task=go native.Check(checked,n);
 return pair,direct,out[0],await task;
}
`,
	}
	for name, input := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(input), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	generated, diagnostics, err := EmitGo([]string{filepath.Join(root, "entry.km")}, "contextual")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	// A source contract can include the package path in a nominal type tag.
	// The Go source must never import that package or select a private name.
	if strings.Contains(string(generated), ".hidden") || strings.Contains(string(generated), ".comparator") || strings.Contains(string(generated), "\"example.com/native/internal/detail\"") {
		t.Fatalf("generated code named private storage:\n%s", generated)
	}
	mapped, diagnostics, err := EmitGoWithSourceMap([]string{filepath.Join(root, "entry.km")}, "contextual")
	if err != nil || len(diagnostics) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("mapped callback emission: %v %v", err, diagnostics)
	}
	reference := `package reference
import("cmp";"example.com/native")
func identity[T any](v T)T{return v}
func Methods(n int)[]int{
 order:=0
 next:=func(digit int)int{order=10*order+digit;return digit}
 direct:=native.CompareUsing(native.Offset(next(1)),n,4)
 next(2)
 multiple:=native.PairUsing(pairSource[int],n)
 variable:=native.Variadic(n,native.Offset(next(3)),native.Offset(next(4)))
 out:=[]int{0}
 atDefer:=0
 func(){
  defer native.Save(out,native.Offset(next(5)),n)
  atDefer=order
 }()
 callback:=native.Offset(next(6))
 result:=make(chan int,1)
 go func(){result<-native.CompareUsing(callback,n,4)}()
 atLaunch:=order
 saved:=out[0]
 counter:=n
 func(){defer func(value int){out[0]=value}(counter);counter=99}()
 calls:=0
 count:=func()int{calls++;return calls}
 total:=n
 total+=count()
 total+=count()
 return []int{native.Accept(identity),direct,multiple,variable,saved,atDefer,atLaunch,<-result,out[0],order,total,calls,native.Accept(identity),n-4+7}
}
func Apply(n int)[]int{
 order:=0
 next:=func(digit,value int)int{order=10*order+digit;return value}
 direct:=native.CompareUsing(cmp.Compare,next(1,n),next(2,4))
 dynamic:=native.Factory()(cmp.Compare,next(3,4),next(4,n))
 pair:=native.PairUsing(native.Pair[int],next(5,n))
 callbacks:=native.Variadic(n,cmp.Compare,cmp.Compare)
 spread:=native.Spread(cmp.Compare,[]int{next(6,n),next(7,4)}...)
 return []int{direct,dynamic,pair,callbacks,spread,order}
}
func Capture(n int)[]int{
 order:=0
 next:=func(digit,value int)int{order=10*order+digit;return value}
 out:=[]int{0,0}
 func(){
  defer native.Writer(out,next(1,0))(cmp.Compare,next(2,n),next(3,4))
  defer native.Writer(out,next(4,0))(cmp.Compare,next(5,4),next(6,n))
  out[1]=order
 }()
 values:=[]int{next(7,n),next(8,4)}
 task:=make(chan int,1)
 go func(){task<-native.Spread(cmp.Compare,values...)}()
 atLaunch:=order
 pairInput:=next(9,n)
 pair:=make(chan int,1)
 go func(){pair<-native.PairUsing(native.Pair[int],pairInput)}()
 foreign:=make(chan int,1)
 go func(){foreign<-native.Foreign(cmp.Compare,n)}()
 return []int{out[0],out[1],atLaunch,<-task,<-pair,<-foreign,order}
}
func Recovery()int{
 out:=[]int{0}
 func(){defer native.Recover(cmp.Compare,out);panic("callback")}()
 return out[0]
}
func pairSource[A any,B ~int](a A,b B)(A,B){return a,b+1}
type box[T any] struct{value T}
func matchSource[T any](value T)bool{var stored any=box[T]{value};_,ok:=stored.(box[T]);return ok}
func SourceCallbacks(n int)(int,bool,bool,bool){
 pair:=native.PairUsing(pairSource[int],n)
 direct:=native.Check(matchSource,n)
 out:=[]bool{false}
 func(){defer native.WriteCheck(matchSource,out,n)}()
 task:=make(chan bool,1)
 go func(){task<-native.Check(matchSource,n)}()
 return pair,direct,out[0],<-task
}
`
	comparison := `package contextual_test
import("reflect";"testing";g "contextual-go-private.test";r "contextual-go-private.test/reference")
func TestCallbacks(t *testing.T){
 for _,n:=range []int{-3,4,9}{
  if got,want:=g.Methods(n),r.Methods(n);!reflect.DeepEqual(got,want){t.Fatalf("methods %d: got %v want %v",n,got,want)}
  if got,want:=g.Apply(n),r.Apply(n);!reflect.DeepEqual(got,want){t.Fatalf("%d: got %v want %v",n,got,want)}
  if got,want:=g.Capture(n),r.Capture(n);!reflect.DeepEqual(got,want){t.Fatalf("capture %d: got %v want %v",n,got,want)}
  a,b,c,d:=g.SourceCallbacks(n)
  e,f,h,i:=r.SourceCallbacks(n)
  if a!=e||b!=f||c!=h||d!=i{t.Fatalf("source %d: got %d %t %t %t, want %d %t %t %t",n,a,b,c,d,e,f,h,i)}
 }
 if got,want:=g.Recovery(),r.Recovery();got!=want{t.Fatalf("recovery: got %d want %d",got,want)}
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "contextual-go-private.test", generated, reference, comparison, nil, nil)
	invalid := filepath.Join(root, "bad-bound.km")
	if err := os.WriteFile(invalid, []byte(`import go native from "example.com/native";
constraint Text=~bstring;
function check<T extends Text>(value:T):boolean{return len(value)>0;}
const bad=native.Check(check,7);
`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, diagnostics, err = EmitGo([]string{invalid}, "contextual")
	if err != nil || len(diagnostics) != 1 || !strings.Contains(diagnostics[0].Message, "type parameter constraint for generic function value") {
		t.Fatalf("invalid native callback bound: %v %v", err, diagnostics)
	}
}

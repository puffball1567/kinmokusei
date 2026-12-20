package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123GenericLiteralContextRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "entry.km")
	const source = `
import go slices from "slices";
import go maps from "maps";
type Pair<T>=distinct [2]T;
type Table<K,V>=distinct Map<K,V>;
function pick<T>(xs:T[],v:T):T{if(len(xs)==0){return v;}return xs[0];}
function batch<T>(xs:Pair<T>[],v:T):T{return xs[0][1];}
function lookup<K extends comparable,V>(xs:Table<K,V>,k:K,v:V):V{const [x,ok]=xs[k];if(ok){return x;}return v;}
function combine<T>(xs:T[],a:T,b:T):T{if(xs===nil){return a;}return b;}
function visit<T>(xs:T[],f:(v:T)=>T):T{return f(xs[0]);}

export function Probe(n:byte):int[] {
 const bs:byte[]=[n,255];
 const m:Map<bstring,byte>={a:n};
 let score=0;
 if(slices.Equal([0,255],bs)){score++;}
 if(maps.Equal({a:255},m)){score+=2;}
 const whole=slices.Concat([],[0,255],bs);
 const key:string="key";
 const a=pick([],n);
 const b=batch([[0,1<<7]],n);
 const c=lookup({key:255},key,n);
 const d=visit([2],(x:byte):byte=>x^n);
 return [int(a),int(b),int(c),int(d),len(whole),int(whole[2]),score];
}
export function Order(seed:int):int[]{
 let x=seed;
 const next=():int=>{x++;return x;};
 const value=combine([],next(),next());
 const other=combine([next()],next(),next());
 return [value,other,x];
}
`
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{entry}, "contexts")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap([]string{entry}, "contexts")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("mapped: %v %v", err, ds)
	}
	const reference = `package reference
import("slices";"maps")
type pair[T any] [2]T
type table[K comparable,V any] map[K]V
func pick[T any](xs []T,v T)T{if len(xs)==0{return v};return xs[0]}
func batch[T any](xs []pair[T],v T)T{return xs[0][1]}
func lookup[K comparable,V any](xs table[K,V],k K,v V)V{if x,ok:=xs[k];ok{return x};return v}
func combine[T any](xs []T,a,b T)T{if xs==nil{return a};return b}
func visit[T any](xs []T,f func(T)T)T{return f(xs[0])}
func Probe(n byte)[]int{
 bs:=[]byte{n,255}
 m:=map[string]byte{"a":n}
 score:=0
 if slices.Equal([]byte{0,255},bs){score++}
 if maps.Equal(map[string]byte{"a":255},m){score+=2}
 whole:=slices.Concat([]byte{},[]byte{0,255},bs)
 a:=pick([]byte{},n)
 b:=batch([]pair[byte]{{0,1<<7}},n)
 c:=lookup(table[string,byte]{"key":255},"key",n)
 d:=visit([]byte{2},func(x byte)byte{return x^n})
 return []int{int(a),int(b),int(c),int(d),len(whole),int(whole[2]),score}
}
func Order(seed int)[]int{
 x:=seed
 next:=func()int{x++;return x}
 value:=combine([]int{},next(),next())
 other:=combine([]int{next()},next(),next())
 return []int{value,other,x}
}
`
	const comparison = `package contexts_test
import (
 "testing"
 "slices"
 g "generic-literal-order.test"
 r "generic-literal-order.test/reference"
)
func TestContexts(t *testing.T){
 for i:=0;i<256;i++{
  n:=byte(i)
  if got,want:=g.Probe(n),r.Probe(n);!slices.Equal(got,want){t.Fatalf("Probe(%d)=%v, want %v",i,got,want)}
  if got,want:=g.Order(i-128),r.Order(i-128);!slices.Equal(got,want){t.Fatalf("Order(%d)=%v, want %v",i-128,got,want)}
 }
}
`
	runGeneratedGoDifferentialTest(t, root, "generic-literal-order.test", generated, reference, comparison)
}

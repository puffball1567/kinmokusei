package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123ComputedMapKeysRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "entry.km")
	const dependency = `export function offset(n:int):int{return n+40;}`
	const source = `
import {offset as fromModule} from "./keys";
type Pair=distinct [2]byte;
type Grid=distinct Map<Pair,int>;
type Scores=distinct Map<string,int>;
class Base {constructor(public n:int){}}
class Child extends Base {constructor(n:int){super(n);}}
function stamp<T extends comparable>(key:T,n:int):Map<T,int>{return {[key]:n};}

export function Data(n:byte):int[] {
  const k=int(n);
  const player="alice";
  const a:Scores={player:1,[player]:k,[player+"!"]:k+1};
  const grid=Grid{[[n,255]]:2,[[n,0]]:3};
  const child=new Child(k);
  const objects:Map<Base,int>={[child]:k+5};
  const b=Map<int,int>{[fromModule(k)]:7};
  const c:Map<int,int>={[fromModule(k)]:8};
  const m=stamp(player,k+6);
  return [a["player"],a[player],a["alice!"],grid[[n,255]],grid[[n,0]],objects[child],b[k+40],c[k+40],m["alice"]];
}

export function Order(seed:int):int[] {
  let x=seed;
  const next=():int=>{x++;return x;};
  const m=Map<int,int>{[x]:next(),[next()]:x,[next()]:next()};
  const nested:Map<int,Map<int,int>>={[x]:{[next()]:x}};
  const repeats=Map<int,int>{[x]:1,[x]:2};
  const read=Map<int,int>{[seed]:x,[next()]:x};
  return [m[seed],m[seed+2],m[seed+3],nested[seed+4][seed+5],repeats[seed+5],read[seed],read[seed+6],x];
}

export function Trace(n:byte,s:int,log:(x:int)=>void):int {
  const key=():byte=>{log(1);return n;};
  const shift=():int=>{log(2);return s;};
  const value=():int=>{log(3);return 9;};
  const m:Grid={[[key(),1<<shift()]]:value()};
  return m[[n,1<<s]];
}
`
	for path, src := range map[string]string{filepath.Join(root, "keys.km"): dependency, entry: source} {
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	generated, ds, err := EmitGo([]string{entry}, "computed")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap([]string{entry}, "computed")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("mapped: %v %v", err, ds)
	}
	const reference = `package reference
type pair [2]byte
type grid map[pair]int
type scores map[string]int
func offset(n int) int{return n+40}
func stamp[T comparable](key T,n int) map[T]int{return map[T]int{key:n}}
func Data(n byte) []int {
 k:=int(n)
 player:="alice"
 a:=scores{"player":1,player:k,player+"!":k+1}
 g:=grid{{n,255}:2,{n,0}:3}
 type base struct{n int}
 child:=&base{k}
 objects:=map[*base]int{child:k+5}
 b:=map[int]int{offset(k):7}
 c:=map[int]int{offset(k):8}
 m:=stamp(player,k+6)
 return []int{a["player"],a[player],a["alice!"],g[pair{n,255}],g[pair{n,0}],objects[child],b[k+40],c[k+40],m["alice"]}
}
func Order(seed int) []int {
 x:=seed
 next:=func()int{x++;return x}
 // Separate plain reads from calls to define the intended source order.
 k1:=x
 v1:=next()
 k2:=next()
 v2:=x
 k3:=next()
 v3:=next()
 m:=map[int]int{k1:v1,k2:v2,k3:v3}
 outer:=x
 inner:=next()
 nested:=map[int]map[int]int{outer:{inner:x}}
 repeats:=map[int]int{x:1,x:2}
 before:=x
 last:=next()
 read:=map[int]int{seed:before,last:x}
 return []int{m[seed],m[seed+2],m[seed+3],nested[seed+4][seed+5],repeats[seed+5],read[seed],read[seed+6],x}
}
func Trace(n byte,s int,log func(int)) int {
 key:=func()byte{log(1);return n}
 shift:=func()int{log(2);return s}
 value:=func()int{log(3);return 9}
 m:=grid{{key(),1<<shift()}:value()}
 return m[pair{n,1<<s}]
}
`
	const comparison = `package computed_test
import (
 "testing"
 "reflect"
 "slices"
 "fmt"
 g "computed-map-keys.test"
 r "computed-map-keys.test/reference"
)
type observation struct { trace []int; value int; failure string }
func observe(run func(byte,int,func(int))int,n byte,s int)(o observation){
 defer func(){if reason:=recover();reason!=nil{o.failure=fmt.Sprint(reason)}}()
 o.value=run(n,s,func(x int){o.trace=append(o.trace,x)})
 return
}
func TestComputed(t *testing.T){
 for i:=0;i<256;i++{
  n:=byte(i)
  if got,want:=g.Data(n),r.Data(n);!slices.Equal(got,want){t.Fatalf("Data(%d)=%v, want %v",i,got,want)}
  if got,want:=g.Order(i-128),r.Order(i-128);!slices.Equal(got,want){t.Fatalf("Order(%d)=%v, want %v",i-128,got,want)}
  for _,shift:=range []int{-1,0,1,7,8,31,64}{
   if got,want:=observe(g.Trace,n,shift),observe(r.Trace,n,shift);!reflect.DeepEqual(got,want){
    t.Fatalf("Trace(%d,%d)=%v, want %v",i,shift,got,want)
   }
  }
 }
}
`
	runGeneratedGoDifferentialTest(t, root, "computed-map-keys.test", generated, reference, comparison)
}

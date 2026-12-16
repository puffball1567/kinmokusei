package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123MapLiteralsRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "maps.km")
	const source = `
import go http from "net/http";
type Table<K,V> = distinct Map<K,V>;
type Pair = distinct [2]byte;
type Counts = distinct Map<string,int>;
constraint Totals = ~Map<string,int>;
function totals<T extends Totals>(n:int):T{return {a:n,A:n+1};}
function id<T>(x:T):T{return x;}
function counts():Counts{return {};}
class Counter { constructor(public value:int){} }
class Double extends Counter {constructor(n:int){super(n*2);}}

export function Data(input:byte):int[] {
  const n=int(input);
  const names:Table<string,Pair>={a:[input,255],A:[0,input],"x-y":[1,2],"":[3,4]};
  const byID=Map<int,Table<string,Pair>>{-1:names,0:{a:[input,1]}};
  const flags:Map<boolean,int>={true:n,false:-n};
  const m=totals<Counts>(n);
  let empty=counts();
  empty["ok"]=n;
  const h:http.Header={"X-Test":["a","b"]};
  const raw:Map<bstring,int>={b"\xff":3};
  return [len(names),int(byID[-1]["A"][1]),int(byID[0]["a"][1]),int(names["x-y"][0]),int(names[""][1]),flags[true],flags[false],m["a"],m["A"],empty["ok"],len(h["X-Test"]),raw[b"\xff"]];
}
export function Order(n:int):int[] {
  let x=n;
  const step=(v:int):int=>{x=x*3+v;return x;};
  const values:Counts={z:x,y:step(1),b:x,a:step(2)};
  const same=values;
  same["more"]=x;
  const callbacks:Map<string,(n:int)=>int>={keep:id,twice:(v)=>v*2};
  const objects:Map<int,Counter>={0:new Counter(n),1:new Double(n)};
  const keep=callbacks["keep"]!;
  const twice=callbacks["twice"]!;
  return [values["z"],values["y"],values["b"],values["a"],values["more"],keep(x),twice(n),objects[0]!.value,objects[1]!.value];
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{path}, "maps")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap([]string{path}, "maps")
	if err != nil || len(ds) != 0 || !bytes.Equal(mapped.GoSource, generated) {
		t.Fatalf("mapped: %v %v", err, ds)
	}
	const reference = `package reference
import "net/http"
type table[K comparable,V any] map[K]V
type pair [2]byte
type counts map[string]int
func totals[T ~map[string]int](n int) T { return T{"a":n,"A":n+1} }
func id[T any](x T) T{return x}
func Data(input byte) []int {
 n:=int(input)
 names:=table[string,pair]{"a":{input,255},"A":{0,input},"x-y":{1,2},"":{3,4}}
 byID:=map[int]table[string,pair]{-1:names,0:{"a":{input,1}}}
 flags:=map[bool]int{true:n,false:-n}
 m:=totals[counts](n)
 empty:=counts{}
 empty["ok"]=n
 h:=http.Header{"X-Test":{"a","b"}}
 raw:=map[string]int{"\xff":3}
 return []int{len(names),int(byID[-1]["A"][1]),int(byID[0]["a"][1]),int(names["x-y"][0]),int(names[""][1]),flags[true],flags[false],m["a"],m["A"],empty["ok"],len(h["X-Test"]),raw["\xff"]}
}
func Order(n int) []int {
 x:=n
 step:=func(v int)int{x=x*3+v;return x}
 // Save plain reads explicitly to specify their order relative to calls.
 z:=x
 y:=step(1)
 b:=x
 values:=counts{"z":z,"y":y,"b":b,"a":step(2)}
 same:=values
 same["more"]=x
 callbacks:=map[string]func(int)int{"keep":id[int],"twice":func(v int)int{return v*2}}
 type counter struct { value int }
 objects:=map[int]*counter{0:{n},1:{2*n}}
 return []int{values["z"],values["y"],values["b"],values["a"],values["more"],callbacks["keep"](x),callbacks["twice"](n),objects[0].value,objects[1].value}
}
`
	const comparison = `package maps_test
import (
 "slices"
 "testing"
 g "map-literals.test"
 r "map-literals.test/reference"
)
func TestMaps(t *testing.T){
 for i:=0;i<256;i++ {
  if got,want:=g.Data(byte(i)),r.Data(byte(i)); !slices.Equal(got,want){t.Fatalf("Data(%d) = %v, want %v",i,got,want)}
  if got,want:=g.Order(i-128),r.Order(i-128); !slices.Equal(got,want){t.Fatalf("Order(%d) = %v, want %v",i-128,got,want)}
 }
}
`
	runGeneratedGoDifferentialTest(t, root, "map-literals.test", generated, reference, comparison)
}

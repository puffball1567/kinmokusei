package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123GenericCollectionShapesRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "entry.km")
	const source = `
import go maps from "maps";
type Pair<T>=distinct [2]T;
type Table<K,V>=distinct Map<K,V>;
function dict<K extends comparable,V>(m:Map<K,V>):Map<K,V>{return m;}
function grid<K extends comparable,V>(m:Table<K,Pair<V>>):Table<K,Pair<V>>{return m;}
function rows<T>(m:Map<string,T[]>):Map<string,T[]>{return m;}
function pair<T>(a:[2]T):[2]T{return a;}
function apply<T>(xs:Pair<T>,f:(v:T)=>T):T{return f(xs[0]);}
export function Values(n:int):int[]{
 const m=dict({a:17,b:23});
 const lists=dict({a:[],b:[4,8]});
 const g=grid({0:[10,11],1:[20,21]});
 const r=rows({empty:[],other:[1,2]});
 const a=pair([1<<5,7]);
 const cloned=maps.Clone({a:1,b:2});
 const i=n%2;
 const j=(n/2)%2;
 m["a"]+=n;
 cloned["b"]+=n;
 return [m["a"],m["b"],g[i][j],len(r["empty"]),r["other"][j],a[i],cloned["b"],len(lists["a"]),lists["b"][i]];
}
export function Callback(n:int):int[]{
 let count=0;
 const x=apply([2,7],(v)=>{count++;return v*n;});
 const y=apply([4,9],(v)=>{count++;return v+n;});
 return [x,y,count];
}
`
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{entry}, "shapes")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap([]string{entry}, "shapes")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) || len(mapped.SourceMap.Mappings) == 0 {
		t.Fatalf("mapped: %v %v", err, ds)
	}
	const reference = `package reference
import "maps"
type pair[T any] [2]T
type table[K comparable,V any] map[K]V
func dict[K comparable,V any](m map[K]V)map[K]V{return m}
func grid[K comparable,V any](m table[K,pair[V]])table[K,pair[V]]{return m}
func rows[T any](m map[string][]T)map[string][]T{return m}
func fixed[T any](a [2]T)[2]T{return a}
func apply[T any](xs pair[T],f func(T)T)T{return f(xs[0])}
func Values(n int)[]int{
 m:=dict(map[string]int{"a":17,"b":23})
 lists:=dict(map[string][]int{"a":{},"b":{4,8}})
 g:=grid(table[int,pair[int]]{0:{10,11},1:{20,21}})
 r:=rows(map[string][]int{"empty":{},"other":{1,2}})
 a:=fixed([2]int{1<<5,7})
 cloned:=maps.Clone(map[string]int{"a":1,"b":2})
 i,j:=n%2,(n/2)%2
 m["a"]+=n
 cloned["b"]+=n
 return []int{m["a"],m["b"],g[i][j],len(r["empty"]),r["other"][j],a[i],cloned["b"],len(lists["a"]),lists["b"][i]}
}
func Callback(n int)[]int{
 count:=0
 x:=apply(pair[int]{2,7},func(v int)int{count++;return v*n})
 y:=apply(pair[int]{4,9},func(v int)int{count++;return v+n})
 return []int{x,y,count}
}
`
	const comparison = `package shapes_test
import(
 "testing"
 "slices"
 g "generic-collection-shapes.test"
 r "generic-collection-shapes.test/reference"
)
func TestShapes(t *testing.T){
 for n:=0;n<256;n++{
  if got,want:=g.Values(n),r.Values(n);!slices.Equal(got,want){t.Fatalf("Values(%d)=%v, want %v",n,got,want)}
  if got,want:=g.Callback(n-128),r.Callback(n-128);!slices.Equal(got,want){t.Fatalf("Callback(%d)=%v, want %v",n-128,got,want)}
 }
}
`
	runGeneratedGoDifferentialTest(t, root, "generic-collection-shapes.test", generated, reference, comparison)
}

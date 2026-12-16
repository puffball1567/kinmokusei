package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123GenericRecordsRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "entry.km")
	const source = `
type Pair<T>=distinct [2]T;
function pick<T>(v:{items:T[],fallback:T}):T{
 if(len(v.items)==0){return v.fallback;}
 return v.items[0];
}
function read<T>(v:{data:{values:Pair<T>}},i:int):T{return v.data.values[i];}
function table<K extends comparable,V>(v:{rows:Map<K,V>}):Map<K,V>{return v.rows;}
function dict<T>(v:Map<string,T>):T{
 const [x,ok]=v["a"];
 if(!ok){throw new Exception("missing");}
 return x;
}
function transform<T>(v:{items:[2]T},f:(n:T)=>T):T{return f(v.items[1]);}
function pairs<T>(xs:[2]T,i:int):T{return xs[i];}

export function Values(n:int):int[]{
 const i=n%2;
 const x=pick({items:[],fallback:7});
 const y=pick({fallback:{id:8},items:[]});
 const z=read({data:{values:[3,9]}},i);
 const t=table({rows:{[1<<1]:5,3:11}});
 const p=pairs([{id:1,name:"x"},{name:"abc",id:4}],i);
 let calls=0;
 const v=transform({items:[1,2]},(k)=>{calls++;return k*n;});
 return [x,y.id,z,t[2+i],p.id,len(p.name),v,calls];
}
export function Copies(n:int):int[]{
 let item=dict({a:{id:3,items:[4,5]}});
 let other=item;
 other.id=n;
 other.items[1]=n+1;
 const nested=table({rows:{a:[1,2],b:[]}});
 nested["a"][0]=n;
 return [item.id,other.id,item.items[1],other.items[1],nested["a"][0],len(nested["b"])];
}
`
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{entry}, "records")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap([]string{entry}, "records")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) || len(mapped.SourceMap.Mappings) == 0 {
		t.Fatalf("mapped: %v %v", err, ds)
	}
	const reference = `package reference
type pair[T any] [2]T
func pick[T any](v struct{Items []T;Fallback T})T{
 if len(v.Items)==0{return v.Fallback}
 return v.Items[0]
}
func read[T any](v struct{Data struct{Values pair[T]}},i int)T{return v.Data.Values[i]}
func table[K comparable,V any](v struct{Rows map[K]V})map[K]V{return v.Rows}
func dict[T any](v map[string]T)T{
 x,ok:=v["a"]
 if !ok{panic("missing")}
 return x
}
func transform[T any](v struct{Items [2]T},f func(T)T)T{return f(v.Items[1])}
func pairs[T any](xs [2]T,i int)T{return xs[i]}
func Values(n int)[]int{
 i:=n%2
 x:=pick(struct{Items []int;Fallback int}{[]int{},7})
 type row=struct{Id int}
 y:=pick(struct{Items []row;Fallback row}{Fallback:row{8},Items:[]row{}})
 type data=struct{Values pair[int]}
 z:=read(struct{Data data}{data{pair[int]{3,9}}},i)
 t:=table(struct{Rows map[int]int}{map[int]int{1<<1:5,3:11}})
 p:=pairs([2]struct{Id int;Name string}{{1,"x"},{Name:"abc",Id:4}},i)
 calls:=0
 v:=transform(struct{Items [2]int}{[2]int{1,2}},func(k int)int{calls++;return k*n})
 return []int{x,y.Id,z,t[2+i],p.Id,len(p.Name),v,calls}
}
func Copies(n int)[]int{
 item:=dict(map[string]struct{Id int;Items []int}{"a":{3,[]int{4,5}}})
 other:=item
 other.Id=n
 other.Items[1]=n+1
 nested:=table(struct{Rows map[string][]int}{map[string][]int{"a":{1,2},"b":{}}})
 nested["a"][0]=n
 return []int{item.Id,other.Id,item.Items[1],other.Items[1],nested["a"][0],len(nested["b"])}
}
`
	const comparison = `package records_test
import(
 "testing"
 "slices"
 g "generic-records.test"
 r "generic-records.test/reference"
)
func TestRecords(t *testing.T){
 for n:=0;n<256;n++{
  if got,want:=g.Values(n),r.Values(n);!slices.Equal(got,want){t.Fatalf("Values(%d)=%v, want %v",n,got,want)}
  if got,want:=g.Copies(n-128),r.Copies(n-128);!slices.Equal(got,want){t.Fatalf("Copies(%d)=%v, want %v",n-128,got,want)}
 }
}
`
	runGeneratedGoDifferentialTest(t, root, "generic-records.test", generated, reference, comparison)
}

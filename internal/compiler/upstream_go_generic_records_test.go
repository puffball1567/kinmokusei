package compiler

import "testing"

// Spell out the Go struct fields so the comparison also fixes the intended
// types of empty, named and nested collection literals.
func TestUpstreamGo123GenericRecords(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/typeinference.go", topic: "record-fields",
		goSetup: `
type Pair[T any] [2]T
func pick[T any](v struct{Items []T; Fallback T}) T{return v.Fallback}
func fixed[T any](v struct{Items [2]T}) T{return v.Items[0]}
func nested[T any](v struct{Data struct{Values Pair[T]}}) T{return v.Data.Values[0]}
func table[K comparable,V any](v struct{Rows map[K]V}) map[K]V{return v.Rows}
func config[K comparable,V any](v struct{Data map[K]V; Key K; Value V})V{return v.Value}
func keys[T any](v []struct{Items [2]T}) T{return v[0].Items[0]}
func transform[T any](v struct{Items [2]T}, f func(T)T) T{return f(v.Items[0])}
func pairs[T any](v [2]T)T{return v[0]}
func dict[T any](v map[string]T)T{return v["a"]}
`,
		kmSetup: `
type Pair<T>=distinct [2]T;
function pick<T>(v:{items:T[],fallback:T}):T{return v.fallback;}
function fixed<T>(v:{items:[2]T}):T{return v.items[0];}
function nested<T>(v:{data:{values:Pair<T>}}):T{return v.data.values[0];}
function table<K extends comparable,V>(v:{rows:Map<K,V>}):Map<K,V>{return v.rows;}
function config<K extends comparable,V>(v:{data:Map<K,V>,key:K,value:V}):V{return v.value;}
function keys<T>(v:{items:[2]T}[]):T{return v[0].items[0];}
function transform<T>(v:{items:[2]T},f:(n:T)=>T):T{return f(v.items[0]);}
function pairs<T>(v:[2]T):T{return v[0];}
function dict<T>(v:Map<string,T>):T{const [x,ok]=v["a"];if(!ok){throw new Exception("missing");}return x;}
`,
		cases: []upstreamGoTypeCase{
			{"empty slice", `var _ int=pick(struct{Items []int;Fallback int}{[]int{},1})`, `const x:int=pick({items:[],fallback:1});`, "", ""},
			{"field order", `_=pick(struct{Items []string;Fallback string}{Fallback:"x",Items:[]string{}})`, `const x:string=pick({fallback:"x",items:[]});`, "", ""},
			{"scalar expression", `_=pick(struct{Items []int;Fallback int}{[]int{},1<<4})`, `const x:int=pick({items:[],fallback:1<<4});`, "", ""},
			{"nested slices", `_=pick(struct{Items [][]int;Fallback []int}{[][]int{{}},[]int{1}})`, `const x:int[]=pick({items:[[]],fallback:[1]});`, "", ""},
			{"fixed field", `_=fixed(struct{Items [2]int}{[2]int{1,2}})`, `const x:int=fixed({items:[1,2]});`, "", ""},
			{"float field", `_=fixed(struct{Items [2]float64}{[2]float64{1.5,2}})`, `const x:float64=fixed({items:[1.5,2]});`, "", ""},
			{"named field", `_=nested(struct{Data struct{Values Pair[int]}}{struct{Values Pair[int]}{Pair[int]{3,4}}})`, `const x:int=nested({data:{values:[3,4]}});`, "", ""},
			{"map field", `_=table(struct{Rows map[string]int}{map[string]int{"a":1}})`, `const x:Map<string,int>=table({rows:{a:1}});`, "", ""},
			{"computed map key", `_=table(struct{Rows map[int]bool}{map[int]bool{1<<3:true}})`, `const x:Map<int,boolean>=table({rows:{[1<<3]:true}});`, "", ""},
			{"partial type", `_=table[byte](struct{Rows map[byte]int}{map[byte]int{255:1}})`, `const x:Map<byte,int>=table<byte>({rows:{255:1}});`, "", ""},
			{"empty map", `_=config(struct{Data map[string]int;Key string;Value int}{map[string]int{},"a",7})`, `const x:int=config({data:{},key:"a",value:7});`, "", ""},
			{"slice of objects", `_=keys([]struct{Items [2]int}{{[2]int{1,2}},{[2]int{3,4}}})`, `const x:int=keys([{items:[1,2]},{items:[3,4]}]);`, "", ""},
			{"callback", `_=transform(struct{Items [2]int}{[2]int{1,2}},func(x int)int{return x+1})`, `const x:int=transform({items:[1,2]},(x)=>x+1);`, "", ""},
			{"array of records", `_=pairs([2]struct{Id int}{{1},{2}}).Id`, `const x:int=pairs([{id:1},{id:2}]).id;`, "", ""},
			{"map of records", `_=dict(map[string]struct{Id int}{"a":{1}}).Id`, `const x:int=dict({a:{id:1}}).id;`, "", ""},
			{"nested record values", `_=dict(map[string]struct{Data struct{Id int}}{"a":{struct{Id int}{1}}}).Data.Id`, `const x:int=dict({a:{data:{id:1}}}).data.id;`, "", ""},
			{"record sibling", `_=pick(struct{Items []struct{Id int};Fallback struct{Id int}}{[]struct{Id int}{},struct{Id int}{4}}).Id`, `const x:int=pick({items:[],fallback:{id:4}}).id;`, "", ""},
			{"long array", `_=fixed(struct{Items [2]int}{[2]int{1,2,3}}) // want-error`, `_=fixed({items:[1,2,3]}); // want-error`, "out of bounds", "fixed array literal"},
			{"mixed array", `_=fixed(struct{Items [2]int}{[2]int{1,"x"}}) // want-error`, `_=fixed({items:[1,"x"]}); // want-error`, "cannot use", "cannot use"},
			{"wrong key", `_=table(struct{Rows map[int]int}{map[int]int{0:1,"x":2}}) // want-error`, `_=table({rows:{0:1,x:2}}); // want-error`, "cannot use", "cannot use"},
			{"key overflow", `_=table[byte](struct{Rows map[byte]int}{map[byte]int{256:2}}) // want-error`, `_=table<byte>({rows:{256:2}}); // want-error`, "overflows", "overflows"},
			{"duplicate key", `_=table(struct{Rows map[int]int}{map[int]int{2:1,1<<1:2}}) // want-error`, `_=table({rows:{2:1,[1<<1]:2}}); // want-error`, "duplicate key", "duplicate map key"},
			{"field mismatch", `_=pairs([2]struct{Id int}{{1},{Other:2}}) // want-error`, `_=pairs([{id:1},{other:2}]); // want-error`, "unknown field", "no field"},
			{"duplicate field", `_=fixed(struct{Items [2]int}{Items:[2]int{1,2},Items:[2]int{1,2}}) // want-error`, `_=fixed({items:[1,2],items:[1,2]}); // want-error`, "duplicate field", "duplicate object field"},
			{"wrong field type", `_=dict(map[string]struct{Id int}{"a":{1},"b":{"x"}}) // want-error`, `_=dict({a:{id:1},b:{id:"x"}}); // want-error`, "cannot use", "cannot use"},
		},
	}})
}

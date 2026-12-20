package compiler

import "testing"

// The explicit Go literals specify the composite types that the source
// checker must reconstruct from the parameter shape and scalar elements.
func TestUpstreamGo123GenericCollectionShapes(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/typeinference.go", topic: "collection-literal-shapes",
		goSetup: `
type Pair[T any] [2]T
type Table[K comparable,V any] map[K]V
func dict[K comparable,V any](m map[K]V) map[K]V{return m}
func named[K comparable,V any](m Table[K,V]) Table[K,V]{return m}
func pair[T any](a [2]T) T{return a[0]}
func nest[T any](a []Pair[T]) T{return a[0][0]}
func grid[K comparable,T any](m Table[K,Pair[T]]) Table[K,Pair[T]]{return m}
func rows[T any](a map[string][]T) map[string][]T{return a}
func combine[K comparable,V any](a,b map[K]V) map[K]V{return a}
func reduce[T any](a [2]T,f func(T)T)T{return f(a[0])}
func ints[T ~int](a [2]T)T{return a[0]}
`,
		kmSetup: `
type Pair<T>=distinct [2]T;
type Table<K,V>=distinct Map<K,V>;
function dict<K extends comparable,V>(m:Map<K,V>):Map<K,V>{return m;}
function named<K extends comparable,V>(m:Table<K,V>):Table<K,V>{return m;}
function pair<T>(a:[2]T):T{return a[0];}
function nest<T>(a:Pair<T>[]):T{return a[0][0];}
function grid<K extends comparable,T>(m:Table<K,Pair<T>>):Table<K,Pair<T>>{return m;}
function rows<T>(a:Map<string,T[]>):Map<string,T[]>{return a;}
function combine<K extends comparable,V>(a:Map<K,V>,b:Map<K,V>):Map<K,V>{return a;}
function reduce<T>(a:[2]T,f:(x:T)=>T):T{return f(a[0]);}
constraint Integer = ~int;
function ints<T extends Integer>(a:[2]T):T{return a[0];}
`,
		cases: []upstreamGoTypeCase{
			{"bare key", `var _ map[string]int=dict(map[string]int{"a":1,"b":2})`, `const x:Map<string,int>=dict({a:1,b:2});`, "", ""},
			{"quoted key", `_=dict(map[string]bool{"a-b":true})`, `const x:Map<string,boolean>=dict({"a-b":true});`, "", ""},
			{"numeric key", `_=dict(map[int]string{0:"a",2:"b"})`, `const x:Map<int,string>=dict({0:"a",2:"b"});`, "", ""},
			{"computed", `_=dict(map[int]int{1<<2:2*3})`, `const x:Map<int,int>=dict({[1<<2]:2*3});`, "", ""},
			{"raw text", `_=dict(map[string]string{"key":"raw"})`, `const x:Map<string,bstring>=dict({key:b"raw"});`, "", ""},
			{"partial", `_=dict[byte](map[byte]string{255:"x"})`, `const x:Map<byte,string>=dict<byte>({255:"x"});`, "", ""},
			{"named", `var _ Table[string,int]=named(Table[string,int]{"a":3})`, `const x:Table<string,int>=named({a:3});`, "", ""},
			{"named partial", `_=named[byte](Table[byte,int]{7:1})`, `const x:Table<byte,int>=named<byte>({7:1});`, "", ""},
			{"fixed", `var _ int=pair([2]int{1,2})`, `const x:int=pair([1,2]);`, "", ""},
			{"negative", `_=pair([2]int{-1,-2})`, `const x:int=pair([-1,-2]);`, "", ""},
			{"boolean", `_=pair([2]bool{true,false})`, `const x:boolean=pair([true,false]);`, "", ""},
			{"float", `_=pair([2]float64{1.5,2})`, `const x:float64=pair([1.5,2]);`, "", ""},
			{"nested array", `_=nest([]Pair[int]{{1,2},{3,4}})`, `const x:int=nest([[1,2],[3,4]]);`, "", ""},
			{"nested map", `_=grid(Table[string,Pair[int]]{"a":{1,2}})`, `const x:Table<string,Pair<int>>=grid({a:[1,2]});`, "", ""},
			{"nested empty", `_=rows(map[string][]int{"a":{},"b":{3}})`, `const x:Map<string,int[]>=rows({a:[],b:[3]});`, "", ""},
			{"empty peer", `_=combine(map[string]int{},map[string]int{"a":1})`, `const x:Map<string,int>=combine({},{a:1});`, "", ""},
			{"callback", `_=reduce([2]int{1,2},func(n int)int{return n+1})`, `const x:int=reduce([1,2],(n)=>n+1);`, "", ""},
			{"constraint", `_=ints([2]int{1,2})`, `const x:int=ints([1,2]);`, "", ""},
			{"slice value", `_=dict(map[string][]int{"a":{1,2}})`, `const x:Map<string,int[]>=dict({a:[1,2]});`, "", ""},
			{"empty value first", `_=dict(map[string][]int{"a":{},"b":{1}})`, `const x:Map<string,int[]>=dict({a:[],b:[1]});`, "", ""},
			{"slice of text", `_=named(Table[string,[]string]{"a":{"x","y"}})`, `const x:Table<string,string[]>=named({a:["x","y"]});`, "", ""},
			{"array of slices", `_=pair([2][]int{{},{1,2}})`, `const x:int[]=pair([[],[1,2]]);`, "", ""},
			{"wrong slice item", `_=dict(map[string][]int{"a":{1,"x"}}) // want-error`, `_=dict({a:[1,"x"]}); // want-error`, "cannot use", "cannot use"},
			{"wrong slice peer", `_=dict(map[string][]int{"a":{1},"b":{false}}) // want-error`, `_=dict({a:[1],b:[false]}); // want-error`, "cannot use", "cannot use"},
			{"overflow key", `_=dict[byte](map[byte]int{256:1}) // want-error`, `_=dict<byte>({256:1}); // want-error`, "overflows", "overflows"},
			{"duplicate", `_=dict(map[int]int{1<<1:1,2:3}) // want-error`, `_=dict({[1<<1]:1,2:3}); // want-error`, "duplicate key", "duplicate map key"},
			{"mixed key", `_=dict(map[int]int{1:2,"x":3}) // want-error`, `_=dict({1:2,x:3}); // want-error`, "cannot use", "cannot use"},
			{"mixed value", `_=named(Table[string,int]{"a":1,"b":false}) // want-error`, `_=named({a:1,b:false}); // want-error`, "cannot use", "cannot use"},
			{"array length", `_=pair([2]int{1,2,3}) // want-error`, `_=pair([1,2,3]); // want-error`, "out of bounds", "fixed array literal"},
			{"array element", `_=pair([2]int{1,"x"}) // want-error`, `_=pair([1,"x"]); // want-error`, "cannot use", "cannot use"},
			{"nested length", `_=grid(Table[string,Pair[int]]{"a":{1,2,3}}) // want-error`, `_=grid({a:[1,2,3]}); // want-error`, "out of bounds", "fixed array literal"},
			{"constraint violation", `_=ints([2]string{"a","b"}) // want-error`, `_=ints(["a","b"]); // want-error`, "does not satisfy", "does not satisfy"},
		},
	}})
}

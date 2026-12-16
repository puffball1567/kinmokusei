package compiler

import "testing"

// Go spells out the literal's type. Compare that construction with the
// context supplied by the other inputs of the Kinmokusei call.
func TestUpstreamGo123GenericLiteralContext(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/typeinference.go", topic: "later-literal-context",
		goSetup: `
type List[T any] []T
type Pair[T any] [2]T
type Table[K comparable,V any] map[K]V
type Bytes []byte
func pick[T any](xs []T, fallback T) T {return fallback}
func pair[T any](xs [2]T,v T) T {return v}
func named[T any](xs List[T],v T) T {return v}
func same[T any](a,b T) T {return a}
func table[K comparable,V any](m map[K]V,k K,v V) V {return v}
func selectAt[K comparable,V any](m Table[K,V],k K,v V) V{return v}
func batch[T any](xs []Pair[T],v T) T{return v}
func visit[T any](xs []T,f func(T) T) T{return f(xs[0])}
func many[T any](xs ...[]T) int{return len(xs)}
func choose[T any](xs []T,a,b T) T{return a}
var b byte=7
var bs=[]byte{7}
var bytes=Bytes{1}
var narrow=List[byte]{7}
var items=Table[string,byte]{"a":1}
var key string="a"
`,
		kmSetup: `
type List<T>=distinct T[];
type Pair<T>=distinct [2]T;
type Table<K,V>=distinct Map<K,V>;
type Bytes=distinct byte[];
function pick<T>(xs:T[],fallback:T):T{return fallback;}
function pair<T>(xs:[2]T,v:T):T{return v;}
function named<T>(xs:List<T>,v:T):T{return v;}
function same<T>(a:T,b:T):T{return a;}
function table<K extends comparable,V>(m:Map<K,V>,k:K,v:V):V{return v;}
function selectAt<K extends comparable,V>(m:Table<K,V>,k:K,v:V):V{return v;}
function batch<T>(xs:Pair<T>[],v:T):T{return v;}
function visit<T>(xs:T[],f:(n:T)=>T):T{return f(xs[0]);}
function many<T>(...xs:T[][]):int{return len(xs);}
function choose<T>(xs:T[],a:T,b:T):T{return a;}
let b:byte=7;
let bs:byte[]=[7];
let bytes:Bytes=[1];
let narrow:List<byte>=[7];
let items:Table<string,byte>={a:1};
let key:string="a";
`,
		cases: []upstreamGoTypeCase{
			{"empty slice", `var _ byte=pick([]byte{},b)`, `const x:byte=pick([],b);`, "", ""},
			{"byte slice", `var _ byte=pick([]byte{0,255},b)`, `const x:byte=pick([0,255],b);`, "", ""},
			{"typed conversion", `_=pick([]byte{1},byte(3))`, `_=pick([1],byte(3));`, "", ""},
			{"constant expression", `_=pick([]byte{2*3,1<<7},b)`, `_=pick([2*3,1<<7],b);`, "", ""},
			{"ordinary slice", `_=same([]byte{},bs)`, `_=same([],bs);`, "", ""},
			{"defined slice", `var _ Bytes=same(Bytes{1},bytes)`, `const x:Bytes=same([1],bytes);`, "", ""},
			{"generic slice", `_=named(List[byte]{255},b)`, `_=named([255],b);`, "", ""},
			{"named instance", `_=same(List[byte]{},narrow)`, `_=same([],narrow);`, "", ""},
			{"fixed array", `_=pair([2]byte{0,255},b)`, `_=pair([0,255],b);`, "", ""},
			{"nested", `_=batch([]Pair[byte]{{0,255},{1,2}},b)`, `_=batch([[0,255],[1,2]],b);`, "", ""},
			{"empty map", `_=table(map[string]byte{},key,b)`, `_=table({},key,b);`, "", ""},
			{"map values", `_=table(map[string]byte{"a":255},key,b)`, `_=table({a:255},key,b);`, "", ""},
			{"map instance", `_=same(Table[string,byte]{"b":2},items)`, `_=same({b:2},items);`, "", ""},
			{"partial", `_=selectAt[string](Table[string,byte]{"a":1},key,b)`, `_=selectAt<string>({a:1},key,b);`, "", ""},
			{"variadic", `_=many([]byte{},[]byte{1},bs)`, `_=many([],[1],bs);`, "", ""},
			{"explicit arrow", `_=visit([]byte{2},func(v byte)byte{return v})`, `_=visit([2],(v:byte):byte=>v);`, "", ""},
			{"constant then typed", `_=choose([]byte{1},0,b)`, `_=choose([1],0,b);`, "", ""},
			{"typed then constant", `_=choose([]byte{},b,255)`, `_=choose([],b,255);`, "", ""},
			{"numeric fallback", `var _ int=pick([]int{},1)`, `const x:int=pick([],1);`, "", ""},
			{"slice fallback", `var _ []int=same([]int{},[]int{1})`, `const x:int[]=same([],[1]);`, "", ""},
			{"overflow", `_=pick([]byte{256},b) // want-error`, `_=pick([256],b); // want-error`, "overflows", "cannot be represented"},
			{"negative", `_=pair([2]byte{0,-1},b) // want-error`, `_=pair([0,-1],b); // want-error`, "overflows", "cannot be represented"},
			{"too long", `_=pair([2]byte{0,1,2},b) // want-error`, `_=pair([0,1,2],b); // want-error`, "out of bounds", "fixed array literal"},
			{"nested overflow", `_=batch([]Pair[byte]{{0,256}},b) // want-error`, `_=batch([[0,256]],b); // want-error`, "overflows", "cannot be represented"},
			{"map overflow", `_=table(map[string]byte{"a":256},key,b) // want-error`, `_=table({a:256},key,b); // want-error`, "overflows", "cannot be represented"},
			{"duplicate", `_=table(map[string]byte{"a":1,"a":2},key,b) // want-error`, `_=table({a:1,"a":2},key,b); // want-error`, "duplicate key", "duplicate map key"},
			{"wrong key", `_=table(map[string]byte{2:1},key,b) // want-error`, `_=table({2:1},key,b); // want-error`, "cannot use", "cannot use"},
			{"wrong element", `_=pick([]byte{"a"},b) // want-error`, `_=pick(["a"],b); // want-error`, "cannot use", "cannot use"},
			{"typed slice", `a:=[]int{1};_=pick(a,b) // want-error`, `const a:int[]=[1];_=pick(a,b); // want-error`, "does not match", "cannot infer"},
			{"explicit disagreement", `_=pick[int]([]int{},b) // want-error`, `_=pick<int>([],b); // want-error`, "cannot use", "cannot infer"},
		},
	}})
}

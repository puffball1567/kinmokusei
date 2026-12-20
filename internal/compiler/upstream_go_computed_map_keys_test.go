package compiler

import "testing"

func TestUpstreamGo123ComputedMapKeys(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/expr3.go", topic: "computed-map-keys",
		goSetup: `
type Counts map[string]int
type Pair [2]byte
type Grid map[Pair]string
type Table[K comparable,V any] map[K]V
type Point struct{ X int }
func twice(n int) int { return n*2 }
func take(m Counts) {}
var key="value"
var n int
var shift uint
var p=&Point{3}
`,
		kmSetup: `
type Counts=distinct Map<string,int>;
type Pair=distinct [2]byte;
type Grid=distinct Map<Pair,string>;
type Table<K,V>=distinct Map<K,V>;
struct Point{public x:int;}
function twice(n:int):int{return n*2;}
function take(m:Counts):void{}
let key="value";
let n:int=3;
let shift:uint=2;
let point=Point{x:3};
const p=&point;
`,
		cases: []upstreamGoTypeCase{
			{"variable", `_=Counts{key:1}`, `_=Counts{[key]:1};`, "", ""},
			{"bare identifier", `_=Counts{"key":1,key:2}`, `const m:Counts={key:1,[key]:2};`, "", ""},
			{"argument", `take(Counts{key:1})`, `take({[key]:1});`, "", ""},
			{"string expression", `_=Counts{key+"!":2}`, `_=Counts{[key+"!"]:2};`, "", ""},
			{"arithmetic", `_=map[int]int{n+1:n}`, `_=Map<int,int>{[n+1]:n};`, "", ""},
			{"call", `_=map[int]int{twice(n):n}`, `_=Map<int,int>{[twice(n)]:n};`, "", ""},
			{"field", `_=map[int]int{p.X:n}`, `_=Map<int,int>{[p.x]:n};`, "", ""},
			{"pointer", `_=map[*Point]int{p:2}`, `_=Map<*Point,int>{[p]:2};`, "", ""},
			{"struct", `_=map[Point]int{Point{X:2}:2}`, `_=Map<Point,int>{[Point{x:2}]:2};`, "", ""},
			{"boolean", `_=map[bool]int{n>0:n}`, `_=Map<boolean,int>{[n>0]:n};`, "", ""},
			{"shift", `_=map[byte]int{1<<shift:2}`, `_=Map<byte,int>{[1<<shift]:2};`, "", ""},
			{"array key", `_=Grid{{0,255}:"ok"}`, `_=Grid{[[0,255]]:"ok"};`, "", ""},
			{"nested array key", `_=map[[2]Pair]int{{{0,1},{2,3}}:4}`, `_=Map<[2]Pair,int>{[[[0,1],[2,3]]]:4};`, "", ""},
			{"generic", `_=Table[string,Pair]{key:{0,255}}`, `_=Table<string,Pair>{[key]:[0,255]};`, "", ""},
			{"nested", `_=map[int]Counts{n:{key:1}}`, `const m:Map<int,Counts>={[n]:{[key]:1}};`, "", ""},
			{"index", `xs:=[]int{1};_=map[int]int{xs[0]:1}`, `const xs=[1];_=Map<int,int>{[xs[0]]:1};`, "", ""},
			{"runtime repeats", `_=Counts{key:1,key:2}`, `_=Counts{[key]:1,[key]:2};`, "", ""},
			{"constant expression", `_=map[byte]int{1+2:2}`, `_=Map<byte,int>{[1+2]:2};`, "", ""},
			{"different dynamic types", `_=map[any]int{int(1):1,byte(1):2}`, `_=Map<interface{},int>{[int(1)]:1,[byte(1)]:2};`, "", ""},
			{"string duplicate", `_=Counts{"ab":1,"a"+"b":2} // want-error`, `_=Counts{ab:1,["a"+"b"]:2}; // want-error`, "duplicate key", "duplicate map key"},
			{"numeric duplicate", `_=map[int]int{1+2:1,3:2} // want-error`, `_=Map<int,int>{[1+2]:1,3:2}; // want-error`, "duplicate key", "duplicate map key"},
			{"constant duplicate", `const k=2;_=map[int]int{k:1,2:2} // want-error`, `const k=2;_=Map<int,int>{[k]:1,2:2}; // want-error`, "duplicate key", "duplicate map key"},
			{"typed duplicate", `_=map[any]int{byte(1):1,byte(1):2} // want-error`, `_=Map<interface{},int>{[byte(1)]:1,[byte(1)]:2}; // want-error`, "duplicate key", "duplicate map key"},
			{"wrong key", `_=Counts{n:1} // want-error`, `_=Counts{[n]:1}; // want-error`, "cannot use", "cannot use"},
			{"typed width", `_=map[byte]int{n:2} // want-error`, `_=Map<byte,int>{[n]:2}; // want-error`, "cannot use", "cannot use"},
			{"overflow", `_=map[byte]int{128*2:1} // want-error`, `_=Map<byte,int>{[128*2]:1}; // want-error`, "overflows", "overflows"},
			{"shift overflow", `_=map[byte]int{256<<shift:1} // want-error`, `_=Map<byte,int>{[256<<shift]:1}; // want-error`, "overflows", "overflows"},
			{"array overflow", `_=Grid{{0,256}:"x"} // want-error`, `_=Grid{[[0,256]]:"x"}; // want-error`, "overflows", "cannot be represented"},
			{"array length", `_=Grid{{0,1,2}:"x"} // want-error`, `_=Grid{[[0,1,2]]:"x"}; // want-error`, "out of bounds", "fixed array literal"},
			{"wrong element", `_=Counts{key:"bad"} // want-error`, `_=Counts{[key]:"bad"}; // want-error`, "cannot use", "cannot use"},
		},
	}})
}

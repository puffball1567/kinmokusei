package compiler

import "testing"

func TestUpstreamGo123MapLiterals(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/expr3.go",
		topic:    "map-literals",
		goSetup: `
type Codes map[string]byte
type Table[K comparable,V any] map[K]V
type Pair [2]byte
type Row struct { N int }
func take(c Codes) {}
func id[T any](v T) T { return v }
`,
		kmSetup: `
type Codes = distinct Map<string,byte>;
type Table<K,V> = distinct Map<K,V>;
type Pair = distinct [2]byte;
struct Row { public n:int; }
function take(c:Codes):void{}
function id<T>(v:T):T{return v;}
`,
		cases: []upstreamGoTypeCase{
			{"empty", `_=map[string]int{}`, `const m:Map<string,int>={};`, "", ""},
			{"identifier", `_=map[string]int{"a":1}`, `const m:Map<string,int>={a:1};`, "", ""},
			{"case sensitive", `_=map[string]int{"a":1,"A":2}`, `const m:Map<string,int>={a:1,A:2};`, "", ""},
			{"quoted", `_=map[string]int{"x-y":1,"":0}`, `const m:Map<string,int>={"x-y":1,"":0};`, "", ""},
			{"explicit", `_=map[string]int{"a":1}`, `_=Map<string,int>{a:1};`, "", ""},
			{"named", `_=Codes{"ok":255}`, `_=Codes{ok:255};`, "", ""},
			{"key bounds", `_=map[byte]string{0:"a",255:"b"}`, `_=Map<byte,string>{0:"a",255:"b"};`, "", ""},
			{"negative", `_=map[int]int{-1:5,0:0}`, `_=Map<int,int>{-1:5,0:0};`, "", ""},
			{"boolean", `_=map[bool]int{true:1,false:0}`, `_=Map<boolean,int>{true:1,false:0};`, "", ""},
			{"nested", `_=map[string]Codes{"a":{"ok":255}}`, `const m:Map<string,Codes>={a:{ok:255}};`, "", ""},
			{"fixed array", `_=map[string]Pair{"a":{1,2}}`, `const m:Map<string,Pair>={a:[1,2]};`, "", ""},
			{"nil slice", `_=map[int][]int{0:nil,1:{}}`, `_=Map<int,int[]>{0:nil,1:[]};`, "", ""},
			{"struct value", `_=map[int]Row{1:Row{N:2}}`, `_=Map<int,Row>{1:Row{n:2}};`, "", ""},
			{"generic", `_=Table[string,byte]{"key":2}`, `_=Table<string,byte>{key:2};`, "", ""},
			{"generic context", `_=id[Codes](Codes{"a":3})`, `_=id<Codes>({a:3});`, "", ""},
			{"generic function", `_=map[string]func(int)int{"id":id[int]}`, `const m:Map<string,(n:int)=>int>={id:id};`, "", ""},
			{"argument", `take(Codes{"ok":255})`, `take({ok:255});`, "", ""},
			{"reassignment", `var m Codes; m=Codes{"ok":255}; _=m`, `let m:Codes=nil; m={ok:255};`, "", ""},
			{"floating key", `_=map[float64]int{-1.25:1,0.5:2}`, `_=Map<float64,int>{-1.25:1,0.5:2};`, "", ""},
			{"imaginary key", `_=map[complex128]int{2i:1,-3i:2}`, `_=Map<complex128,int>{2i:1,-3i:2};`, "", ""},
			{"integral float", `_=map[byte]int{1.0:1}`, `_=Map<byte,int>{1.0:1};`, "", ""},
			{"float duplicate", `_=map[float64]int{1:1,1.0:2} // want-error`, `_=Map<float64,int>{1:1,1.0:2}; // want-error`, "duplicate key", "duplicate map key"},
			{"rounded duplicate", `_=map[float32]int{16777216:1,16777217:2} // want-error`, `_=Map<float32,int>{16777216:1,16777217:2}; // want-error`, "duplicate key", "duplicate map key"},
			{"fractional key", `_=map[int]int{1.5:1} // want-error`, `_=Map<int,int>{1.5:1}; // want-error`, "truncated\ncannot use", "cannot"},
			{"interface key types", `_=map[any]int{1:1,1.0:2}`, `_=Map<interface{},int>{1:1,1.0:2};`, "", ""},
			{"interface duplicate", `_=map[any]int{1:1,0x1:2} // want-error`, `_=Map<interface{},int>{1:1,0x1:2}; // want-error`, "duplicate key", "duplicate map key"},
			{"duplicate", `_=Codes{"a":1,"a":2} // want-error`, `_=Codes{a:1,"a":2}; // want-error`, "duplicate key", "duplicate map key"},
			{"escaped duplicate", `_=Codes{"a":1,"\x61":2} // want-error`, `_=Codes{a:1,"\x61":2}; // want-error`, "duplicate key", "duplicate map key"},
			{"numeric duplicate", `_=map[int]int{10:1,0xa:2} // want-error`, `_=Map<int,int>{10:1,0xa:2}; // want-error`, "duplicate key", "duplicate map key"},
			{"signed zero", `_=map[int]int{0:1,-0:2} // want-error`, `_=Map<int,int>{0:1,-0:2}; // want-error`, "duplicate key", "duplicate map key"},
			{"wrong key", `_=Codes{1:1} // want-error`, `_=Codes{1:1}; // want-error`, "cannot use", "cannot use"},
			{"string key", `_=map[int]int{"1":1} // want-error`, `_=Map<int,int>{"1":1}; // want-error`, "cannot use", "cannot use"},
			{"negative byte", `_=map[byte]int{-1:1} // want-error`, `_=Map<byte,int>{-1:1}; // want-error`, "overflows", "overflows"},
			{"key overflow", `_=map[byte]int{256:1} // want-error`, `_=Map<byte,int>{256:1}; // want-error`, "overflows", "overflows"},
			{"value overflow", `_=Codes{"a":256} // want-error`, `take({a:256}); // want-error`, "overflows", "cannot be represented"},
			{"wrong value", `_=Codes{"a":"v"} // want-error`, `_=Codes{a:"v"}; // want-error`, "cannot use", "cannot use"},
			{"nested overflow", `_=map[string]Pair{"a":{1,256}} // want-error`, `_=Map<string,Pair>{a:[1,256]}; // want-error`, "overflows", "cannot be represented"},
			{"wrong named value", `var a int; _=Codes{"a":a} // want-error`, `let a:int=1; _=Codes{a:a}; // want-error`, "cannot use", "cannot use"},
		},
	}})
}

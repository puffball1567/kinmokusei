package compiler

import "testing"

// Exercise clause-local types and scopes as in Go's check/stmt0.go.
// Go puts the binding in the guard; Kinmokusei names it in each clause.
func TestUpstreamGo123TypeSwitch(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{
		{
			upstream: "check/stmt0.go", topic: "type-switch-bindings",
			goSetup: `
type Count int
func box() any {return 7}
func failure() error {return nil}
`,
			kmSetup: `
type Count = distinct int;
function box(): interface{} {return 7;}
function failure(): error {return nil;}
`,
			cases: []upstreamGoTypeCase{
				{"single scalar", "switch v:=box().(type){case int: var _ int=v}", "switch (box()) {case const v as int { const n:int=v; }}", "", ""},
				{"single defined", "switch v:=box().(type){case Count: var _ Count=v}", "switch (box()) {case const v as Count { const n:Count=v; }}", "", ""},
				{"pointer", "switch v:=box().(type){case *int: var _ *int=v}", "switch (box()) {case const v as *int { const p:*int=v; }}", "", ""},
				{"array", "switch v:=box().(type){case [2]int: var _ [2]int=v}", "switch (box()) {case const v as [2]int { const a:[2]int=v; }}", "", ""},
				{"slice", "switch v:=box().(type){case []byte: var _ []byte=v}", "switch (box()) {case const v as byte[] { const s:byte[]=v; }}", "", ""},
				{"map", "switch v:=box().(type){case map[int]int: var _ map[int]int=v}", "switch (box()) {case const v as Map<int,int> { const m:Map<int,int>=v; }}", "", ""},
				{"receive channel", "switch v:=box().(type){case <-chan int: var _ <-chan int=v}", "switch (box()) {case const v as GoReceiveChannel<int> { const c:GoReceiveChannel<int>=v; }}", "", ""},
				{"raw text", "switch v:=box().(type){case string: var _ string=v}", "switch (box()) {case const v as bstring { const s:bstring=v; }}", "", ""},
				{"function", "switch v:=box().(type){case func(int)int: var _ int=v(1)}", "switch (box()) {case const v as (x:int)=>int { const n:int=v(1); }}", "", ""},
				{"interface case", "switch v:=box().(type){case error: var _ error=v}", "switch (box()) {case const v as error { const e:error=v; }}", "", ""},
				{"nil retains error", "switch v:=failure().(type){case nil:var _ error=v}", "switch (failure()) {case const v as nil {const e:error=v;}}", "", ""},
				{"group retains error", "switch v:=failure().(type){case error,nil:var _ error=v}", "switch (failure()) {case const v as error,nil {const e:error=v;}}", "", ""},
				{"group with nil", "switch v:=box().(type){case nil,int,*int: var _ any=v}", "switch (box()) {case const v as nil,int,*int {const a:interface{}=v;}}", "", ""},
				{"default only", "switch v:=box().(type){default:var _ any=v}", "switch (box()) {default const v {const a:interface{}=v;}}", "", ""},
				{"default retains error", "switch v:=failure().(type){case nil:default:var _ error=v}", "switch (failure()) {case nil {} default const v {const e:error=v;}}", "", ""},
				{"default before type", "switch v:=box().(type){default: var _ any=v;case int:var _ int=v}", "switch (box()) {default const v {const a:interface{}=v;} case const v as int {const i:int=v;}}", "", ""},
				{"write to default after capture", "switch v:=box().(type){default:_=func()any{return v};v=true}", "switch (box()) {default let v {const get=():interface{}=>v;v=true;}}", "", ""},
				{"assigned default", "switch v:=box().(type){default:v=nil;_=v}", "switch (box()) {default let v {v=nil;}}", "", ""},
				{"assigned group", "switch v:=box().(type){case int,float32:v=true;_=v}", "switch (box()) {case let v as int,float32 {v=true;}}", "", ""},
				{"case-local closures", "switch v:=box().(type){case int:_=func()int{return v};case float32:_=func()float32{return v}}", "switch (box()) {case const v as int {const f=():int=>v;} case const v as float32 {const f=():float32=>v;}}", "", ""},
				{"initializer shadow", "switch v:=failure();v:=v.(type){case nil:var _ error=v;default:var _ error=v}", "switch (const v=failure();v) {case const v as nil {const e:error=v;} default const v {const e:error=v;}}", "", ""},
				{"nested switch", "switch v:=box().(type){default:switch v:=v.(type){case int:var _ int=v}}", "switch (box()) {default const v {switch (v) {case const v as int {const i:int=v;}}}}", "", ""},
				{"no outer declaration for type case", "switch v:=box().(type){case int:v=5;_=v}", "switch (box()) {case let v as int {v=5;}}", "", ""},
				{"no outer declaration for default", "switch v:=failure().(type){default:v=nil;_=v}", "switch (failure()) {default let v {v=nil;}}", "", ""},
				{"default closure", "switch v:=failure().(type){default:_=func()error{return v}}", "switch (failure()) {default const v {const get=():error=>v;}}", "", ""},
				{"single scalar mismatch", "switch v:=box().(type){case int:var _ int32=v} // want-error", "switch (box()) {case const v as int {const n:int32=v;}} // want-error", "cannot use", "cannot use int as int32"},
				{"defined scalar mismatch", "switch v:=box().(type){case Count:var _ int=v} // want-error", "switch (box()) {case const v as Count {const n:int=v;}} // want-error", "cannot use", "cannot use Count"},
				{"nil not narrowed", "switch v:=box().(type){case nil:var _ bool=v} // want-error", "switch (box()) {case const v as nil {const b:boolean=v;}} // want-error", "cannot use", "cannot use"},
				{"group not narrowed", "switch v:=box().(type){case int,float32:var _ int=v} // want-error", "switch (box()) {case const v as int,float32 {const i:int=v;}} // want-error", "cannot use", "cannot use"},
				{"nil in pair not narrowed", "switch v:=box().(type){case nil,*int:var _ *int=v} // want-error", "switch (box()) {case const v as nil,*int {const p:*int=v;}} // want-error", "cannot use", "cannot use"},
				{"default not narrowed", "switch v:=box().(type){case int:default:var _ int=v} // want-error", "switch (box()) {case const v as int {} default const v {const i:int=v;}} // want-error", "cannot use", "cannot use"},
				{"default error cannot store int", "switch v:=failure().(type){default:_=v;v=5} // want-error", "switch (failure()) {default let v {v=5;}} // want-error", "does not implement error", "cannot use"},
				{"assignment to narrowed binding", "switch v:=box().(type){case int:_=v;v=true} // want-error", "switch (box()) {case let v as int {v=true;}} // want-error", "cannot use", "cannot use"},
				{"non-interface", "var n int;switch n.(type){case int:} // want-error", "let n=0;switch (n) {case const _ as int {}} // want-error", "not an interface", "requires a Go interface"},
				{"two defaults", "switch box().(type){default:default:} // want-error", "switch (box()) {default const x {} default {}} // want-error", "multiple defaults", "at most one default"},
				{"fallthrough in default", "switch box().(type){default:fallthrough;case int:} // want-error", "switch (box()) {default const x {fallthrough;} case const _ as int {}} // want-error", "cannot fallthrough in type switch", "fallthrough may only"},
				{"local out of scope", "switch v:=box().(type){default:_=v};_=v // want-error", "switch (box()) {default const v {}} const a=v; // want-error", "undefined: v", "undefined name"},
			},
		},
		{
			upstream: "check/stmt0.go", topic: "type-switch-identity",
			goSetup: "type Index = int\ntype Count int\nfunc box() any {return nil}\n",
			kmSetup: "alias Index = int;\ntype Count = distinct int;\nfunction box(): interface{} {return nil;}\n",
			cases: []upstreamGoTypeCase{
				{"defined scalar and base", "switch box().(type){case Count:case int:}", "switch (box()) {case const _ as Count {} case const _ as int {}}", "", ""},
				{"different array lengths", "switch box().(type){case [1]int:case [2]int:}", "switch (box()) {case const _ as [1]int {} case const _ as [2]int {}}", "", ""},
				{"channel directions", "switch box().(type){case chan int:case <-chan int:case chan<- int:}", "switch (box()) {case const _ as GoChannel<int> {} case const _ as GoReceiveChannel<int> {} case const _ as GoSendChannel<int> {}}", "", ""},
				{"different function results", "switch box().(type){case func()int:case func()bool:}", "switch (box()) {case const _ as ()=>int {} case const _ as ()=>boolean {}}", "", ""},
				duplicateTypeCase("scalar alias", "int", "Index", "int", "Index"),
				duplicateTypeCase("predeclared alias", "byte", "uint8", "byte", "uint8"),
				duplicateTypeCase("pointer alias", "*int", "*Index", "*int", "*Index"),
				duplicateTypeCase("slice alias", "[]int", "[]Index", "int[]", "Index[]"),
				duplicateTypeCase("same array length", "[1+1]int", "[2]int", "[1+1]int", "[2]int"),
				duplicateTypeCase("map alias", "map[int]int", "map[Index]int", "Map<int,int>", "Map<Index,int>"),
				duplicateTypeCase("callback parameter names", "func(x int)", "func(y int)", "(x:int)=>void", "(y:int)=>void"),
				duplicateTypeCase("overlapping groups", "Count,int", "int,byte", "Count,int", "int,byte"),
				{"nil in two groups", "switch box().(type){\ncase int,nil: // previous-case\ncase nil,byte: // want-error\n}", "switch (box()) {\ncase const _ as int,nil {}\ncase const _ as nil,byte {} // want-error\n}", "duplicate case", "at most one nil case"},
			},
		},
		{
			upstream: "check/stmt0.go", topic: "write-only-headers",
			cases: []upstreamGoTypeCase{
				{"receive value", "var c chan int;select{case x:=<-c:x=8;_=x}", "const c:GoChannel<int>=nil;select{case let x=<-c {x=8;}}", "", ""},
				{"receive open flag", "var c chan int;select{case _,ok:=<-c:ok=true;_=ok}", "const c:GoChannel<int>=nil;select{case let [_,ok]=<-c {ok=true;}}", "", ""},
				{"receive plus capture", "var c chan int;select{case x:=<-c:f:=func(){x=8};f();_=x}", "const c:GoChannel<int>=nil;select{case let x=<-c {const f=():void=>{x=8;};f();}}", "", ""},
				{"write in post", "for x:=0;false;x=9{_=x}", "for (let x=0;false;x=9) {}", "", ""},
				{"write before break", "for x:=0;;{x=9;_=x;break}", "for (let x=0;;) {x=9;break;}", "", ""},
				{"assignment preserves type", "for x:=0;;{_=x;x=false;break} // want-error", "for (let x=0;;) {x=false;break;} // want-error", "cannot use", "cannot use"},
				{"flag preserves type", "var c chan int;select{case _,ok:=<-c:_=ok;ok=1} // want-error", "const c:GoChannel<int>=nil;select{case let [_,ok]=<-c {ok=1;}} // want-error", "cannot use", "cannot use"},
			},
		},
	})
}

func duplicateTypeCase(name, goFirst, goSecond, kmFirst, kmSecond string) upstreamGoTypeCase {
	return upstreamGoTypeCase{
		name,
		"switch box().(type){\ncase " + goFirst + ": // previous-case\ncase " + goSecond + ": // want-error\n}",
		"switch (box()) {\ncase const _ as " + kmFirst + " {}\ncase const _ as " + kmSecond + " {} // want-error\n}",
		"duplicate case", "duplicate type switch case",
	}
}

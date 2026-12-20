package compiler

import "testing"

// These independent programs exercise Go 1.23.12 range rules. A single
// Kinmokusei binding selects the value in a pair, so the matching Go
// program explicitly discards the key.
func TestUpstreamGo123RangeTypes(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{
		{
			upstream: "spec/range_int.go",
			goSetup:  "type Count int16\n",
			kmSetup:  "type Count = distinct int16;\n",
			cases: []upstreamGoTypeCase{
				{"negative bound", "for range -4 {}", "for (const _ of -4) {}", "", ""},
				{"zero bound", "for range 0 {}", "for (const _ of 0) {}", "", ""},
				{"untyped bound defaults to int", "for i:=range 3 {var _ int=i}", "for (const i of 3) { const n:int=i; }", "", ""},
				{"constant arithmetic", "for i:=range 2+3 {var _ int=i}", "for (const i of 2+3) { const n:int=i; }", "", ""},
				{"typed unsigned limit", "for i:=range uint8(255) {var _ uint8=i}", "for (const i of uint8(255)) { const n:uint8=i; }", "", ""},
				{"typed signed minimum", "for i:=range int8(-128) {var _ int8=i}", "for (const i of int8(-128)) { const n:int8=i; }", "", ""},
				{"bound retains int64", "for i:=range int64(1) {var _ int64=i}", "for (const i of int64(1)) { const n:int64=i; }", "", ""},
				{"defined integer stays defined", "for i:=range Count(2) {var _ Count=i}", "for (const i of Count(2)) { const n:Count=i; }", "", ""},
				{"assignment to a fresh variable", "for i:=range 4 {i=6;_=i}", "for (let i of 4) { i=6; }", "", ""},
				{"integer yields only one variable", "for _,_ = range 2 {} // want-error", "for (const [_,_] of 2) {} // want-error", "only one iteration variable", "integer range requires exactly one binding"},
				{"integer is not implicitly widened", "for i:=range 2 {var _ int64=i} // want-error", "for (const i of 2) { const n:int64=i; } // want-error", "cannot use", "cannot use int as int64"},
				{"defined integer cannot lose its name", "for i:=range Count(4) {var _ int16=i} // want-error", "for (const i of Count(4)) { const n:int16=i; } // want-error", "cannot use", "cannot use Count"},
				{"negative unsigned conversion", "for range uint8(-1) {} // want-error", "for (const _ of uint8(-1)) {} // want-error", "overflows", "cannot be represented"},
				{"unsigned conversion overflow", "for range uint8(256) {} // want-error", "for (const _ of uint8(256)) {} // want-error", "overflows", "cannot be represented"},
				{"untyped bound exceeds int", "for range 1<<64 {} // want-error", "for (const _ of 1<<64) {} // want-error", "overflows", "overflows"},
				{"large bound with index", "for i:=range 18446744073709551615 { _=i } // want-error", "for (const i of 18446744073709551615) {} // want-error", "overflows", "overflows"},
				{"integral float still invalid", "for range 2.0 {} // want-error", "for (const _ of 2.0) {} // want-error", "cannot range over", "range requires an integer"},
				{"fractional bound", "for range 2.5 {} // want-error", "for (const _ of 2.5) {} // want-error", "cannot range over", "range requires an integer"},
				{"exponential notation", "for range 1e3 {} // want-error", "for (const _ of 1e3) {} // want-error", "cannot range over", "range requires an integer"},
				{"typed float", "for range float32(3) {} // want-error", "for (const _ of float32(3)) {} // want-error", "cannot range over", "range requires an integer"},
				{"complex bound", "for range complex(2,0) {} // want-error", "for (const _ of complex(2,0)) {} // want-error", "cannot range over", "range requires an integer"},
			},
		},
		{
			upstream: "spec/range.go", topic: "yield-and-bindings",
			goSetup: `
type Index int
type Visitor func(Index)bool
type Sequence func(Visitor)
func tick(y func()bool){}
func values(y func(Index)bool){}
func pairs(y func(Index,byte)bool){}
func named(y Visitor){}
`,
			kmSetup: `
type Index=distinct int;
type Visitor=distinct (v:Index)=>boolean;
type Sequence=distinct (y:Visitor)=>void;
function tick(y:()=>boolean):void{}
function values(y:(v:Index)=>boolean):void{}
function pairs(y:(k:Index,v:byte)=>boolean):void{}
function named(y:Visitor):void{}
`,
			cases: []upstreamGoTypeCase{
				{"zero values", "for range tick {}", "for (const _ of tick) {}", "", ""},
				{"ignore single value", "for range values {}", "for (const _ of values) {}", "", ""},
				{"one defined value", "for v:=range values {var _ Index=v}", "for (const v of values) { const n:Index=v; }", "", ""},
				{"ignore both values", "for range pairs {}", "for (const [_,_] of pairs) {}", "", ""},
				{"keep both values", "for k,v:=range pairs {var _ Index=k;var _ byte=v}", "for (const [k,v] of pairs) { const i:Index=k;const n:byte=v; }", "", ""},
				{"key only", "for k:=range pairs {var _ Index=k}", "for (const [k,_] of pairs) { const i:Index=k; }", "", ""},
				{"value only", "for _,v:=range pairs {var _ byte=v}", "for (const v of pairs) { const n:byte=v; }", "", ""},
				{"named callback", "for v:=range named {var _ Index=v}", "for (const v of named) { const n:Index=v; }", "", ""},
				{"named sequence", "var seq Sequence=named;for v:=range seq {var _ Index=v}", "const seq:Sequence=named;for (const v of seq) { const n:Index=v; }", "", ""},
				{"no binding available", "for i:=range tick { _=i } // want-error", "for (const i of tick) {} // want-error", "no iteration variables", "zero-value iterator range"},
				{"one value cannot bind a pair", "for _,_=range values {} // want-error", "for (const [_,_] of values) {} // want-error", "only one iteration variable", "single-value iterator range"},
				{"no implicit underlying conversion", "for i:=range values {var _ int=i} // want-error", "for (const i of values) { const n:int=i; } // want-error", "cannot use", "cannot use Index"},
				{"wrong value slot", "for _,v:=range pairs {var _ Index=v} // want-error", "for (const v of pairs) { const n:Index=v; } // want-error", "cannot use", "cannot use byte"},
			},
		},
		{
			upstream: "spec/range.go", topic: "invalid-signatures",
			goSetup: `
func empty(){}
func extra(y func()bool,n int){}
func scalar(n int){}
func result(y func()bool)bool{return false}
func noResult(y func(int)){}
func wrong(y func(int)int){}
func multiple(y func(int)(bool,bool)){}
func triple(y func(int,int,int)bool){}
`,
			kmSetup: `
function empty():void{}
function extra(y:()=>boolean,n:int):void{}
function scalar(n:int):void{}
function result(y:()=>boolean):boolean{return false;}
function noResult(y:(n:int)=>void):void{}
function wrong(y:(n:int)=>int):void{}
function multiple(y:(n:int)=>(boolean,boolean)):void{}
function triple(y:(i:int,j:int,k:int)=>boolean):void{}
`,
			cases: []upstreamGoTypeCase{
				{"missing callback", "for range empty {} // want-error", "for (const _ of empty) {} // want-error", "wrong argument count", "taking one yield callback"},
				{"extra argument", "for range extra {} // want-error", "for (const _ of extra) {} // want-error", "wrong argument count", "taking one yield callback"},
				{"argument is not callable", "for range scalar {} // want-error", "for (const _ of scalar) {} // want-error", "argument is not func", "yield callback must take"},
				{"iterator must return nothing", "for range result {} // want-error", "for (const _ of result) {} // want-error", "unexpected results", "returning void"},
				{"yield returns nothing", "for range noResult {} // want-error", "for (const _ of noResult) {} // want-error", "does not return bool", "return boolean"},
				{"yield returns integer", "for range wrong {} // want-error", "for (const _ of wrong) {} // want-error", "does not return bool", "return boolean"},
				{"yield returns two booleans", "for range multiple {} // want-error", "for (const _ of multiple) {} // want-error", "does not return bool", "return boolean"},
				{"yield has three inputs", "for range triple {} // want-error", "for (const _ of triple) {} // want-error", "too many parameters", "yield callback must take"},
			},
		},
		{
			upstream: "check/stmt0.go", topic: "collection-bindings",
			goSetup: "type Unit uint16\n",
			kmSetup: "type Unit = distinct uint16;\n",
			cases: []upstreamGoTypeCase{
				{"array pair", "var a [2]byte;for i,v:=range a {var _ int=i;var _ byte=v}", "const a:[2]byte=[1,2];for (const [i,v] of a) { const n:int=i;const b:byte=v; }", "", ""},
				{"array key only", "var a [2]byte;for i:=range a {var _ int=i}", "const a:[2]byte=[1,2];for (const [i,_] of a) { const n:int=i; }", "", ""},
				{"pointer value", "var p *[2]int;for _,v:=range p {var _ int=v}", "const p:*[2]int=nil;for (const v of p) { const n:int=v; }", "", ""},
				{"zero length pointer", "var p *[0]int;for _,v:=range p {var _ int=v}", "const p:*[0]int=nil;for (const v of p) { const n:int=v; }", "", ""},
				{"pointer to defined elements", "var p *[2]Unit;for i,v:=range p {var _ int=i;var _ Unit=v}", "const p:*[2]Unit=nil;for (const [i,v] of p) { const n:int=i;const b:Unit=v; }", "", ""},
				{"dereferenced pointer", "var p *[2]float32;for _,v:=range *p {var _ float32=v}", "const p:*[2]float32=nil;for (const v of *p) { const f:float32=v; }", "", ""},
				{"slice pair", "var s []uint16;for i,v:=range s {var _ int=i;var _ uint16=v}", "const s:uint16[]=[];for (const [i,v] of s) { const n:int=i;const b:uint16=v; }", "", ""},
				{"string pair", "for i,v:=range \"橙\" {var _ int=i;var _ rune=v}", "for (const [i,v] of \"橙\") { const n:int=i;const r:int32=v; }", "", ""},
				{"raw string pair", "var s string;for i,v:=range s {var _ int=i;var _ rune=v}", "const s:bstring=bstring(\"x\");for (const [i,v] of s) { const n:int=i;const r:int32=v; }", "", ""},
				{"array index is int", "var a [2]byte;for i:=range a {var _ byte=i} // want-error", "const a:[2]byte=[1,2];for (const [i,_] of a) { const n:byte=i; } // want-error", "cannot use", "cannot use int as byte"},
				{"array value is byte", "var a [2]byte;for _,v:=range a {var _ int=v} // want-error", "const a:[2]byte=[1,2];for (const v of a) { const n:int=v; } // want-error", "cannot use", "cannot use byte as int"},
				{"pointer element is defined", "var p *[2]Unit;for _,v:=range p {var _ uint16=v} // want-error", "const p:*[2]Unit=nil;for (const v of p) { const n:uint16=v; } // want-error", "cannot use", "cannot use Unit"},
				{"no float widening", "var p *[2]float32;for _,v:=range *p {var _ float64=v} // want-error", "const p:*[2]float32=nil;for (const v of *p) { const f:float64=v; } // want-error", "cannot use", "cannot use float32 as float"},
				{"double pointer", "var p **[2]int;for range p {} // want-error", "const p:**[2]int=nil;for (const _ of p) {} // want-error", "cannot range over", "range requires an integer"},
				{"pointer to slice", "var p *[]int;for range p {} // want-error", "let s:int[]=[];const p=&s;for (const _ of p) {} // want-error", "cannot range over", "range requires an integer"},
				{"slice index is int", "var s []uint16;for i:=range s {var _ uint16=i} // want-error", "const s:uint16[]=[];for (const [i,_] of s) { const n:uint16=i; } // want-error", "cannot use", "cannot use int as uint16"},
				{"string value is rune", "for _,v:=range \"橙\" {var _ byte=v} // want-error", "for (const v of \"橙\") { const b:byte=v; } // want-error", "cannot use", "cannot use int32 as byte"},
				{"boolean not iterable", "for range true {} // want-error", "for (const _ of true) {} // want-error", "cannot range over", "range requires an integer"},
			},
		},
	})
}

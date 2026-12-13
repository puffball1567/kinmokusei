package sema

import (
	"strings"
	"testing"
)

func TestDataEnumSemantics(t *testing.T) {
	const declarations = `enum Value { Empty, Pair(x:int, y:int), Flag(on:boolean) }
enum Option<T> { None, Some(value:T) }
`
	for _, tt := range []struct{ name, src, want string }{
		{"variant coverage", `function f(v:Value):int{return match(v){case Value.Empty=>0,case Value.Pair(x,_)=>x,case Value.Flag(true)=>1,case Value.Flag(false)=>2}}`, ""},
		{"generic nested", `function f(v:Option<Value>):int{return match(v){case Option.None=>0,case Option.Some(Value.Empty)=>1,case Option.Some(Value.Pair(x,y))=>x+y,case Option.Some(Value.Flag(_))=>2}}`, ""},
		{"safe zero", `function f():Option<int>{return *new<Option<int>>()}`, ""},
		{"no zero", `enum Data { Value(n:int), Empty } function f():Data{return *new<Data>()}`, "cannot initialize Data with its zero value"},
		{"constrained", `enum Box<T extends comparable> { Empty, Item(value:T) } function f():void{const x=Box.Item<int[]>([1])}`, "does not satisfy"},
		{"receiver method", `public function get<T>(this:Option<T>, alt:T):T{return match(this){case Option.Some(n)=>n,case Option.None=>alt}} function f():int{return Option.Some(1).get(0)}`, ""},
		{"shadowed", `function f(Value:int,v:Value):int{return match(v){case Value.Empty=>1,default=>0}}`, "enum variant is not visible"},
		{"missing variant", `function f(v:Value):int{return match(v){case Value.Empty=>0,case Value.Pair(x,y)=>x+y}}`, "missing enum variants: Flag"},
		{"guard only", `function f(v:Option<int>):int{return match(v){case Option.None=>0,case Option.Some(x) if (x>0)=>x}}`, "missing enum variants: Some"},
		{"partial nested", `function f(v:Option<boolean>):int{return match(v){case Option.None=>0,case Option.Some(true)=>1}}`, "non-exhaustive match"},
		{"type mismatch", `function f():Value{return Value.Pair(true,1)}`, "cannot use boolean as int"},
		{"generic type", `function f():Option<int>{return Option.Some("x")}`, "cannot use"},
		{"bad pattern count", `function f(v:Value):int{return match(v){case Value.Pair(x)=>1,default=>0}}`, "expects 2 payload patterns"},
		{"no payload pattern", `function f(v:Value):int{return match(v){case Value.Pair=>1,default=>0}}`, "expects 2 payload patterns"},
		{"wrong enum", `function f(v:Value):int{return match(v){case Option.Some(x)=>1,default=>0}}`, "cannot match Value"},
		{"unknown variant", `function f(v:Value):int{return match(v){case Value.Other(x)=>1,default=>0}}`, "expected a data enum variant"},
		{"duplicate binding", `function f(v:Value):int{return match(v){case Value.Pair(x,x)=>1,default=>0}}`, "duplicate"},
		{"literal", `function f():Value{return Value{}}`, "through a variant"},
		{"collision", `const ValuePair:int=3`, "generated Go name"},
		{"unit assignment", `function f():void{Value.Empty=Value.Pair(1,2)}`, "assign"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ds := checkSource(t, declarations+tt.src)
			if tt.want == "" && len(ds) > 0 || tt.want != "" && !strings.Contains(strings.Join(ds, "\n"), tt.want) {
				t.Errorf("got %v, want %q", ds, tt.want)
			}
		})
	}
}

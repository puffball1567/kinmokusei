package sema

import (
	"strings"
	"testing"
)

func TestMapLiteralContracts(t *testing.T) {
	t.Parallel()
	const setup = `
class Item {constructor(public n:int){}}
class Child extends Item {constructor(n:int){super(n);}}
alias Maybe=Item|null;
type Items=distinct Map<string,Item>;
type Optional=distinct Map<string,Maybe>;
type Codes=distinct Map<string,byte>;
type Table<K,V>=distinct Map<K,V>;
struct Entry{public n:int;}
`
	for _, test := range []struct{ name, body, want string }{
		{"object inference", `function f():int{const x={a:1,b:"two"};return x.a;}`, ""},
		{"struct literal", `function f():Entry{return Entry{n:1};}`, ""},
		{"structural type", `function f():{n:int}{return {n:1};}`, ""},
		{"duplicate field", `function f():void{const o={a:1,a:2};}`, "duplicate object field"},
		{"inferred field collision", `function f():int{const x={a:1,A:2};return x.a;}`, "both generate Go field"},
		{"declared field collision", `function f(x:{a:int,A:int}):int{return x.a;}`, "both generate Go field"},
		{"untyped quoted", `function f():void{const x={"a":1};}`, "literal keys require a map"},
		{"quoted struct", `function f():Entry{return Entry{"n":1};}`, "literal keys require a map"},
		{"integer object", `function f():{n:int}{return {1:2};}`, "literal keys require a map"},
		{"not a variable", `function f(key:int):Map<int,int>{return {key:1};}`, "cannot use"},
		{"typed return", `function f():Items{return {alice:new Child(3)};}`, ""},
		{"nullable map", `function f():Items|null{return {};}`, ""},
		{"nullable element", `function f():Optional{return {alice:null};}`, ""},
		{"nonnullable element", `function f():Items{return {alice:null};}`, "cannot use null"},
		{"nil class", `function f():Items{return {alice:nil};}`, "cannot use nil"},
		{"typed key", `function f():Map<boolean,int>{return {true:1,false:0};}`, ""},
		{"bool duplicate", `function f():Map<boolean,int>{return {true:1,true:2};}`, "duplicate map key"},
		{"rounded duplicate", `function f():Map<float32,int>{return {16777216:1,16777217:2};}`, "duplicate map key"},
		{"signed duplicate", `function f():Map<int,int>{return {+3:1,3:2};}`, "duplicate map key"},
		{"text key", `function f():Codes{return {"\xff":1};}`, "not valid UTF-8"},
		{"raw key", `function f():Codes{return {b"\xff":1};}`, "cannot use"},
		{"raw map", `function f():Map<bstring,int>{return {b"\xff":1};}`, ""},
		{"raw duplicate", `function f():Map<bstring,int>{return {b"x":1,x:2};}`, "duplicate map key"},
		{"raw value", `function f():Map<string,string>{return {x:b"\xff"};}`, "cannot use"},
		{"bound contract", `constraint C=Items|Optional;function f<T extends C>():T{return {x:null};}`, "consistent key and value types"},
		{"bound same", `constraint C=Items|Table<string,Item>;function f<T extends C>():T{return {x:new Item(1)};}`, ""},
		{"dependent bound", `constraint C<V>=~Map<string,V>;function f<V,T extends C<V>>(v:V):T{return {x:v};}`, ""},
		{"bound width", `constraint C=~byte|~uint16;function f<T extends C>():Map<string,T>{return {x:256};}`, "cannot be represented"},
		{"nested", `function f():Map<string,Map<int,Item>>{return {x:{1:null}};}`, "cannot use null"},
		{"named assignment", `function f():void{let m:Items={};m={a:new Child(1)};}`, ""},
		{"named map key", `type Name=distinct string;function f():Map<Name,int>{return {alice:1};}`, ""},
		{"channel", `function f(q:GoChannel<Codes>):void{q<-{a:1};}`, ""},
		{"append", `function f(xs:Codes[]):Codes[]{return append(xs,{key:255});}`, ""},
		{"tap class field", `class Group{public scores:Codes={ok:5};}`, ""},
		{"invalid key type", `function f():Map<Item,int>{return {x:3};}`, "cannot use"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := strings.Join(checkSource(t, setup+test.body), "\n")
			if test.want == "" && got != "" || test.want != "" && !strings.Contains(got, test.want) {
				t.Fatalf("diagnostics=%q, want %q", got, test.want)
			}
		})
	}
}

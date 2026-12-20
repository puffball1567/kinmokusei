package sema

import (
	"strings"
	"testing"
)

func TestComputedMapKeyContracts(t *testing.T) {
	t.Parallel()
	const setup = `
class Item {constructor(public value:int){}}
class Child extends Item { constructor(n:int){super(n);} }
struct Entry {public id:int;}
type Codes=distinct Map<string,byte>;
alias Maybe=Item|null;
type Table<K,V>=distinct Map<K,V>;
type Pair=distinct [2]byte;
function identity<T>(x:T):T{return x;}
`
	for _, test := range []struct{ name, body, want string }{
		{"bare key ignores variables", `function f(k:int):Codes{return {k:1};}`, ""},
		{"computed key checks variable", `function f(k:int):Codes{return {[k]:1};}`, "cannot use"},
		{"unknown variable", `function f():Codes{return {[missing]:1};}`, "missing"},
		{"untyped object", `function f(k:string):void{const m={[k]:1};}`, "require a map type"},
		{"object annotation", `function f(k:string):{id:int}{return {[k]:1};}`, "require a map type"},
		{"struct literal", `function f(k:string):Entry{return Entry{[k]:1};}`, "require a map type"},
		{"nullable key", `function f(k:Maybe):Map<Maybe,int>{return {[k]:1,[null]:2};}`, ""},
		{"non-null key", `function f(k:Maybe):Map<Item,int>{return {[k]:1};}`, "cannot use"},
		{"narrowed", `function f(k:Maybe):Map<Item,int>{if(k!==null){return {[k]:1};}return {};}`, ""},
		{"subclass", `function f(k:Child):Map<Item,int>{return {[k]:1};}`, ""},
		{"class result", `function f(k:string):Map<string,Item>{return {[k]:new Child(2)};}`, ""},
		{"invalid result", `function f(k:string):Map<string,Item>{return {[k]:null};}`, "cannot use null"},
		{"raw text", `function f(k:bstring):Codes{return {[k]:1};}`, "cannot use"},
		{"raw literal", `function f():Codes{return {[b"\xff"]:1};}`, "cannot use"},
		{"text duplicate", `function f():Codes{const k="key";return {[k]:1,key:2};}`, "duplicate map key"},
		{"imported duplicate", `function f():Map<int,int>{return {[math.MaxUint8]:1,255:2};}`, "duplicate map key"},
		{"constant conversion", `function f():Map<byte,int>{return {[byte(2)]:1,2:2};}`, "duplicate map key"},
		{"runtime conversion", `function f(n:int):Map<byte,int>{return {[byte(n)]:1,2:2};}`, ""},
		{"constant expression", `function f():Map<int,int>{return {[len("abc")]:1,[1+2]:2};}`, "duplicate map key"},
		{"mixed key", `function f(p:Pair):Map<Pair,int>{return {[p]:1,[[0,255]]:2};}`, ""},
		{"bad array element", `function f():Map<Pair,int>{return {[[0,-1]]:2};}`, "cannot be represented"},
		{"generic", `function f<K extends comparable,V>(k:K,v:V):Table<K,V>{return {[k]:v};}`, ""},
		{"bound key", `constraint C=~byte|~uint16;function f<K extends C>(x:K):Map<K,int>{return {[x]:3};}`, ""},
		{"wrong bound key", `constraint C=~byte|~uint16;function f<K extends C>():Map<K,int>{return {[256]:3};}`, "overflows"},
		{"channel send", `function f(q:GoChannel<Codes>,k:string):void{q<-{[k]:1};}`, ""},
		{"spread", `function f(xs:Codes[],k:string):Codes[]{return append(xs,[{[k]:1}]...);}`, ""},
		{"callback", `function f(k:string):Map<string,(v:int)=>int>{return {[k]:identity};}`, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			program := setup + test.body
			if strings.Contains(test.body, "math.") {
				program = `import go math from "math";` + program
			}
			got := strings.Join(checkSource(t, program), "\n")
			if test.want == "" && got != "" || test.want != "" && !strings.Contains(got, test.want) {
				t.Fatalf("diagnostics=%q want %q", got, test.want)
			}
		})
	}
}

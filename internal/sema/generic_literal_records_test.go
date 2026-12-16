package sema

import (
	"strings"
	"testing"
)

func TestGenericLiteralRecordContracts(t *testing.T) {
	t.Parallel()
	const setup = `
function pick<T>(v:{items:T[],fallback:T}):T{return v.fallback;}
function fixed<T>(v:{items:[2]T}):T{return v.items[0];}
function both<T>(v:{a:T[],b:T[]}):void{}
function value<T>(v:{id:T},other:T):T{return v.id;}
function table<T>(v:{rows:Map<string,T>}):Map<string,T>{return v.rows;}
function records<T>(xs:[2]T):T{return xs[0];}
function main():void{
`
	for _, tc := range []struct{ name, body, want string }{
		{"plain", `const x:int=value({id:1},1.0);`, ""},
		{"narrow", `const x:byte=value({id:255},byte(1));`, ""},
		{"overflow", `_=value({id:256},byte(1));`, "cannot be represented"},
		{"sibling before empty", `both({a:[1],b:[]});`, ""},
		{"empty before sibling", `both({a:[],b:[1]});`, ""},
		{"cannot infer", `both({a:[],b:[]});`, "cannot infer"},
		{"explicit empty", `both<byte>({a:[],b:[]});`, ""},
		{"incomplete record first", `const x:int[]=records([{data:[]},{data:[1]}]).data;`, ""},
		{"typed map field", `const x:Map<string,int>=table({rows:{"a":1}});`, ""},
		{"raw text", `const x:bstring=records([{name:b"abc"},{name:b"xyz"}]).name;`, ""},
		{"verified text", `const x:string=records([{name:"a"+"b"},{name:"c"}]).name;`, ""},
		{"raw cannot enter verified field", `_=records([{name:"a"},{name:b"b"}]);`, "cannot use"},
		{"missing", `_=pick({fallback:1});`, "missing field"},
		{"extra", `_=fixed({items:[1,2],extra:true});`, "no field"},
		{"duplicate", `_=pick({items:[],fallback:1,fallback:2});`, "duplicate object field"},
		{"exported names collide", `_=records([{id:1,Id:2},{id:2,Id:3}]);`, "both generate Go field"},
		{"missing peer field", `_=records([{id:1},{}]);`, "missing field"},
		{"quoted record key", `_=records([{"id":1},{id:2}]);`, "literal keys require a map"},
		{"no implied record from null", `_=records([{id:null},{id:null}]);`, "cannot infer"},
		{"no stored slice conversion", `const v={items:[1,2]};_=fixed(v);`, "cannot"},
		{"short fixed field", `_=fixed({items:[1]});`, "fixed array literal"},
		{"explicit fixed length", `_=fixed<int>({items:[]});`, "fixed array literal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(checkSource(t, setup+tc.body+"}"), "\n")
			if (tc.want == "" && got != "") || !strings.Contains(got, tc.want) {
				t.Fatalf("diagnostics %q, want %q", got, tc.want)
			}
		})
	}
}

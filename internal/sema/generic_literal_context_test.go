package sema

import (
	"strings"
	"testing"
)

func TestGenericLiteralContextContracts(t *testing.T) {
	t.Parallel()
	const setup = `
import go slices from "slices";
import go maps from "maps";
function pick<T>(xs:T[],v:T):T{return v;}
function pair<T>(xs:[2]T,v:T):T{return v;}
function same<T>(a:T,b:T):T{return a;}
function supply<T>(xs:T[],f:()=>T):T{return f();}
function apply<T>(xs:T[],f:(x:T)=>T):T{return f(xs[0]);}
function table<K extends comparable,V>(xs:Map<K,V>,k:K,v:V):V{return v;}
function main():void{
 let b:byte=9;
 let bs:byte[]=[1];
 let m:Map<bstring,byte>={};
`
	for _, tc := range []struct{ name, body, want string }{
		{"Go slice", `_=slices.Equal([],bs);`, ""},
		{"Go compare", `_=slices.Compare([1,2],bs);`, ""},
		{"Go variadic", `_=slices.Concat([],[1],bs);`, ""},
		{"Go map", `_=maps.Equal({a:1},m);`, ""},
		{"Go map empty", `maps.Copy({},m);`, ""},
		{"Go map overflow", `_=maps.Equal({a:256},m);`, "cannot be represented"},
		{"Go overflow", `_=slices.Equal([256],bs);`, "cannot be represented"},
		{"callback result", `const x:byte=supply([],()=>b);`, ""},
		{"callback input", `const x:int=apply([1],(x)=>x+1);`, ""},
		{"callback cycle", `_=apply([],(x)=>x);`, "cannot infer"},
		{"ordinary before empty", `const x:int[]=same([1],[]);`, ""},
		{"nested fallback", `const x:int[][]=same([[]],[[1]]);`, ""},
		{"slice over float constant", `const x:int=pick([1],1.0);`, ""},
		{"fixed array with default", `const x:int=pair([0,1],7);`, ""},
		{"map with defaults", `const x:int=table({a:1},"a",2);`, ""},
		{"missing context", `_=same([],[]);`, "cannot infer"},
		{"argument order", `_=pick([b],1);`, ""},
		{"stored slice", `const a=[1];_=pick(a,b);`, "cannot infer"},
		{"raw bytes", `const raw:bstring[]=[];_=same(["abc"],raw);`, ""},
		{"verified storage", `const raw:bstring[]=[];const text:string[]=["abc"];_=same(text,raw);`, "cannot use"},
		{"nested storage", `const raw:bstring[][]=[];const text:string[]=["abc"];_=same([text],raw);`, "cannot use"},
		{"Go map verified keys", `const text:Map<string,byte>={};_=maps.Equal({a:1},text);`, "cannot use"},
		{"explicit bound", `_=pick<byte>([256],b);`, "cannot be represented"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(checkSource(t, setup+tc.body+"}"), "\n")
			if (tc.want == "" && got != "") || !strings.Contains(got, tc.want) {
				t.Fatalf("diagnostics %q, want %q", got, tc.want)
			}
		})
	}
}

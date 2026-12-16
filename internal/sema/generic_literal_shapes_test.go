package sema

import (
	"strings"
	"testing"
)

func TestGenericLiteralShapeContracts(t *testing.T) {
	t.Parallel()
	const setup = `
import go maps from "maps";
import go slices from "slices";
type Pair<T>=distinct [2]T;
function dict<K extends comparable,V>(m:Map<K,V>):Map<K,V>{return m;}
function matrix<T>(xs:Map<string,Map<int,Pair<T>>>):void{}
function pair<T>(xs:Pair<T>):Pair<T>{return xs;}
function main():void{
`
	for _, tc := range []struct{ name, body, want string }{
		{"Go map", `const m:Map<bstring,int>=maps.Clone({a:1});`, ""},
		{"Go numeric keys", `const m:Map<int,int>=maps.Clone({[1<<3]:2});`, ""},
		{"Go raw keys", `const m:Map<bstring,bstring>=maps.Clone({a:"ok"});`, ""},
		{"Go untyped empty", `_=maps.Clone({});`, "cannot infer"},
		{"Go prior slice", `const s:int[]=slices.Clone([2,3]);`, ""},
		{"native text", `const m:Map<string,string>=dict({a:"a"+"b"});`, ""},
		{"raw text", `const m:Map<string,bstring>=dict({a:b"a"+"b"});`, ""},
		{"raw key", `const m:Map<bstring,int>=dict({[b"a"]:2});`, ""},
		{"raw cannot enter text", `const m:Map<string,string>=dict({a:"ok",b:b"bad"});`, "cannot use"},
		{"ordinary object", `const v={a:1};_=dict(v);`, "cannot infer"},
		{"empty", `_=dict({});`, "cannot infer"},
		{"untyped null", `_=dict({a:null});`, "cannot infer"},
		{"invalid text", `_=dict({a:"\xff"});`, "not valid UTF-8"},
		{"empty fixed", `_=pair([]);`, "cannot infer"},
		{"fixed length", `_=pair([1]);`, "fixed array literal"},
		{"nested", `matrix({a:{0:[1,2]}});`, ""},
		{"nested wrong type", `matrix({a:{0:[1,2],1:[true,true]}});`, "cannot use"},
		{"nested no context", `matrix({a:{}});`, "cannot infer"},
		{"fixed stored slice", `const xs=[1,2];_=pair(xs);`, "cannot"},
		{"invalid constant", `_=dict({a:1/0});`, "zero"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(checkSource(t, setup+tc.body+"}"), "\n")
			if (tc.want == "" && got != "") || !strings.Contains(got, tc.want) {
				t.Fatalf("diagnostics %q, want %q", got, tc.want)
			}
		})
	}
}

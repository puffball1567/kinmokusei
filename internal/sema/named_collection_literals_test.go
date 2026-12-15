package sema

import (
	"strings"
	"testing"
)

func TestNamedCollectionLiteralContracts(t *testing.T) {
	t.Parallel()
	const setup = `
class Base { public n:int=1; }
class Child extends Base {}
type List<T> = distinct T[];
type Pair<T> = distinct [2]T;
alias Maybe=Base|null;
type MaybePair = distinct [2]Maybe;
type ClassPair = distinct [2]Base;
alias Transform=(x:byte)=>byte;
function id<T>(x:T):T{return x;}
`
	for _, test := range []struct{ name, source, want string }{
		{"incomplete fixed array", "function f():Pair<byte>{return [1];}", "fixed array literal has 1 elements, expected 2"},
		{"nested incomplete fixed array", "function f():List<Pair<byte>>{return [[1,2],[]];}", "fixed array literal has 0 elements"},
		{"raw text", "function f():List<string>{return [b\"text\"];}", "cannot use"},
		{"nullable values", "function f():MaybePair{return [new Child(),null];}", ""},
		{"non-null values", "function f():ClassPair{return [new Child(),null];}", "cannot use null"},
		{"nullable slice", "function f():List<byte>|null{return [];}", ""},
		{"callback elements", "function f():Pair<Transform>{return [id,(v)=>v];}", ""},
		{"unknown context", "function f():void{const xs=[];}", "cannot infer"},
		{"unconstrained", "function f<T>():T{return [];}", "cannot infer"},
		{"fixed parameter", "constraint C=~[2]byte; function f<T extends C>():T{return [255,0];}", ""},
		{"dependent parameter", "constraint C<E>=~E[]; function f<E,S extends C<E>>(x:E):S{return [x];}", ""},
		{"narrow element", "constraint C=~byte|~uint16;function f<T extends C>():List<T>{return [256];}", "cannot be represented"},
		{"mixed element contracts", "constraint C=ClassPair|MaybePair;function f<T extends C>():T{return [null,null];}", "consistent element contract"},
		{"mixed lengths", "constraint C=~[2]int|~[3]int;function f<T extends C>():T{return [1,2];}", "cannot use"},
		{"ambiguous shapes", "constraint C=~int[]|~[2]int;function f<T extends C>():T{return [1,2];}", "cannot use"},
		{"parameter callback", "function f(cb:Transform):List<Transform>{return [cb];}", ""},
		{"distinct slices", "type Bytes=distinct byte[];function f(b:Bytes):List<byte>{return b;}", "cannot use"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := strings.Join(checkSource(t, setup+test.source), "\n")
			if test.want == "" && got != "" || test.want != "" && !strings.Contains(got, test.want) {
				t.Fatalf("diagnostics = %q, want %q", got, test.want)
			}
		})
	}
}

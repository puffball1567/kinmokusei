package compiler

import "testing"

// Extend the interface variadics and sole-call forwarding cases from
// expr3.go to concurrent calls. Distinguish a single slice from a spread.
func TestUpstreamGo123TaskInterfaces(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/expr3.go",
		topic:    "task-interface-inputs",
		goSetup: `
type Args []any
func pair() (int, bool) { return 1, true }
func reverse() (bool, int) { return false, 3 }
func triple() (int, bool, int) { return 1, true, 3 }
func fixed(n int, v any) {}
func head(v any, n int) {}
func all(v ...any) {}
func rest(n int, v ...any) {}
func check(n int, v error) {}
func errors(v ...error) {}
func typed[T any](x T, y any) T { return x }
`,
		kmSetup: `
type Args = distinct interface{}[];
function pair():(int,boolean) { return 1,true; }
function reverse():(boolean,int) { return false,3; }
function triple():(int,boolean,int) { return 1,true,3; }
function fixed(n:int,v:interface{}):void {}
function head(v:interface{},n:int):void {}
function all(...v:interface{}[]):void {}
function rest(n:int,...v:interface{}[]):void {}
function check(n:int,v:error):void {}
function errors(...v:error[]):void {}
function typed<T>(x:T,y:interface{}):T { return x; }
`,
		cases: []upstreamGoTypeCase{
			{"interface last", "go fixed(pair())", "go fixed(pair());", "", ""},
			{"interface first", "go head(reverse())", "go head(reverse());", "", ""},
			{"interface pair", "go all(pair())", "go all(pair());", "", ""},
			{"three heterogeneous arguments", "go all(triple())", "go all(triple());", "", ""},
			{"empty variadic tail", "go rest(1)", "go rest(1);", "", ""},
			{"fixed and variadic", "go rest(triple())", "go rest(triple());", "", ""},
			{"nil interface", "go fixed(1,nil)", "go fixed(1,nil);", "", ""},
			{"nil error", "go check(1,nil)", "go check(1,nil);", "", ""},
			{"named slice spread", "a := Args{1,true}; go all(a...)", "const values:interface{}[]=[1,true]; const a=Args(values); go all(a...);", "", ""},
			{"slice as single interface", "go all([]int{1,2})", "go all([1,2]);", "", ""},
			{"inferred first slot", "go typed(pair())", "const t=go typed(pair()); detach t;", "", ""},
			{"explicit first slot", "go typed[bool](reverse())", "const t=go typed<boolean>(reverse()); detach t;", "", ""},
			{"missing error method", "go check(pair()) // want-error", "go check(pair()); // want-error", "does not implement", "as error"},
			{"variadic missing error method", "go errors(7) // want-error", "go errors(7); // want-error", "does not implement", "as error"},
			{"integer prefix", "go rest(reverse()) // want-error", "go rest(reverse()); // want-error", "as int", "as int"},
			{"integer suffix", "go head(pair()) // want-error", "go head(pair()); // want-error", "as int", "as int"},
			{"extra result", "go fixed(triple()) // want-error", "go fixed(triple()); // want-error", "too many arguments", "got 3 values for 2 parameters"},
			{"missing result", "go fixed(1) // want-error", "go fixed(1); // want-error", "not enough arguments", "got 1"},
			{"cannot mix values with result list", "go all(0,pair()) // want-error", "go all(0,pair()); // want-error", "multiple-value", "multiple"},
			{"slice elements are not boxed by spread", "go all([]int{1,2}...) // want-error", "const a=[1,2]; go all(a...); // want-error", "cannot use", "cannot use"},
			{"nonvariadic spread", "go fixed(1,[]any{}...) // want-error", "const a:interface{}[]=[true]; go fixed(1,a...); // want-error", "non-variadic", "variadic"},
			{"explicit type mismatch", "go typed[bool](pair()) // want-error", "const t=go typed<boolean>(pair()); detach t; // want-error", "cannot use", "from result 1"},
		},
	}})
}

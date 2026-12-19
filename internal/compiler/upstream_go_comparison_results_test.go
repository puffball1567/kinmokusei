package compiler

import "testing"

func TestUpstreamGo123ComparisonResultTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "spec/comparisons.go",
		topic:    "untyped results in boolean destinations",
		goSetup: `
import "slices"
type Flag bool
type Other bool
type Record struct { Flag Flag; Value int }
var a,b int
var f,g float64
var text string
var p *int
var boxed any
var flag Flag
var other Other
func next() int{return 7}
func typed() Flag{return flag}
func accept(mark Flag, value int) Flag {return mark}
func same[T ~bool](left,right T) T {return left}
func single[T ~bool](x T) T {return x}
func pair()(Flag,int){return a<b,next()}
func imported() bool{return slices.Contains([]Flag{true},a<b)}
`,
		kmSetup: `
import go slices from "slices";
type Flag=distinct boolean;
type Other=distinct boolean;
struct Record { public Flag:Flag; public Value:int; }
let a=0;
let b=1;
let f:float64=0;
let g:float64=1;
let text="a";
let p:*int=nil;
let boxed:interface{}=nil;
let flag:Flag=false;
let other:Other=false;
function next():int{return 7;}
function typed():Flag{return flag;}
function accept(mark:Flag,value:int):Flag{return mark;}
constraint Flags=~boolean;
function same<T extends Flags>(left:T,right:T):T{return left;}
function single<T extends Flags>(x:T):T{return x;}
function pair():(Flag,int){return a<b,next();}
function imported():boolean{const values:Flag[]=[true];return slices.Contains(values,a<b);}
`,
		cases: []upstreamGoTypeCase{
			{"integer ordering", `var _ Flag=a<b`, `const out:Flag=a<b;`, "", ""},
			{"integer equality", `var _ Flag=a==b`, `const out:Flag=a===b;`, "", ""},
			{"floating-point ordering", `var _ Flag=f>=g`, `const out:Flag=f>=g;`, "", ""},
			{"text ordering", `var _ Flag=text<"b"`, `const out:Flag=text<"b";`, "", ""},
			{"pointer comparison", `var _ Flag=p!=nil`, `const out:Flag=p!==nil;`, "", ""},
			{"interface comparison", `var _ Flag=boxed==nil`, `const out:Flag=boxed===nil;`, "", ""},
			{"defined booleans compared", `var _ Other=flag==Flag(true)`, `const out:Other=flag===Flag(true);`, "", ""},
			{"negated runtime comparison", `var _ Flag=!(a<b)`, `const out:Flag=!(a<b);`, "", ""},
			{"logical result with untyped operands", `var _ Flag=(a<b)&&(f!=g)`, `const out:Flag=(a<b)&&(f!==g);`, "", ""},
			{"typed operand supplies logical result type", `var _ Flag=(a<b)||typed()`, `const out:Flag=(a<b)||typed();`, "", ""},
			{"comparison captured before next argument", `_=accept(a<b,next())`, `_=accept(a<b,next());`, "", ""},
			{"comparison as a peer operand", `var _ Other=(a<b)==typed()`, `const out:Other=(a<b)===typed();`, "", ""},
			{"record field with later call", `_=Record{Flag:a<b,Value:next()}`, `_=Record{Flag:a<b,Value:next()};`, "", ""},
			{"slice element with later call", `_=[]Flag{!(a<b),typed()}`, `const out:Flag[]=[!(a<b),typed()];`, "", ""},
			{"map key before a computed value", `_=map[Flag]int{a<b:next()}`, `const out:Map<Flag,int>={[a<b]:next()};`, "", ""},
			{"inference from typed argument after comparison", `var _ Flag=same(a<b,typed())`, `const out:Flag=same(a<b,typed());`, "", ""},
			{"inference from typed argument before comparison", `var _ Flag=same(typed(),a<b)`, `const out:Flag=same(typed(),a<b);`, "", ""},
			{"standalone generic comparison defaults to bool", `var _ bool=single(a<b)`, `const out:boolean=single(a<b);`, "", ""},
			{"inferred comparison storage defaults to bool", `stored:=a<b;var _ Flag=stored // want-error`, `const stored=a<b;const out:Flag=stored; // want-error`, "cannot use", "cannot use"},
			{"explicit bool conversion keeps its type", `var _ Flag=bool(a<b) // want-error`, `const out:Flag=boolean(a<b); // want-error`, "cannot use", "cannot use"},
			{"typed logical result retains identity", `var _ Other=flag&&(a<b) // want-error`, `const out:Other=flag&&(a<b); // want-error`, "cannot use", "cannot use"},
			{"two different defined boolean operands stay incompatible", `_=flag==other // want-error`, `_=flag===other; // want-error`, "mismatched types", "mismatched types"},
			{"switch defaults runtime comparison to bool", `switch a<b{case flag:} // want-error`, `switch(a<b){case flag{}} // want-error`, "mismatched types", "cannot use"},
			{"comparison is not an integer", `var _ int=a<b // want-error`, `const out:int=a<b; // want-error`, "cannot use", "cannot use"},
		},
	}})
}

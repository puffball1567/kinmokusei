package compiler

import "testing"

func TestUpstreamGo123ContextualCallCaptureTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/stmt0.go",
		topic:    "preserve defined boolean argument context in deferred and concurrent calls",
		goSetup: `
type Flag bool
type Other bool
var a,b int
var flag Flag
var other Other
var shift uint
func use(Flag) int {return 0}
func accept(Flag) {}
func acceptInt(int) {}
func ordinary() bool {return true}
func generic[T ~bool](x,y T) int {return 0}
func varied(...Flag) {}
func boxed(any) {}
`,
		kmSetup: `
type Flag=distinct boolean;
type Other=distinct boolean;
let a=0;
let b=1;
let flag:Flag=false;
let other:Other=false;
let shift:uint=0;
function use(mark:Flag):int{return 0;}
function accept(mark:Flag):void{}
function acceptInt(mark:int):void{}
function ordinary():boolean{return true;}
constraint Flags=~boolean;
function generic<T extends Flags>(x:T,y:T):int{return 0;}
function varied(...marks:Flag[]):void{}
function boxed(value:interface{}):void{}
`,
		cases: []upstreamGoTypeCase{
			{"ordinary defer", `defer use(a<b)`, `defer use(a<b);`, "", ""},
			{"defer crossing an exception frame", `defer use(a<b)`, `try{defer use(a<b);}finally{}`, "", ""},
			{"deferred negation", `defer accept(!(a==b))`, `try{defer accept(!(a===b));}finally{}`, "", ""},
			{"deferred logical expression", `defer accept((a<b)&&(a!=b))`, `try{defer accept((a<b)&&(a!==b));}finally{}`, "", ""},
			{"deferred variadic values", `defer varied(a<b,!(a<b),a==b)`, `try{defer varied(a<b,!(a<b),a===b);}finally{}`, "", ""},
			{"deferred generic inference", `defer generic(a<b,flag)`, `try{defer generic(a<b,flag);}finally{}`, "", ""},
			{"deferred interface boxing", `defer boxed(a<b)`, `try{defer boxed(a<b);}finally{}`, "", ""},
			{"deferred delete with defined boolean map key", `m:=map[Flag]int{};defer delete(m,a<b)`, `const m:Map<Flag,int>={};try{defer delete(m,a<b);}finally{}`, "", ""},
			{"deferred comparison contains a shift", `defer use(1<<shift==uint64(1))`, `try{defer use((1<<shift)===uint64(1));}finally{}`, "", ""},
			{"go statement", `go accept(a<b)`, `go accept(a<b);`, "", ""},
			{"go statement with generic inference", `go generic(a<b,flag)`, `go generic(a<b,flag);`, "", ""},
			{"structured task", `go use(a<b)`, `const task=go use(a<b);_=await task;`, "", ""},
			{"structured task with generic inference", `go generic(! (a<b),flag)`, `const task=go generic(!(a<b),flag);_=await task;`, "", ""},
			{"void structured task", `go accept(a<b)`, `const task=go accept(a<b);await task;`, "", ""},
			{"stored comparison keeps its default type", `v:=a<b;defer accept(v) // want-error`, `const v=a<b;try{defer accept(v);}finally{} // want-error`, "cannot use", "cannot use"},
			{"typed function result remains bool", `defer accept(ordinary()) // want-error`, `try{defer accept(ordinary());}finally{} // want-error`, "cannot use", "cannot use"},
			{"go call keeps explicit bool conversion", `go accept(bool(a<b)) // want-error`, `go accept(boolean(a<b)); // want-error`, "cannot use", "cannot use"},
			{"logical result keeps named operand type", `defer accept(other||(a<b)) // want-error`, `try{defer accept(other||(a<b));}finally{} // want-error`, "cannot use", "cannot use"},
			{"comparison cannot become an integer argument", `go acceptInt(a<b) // want-error`, `go acceptInt(a<b); // want-error`, "cannot use", "cannot use"},
		},
	}})
}

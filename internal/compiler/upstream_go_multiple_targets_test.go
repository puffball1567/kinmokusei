package compiler

import "testing"

func TestUpstreamGo123MultipleTargetTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/stmt0.go",
		topic:    "multiple assignment to writable expressions",
		goSetup: `
import "image"
type Code byte
type Cell struct { Value int }
type Box struct { *Cell }
func pair() (int,int) { return 7,9 }
func typed() (Code,int) { return 7,9 }
func cell() Cell { return Cell{} }
func ptr() *Cell { return nil }
func boxed() Box { return Box{} }
func point() image.Point { return image.Point{} }
func callback() func()(int,int) { return pair }
`,
		kmSetup: `
import go image from "image";
type Code = distinct byte;
struct Cell { public Value:int; }
struct Box { *Cell; }
function pair():(int,int) { return 7,9; }
function typed():(Code,int) { return 7,9; }
function cell():Cell { return Cell{Value:0}; }
function ptr():*Cell { return nil; }
function boxed():Box { return Box{Cell:nil}; }
function point():image.Point { return image.Point{X:0,Y:0}; }
function callback():()=>(int,int) { return pair; }
`,
		cases: []upstreamGoTypeCase{
			{"variable and slice element", `i:=0;v:=[]int{1};i,v[i]=pair();_=i`, `let i=0;const v=[1];[i,v[i]]=pair();`, "", ""},
			{"two writes to one destination", `v:=[]int{1};v[0],v[0]=pair()`, `const v=[1];[v[0],v[0]]=pair();`, "", ""},
			{"addressable struct", `v:=cell();v.Value,_=pair()`, `let v=cell();[v.Value,_]=pair();`, "", ""},
			{"pointer field", `ptr().Value,_=pair()`, `[ptr().Value,_]=pair();`, "", ""},
			{"promoted pointer field", `boxed().Value,_=pair()`, `[boxed().Value,_]=pair();`, "", ""},
			{"imported struct selector", `p:=point();p.X,p.Y=pair()`, `let p=point();[p.X,p.Y]=pair();`, "", ""},
			{"pointer dereference", `i:=0;*(&i),_=pair()`, `let i=0;[*(&i),_]=pair();`, "", ""},
			{"array pointer indices", `a:=[2]int{};p:=&a;p[1],p[0]=pair()`, `let a:[2]int=[0,0];const p=&a;[p[1],p[0]]=pair();`, "", ""},
			{"typed map key", `v:=map[Code]int{};v[1],v[2]=pair()`, `const v:Map<Code,int>={};[v[1],v[2]]=pair();`, "", ""},
			{"map lookup", `m:=map[int]int{};a:=[1]int{};var present bool;a[0],present=m[0];_=present`, `const m:Map<int,int>={};let a:[1]int=[0];let present=false;[a[0],present]=m[0];`, "", ""},
			{"channel receive", `ch:=make(chan int);v:=cell();var open bool;v.Value,open=<-ch;_=open`, `const ch=goChannel<int>(0);let v=cell();let open=false;[v.Value,open]=<-ch;`, "", ""},
			{"call through a function", `v:=cell();v.Value,_=callback()()`, `let v=cell();[v.Value,_]=callback()();`, "", ""},
			{"for post", `v:=cell();for i:=0;i<1;v.Value,i=pair(){}`, `let v=cell();for(let i=0;i<1;[v.Value,i]=pair()){}`, "", ""},
			{"two discards", `_,_=pair()`, `[_,_]=pair();`, "", ""},
			{"temporary value field", `cell().Value,_=pair() // want-error`, `[cell().Value,_]=pair(); // want-error`, "cannot assign", "not assignable"},
			{"map value field", `m:=map[int]Cell{};m[0].Value,_=pair() // want-error`, `const m:Map<int,Cell>={};[m[0].Value,_]=pair(); // want-error`, "cannot assign", "not assignable"},
			{"constant destination", `const fixed=0;fixed,_=pair() // want-error`, `const fixed=0;[fixed,_]=pair(); // want-error`, "cannot assign", "cannot assign to const"},
			{"string index", `s:="x";s[0],_=typed() // want-error`, `const s="x";[s[0],_]=typed(); // want-error`, "cannot assign", "not assignable"},
			{"fixed array bounds", `v:=[1]int{};v[1],_=pair() // want-error`, `let v:[1]int=[0];[v[1],_]=pair(); // want-error`, "out of bounds", "out of bounds"},
			{"unassignable defined type", `v:=cell();v.Value,_=typed() // want-error`, `let v=cell();[v.Value,_]=typed(); // want-error`, "cannot use", "cannot use"},
			{"incompatible map key", `v:=map[Code]int{};k:=1;v[k],_=pair() // want-error`, `const v:Map<Code,int>={};let k=1;[v[k],_]=pair(); // want-error`, "cannot use", "cannot use"},
			{"too few destinations", `v:=cell();v.Value=pair() // want-error`, `let v=cell();[v.Value]=pair(); // want-error`, "assignment mismatch", "binding count mismatch"},
			{"too many destinations", `v:=cell();v.Value,_,_=pair() // want-error`, `let v=cell();[v.Value,_,_]=pair(); // want-error`, "assignment mismatch", "binding count mismatch"},
			{"invalid indirect destination", `x:=0;*x,_=pair() // want-error`, `let x=0;[*x,_]=pair(); // want-error`, "cannot indirect", "requires a pointer operand"},
		},
	}})
}

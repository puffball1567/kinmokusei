package compiler

import "testing"

func TestUpstreamGo123PointerIndirection(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/issues1.go",
		topic:    "constrained pointer reads writes and aliases",
		goSetup: `
type Count int
type Cell struct { Value Count }
type CellPtr *Cell
type IntPtr *int
type OtherPtr *int
type IntAlias = IntPtr
type IntPointer interface { ~*int }
type Exact interface { IntPtr | OtherPtr }
type Pointer[E any] interface { ~*E }
type PointerToPointer[E any] interface { ~**E }
func load[P IntPointer](p P) int { return *p }
func replace[P Exact](p P,v int) int { old:=*p; *p=v; return old }
func address[E any,P Pointer[E]](p P) *E { return &*p }
func loadField[P Pointer[Cell]](p P) Count { return (*p).Value }
func storeField[P Pointer[Cell]](p P,v Count) { (*p).Value=v }
func array[P Pointer[[2]int]](p P) int { return (*p)[1] }
func nested[E any,P PointerToPointer[E]](p P) E { return **p }
func withCall[P IntPointer](get func()P) int { *get()+=2; return *get() }
func setThroughResult[E any,P Pointer[E]](get func()P, v E) { *get()=v }
`,
		kmSetup: `
type Count = distinct int;
struct Cell { public Value:Count; }
type CellPtr = distinct *Cell;
type IntPtr = distinct *int;
type OtherPtr = distinct *int;
alias IntAlias = IntPtr;
constraint IntPointer = ~*int;
constraint Exact = IntPtr | OtherPtr;
constraint Pointer<E> = ~*E;
constraint PointerToPointer<E> = ~**E;
function load<P extends IntPointer>(p:P):int { return *p; }
function replace<P extends Exact>(p:P,v:int):int { const old=*p; *p=v; return old; }
function address<E,P extends Pointer<E>>(p:P):*E { return &*p; }
function loadField<P extends Pointer<Cell>>(p:P):Count { return (*p).Value; }
function storeField<P extends Pointer<Cell>>(p:P,v:Count):void { (*p).Value=v; }
function array<P extends Pointer<[2]int>>(p:P):int { return (*p)[1]; }
function nested<E,P extends PointerToPointer<E>>(p:P):E { return **p; }
function withCall<P extends IntPointer>(get:()=>P):int { *get()+=2; return *get(); }
function setThroughResult<E,P extends Pointer<E>>(get:()=>P,v:E):void { *get()=v; }
`,
		cases: []upstreamGoTypeCase{
			{"unnamed pointer", `v:=3; var _ int=load(&v)`, `let v=3; const n:int=load(&v);`, "", ""},
			{"named pointer", `v:=3; p:=IntPtr(&v); var _ int=load(p)`, `let v=3; const p=IntPtr(&v); const n:int=load(p);`, "", ""},
			{"exact union update", `v:=3; a:=IntPtr(&v); b:=OtherPtr(&v); _=replace(a,4); _=replace(b,5)`, `let v=3; const a=IntPtr(&v); const b=OtherPtr(&v); _=replace(a,4); _=replace(b,5);`, "", ""},
			{"ordinary alias of a defined pointer", `v:=3; a:=IntAlias(&v); _=replace(a,4)`, `let v=3; const a=IntAlias(&v); _=replace(a,4);`, "", ""},
			{"address of dereference", `var v Count=3; var _ *Count=address[Count](&v)`, `let v:Count=3; const p:*Count=address<Count>(&v);`, "", ""},
			{"dependent pointee inference", `var v Count=3; var _ *Count=address(&v)`, `let v:Count=3; const p:*Count=address(&v);`, "", ""},
			{"source struct fields and defined pointer", `var v Cell; p:=CellPtr(&v); storeField(p,6); var _ Count=loadField(p)`, `let v=Cell{Value:0}; const p=CellPtr(&v); storeField(p,6); const n:Count=loadField(p);`, "", ""},
			{"defined pointer read without generic bound", `var v Cell; p:=CellPtr(&v); var n Count=(*p).Value; _=n`, `let v=Cell{Value:0}; const p=CellPtr(&v); const n:Count=(*p).Value;`, "", ""},
			{"pointer to fixed array", `v:=[2]int{1,2}; var _ int=array(&v)`, `let v:[2]int=[1,2]; const n:int=array(&v);`, "", ""},
			{"two levels of indirection", `v:=3; p:=&v; var _ int=nested[int](&p)`, `let v=3; let p=&v; const n:int=nested<int>(&p);`, "", ""},
			{"through call result", `v:=3; var _ int=withCall(func()*int{return &v})`, `let v=3; const n:int=withCall(():*int=>&v);`, "", ""},
			{"assignment through call result", `v:=3; setThroughResult(func()*int{return &v},5)`, `let v=3; setThroughResult(():*int=>&v,5);`, "", ""},
			{"nil pointer is valid input", `var p IntPtr; _=load(p)`, `const p:IntPtr=nil; _=load(p);`, "", ""},
		},
	}, {
		upstream: "check/issues1.go",
		topic:    "different pointee types",
		goSetup: `type Other int
func invalid[P interface{ ~*int | ~*Other }](p P) { _ = *p } // want-error`,
		kmSetup: `type Other = distinct int;
constraint Pointers = ~*int | ~*Other;
function invalid<P extends Pointers>(p:P):void { _=*p; } // want-error`,
		cases: []upstreamGoTypeCase{{name: "pointee nominal identity matters", goError: "identical base types", kmError: "same pointee type"}},
	}, {
		upstream: "check/issues1.go",
		topic:    "arrays of differing lengths",
		goSetup:  `func invalid[P interface{ ~*[2]int | ~*[3]int }](p P) { _ = *p } // want-error`,
		kmSetup: `constraint Pointers = ~*[2]int | ~*[3]int;
function invalid<P extends Pointers>(p:P):void { _=*p; } // want-error`,
		cases: []upstreamGoTypeCase{{name: "array length participates in pointee identity", goError: "identical base types", kmError: "same pointee type"}},
	}, {
		upstream: "check/issues1.go",
		topic:    "pointer and nonpointer alternatives",
		goSetup:  `func invalid[P interface{ ~*int | ~int }](p P) { _ = *p } // want-error`,
		kmSetup: `constraint Mixed = ~*int | ~int;
function invalid<P extends Mixed>(p:P):void { _=*p; } // want-error`,
		cases: []upstreamGoTypeCase{{name: "one pointer alternative is insufficient", goError: "cannot indirect", kmError: "requires a pointer"}},
	}, {
		upstream: "check/issues1.go",
		topic:    "open type parameter",
		goSetup:  `func invalid[P any](p P) { _ = *p } // want-error`,
		kmSetup:  `function invalid<P>(p:P):void { _=*p; } // want-error`,
		cases:    []upstreamGoTypeCase{{name: "unconstrained type parameter cannot be dereferenced", goError: "cannot indirect", kmError: "requires a pointer"}},
	}, {
		upstream: "check/expr0.go",
		topic:    "invalid concrete dereferences",
		goSetup:  `func read() int { return 0 }; func pair() (*int,*int) { return nil,nil }`,
		kmSetup:  `function read():int { return 0; } function pair():(*int,*int) { return nil,nil; }`,
		cases: []upstreamGoTypeCase{
			{"scalar", `_=*read() // want-error`, `_=*read(); // want-error`, "cannot indirect", "requires a pointer operand"},
			{"map", `var v map[int]int; _=*v // want-error`, `const v:Map<int,int>=nil; _=*v; // want-error`, "cannot indirect", "requires a pointer operand"},
			{"multi-value", `_=*pair() // want-error`, `_=*pair(); // want-error`, "multiple-value", "multiple"},
			{"address of value from function call", `_=&read() // want-error`, `_=&read(); // want-error`, "cannot take address", "addressable operand"},
			{"incompatible write", `var v int; p:=&v; *p=true // want-error`, `let v=0; const p=&v; *p=true; // want-error`, "cannot use", "cannot use"},
		},
	}})
}

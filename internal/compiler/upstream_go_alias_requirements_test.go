package compiler

import (
	"go/version"
	"runtime"
	"testing"
)

func TestUpstreamGo123AliasRequirements(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "spec/typeAliases1.8.go",
		topic:    "ordinary aliases",
		goSetup: `
type Count int
type Same = Count
type Chained = Same
type Wrapped Count
type Lookup = map[Same]int
type Pair = [2]Same
type Pointer = *Same
type Queue = chan Same
type Producer = func() Same
type Header struct{ Count Same }
type HeaderAlias = Header
type NodeAlias = Node
type Node struct{ Next *NodeAlias }
type Cell[T any] struct{ Item T }
type Fixed = Cell[int]
`,
		kmSetup: `
type Count = distinct int;
alias Same = Count;
alias Chained = Same;
type Wrapped = distinct Count;
alias Lookup = Map<Same,int>;
alias Pair = [2]Same;
alias Pointer = *Same;
alias Queue = GoChannel<Same>;
alias Producer = ()=>Same;
struct Header { public Count:Same; }
alias HeaderAlias = Header;
alias NodeAlias = Node;
struct Node { public Next:*NodeAlias; }
struct Cell<T> { public Item:T; }
alias Fixed = Cell<int>;
`,
		cases: []upstreamGoTypeCase{
			{"named type identity", `var c Count=2; var s Same=c; var _ Chained=s`, `let c:Count=2; const s:Same=c; const x:Chained=s;`, "", ""},
			{"explicit new type remains distinct", `var s Same; var _ Wrapped=s // want-error`, `let s:Same=0; const w:Wrapped=s; // want-error`, "cannot use", "cannot use"},
			{"map key identity", `m:=Lookup{1:2}; var key Count=1; _=m[key]`, `const m:Lookup={1:2}; let key:Count=1; _=m[key];`, "", ""},
			{"map rejects differing named key", `var m Lookup; var key Wrapped; _=m[key] // want-error`, `const m:Lookup={}; let key:Wrapped=1; _=m[key]; // want-error`, "cannot use", "cannot use"},
			{"array identity", `var a Pair; var _ [2]Count=a`, `const a:Pair=[1,2]; const b:[2]Count=a;`, "", ""},
			{"pointer identity", `var x Count; var p Pointer=&x; var _ *Count=p`, `let x:Count=1; const p:Pointer=&x; const q:*Count=p;`, "", ""},
			{"directional channel assignment", `var x Queue; var _ <-chan Count=x`, `const x:Queue=nil; const y:GoReceiveChannel<Count>=x;`, "", ""},
			{"function argument identity", `var p Producer=func() Count{return 3}; var _ Same=p()`, `const p:Producer=():Count=>3; const n:Same=p();`, "", ""},
			{"composite literal alias", `var h Header=HeaderAlias{Count:3}; _=h.Count`, `const h:Header=HeaderAlias{Count:3}; _=h.Count;`, "", ""},
			{"recursive record uses alias of declared type", `var n Node; n.Next=&n; var _ *NodeAlias=n.Next`, `let n:Node=Node{Next:nil}; n.Next=&n; const p:*NodeAlias=n.Next;`, "", ""},
			{"ordinary alias fixes generic type argument", `var v Fixed=Cell[int]{Item:1}; var _ int=v.Item`, `const v:Fixed=Fixed{Item:1}; const n:int=v.Item;`, "", ""},
			{"ordinary alias rejects further type arguments", `var _ Fixed[byte] // want-error`, `const v:Fixed<byte>=Fixed{Item:1}; // want-error`, "not a generic type", "not generic"},
		},
	}})
}

func TestUpstreamGo123IndirectAliasRequirements(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/cycles5a.go",
		topic:    "pointer alias with named array",
		goSetup: `type Link = *Node
type Node [1]Link`,
		kmSetup: `alias Link = *Node;
type Node = distinct [1]Link;`,
		cases: []upstreamGoTypeCase{{"indirect storage", `var n Node; n[0]=&n; _=n[0]==&n`, `let n:Node=[nil]; n[0]=&n; _=n[0]===&n;`, "", ""}},
	}, {
		upstream: "check/cycles5a.go",
		topic:    "pointer alias with named array in reverse order",
		goSetup: `type Node [1]Link
type Link = *Node`,
		kmSetup: `type Node = distinct [1]Link;
alias Link = *Node;`,
		cases: []upstreamGoTypeCase{{"indirect storage", `var n Node; n[0]=&n; _=n[0]==&n`, `let n:Node=[nil]; n[0]=&n; _=n[0]===&n;`, "", ""}},
	}, {
		upstream: "check/cycles5a.go",
		topic:    "slice alias with named array",
		goSetup: `type Children = []Node
type Node [1]Children`,
		kmSetup: `alias Children = Node[];
type Node = distinct [1]Children;`,
		cases: []upstreamGoTypeCase{{"indirect storage", `var n Node; n[0]=append(n[0],n); _=len(n[0])`, `let n:Node=[[]]; n[0]=append(n[0],n); _=len(n[0]);`, "", ""}},
	}, {
		upstream: "check/cycles5a.go",
		topic:    "pointer alias with native record",
		goSetup: `type Link = *Node
type Node struct{ Next Link }`,
		kmSetup: `alias Link = *Node;
struct Node{public Next:Link;}`,
		cases: []upstreamGoTypeCase{{"indirect field", `var n Node; n.Next=&n; _=n.Next==&n`, `let n=Node{Next:nil}; n.Next=&n; _=n.Next===&n;`, "", ""}},
	}, {
		upstream: "check/cycles5a.go",
		topic:    "multiple alias declarations before the distinct type",
		goSetup: `type Link = *Target
type Target = Node
type Node [1]Link`,
		kmSetup: `alias Link = *Target;
alias Target = Node;
type Node = distinct [1]Link;`,
		cases: []upstreamGoTypeCase{{"alias chain", `var n Node; n[0]=&n; _=n[0]==&n`, `let n:Node=[nil]; n[0]=&n; _=n[0]===&n;`, "", ""}},
	}, {
		upstream: "check/cycles5a.go",
		topic:    "pointer alias to a fixed array with named elements",
		goSetup: `type Link = *[1]Node
type Node [1]Link`,
		kmSetup: `alias Link = *[1]Node;
type Node = distinct [1]Link;`,
		cases: []upstreamGoTypeCase{{"array nested under pointer", `var n Node; var a [1]Node; n[0]=&a; _=n[0]==&a`, `let n:Node=[nil]; let a:[1]Node=[n]; n[0]=&a; _=n[0]===&a;`, "", ""}},
	}, {
		upstream: "check/cycles5a.go",
		topic:    "map alias with named array",
		goSetup: `type Index = map[int]Node
type Node [1]Index`,
		kmSetup: `alias Index = Map<int,Node>;
type Node = distinct [1]Index;`,
		cases: []upstreamGoTypeCase{{"indirect map element", `var n Node; var m Index=make(map[int]Node); n[0]=m; m[1]=n`, `let n:Node=[{}]; let m:Index={}; n[0]=m; m[1]=n;`, "", ""}},
	}, {
		upstream: "check/cycles5a.go",
		topic:    "map key with indirect noncomparable storage",
		goSetup: `type Index = map[Node]int // want-error
type Node [1]Index`,
		kmSetup: `alias Index = Map<Node,int>; // want-error
type Node = distinct [1]Index;`,
		cases: []upstreamGoTypeCase{{name: "map key checked after recursive storage is resolved", goError: "invalid map key type", kmError: "cannot be used as a Map key"}},
	}, {
		upstream: "check/cycles5a.go",
		topic:    "channel alias with named array",
		goSetup: `type Stream = chan Node
type Node [1]Stream`,
		kmSetup: `alias Stream = GoChannel<Node>;
type Node = distinct [1]Stream;`,
		cases: []upstreamGoTypeCase{{"indirect channel element", `var n Node; var ch Stream=n[0]; ch <- n`, `let n:Node=[nil]; let ch:Stream=n[0]; ch <- n;`, "", ""}},
	}, {
		upstream: "check/cycles5a.go",
		topic:    "function alias with named array",
		goSetup: `type Factory = func() Node
type Node [1]Factory
func build() Node { return Node{build} }`,
		kmSetup: `alias Factory = ()=>Node;
type Node = distinct [1]Factory;
function build():Node { return [build]; }`,
		cases: []upstreamGoTypeCase{{"indirect result", `var fn Factory=build; _=fn()`, `const fn:Factory=build; _=fn();`, "", ""}},
	}, {
		upstream: "check/cycles5a.go",
		topic:    "self reference through an alias only",
		goSetup:  `type Link = *Link // want-error`,
		kmSetup:  `alias Link = *Link; // want-error`,
		cases:    []upstreamGoTypeCase{{name: "pointer does not terminate expansion", goError: "invalid recursive type", kmError: "type declaration cycle"}},
	}, {
		upstream: "check/cycles5a.go",
		topic:    "recursive by-value array storage",
		goSetup:  `type Node [1]Node // want-error`,
		kmSetup:  `type Node = distinct [1]Node; // want-error`,
		cases:    []upstreamGoTypeCase{{name: "array does not break the value cycle", goError: "invalid recursive type", kmError: "type declaration cycle"}},
	}})
}

func TestUpstreamGo124GenericAliasRequirements(t *testing.T) {
	if version.Compare(runtime.Version(), "go1.24") < 0 {
		t.Skip("Go generic aliases require Go 1.24")
	}
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream:  "spec/typeAliases1.23b.go",
		topic:     "arity, identity and constraints",
		goVersion: "go1.24",
		goSetup: `
type Integer interface{ ~int }
type Small interface{ ~int8 }
type Digits int
type Item[V any,N Integer] struct { Value V; Count N }
type Fixed[V any] = Item[V,int]
type Via[V any] = Fixed[V]
type Extra[V any,N Integer, K comparable] = Item[V,N]
type Narrow[V any,N int] = Item[V,N]
type Flip[N Integer,V any] = Item[V,N]
type List[V any] = []V
type Table[K comparable,V any] = map[K]V
type ViaTable[K comparable,V any] = Table[K,V]
type Static[T comparable] = int
type Nominal[V any] []V
type SameNominal[V any] = Nominal[V]
type Distinct[V any] []V
type Extract[V any] = func() V
func infer[V any](v Via[V]) V { return v.Value }
func ignore[K comparable](v Static[K]) K { var k K; return k }
`,
		kmSetup: `
constraint Integer = ~int;
constraint Small = ~int8;
type Digits = distinct int;
struct Item<V,N extends Integer> { public Value:V; public Count:N; }
alias Fixed<V> = Item<V,int>;
alias Via<V> = Fixed<V>;
alias Extra<V,N extends Integer,K extends comparable> = Item<V,N>;
constraint Int = int;
alias Narrow<V,N extends Int> = Item<V,N>;
alias Flip<N extends Integer,V> = Item<V,N>;
alias List<V> = V[];
alias Table<K extends comparable,V> = Map<K,V>;
alias ViaTable<K extends comparable,V> = Table<K,V>;
alias Static<T extends comparable> = int;
type Nominal<V> = distinct V[];
alias SameNominal<V> = Nominal<V>;
type Distinct<V> = distinct V[];
alias Extract<V> = ()=>V;
function infer<V>(v:Via<V>):V { return v.Value; }
function ignore<K extends comparable>(v:Static<K>):void {}
`,
		cases: []upstreamGoTypeCase{
			{"reduced arity", `var a Fixed[string]=Fixed[string]{Value:"x",Count:42}; var _ int=a.Count`, `const a:Fixed<string>=Fixed<string>{Value:"x",Count:42}; const n:int=a.Count;`, "", ""},
			{"extra parameter", `var x Extra[string,Digits,bool]=Item[string,Digits]{Value:"x",Count:1}; var _ Digits=x.Count`, `const x:Extra<string,Digits,boolean>=Item<string,Digits>{Value:"x",Count:1}; const n:Digits=x.Count;`, "", ""},
			{"extra parameter bound still checked", `var _ Extra[string,int,[]int] // want-error`, `let x:Extra<string,int,int[]>=Item<string,int>{Value:"x",Count:1}; // want-error`, "does not satisfy comparable", "constraint"},
			{"exact narrower RHS parameter", `var x Narrow[bool,int]=Narrow[bool,int]{Value:true}; _=x.Count`, `const x:Narrow<boolean,int>=Narrow<boolean,int>{Value:true,Count:0}; _=x.Count;`, "", ""},
			{"exact bound rejects named integer", `var _ Narrow[bool,Digits] // want-error`, `const x:Narrow<boolean,Digits>=Item<boolean,Digits>{Value:true,Count:0}; // want-error`, "does not satisfy", "constraint"},
			{"reordered parameters", `var a Flip[Digits,string]=Item[string,Digits]{Value:"x",Count:1}; var _ Digits=a.Count`, `const a:Flip<Digits,string>=Item<string,Digits>{Value:"x",Count:1}; const n:Digits=a.Count;`, "", ""},
			{"alias chain", `var x Via[bool]; var _ Fixed[bool]=x`, `const x:Via<boolean>=Via<boolean>{Value:true,Count:3}; const v:Fixed<boolean>=x;`, "", ""},
			{"inference through alias body", `var _ string=infer(Item[string,int]{Value:"x"})`, `const v:string=infer(Item<string,int>{Value:"x",Count:0});`, "", ""},
			{"unused parameter cannot infer", `_=ignore(4) // want-error`, `ignore(4); // want-error`, "cannot infer", "cannot infer"},
			{"unused parameter with explicit argument", `_=ignore[bool](4)`, `ignore<boolean>(4);`, "", ""},
			{"incompatible expanded instance", `var x Via[bool]; var _ Item[int,int]=x // want-error`, `const x:Via<boolean>=Via<boolean>{Value:true,Count:0}; const y:Item<int,int>=x; // want-error`, "cannot use", "cannot use"},
			{"member lookup", `var a Via[bool]; _=a.Missing // want-error`, `const a=Via<boolean>{Value:true,Count:0}; _=a.Missing; // want-error`, "no field or method", "field"},
			{"missing argument", `var _ Via // want-error`, `const v:Via=Via<boolean>{Value:true,Count:0}; // want-error`, "without instantiation", "expects 1 type arguments"},
			{"too many arguments", `var _ Via[bool,int] // want-error`, `const v:Via<boolean,int>=Via<boolean>{Value:true,Count:0}; // want-error`, "too many type arguments", "expects 1 type arguments"},
			{"map alias comparability", `m:=ViaTable[string,int]{"x":1}; _=m["x"]`, `const m:ViaTable<string,int>={x:1}; _=m["x"];`, "", ""},
			{"map alias rejects noncomparable key", `var _ ViaTable[[]int,int] // want-error`, `const m:ViaTable<int[],int>=nil; // want-error`, "does not satisfy comparable", "constraint"},
			{"named slice identity retained", `var n Nominal[int]; var _ SameNominal[int]=n`, `const n:Nominal<int>=nil; const s:SameNominal<int>=n;`, "", ""},
			{"distinct slice identity retained", `var n Nominal[int]; var _ Distinct[int]=n // want-error`, `const n:SameNominal<int>=nil; const s:Distinct<int>=n; // want-error`, "cannot use", "cannot use"},
			{"function result identity", `var f Extract[int]=func()int{return 7}; var _ int=f()`, `const f:Extract<int>=():int=>7; const v:int=f();`, "", ""},
			{"unnamed instance identity", `var a List[int]; var _ []int=a`, `const a:List<int>=nil; const b:int[]=a;`, "", ""},
		},
	}, {
		upstream:  "spec/typeAliases1.23b.go",
		topic:     "constraint implication at declaration",
		goVersion: "go1.24",
		goSetup: `type Number[N ~int] struct{ Value N }
type Wrong[P any] = Number[P] // want-error`,
		kmSetup: `constraint Integer = ~int;
struct Number<N extends Integer>{ public Value:N; }
alias Wrong<P> = Number<P>; // want-error`,
		cases: []upstreamGoTypeCase{{name: "weaker bound", goError: "does not satisfy", kmError: "constraint"}},
	}})
}

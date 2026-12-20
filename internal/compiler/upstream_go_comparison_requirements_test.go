package compiler

import "testing"

// Reproduce Go's comparison requirements using independent declarations and
// source signatures. Tests include mixed type sets and constant operands
// because same-type comparisons alone cannot establish these rules.
func TestUpstreamGo123ComparisonRequirements(t *testing.T) {
	t.Parallel()
	const goSetup = `
type Flag byte
type SliceRecord struct{ Data []int }
type Integer interface{ ~int8|~int64 }
type Float interface{ ~float32|~float64 }
type Ordered interface{ ~int16|~float64|~string }
type Bool interface{ ~bool }
type Complex interface{ ~complex64|~complex128 }
type Numeric interface{ ~float64|~complex128 }
type Arrays interface{ ~[2]int|~[3]int }
type CallbackArrays interface{ ~[2]func()int }
type SliceRecords interface{ SliceRecord }
type Pointers interface{ ~*SliceRecord }
type Maps interface{ ~map[int]int }
type Slices interface{ ~[]int }
type Nilable interface{ ~[]int|~map[int]int|~*int }
type Mixed interface{ ~[]int|~[2]int }
type Queues interface{ ~chan int|~<-chan int }
`
	const kmSetup = `
type Flag = distinct byte;
struct SliceRecord { public Data:int[]; }
constraint Integer = ~int8 | ~int64;
constraint Float = ~float32 | ~float64;
constraint Ordered = ~int16 | ~float64 | ~string;
constraint Bool = ~boolean;
constraint Complex = ~complex64 | ~complex128;
constraint Numeric = ~float64 | ~complex128;
constraint Arrays = ~[2]int | ~[3]int;
alias Callback = ()=>int;
constraint CallbackArrays = ~[2]Callback;
constraint SliceRecords = SliceRecord;
constraint Pointers = ~*SliceRecord;
constraint Maps = ~Map<int,int>;
constraint Slices = ~int[];
constraint Nilable = ~int[] | ~Map<int,int> | ~*int;
constraint Mixed = ~int[] | ~[2]int;
constraint Queues = ~GoChannel<int> | ~GoReceiveChannel<int>;
`
	tests := []struct {
		name, goSig, kmSig, goExpr, kmExpr, goError, kmError string
	}{
		{"integer equality", "[T Integer](a,b T)", "<T extends Integer>(a:T,b:T)", "a == b", "a === b", "", ""},
		{"integer ordering", "[T Integer](a,b T)", "<T extends Integer>(a:T,b:T)", "a <= b", "a <= b", "", ""},
		{"constant fits before ordering", "[T Integer](a T)", "<T extends Integer>(a:T)", "a > -128", "a > -128", "", ""},
		{"constant fits before equality", "[T Integer](a T)", "<T extends Integer>(a:T)", "127 == a", "127 === a", "", ""},
		{"constant overflows narrow union", "[T Integer](a T)", "<T extends Integer>(a:T)", "a == 128", "a === 128", "cannot convert\nmismatched types\noverflows", "cannot convert"},
		{"constant underflows narrow union", "[T Integer](a T)", "<T extends Integer>(a:T)", "-129 < a", "-129 < a", "cannot convert\nmismatched types\noverflows", "cannot convert"},
		{"byte overflow right", "(a byte)", "(a:byte)", "a < 1 << 8", "a < 1 << 8", "overflows", "overflows"},
		{"byte overflow left", "(a byte)", "(a:byte)", "256 == a", "256 === a", "overflows", "overflows"},
		{"unsigned negative", "(a uint64)", "(a:uint64)", "a != -1", "a !== -1", "overflows", "overflows"},
		{"named integer overflow", "(a Flag)", "(a:Flag)", "a == 256", "a === 256", "overflows", "overflows"},
		{"wide constant above machine int", "(a uint64)", "(a:uint64)", "a >= 1 << 63", "a >= 1 << 63", "", ""},
		{"constant precision on both operands", "()", "()", "1<<100 > 1<<99", "1<<100 > 1<<99", "", ""},
		{"constant default overflows in interface comparison", "(a any)", "(a:interface{})", "a == 1 << 100", "a === 1 << 100", "overflows", "overflows"},
		{"integer constant rounds to float32", "(a float32)", "(a:float32)", "a == (1<<24)+1", "a === (1<<24)+1", "", ""},
		{"integer constant overflows float32", "(a float32)", "(a:float32)", "a < 1 << 128", "a < 1 << 128", "overflows", "overflows"},
		{"float ordering", "[T Float](a,b T)", "<T extends Float>(a:T,b:T)", "a < b", "a < b", "", ""},
		{"float constant coerces", "[T Float](a T)", "<T extends Float>(a:T)", "a >= 1.25", "a >= 1.25", "", ""},
		{"float constant overflows narrow union", "[T Float](a T)", "<T extends Float>(a:T)", "a >= 1e39", "a >= 1e39", "cannot convert\nmismatched types\noverflows", "cannot convert"},
		{"ordered union supports equality", "[T Ordered](a,b T)", "<T extends Ordered>(a:T,b:T)", "a == b", "a === b", "", ""},
		{"ordered heterogeneous union", "[T Ordered](a,b T)", "<T extends Ordered>(a:T,b:T)", "a < b", "a < b", "", ""},
		{"boolean ordering rejected", "[T Bool](a,b T)", "<T extends Bool>(a:T,b:T)", "a < b", "a < b", "not comparable with <\ncannot use operator <", "operator <"},
		{"boolean equality", "[T Bool](a,b T)", "<T extends Bool>(a:T,b:T)", "a == b", "a === b", "", ""},
		{"ordered and complex union cannot order", "[T Numeric](a,b T)", "<T extends Numeric>(a:T,b:T)", "a < b", "a < b", "not comparable with <\ncannot use operator <", "operator <"},
		{"complex equality", "[T Complex](a,b T)", "<T extends Complex>(a:T,b:T)", "a != b", "a !== b", "", ""},
		{"comparable bound equality", "[T comparable](a,b T)", "<T extends comparable>(a:T,b:T)", "a == b", "a === b", "", ""},
		{"comparable bound cannot order", "[T comparable](a,b T)", "<T extends comparable>(a:T,b:T)", "a < b", "a < b", "not comparable with <\ncannot use operator <", "operator <"},
		{"comparable bound cannot compare to nil", "[T comparable](a T)", "<T extends comparable>(a:T)", "a == nil", "a === nil", "mismatched types", "cannot compare"},
		{"independent comparable parameters", "[S,D comparable](a S,b D)", "<S extends comparable,D extends comparable>(a:S,b:D)", "a == b", "a === b", "mismatched types", "cannot compare"},
		{"unconstrained cannot compare", "[T any](a,b T)", "<T>(a:T,b:T)", "a == b", "a === b", "incomparable types", "not comparable"},
		{"generic array equality", "[E comparable](a,b [2]E)", "<E extends comparable>(a:[2]E,b:[2]E)", "a != b", "a !== b", "", ""},
		{"generic array with unconstrained element", "[E any](a,b [0]E)", "<E>(a:[0]E,b:[0]E)", "a == b", "a === b", "cannot be compared", "not comparable"},
		{"array type set with different lengths", "[T Arrays](a,b T)", "<T extends Arrays>(a:T,b:T)", "a == b", "a === b", "", ""},
		{"array of callbacks cannot compare", "[T CallbackArrays](a,b T)", "<T extends CallbackArrays>(a:T,b:T)", "a == b", "a === b", "incomparable types", "not comparable"},
		{"record containing slice cannot compare", "[T SliceRecords](a,b T)", "<T extends SliceRecords>(a:T,b:T)", "a == b", "a === b", "incomparable types", "not comparable"},
		{"pointer to noncomparable referent", "[T Pointers](a,b T)", "<T extends Pointers>(a:T,b:T)", "a == b", "a === b", "", ""},
		{"pointer parameter can compare to nil", "[T Pointers](a T)", "<T extends Pointers>(a:T)", "nil == a", "nil === a", "", ""},
		{"pointer parameter cannot order", "[T Pointers](a,b T)", "<T extends Pointers>(a:T,b:T)", "a > b", "a > b", "not comparable with >\ncannot use operator >", "operator >"},
		{"map parameter can compare to nil", "[T Maps](a T)", "<T extends Maps>(a:T)", "a == nil", "a === nil", "", ""},
		{"maps cannot compare", "[T Maps](a,b T)", "<T extends Maps>(a:T,b:T)", "a == b", "a === b", "incomparable types", "not comparable"},
		{"slice parameter can compare to nil", "[T Slices](a T)", "<T extends Slices>(a:T)", "nil != a", "nil !== a", "", ""},
		{"slices cannot compare", "[T Slices](a,b T)", "<T extends Slices>(a:T,b:T)", "a != b", "a !== b", "incomparable types", "not comparable"},
		{"nil with all-nilable shapes", "[T Nilable](a T)", "<T extends Nilable>(a:T)", "a == nil", "a === nil", "", ""},
		{"nil with value alternative", "[T Mixed](a T)", "<T extends Mixed>(a:T)", "a == nil", "a === nil", "mismatched types", "cannot compare"},
		{"channel parameter equals same type", "[T Queues](a,b T)", "<T extends Queues>(a:T,b:T)", "a == b", "a === b", "", ""},
		{"channel parameter compares to compatible receive", "[T Queues](a T,b <-chan int)", "<T extends Queues>(a:T,b:GoReceiveChannel<int>)", "a == b", "a === b", "", ""},
		{"direction mismatch in type set", "[T Queues](a T,b chan<- int)", "<T extends Queues>(a:T,b:GoSendChannel<int>)", "a == b", "a === b", "mismatched types", "cannot compare"},
		{"channel parameter cannot order", "[T Queues](a,b T)", "<T extends Queues>(a:T,b:T)", "a < b", "a < b", "not comparable with <\ncannot use operator <", "operator <"},
		{"structural objects equal", "(a,b struct{ Code int; Active bool })", "(a:{code:int,active:boolean},b:{code:int,active:boolean})", "a == b", "a === b", "", ""},
		{"inferred structural objects equal", "()", "()", "struct{Code int}{7} == struct{Code int}{7}", "{code:7} === {code:7}", "", ""},
		{"nested structural objects equal", "(a,b struct{ Data [2]struct{ Id int } })", "(a:{data:[2]{id:int}},b:{data:[2]{id:int}})", "a == b", "a === b", "", ""},
		{"structural object contains slice", "(a,b struct{ Data []int })", "(a:{data:int[]},b:{data:int[]})", "a == b", "a === b", "cannot be compared", "not comparable"},
	}
	groups := make([]upstreamGoTypeGroup, 0, len(tests))
	for _, tc := range tests {
		marker := ""
		if tc.goError != "" {
			marker = " // want-error"
		}
		groups = append(groups, upstreamGoTypeGroup{
			upstream: "spec/comparisons.go",
			topic:    tc.name,
			goSetup:  goSetup + "func compare" + tc.goSig + " bool {\nreturn " + tc.goExpr + marker + "\n}",
			kmSetup:  kmSetup + "function compare" + tc.kmSig + ":boolean {\nreturn " + tc.kmExpr + ";" + marker + "\n}",
			cases:    []upstreamGoTypeCase{{name: "comparison", goError: tc.goError, kmError: tc.kmError}},
		})
	}
	runUpstreamGoTypeChecks(t, groups)
}

func TestUpstreamGo123ComparableRequirements(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "spec/comparable.go",
		topic:    "type arguments",
		goSetup: `
type Strict interface{ comparable }
type Reader interface{ Read() int }
type NamedSlice []int
func equal[T comparable](a,b T) bool { return a == b }
func strict[T Strict](a,b T) bool { return a != b }
func boxed(a,b any) bool { return equal[any](a,b) }
func named(a,b Reader) bool { return strict[Reader](a,b) }
func forward[T comparable](a,b T) bool { return strict[T](a,b) }
func forwardInt[T ~int](a,b T) bool { return equal[T](a,b) }
`,
		kmSetup: `
constraint Strict = comparable;
interface Reader { function Read():int; }
type NamedSlice = distinct int[];
function equal<T extends comparable>(a:T,b:T):boolean { return a === b; }
function strict<T extends Strict>(a:T,b:T):boolean { return a !== b; }
function boxed(a:interface{},b:interface{}):boolean { return equal<interface{}>(a,b); }
class Counter implements Reader { public function Read():int{return 1;} }
function named(a:Reader,b:Reader):boolean { return strict<Reader>(a,b); }
function forward<T extends comparable>(a:T,b:T):boolean { return strict<T>(a,b); }
constraint Integer = ~int;
function forwardInt<T extends Integer>(a:T,b:T):boolean { return equal<T>(a,b); }
`,
		cases: []upstreamGoTypeCase{
			{"scalar", `_ = equal[int](1,2)`, `_ = equal<int>(1,2);`, "", ""},
			{"ordinary interface type argument", `_ = boxed(1,2)`, `_ = boxed(1,2);`, "", ""},
			{"named interface argument in composed bound", `var a,b Reader; _ = named(a,b)`, `const v=new Counter(); _=named(v,v);`, "", ""},
			{"forward comparable", `_ = forward(2,3)`, `_ = forward(2,3);`, "", ""},
			{"forward integer bound", `_ = forwardInt(2,3)`, `_ = forwardInt(2,3);`, "", ""},
			{"interface elements in a fixed array", `_ = equal[[2]any]([2]any{1,2},[2]any{2,3})`, `const a:[2]interface{}=[1,2]; const b:[2]interface{}=[2,3]; _=equal(a,b);`, "", ""},
			{"slice inferred", `_ = equal([]int{1}, []int{1}) // want-error`, `let a:int[]=[1]; _=equal(a,a); // want-error`, "does not satisfy", "constraint"},
			{"named slice explicit", `_ = strict[NamedSlice](nil,nil) // want-error`, `const a:NamedSlice=nil; _=strict<NamedSlice>(a,a); // want-error`, "does not satisfy", "constraint"},
			{"map inferred", `var m map[int]int; _=strict(m,m) // want-error`, `const m:Map<int,int>=nil; _=strict(m,m); // want-error`, "does not satisfy", "constraint"},
			{"array of slices", `var a [0][]int; _=equal(a,a) // want-error`, `const a:[0]int[]=[]; _=equal(a,a); // want-error`, "does not satisfy", "constraint"},
		},
	}, {
		upstream: "spec/comparable.go",
		topic:    "unconstrained type parameter",
		goSetup: `func equal[T comparable](a,b T)bool{return a==b}
func f[T any](v T)bool{
return equal[T](v,v) // want-error
}`,
		kmSetup: `function equal<T extends comparable>(a:T,b:T):boolean{return a===b;}
function f<T>(v:T):boolean{
return equal<T>(v,v); // want-error
}`,
		cases: []upstreamGoTypeCase{{name: "bound", goError: "does not satisfy", kmError: "constraint"}},
	}})
}

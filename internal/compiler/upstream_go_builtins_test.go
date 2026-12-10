package compiler

import "testing"

// Upstream builtin regressions isolate shape, contextual typing, and result
// forwarding. The two inputs use equivalent, independently written programs.
func TestUpstreamGo123BuiltinTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{
		{
			upstream: "check/builtins0.go",
			topic:    "append-and-copy",
			goSetup: `
type Buffer []byte
type Raw string
func inputs() ([]int, int, int) { return []int{4}, 5, 6 }
func transfers() ([]int, []int) { return []int{4}, []int{5, 6} }
`,
			kmSetup: `
type Buffer=distinct byte[];
type Raw=distinct bstring;
function inputs():(int[],int,int){return [4],5,6;}
function transfers():(int[],int[]){return [4],[5,6];}
`,
			cases: []upstreamGoTypeCase{
				{"append with zero elements", "var _ Buffer = append(Buffer{18})", "const result:Buffer=append(Buffer([byte(18)]));", "", ""},
				{"append preserves named byte slice", "var _ Buffer = append(Buffer{25}, 7)", "const result:Buffer=append(Buffer([byte(25)]),7);", "", ""},
				{"append accepts named byte slice spread", "var _ Buffer = append(Buffer{25}, Buffer{7, 8}...)", "const result:Buffer=append(Buffer([byte(25)]),Buffer([byte(7),byte(8)])...);", "", ""},
				{"append accepts named Go string spread", "var _ Buffer = append(Buffer{25}, Raw(\"xy\")...)", "const result:Buffer=append(Buffer([byte(25)]),Raw(b\"xy\")...);", "", ""},
				{"append forwards slice and two result values", "var _ []int = append(inputs())", "const result:int[]=append(inputs());", "", ""},
				{"append arity", "_ = append() // want-error", "_=append(); // want-error", "not enough arguments", "expects a destination slice"},
				{"append untyped nil destination", "_ = append(nil, 4) // want-error", "_=append(nil,4); // want-error", "must be a slice", "requires a slice"},
				{"append named byte slice rejects unspread text", "_ = append(Buffer{18}, Raw(\"xy\")) // want-error", "_=append(Buffer([byte(18)]),Raw(b\"xy\")); // want-error", "cannot use", "cannot use"},
				{"append spread rejects different element types", "_ = append([]int{4}, []int64{8}...) // want-error", "_=append([4],[int64(8)]...); // want-error", "cannot use", "does not match destination element"},
				{"append rejects mixed scalars and spread", "_ = append([]int{4}, 2, []int{8}...) // want-error", "_=append([4],2,[8]...); // want-error", "too many arguments", "spread append expects"},
				{"copy accepts named byte slice and named text", "var _ int = copy(Buffer{9, 8}, Raw(\"x\"))", "const count:int=copy(Buffer([byte(9),byte(8)]),Raw(b\"x\"));", "", ""},
				{"copy forwards two result slices", "var _ int = copy(transfers())", "const count:int=copy(transfers());", "", ""},
				{"copy lacks source operand", "_ = copy([]int{4}) // want-error", "_=copy([4]); // want-error", "not enough arguments", "expects 2 arguments"},
				{"copy rejects array destination", "_ = copy([1]int{5}, []int{8}) // want-error", "const a:[1]int=[5];_=copy(a,[8]); // want-error", "slice", "destination must be a slice"},
				{"copy rejects unequal element widths", "_ = copy([]int{5}, []int64{8}) // want-error", "_=copy([5],[int64(8)]); // want-error", "different element types", "does not match destination element"},
				{"copy rejects spread", "_ = copy([]int{4}, []int{8}...) // want-error", "_=copy([4],[8]...); // want-error", "invalid use of ...", "does not accept spread"},
			},
		},
		{
			upstream: "check/builtins0.go",
			topic:    "length-capacity-and-mutation",
			goSetup:  `func key() (map[string]int, string) { return map[string]int{"x": 5}, "x" }`,
			kmSetup:  `function key():(Map<bstring,int>,bstring){const m=make[Map<bstring,int>]();m[b"x"]=5;return m,b"x";}`,
			cases: []upstreamGoTypeCase{
				{"len counts raw text bytes", "const n = len(\"é\"); var _ [n]int", "const n=len(b\"é\");const a:[n]int=[0,0];", "", ""},
				{"len fixed array constant", "var x [2]int; const n = len(x); var _ [n]int", "let x:[2]int=[8,9];const n=len(x);const a:[n]int=[0,0];", "", ""},
				{"cap fixed array pointer constant", "var x *[2]int; const n = cap(x); var _ [n]int", "const x:*[2]int=nil;const n=cap(x);const a:[n]int=[0,0];", "", ""},
				{"cap channel", "var _ int = cap(make(chan byte, 6))", "const n:int=cap(make[GoChannel<byte>](6));", "", ""},
				{"cap nested slice", "var _ int = cap([][]byte{{7}})", "const b:byte[]=[7];const all:byte[][]=[b];const n:int=cap(all);", "", ""},
				{"len lacks operand", "_ = len() // want-error", "_=len(); // want-error", "not enough arguments", "expects 1 arguments"},
				{"len rejects scalar", "_ = len(28) // want-error", "_=len(28); // want-error", "invalid argument", "len requires"},
				{"cap rejects text", "_ = cap(\"raw\") // want-error", "_=cap(b\"raw\"); // want-error", "invalid argument", "cap requires"},
				{"cap rejects map", "_ = cap(make(map[int]int)) // want-error", "_=cap(make[Map<int,int>]()); // want-error", "invalid argument", "cap requires"},
				{"cap result is typed int", "var a [2]int; var _ byte = cap(a) // want-error", "const a:[2]int=[1,2];const n:byte=cap(a); // want-error", "as byte", "of type int"},
				{"clear accepts a map", "clear(make(map[int]int))", "clear(make[Map<int,int>]());", "", ""},
				{"clear accepts a slice", "clear([]int{7, 8})", "clear([7,8]);", "", ""},
				{"clear rejects array pointer", "var a [2]int; clear(&a) // want-error", "let a:[2]int=[7,8];clear(&a); // want-error", "cannot clear", "clear requires a slice or map"},
				{"delete forwards map and key", "delete(key())", "delete(key());", "", ""},
				{"delete rejects key type mismatch", "delete(make(map[string]int), 17) // want-error", "delete(make[Map<bstring,int>](),17); // want-error", "cannot use", "as bstring"},
				{"close accepts send-only", "var out chan<- int; close(out)", "const out:GoSendChannel<int>=nil;closeGoChannel(out);", "", ""},
				{"close rejects receive-only", "var in <-chan int; close(in) // want-error", "const in:GoReceiveChannel<int>=nil;closeGoChannel(in); // want-error", "receive-only channel", "receive-only"},
			},
		},
		{
			upstream: "check/builtins0.go",
			topic:    "allocation-and-ordered-values",
			goSetup:  `type Samples []int; type Rank int; type Label string`,
			kmSetup:  `type Samples=distinct int[];type Rank=distinct int;type Label=distinct bstring;`,
			cases: []upstreamGoTypeCase{
				{"make preserves a named slice", "var _ Samples = make(Samples, 4, 7)", "const values:Samples=make[Samples](4,7);", "", ""},
				{"make accepts integral untyped float lengths", "var _ []int = make([]int, 2.0, 5.0)", "const values:int[]=make[int[]](2.0,5.0);", "", ""},
				{"make accepts typed integer lengths", "var n uint16 = 4; var _ []int = make([]int, n)", "let n:uint16=4;const values:int[]=make[int[]](n);", "", ""},
				{"make map without hint", "var _ map[int]byte = make(map[int]byte)", "const values:Map<int,byte>=make[Map<int,byte>]();", "", ""},
				{"make direction-qualified channel", "var _ chan<- byte = make(chan<- byte, 3)", "const values:GoSendChannel<byte>=make[GoSendChannel<byte>](3);", "", ""},
				{"make rejects noncollection type", "_ = make(int) // want-error", "_=make[int](); // want-error", "cannot make", "make target must be a slice, map, or channel"},
				{"make rejects missing slice length", "_ = make([]int) // want-error", "_=make[int[]](); // want-error", "expects 2 or 3 arguments", "expects between 1 and 2 size arguments"},
				{"make rejects negative capacity", "_ = make(chan int, -3) // want-error", "_=make[GoChannel<int>](-3); // want-error", "must not be negative", "cannot be negative"},
				{"make rejects capacity below length", "_ = make([]int, 5, 3) // want-error", "_=make[int[]](5,3); // want-error", "length and capacity swapped", "capacity cannot be smaller than length"},
				{"make rejects fractional length", "_ = make([]int, 2.25) // want-error", "_=make[int[]](2.25); // want-error", "truncated to int", "size must be an integer"},
				{"max keeps defined integer type", "var x Rank = 5; var _ Rank = max(x, 7)", "const x:Rank=Rank(5);const r:Rank=max(x,7);", "", ""},
				{"min keeps defined string type", "var x Label = \"xy\"; var _ Label = min(x, \"z\")", "const x:Label=Label(b\"xy\");const r:Label=min(x,b\"z\");", "", ""},
				{"untyped mixed min can fit integer", "var _ int = min(3, 4.25)", "const result:int=min(3,4.25);", "", ""},
				{"max rejects no arguments", "_ = max() // want-error", "_=max(); // want-error", "not enough arguments", "expects at least 1 argument"},
				{"min rejects booleans", "_ = min(false, true) // want-error", "_=min(false,true); // want-error", "cannot be ordered", "requires ordered operands"},
				{"max rejects distinct int mixed with typed int", "var n int = 8; _ = max(n, Rank(7)) // want-error", "let n:int=8;_=max(n,Rank(7)); // want-error", "mismatched types", "mismatched types"},
				{"unselected argument must fit byte", "var b byte = 5; _ = min(b, 256) // want-error", "let b:byte=5;_=min(b,256); // want-error", "overflows byte", "overflows uint8"},
			},
		},
	})
}

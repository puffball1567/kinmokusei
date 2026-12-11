package compiler

import "testing"

func TestUpstreamGo123EqualityTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{
		{
			upstream: "check/expr2.go",
			topic:    "arrays-and-records",
			goSetup: `
type Bits [2]int
type Mask [2]int
type Cell struct { Pair [2]int; Link *int }
type Nested struct { Rows [1]map[int]int }
type Scalar int
`,
			kmSetup: `
type Bits = distinct [2]int
type Mask = distinct [2]int
struct Cell { public Pair: [2]int; public Link: *int; }
struct Nested { public Rows: [1]Map<int, int>; }
type Scalar = distinct int
`,
			cases: []upstreamGoTypeCase{
				{"array equality compares elements", `var _ bool = [2]int{1, 2} == [2]int{2, 1}`, `const x: [2]int = [1, 2]; const y: [2]int = [2, 1]; const equal: boolean = x === y;`, "", ""},
				{"defined array compares with its unnamed underlying type", `var _ bool = Bits{1, 2} == [2]int{1, 2}`, `const x = Bits([1, 2]); const y: [2]int = [1, 2]; const equal: boolean = x === y;`, "", ""},
				{"unequal array lengths cannot compare", `_ = [1]int{} == [2]int{} // want-error`, `const x: [1]int = [0]; const y: [2]int = [0, 0]; _ = x === y; // want-error`, "mismatched types", "cannot compare"},
				{"different named arrays cannot compare", `_ = Bits{} == Mask{} // want-error`, `_ = Bits([0, 0]) === Mask([0, 0]); // want-error`, "mismatched types", "cannot compare"},
				{"array does not support less-than", `_ = Bits{} < Bits{} // want-error`, `_ = Bits([0, 0]) < Bits([0, 0]); // want-error`, "not defined", "operator <"},
				{"zero length does not make slice element comparable", `_ = [0][]int{} == [0][]int{} // want-error`, `const x: [0]int[] = []; _ = x === x; // want-error`, "cannot be compared", "not comparable"},
				{"record containing array and pointer is comparable", `var _ bool = Cell{} != Cell{Pair: [2]int{0, 1}}`, `const equal: boolean = Cell{Pair: [0, 0], Link: nil} !== Cell{Pair: [0, 1], Link: nil};`, "", ""},
				{"record containing array of maps cannot compare", `_ = Nested{} == Nested{} // want-error`, `const x = Nested{Rows: [make[Map<int, int>]() ]}; _ = x === x; // want-error`, "cannot be compared", "not comparable"},
				{"pointer to a noncomparable record compares by identity", `n := Nested{}; var _ bool = &n == &n`, `let n = Nested{Rows: [make[Map<int, int>]() ]}; const equal: boolean = &n === &n;`, "", ""},
				{"record value cannot compare with nil", `_ = Cell{} == nil // want-error`, `_ = Cell{Pair: [0, 0], Link: nil} === nil; // want-error`, "nil", "cannot compare"},
				{"typed pointer can compare with nil on the left", `var p *int; var _ bool = nil == p`, `const p: *int = nil; const equal: boolean = nil === p;`, "", ""},
				{"pointer ordering is rejected", `var p *int; _ = p > p // want-error`, `const p: *int = nil; _ = p > p; // want-error`, "not defined", "operator >"},
				{"different pointer element types do not compare", `var x *int; var y *Scalar; _ = x == y // want-error`, `const x: *int = nil; const y: *Scalar = nil; _ = x === y; // want-error`, "mismatched types", "cannot compare"},
				{"comparison can contextualize constants to named scalar", `var x Scalar; var _ bool = x == 12`, `const x = Scalar(0); const equal: boolean = x === 12;`, "", ""},
				{"named scalar cannot compare with a distinct typed scalar", `var x Scalar; var y int; _ = x == y // want-error`, `const x = Scalar(0); let y: int = 0; _ = x === y; // want-error`, "mismatched types", "cannot compare"},
			},
		},
		{
			upstream: "check/expr2.go",
			topic:    "interfaces-channels-and-nil",
			goSetup: `
type Queue chan int
type ReadQueue <-chan int
type Word func() int
func box(v any) any { return v }
`,
			kmSetup: `
type Queue = distinct GoChannel<int>
type ReadQueue = distinct GoReceiveChannel<int>
type Word = distinct () => int
function box(v: interface{}): interface{} { return v; }
`,
			cases: []upstreamGoTypeCase{
				{"same typed interface may compare", `var _ bool = box(1) == box(2)`, `const equal: boolean = box(1) === box(2);`, "", ""},
				{"interface can compare with concrete integer", `var _ bool = box(1) == int(1)`, `const equal: boolean = box(1) === int(1);`, "", ""},
				{"interface can compare in the opposite order", `var _ bool = int(1) != box(2)`, `const equal: boolean = int(1) !== box(2);`, "", ""},
				{"interface and concrete slice cannot compare", `var s []int; _ = box(1) == s // want-error`, `const s: int[] = nil; _ = box(1) === s; // want-error`, "compared to nil", "compar"},
				{"interface ordering is rejected", `_ = box(1) < box(2) // want-error`, `_ = box(1) < box(2); // want-error`, "not defined", "operator <"},
				{"send channel can compare with bidirectional channel", `c := make(chan int); var w chan<- int = c; var _ bool = w == c`, `const c = goChannel<int>(); const w: GoSendChannel<int> = c; const equal: boolean = w === c;`, "", ""},
				{"receive channel can compare with bidirectional channel", `c := make(chan int); var r <-chan int = c; var _ bool = c == r`, `const c = goChannel<int>(); const r: GoReceiveChannel<int> = c; const equal: boolean = c === r;`, "", ""},
				{"named bidirectional and unnamed receive may compare", `var c Queue; var r <-chan int; var _ bool = c == r`, `const c: Queue = nil; const r: GoReceiveChannel<int> = nil; const equal: boolean = c === r;`, "", ""},
				{"named channels with distinct direction cannot compare", `var c Queue; var r ReadQueue; _ = c == r // want-error`, `const c: Queue = nil; const r: ReadQueue = nil; _ = c === r; // want-error`, "mismatched types", "cannot compare"},
				{"opposite channel directions cannot compare", `var w chan<- int; var r <-chan int; _ = w == r // want-error`, `const w: GoSendChannel<int> = nil; const r: GoReceiveChannel<int> = nil; _ = w === r; // want-error`, "mismatched types", "cannot compare"},
				{"channels with different element types cannot compare", `var x chan int; var y chan bool; _ = x == y // want-error`, `const x: GoChannel<int> = nil; const y: GoChannel<boolean> = nil; _ = x === y; // want-error`, "mismatched types", "cannot compare"},
				{"channel compares with nil", `var c Queue; var _ bool = c != nil`, `const c: Queue = nil; const equal: boolean = c !== nil;`, "", ""},
				{"slice compares with nil", `var v []int; var _ bool = v != nil`, `const v: int[] = nil; const equal: boolean = v !== nil;`, "", ""},
				{"map compares with nil", `var v map[int]int; var _ bool = v == nil`, `const v: Map<int, int> = nil; const equal: boolean = v === nil;`, "", ""},
				{"function compares with nil", `var v Word; var _ bool = v == nil`, `const v: Word | null = null; const equal: boolean = v === null;`, "", ""},
				{"slice values cannot compare", `var x, y []int; _ = x != y // want-error`, `const x: int[] = nil; const y: int[] = nil; _ = x !== y; // want-error`, "compared to nil", "not comparable"},
				{"map values cannot compare", `var x, y map[int]int; _ = x == y // want-error`, `const x: Map<int, int> = nil; const y: Map<int, int> = nil; _ = x === y; // want-error`, "compared to nil", "not comparable"},
				{"function values cannot compare", `var x, y Word; _ = x == y // want-error`, `const x = Word((): int => 1); const y = Word((): int => 2); _ = x === y; // want-error`, "compared to nil", "not comparable"},
				{"untyped nil cannot compare with itself", `_ = nil == nil // want-error`, `_ = nil === nil; // want-error`, "untyped nil", "without a concrete nilable type"},
			},
		},
	})
}

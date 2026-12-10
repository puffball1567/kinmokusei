package compiler

import "testing"

func TestUpstreamGo123CollectionTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{
		{
			upstream: "check/expr3.go",
			topic:    "indexing",
			goSetup: `
type Row [3]int
func row() Row { return Row{1, 4, 9} }
`,
			kmSetup: `
type Row = distinct [3]int
function row(): Row { return Row([1, 4, 9]); }
`,
			cases: []upstreamGoTypeCase{
				{"array result can be read by index", `var _ int = row()[2]`, `const n: int = row()[2];`, "", ""},
				{"pointer to named array can be indexed", `var a Row; p := &a; p[1] = 7`, `let a: Row = row(); const p = &a; p[1] = 7;`, "", ""},
				{"slice index is addressable even on call result", `var _ *int = &make([]int, 2)[1]`, `const p: *int = &make[int[]](2)[1];`, "", ""},
				{"index accepts integral untyped float", `var _ int = row()[2.0]`, `const n: int = row()[2.0];`, "", ""},
				{"index accepts narrow unsigned integer", `var i uint8 = 2; var _ int = row()[i]`, `let i: uint8 = 2; const n: int = row()[i];`, "", ""},
				{"raw string indexing returns a byte", `var _ byte = "朝"[1]`, `const n: byte = b"朝"[1];`, "", ""},
				{"empty raw string cannot be indexed", `_ = ""[0] // want-error`, `_ = b""[0]; // want-error`, "out of bounds", "out of bounds"},
				{"negative index is rejected", `_ = row()[-1] // want-error`, `_ = row()[-1]; // want-error`, "negative", "negative"},
				{"index equal to fixed array length is rejected", `_ = row()[3] // want-error`, `_ = row()[3]; // want-error`, "out of bounds", "out of bounds"},
				{"index equal to pointed array length is rejected", `var a Row; p := &a; _ = p[3] // want-error`, `let a: Row = row(); const p = &a; _ = p[3]; // want-error`, "out of bounds", "out of bounds"},
				{"constant fractional index is rejected", `_ = row()[1.5] // want-error`, `_ = row()[1.5]; // want-error`, "truncated", "index must be an integer"},
				{"typed float index is rejected even when integral", `var i float64 = 1; _ = row()[i] // want-error`, `let i: float64 = 1; _ = row()[i]; // want-error`, "must be integer", "index must be an integer"},
				{"string index cannot be addressed", `_ = &"cat"[0] // want-error`, `_ = &b"cat"[0]; // want-error`, "cannot take address", "addressable operand"},
				{"index uses byte length of constant string expression", `_ = ("é" + "x")[3] // want-error`, `_ = (b"é" + b"x")[3]; // want-error`, "out of bounds", "out of bounds"},
			},
		},
		{
			upstream: "check/expr3.go",
			topic:    "slicing",
			goSetup: `
type Values []int
func row() [3]int { return [3]int{1, 4, 9} }
`,
			kmSetup: `
type Values = distinct int[]
function row(): [3]int { return [1, 4, 9]; }
`,
			cases: []upstreamGoTypeCase{
				{"full slice preserves a named slice type", `var v Values; var _ Values = v[0:0:0]`, `const v: Values = nil; const part: Values = v[0:0:0];`, "", ""},
				{"full slice high and max may exceed current length", `v := make([]int, 1, 4); var _ []int = v[1:3:4]`, `const v = make[int[]](1, 4); const part: int[] = v[1:3:4];`, "", ""},
				{"array slice bounds may all equal the length", `a := row(); var _ []int = a[3:3:3]`, `let a = row(); const part: int[] = a[3:3:3];`, "", ""},
				{"full slice accepts omitted low bound", `a := row(); var _ []int = (&a)[:2:3]`, `let a = row(); const part: int[] = (&a)[:2:3];`, "", ""},
				{"slice bounds accept mixed-width integers", `a := row(); var lo uint8 = 1; var hi int64 = 2; var _ []int = a[lo:hi]`, `let a = row(); let lo: uint8 = 1; let hi: int64 = 2; const part: int[] = a[lo:hi];`, "", ""},
				{"string slice accepts byte offsets", `var _ string = "昼"[1:2]`, `const part: bstring = b"昼"[1:2];`, "", ""},
				{"string rejects three indexes", `_ = "tree"[0:2:3] // want-error`, `_ = b"tree"[0:2:3]; // want-error`, "3-index slice of string", "3-index slice cannot be used with string"},
				{"negative slice low", `var s []int; _ = s[-1:] // want-error`, `const s: int[] = nil; _ = s[-1:]; // want-error`, "negative", "low bound cannot be negative"},
				{"negative slice high", `var s []int; _ = s[:-2] // want-error`, `const s: int[] = nil; _ = s[:-2]; // want-error`, "negative", "high bound cannot be negative"},
				{"negative slice max", `var s []int; _ = s[0:1:-1] // want-error`, `const s: int[] = nil; _ = s[0:1:-1]; // want-error`, "negative", "max bound cannot be negative"},
				{"inverted two-index bounds", `var s []int; _ = s[2:1] // want-error`, `const s: int[] = nil; _ = s[2:1]; // want-error`, "invalid slice indices", "low exceeds high"},
				{"full slice high cannot exceed max", `var s []int; _ = s[1:3:2] // want-error`, `const s: int[] = nil; _ = s[1:3:2]; // want-error`, "invalid slice indices", "high exceeds max"},
				{"array low cannot exceed length", `a := row(); _ = a[4:] // want-error`, `let a = row(); _ = a[4:]; // want-error`, "out of bounds", "low bound 4 exceeds fixed array length 3"},
				{"array high cannot exceed length", `a := row(); _ = a[:4] // want-error`, `let a = row(); _ = a[:4]; // want-error`, "out of bounds", "high bound 4 exceeds fixed array length 3"},
				{"array pointer max cannot exceed length", `a := row(); _ = (&a)[1:2:4] // want-error`, `let a = row(); _ = (&a)[1:2:4]; // want-error`, "out of bounds", "max bound 4 exceeds fixed array length 3"},
				{"array result cannot be sliced", `_ = row()[:] // want-error`, `_ = row()[:]; // want-error`, "addressable", "requires an addressable operand"},
				{"map cannot be sliced", `var m map[int]int; _ = m[1:2] // want-error`, `const m: Map<int, int> = nil; _ = m[1:2]; // want-error`, "cannot slice", "cannot be sliced"},
			},
		},
		{
			upstream: "check/stmt0.go",
			topic:    "map-assignments",
			goSetup: `
type Point struct { X int }
type Key [2]int
type Count int
func consume(int, bool) {}
`,
			kmSetup: `
struct Point { public X: int; }
type Key = distinct [2]int
type Count = distinct int
function consume(value: int, found: boolean): void {}
`,
			cases: []upstreamGoTypeCase{
				{"map slot accepts nil slice", `m := make(map[int][]int); m[6] = nil`, `const m = make[Map<int, int[]>](); m[6] = nil;`, "", ""},
				{"map slot accepts an addressable struct value", `m := make(map[Key]Point); m[Key{3, 6}] = Point{X: 9}`, `const m = make[Map<Key, Point>](); m[Key([3, 6])] = Point{X: 9};`, "", ""},
				{"field of pointed map value can be assigned", `m := make(map[int]*Point); m[2] = &Point{}; m[2].X = 9`, `const m = make[Map<int, *Point>](); m[2] = new[Point](); m[2]!.X = 9;`, "", ""},
				{"slice element reached through map remains assignable", `m := make(map[int][]int); m[3] = []int{0}; m[3][0] = 9`, `const m = make[Map<int, int[]>](); m[3] = [0]; m[3][0] = 9;`, "", ""},
				{"map slot cannot itself be addressed", `var m map[int]int; _ = &m[4] // want-error`, `const m: Map<int, int> = nil; _ = &m[4]; // want-error`, "cannot take address", "addressable operand"},
				{"field of copied map value cannot be assigned", `var m map[int]Point; m[4].X = 3 // want-error`, `const m: Map<int, Point> = nil; m[4].X = 3; // want-error`, "cannot assign to struct field", "assign"},
				{"field of copied map value cannot be addressed", `var m map[int]Point; _ = &m[4].X // want-error`, `const m: Map<int, Point> = nil; _ = &m[4].X; // want-error`, "cannot take address", "addressable operand"},
				{"map lookup is one argument in ordinary call context", `var m map[int]int; consume(m[4]) // want-error`, `const m: Map<int, int> = nil; consume(m[4]); // want-error`, "not enough arguments", "argument"},
				{"map key rejects incompatible width", `var m map[int16]int; var k uint16; _ = m[k] // want-error`, `const m: Map<int16, int> = nil; let k: uint16 = 0; _ = m[k]; // want-error`, "in map index", "int16"},
				{"map value keeps distinct type", `var m map[int]Count; var _ Count = m[4]`, `const m: Map<int, Count> = nil; const n: Count = m[4];`, "", ""},
				{"typed int cannot be assigned to distinct map value", `var m map[int]Count; var v int; m[4] = v // want-error`, `const m: Map<int, Count> = nil; let v: int = 0; m[4] = v; // want-error`, "in assignment", "Count"},
				{"key expression has narrow integer context", `var m map[uint8]int; var _ int = m[255]`, `const m: Map<uint8, int> = nil; const n: int = m[255];`, "", ""},
				{"untyped map key cannot overflow", `var m map[uint8]int; _ = m[256] // want-error`, `const m: Map<uint8, int> = nil; _ = m[256]; // want-error`, "overflows", "overflows"},
			},
		},
	})
}

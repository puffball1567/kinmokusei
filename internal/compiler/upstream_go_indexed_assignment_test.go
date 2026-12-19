package compiler

import "testing"

func TestUpstreamGo123IndexedAssignmentTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/expr3.go",
		topic:    "indexed assignment operands and bounds",
		goSetup: `
type Small byte
type Row [2]Small
type Grid [1]Row
type Rows []Row
func rhs() Small { return 7 }
func number() int { return 1 }
func wide() uint64 { return 1 }
func fraction() float32 { return 1.25 }
func row() Row { return Row{1,2} }
func sequence() []Small { return []Small{1,2} }
func pointer() *Row { value:=row(); return &value }
`,
		kmSetup: `
type Small = distinct byte;
type Row = distinct [2]Small;
type Grid = distinct [1]Row;
type Rows = distinct Row[];
function rhs():Small { return 7; }
function offset():int { return 1; }
function wide():uint64 { return 1; }
function fraction():float32 { return 1.25; }
function row():Row { return [1,2]; }
function sequence():Small[] { return [1,2]; }
function pointer():*Row { let value=row(); return &value; }
`,
		cases: []upstreamGoTypeCase{
			{"slice call result", `sequence()[number()]=rhs()`, `sequence()[offset()]=rhs();`, "", ""},
			{"array pointer call result", `pointer()[number()]=rhs()`, `pointer()[offset()]=rhs();`, "", ""},
			{"explicit array pointer dereference", `(*pointer())[number()]=rhs()`, `(*pointer())[offset()]=rhs();`, "", ""},
			{"addressable nested array", `var a Grid; a[0][number()]=rhs()`, `let a:Grid=[[0,0]]; a[0][offset()]=rhs();`, "", ""},
			{"array row in slice", `a:=Rows{row()}; a[number()-1][number()]=rhs()`, `let a:Rows=[row()]; a[offset()-1][offset()]=rhs();`, "", ""},
			{"runtime wide integer index", `sequence()[wide()]=rhs()`, `sequence()[wide()]=rhs();`, "", ""},
			{"integral untyped floating index", `sequence()[1.0]=rhs()`, `sequence()[1.0]=rhs();`, "", ""},
			{"untyped runtime shift in index", `sequence()[1<<number()]=rhs()`, `sequence()[1<<offset()]=rhs();`, "", ""},
			{"named element gives right side its context", `v:=row(); v[number()]=255`, `let v=row(); v[offset()]=255;`, "", ""},
			{"runtime index can go beyond array length", `v:=row(); v[number()+2]=rhs()`, `let v=row(); v[offset()+2]=rhs();`, "", ""},
			{"for post clause can store", `a:=row(); for n:=0; n<1; a[n]=rhs() { n++ }`, `let a=row(); for(let n=0;n<1;a[n]=rhs()){n++;}`, "", ""},
			{"array constant bounds", `v:=row(); v[2]=rhs() // want-error`, `let v=row(); v[2]=rhs(); // want-error`, "out of bounds", "out of bounds"},
			{"array pointer constant bounds", `pointer()[2]=rhs() // want-error`, `pointer()[2]=rhs(); // want-error`, "out of bounds", "out of bounds"},
			{"nested constant bounds", `a:=Rows{row()}; a[number()-1][2]=rhs() // want-error`, `let a:Rows=[row()]; a[offset()-1][2]=rhs(); // want-error`, "out of bounds", "out of bounds"},
			{"negative constant index", `sequence()[-1]=rhs() // want-error`, `sequence()[-1]=rhs(); // want-error`, "negative", "negative"},
			{"fractional constant index", `sequence()[0.5]=rhs() // want-error`, `sequence()[0.5]=rhs(); // want-error`, "must be integer\ntruncated", "must be an integer"},
			{"typed float cannot supply index", `sequence()[fraction()]=rhs() // want-error`, `sequence()[fraction()]=rhs(); // want-error`, "must be integer", "must be an integer"},
			{"constant overflow in named element", `v:=row(); v[number()]=256 // want-error`, `let v=row(); v[offset()]=256; // want-error`, "overflows", "cannot be represented"},
			{"typed value cannot change element identity", `v:=row(); v[number()]=byte(1) // want-error`, `let v=row(); v[offset()]=byte(1); // want-error`, "cannot use", "cannot use"},
			{"returned array is not writable", `row()[number()]=rhs() // want-error`, `row()[offset()]=rhs(); // want-error`, "cannot assign", "not assignable"},
			{"string index is not writable", `s:="xy"; s[number()]=byte(1) // want-error`, `let s=b"xy"; s[offset()]=byte(1); // want-error`, "cannot assign", "not assignable"},
		},
	}, {
		upstream: "check/stmt0.go",
		topic:    "map and value-storage indexed targets",
		goSetup: `
type Row [2]int
func key() byte { return 0 }
func rhs() int { return 9 }
`,
		kmSetup: `
type Row = distinct [2]int;
function key():byte { return 0; }
function rhs():int { return 9; }
`,
		cases: []upstreamGoTypeCase{
			{"map key taking narrow constant context", `m:=map[byte]int{}; m[255]=rhs()`, `const m:Map<byte,int>={}; m[255]=rhs();`, "", ""},
			{"nil map assignment is type-safe", `var m map[byte]int; m[key()]=rhs()`, `const m:Map<byte,int>=nil; m[key()]=rhs();`, "", ""},
			{"map pointer slot is writable through pointee", `m:=map[byte]*Row{0:new(Row)}; p:=m[key()]; if p!=nil { p[1]=rhs() }`, `const m:Map<byte,*Row>={0:new<Row>()}; const p=m[key()]; if(p!==null){p[1]=rhs();}`, "", ""},
			{"map array value is copied", `var m map[byte]Row; m[key()][0]=rhs() // want-error`, `const m:Map<byte,Row>=nil; m[key()][0]=rhs(); // want-error`, "cannot assign", "not assignable"},
			{"map key width is checked", `var m map[byte]int; m[256]=rhs() // want-error`, `const m:Map<byte,int>=nil; m[256]=rhs(); // want-error`, "overflows", "overflows"},
		},
	}})
}

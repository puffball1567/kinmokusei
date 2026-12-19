package compiler

import "testing"

func TestUpstreamGo123FieldAssignmentTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/stmt0.go",
		topic:    "writable direct and promoted fields",
		goSetup: `
import "image"
type Code byte
type Cell struct { Value Code }
type Copied struct { Cell }
type Link struct { *Cell }
type Layer struct { *Link }
type Foreign struct { *image.Point }
type Box[T any] struct { Value T }
func code() Code { return 7 }
func cell() Cell { return Cell{1} }
func pointer() *Cell { v:=cell(); return &v }
func link() Link { return Link{pointer()} }
func layer() Layer { l:=link(); return Layer{&l} }
func copied() Copied { return Copied{cell()} }
func foreign() Foreign { return Foreign{&image.Point{X:1}} }
func integer() int { return 7 }
func box() *Box[Code] { return &Box[Code]{1} }
`,
		kmSetup: `
import go image from "image";
type Code = distinct byte;
struct Cell { public Value:Code; }
struct Copied { Cell; }
struct Link { *Cell; }
struct Layer { *Link; }
struct Foreign { *image.Point; }
struct Box<T> { public Value:T; }
function code():Code { return 7; }
function cell():Cell { return Cell{Value:1}; }
function pointer():*Cell { let v=cell(); return &v; }
function link():Link { return Link{Cell:pointer()}; }
function layer():Layer { let l=link(); return Layer{Link:&l}; }
function copied():Copied { return Copied{Cell:cell()}; }
function foreign():Foreign { return Foreign{Point:new[image.Point](image.Point{X:1,Y:0})}; }
function integer():int { return 7; }
function box():*Box<Code> { let b=Box<Code>{Value:1}; return &b; }
`,
		cases: []upstreamGoTypeCase{
			{"addressable value", `v:=cell(); v.Value=code()`, `let v=cell(); v.Value=code();`, "", ""},
			{"pointer call result", `pointer().Value=code()`, `pointer().Value=code();`, "", ""},
			{"explicit pointer dereference", `(*pointer()).Value=code()`, `(*pointer()).Value=code();`, "", ""},
			{"promoted pointer through a value result", `link().Value=code()`, `link().Value=code();`, "", ""},
			{"two promoted pointer levels", `layer().Value=code()`, `layer().Value=code();`, "", ""},
			{"explicit path through pointer fields", `layer().Link.Cell.Value=code()`, `layer().Link.Cell.Value=code();`, "", ""},
			{"field of addressable slice element", `v:=[]Cell{cell()};v[0].Value=code()`, `const v=[cell()];v[0].Value=code();`, "", ""},
			{"promoted value field through a pointer", `v:=copied(); (&v).Value=code()`, `let v=copied(); (&v).Value=code();`, "", ""},
			{"imported promoted field", `foreign().X=integer()`, `foreign().X=integer();`, "", ""},
			{"instantiated native struct", `box().Value=code()`, `box().Value=code();`, "", ""},
			{"untyped constant fits named field", `pointer().Value=255`, `pointer().Value=255;`, "", ""},
			{"promoted compound update", `link().Value+=code()`, `link().Value+=code();`, "", ""},
			{"for post field store", `v:=cell(); for i:=0;i<1;v.Value=code(){i++}`, `let v=cell();for(let i=0;i<1;v.Value=code()){i++;}`, "", ""},
			{"defined field type rejects typed byte", `pointer().Value=byte(7) // want-error`, `pointer().Value=byte(7); // want-error`, "cannot use", "cannot use"},
			{"definition preserves field width", `link().Value=256 // want-error`, `link().Value=256; // want-error`, "overflows", "cannot be represented"},
			{"temporary struct field", `cell().Value=code() // want-error`, `cell().Value=code(); // want-error`, "cannot assign", "not assignable"},
			{"temporary promoted value field", `copied().Value=code() // want-error`, `copied().Value=code(); // want-error`, "cannot assign", "not assignable"},
			{"map struct element is a value", `m:=map[int]Cell{};m[0].Value=code() // want-error`, `const m:Map<int,Cell>={};m[0].Value=code(); // want-error`, "cannot assign", "not assignable"},
			{"field of map pointer payload", `m:=map[int]*Cell{0:pointer()};p:=m[0];if p!=nil{p.Value=code()}`, `const m:Map<int,*Cell>={0:pointer()};const p=m[0];if(p!==null){p.Value=code();}`, "", ""},
		},
	}})
}

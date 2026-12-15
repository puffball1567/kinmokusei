package compiler

import "testing"

// Independently exercise the append and copy rules from builtins0.go.
// A fresh Kinmokusei literal has the context of the typed Go source slice.
// A previously bound slice keeps its own type.
func TestUpstreamGo123CollectionInputs(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/builtins0.go",
		topic:    "slice-input-context",
		goSetup: `
type Buffer []byte
type Code int16
func code(x Code) Code { return x }
func id[T any](v T) T { return v }
`,
		kmSetup: `
type Buffer = distinct byte[];
type Code = distinct int16;
function code(x:Code):Code { return x; }
function id<T>(v:T):T { return v; }
alias Fn=(v:Code)=>Code;
alias Row=[2]byte;
`,
		cases: []upstreamGoTypeCase{
			{"nil byte spread", "var dst []byte; _ = append(dst,nil...)", "const dst:byte[]=nil; _=append(dst,nil...);", "", ""},
			{"nil integer spread", "var dst []int; _ = append(dst,nil...)", "const dst:int[]=nil; _=append(dst,nil...);", "", ""},
			{"named nil spread", "var dst Buffer; var _ Buffer = append(dst,nil...)", "const dst:Buffer=nil; const same:Buffer=append(dst,nil...);", "", ""},
			{"nil interface spread", "var dst []any; _ = append(dst,nil...)", "const dst:interface{}[]=nil; _=append(dst,nil...);", "", ""},
			{"nil spread on nested slices", "var dst [][]int; _ = append(dst,nil...)", "const dst:int[][]=nil; _=append(dst,nil...);", "", ""},
			{"empty spread", "var dst Buffer; var _ Buffer = append(dst,[]byte{}...)", "const dst:Buffer=nil; const same:Buffer=append(dst,[]...);", "", ""},
			{"empty copy", "var dst []int; _ = copy(dst,[]int{})", "const dst:int[]=[1]; _=copy(dst,[]);", "", ""},
			{"byte bounds spread", "var dst Buffer; _ = append(dst,[]byte{0,255}...)", "const dst:Buffer=nil; _=append(dst,[0,255]...);", "", ""},
			{"byte bounds copy", "var dst Buffer; _ = copy(dst,[]byte{0,255})", "const dst:Buffer=nil; _=copy(dst,[0,255]);", "", ""},
			{"nested literals", "var dst [][]byte; _ = append(dst,[][]byte{{1,2},{},nil}...)", "const dst:byte[][]=nil; _=append(dst,[[1,2],[],nil]...);", "", ""},
			{"fixed array elements", "var dst [][2]byte; _ = copy(dst,[][2]byte{{4,5}})", "const dst:Row[]=nil; _=copy(dst,[[4,5]]);", "", ""},
			{"mixed interface spread", "var dst []any; _ = append(dst,[]any{nil,2,true}...)", "const dst:interface{}[]=nil; _=append(dst,[nil,2,true]...);", "", ""},
			{"mixed interface copy", "var dst []any; _ = copy(dst,[]any{true,2,nil})", "const dst:interface{}[]=nil; _=copy(dst,[true,2,nil]);", "", ""},
			{"defined signed element", "var dst []Code; _ = append(dst,[]Code{-32768,32767}...)", "const dst:Code[]=nil; _=append(dst,[-32768,32767]...);", "", ""},
			{"constant expression source", "var dst []byte; _ = copy(dst,[]byte{1<<7,255-7})", "const dst:byte[]=nil; _=copy(dst,[1<<7,255-7]);", "", ""},
			{"generic callback spread", "var dst []func(Code)Code; _ = append(dst,[]func(Code)Code{id[Code],code}...)", "const dst:Fn[]=nil; _=append(dst,[id,code]...);", "", ""},
			{"generic callback copy", "var dst []func(Code)Code; _ = copy(dst,[]func(Code)Code{id[Code]})", "const dst:Fn[]=nil; _=copy(dst,[id]);", "", ""},
			{"nil is not a byte", "var dst []byte; _ = append(dst,nil) // want-error", "const dst:byte[]=nil; _=append(dst,nil); // want-error", "cannot use", "cannot use"},
			{"copy requires a typed source", "var dst []int; _ = copy(dst,nil) // want-error", "const dst:int[]=nil; _=copy(dst,nil); // want-error", "copy", "copy source"},
			{"untyped nil destination", "_ = append(nil,nil...) // want-error", "_=append(nil,nil...); // want-error", "must be a slice", "requires a slice"},
			{"missing destination", "var a []byte; _ = append(a...) // want-error", "const a:byte[]=nil; _=append(a...); // want-error", "not enough arguments", "spread append expects"},
			{"cannot mix scalar and nil spread", "var a []byte; _ = append(a,1,nil...) // want-error", "const a:byte[]=nil; _=append(a,1,nil...); // want-error", "too many arguments", "spread append expects"},
			{"negative byte spread", "var a []byte; _ = append(a,[]byte{-1}...) // want-error", "const a:byte[]=nil; _=append(a,[-1]...); // want-error", "overflows", "cannot be represented"},
			{"overflow in copy", "var a []byte; _ = copy(a,[]byte{256}) // want-error", "const a:byte[]=nil; _=copy(a,[256]); // want-error", "overflows", "cannot be represented"},
			{"nil byte in literal", "var a []byte; _ = copy(a,[]byte{nil}) // want-error", "const a:byte[]=nil; _=copy(a,[nil]); // want-error", "cannot use", "cannot use"},
			{"typed integers do not narrow", "var a []byte; _ = append(a,[]byte{int(3)}...) // want-error", "const a:byte[]=nil; _=append(a,[int(3)]...); // want-error", "cannot use", "cannot use"},
			{"bound slice cannot be boxed", "var a []any; b:=[]int{1}; _ = append(a,b...) // want-error", "const a:interface{}[]=nil; const b=[1]; _=append(a,b...); // want-error", "cannot use", "does not match destination element"},
			{"bound slice cannot be narrowed", "var a []byte; b:=[]int{1}; _ = copy(a,b) // want-error", "const a:byte[]=nil; const b=[1]; _=copy(a,b); // want-error", "different element types", "does not match destination element"},
		},
	}})
}

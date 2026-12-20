package compiler

import "testing"

// Go spells out the array type in the composite literal. Kinmokusei gets
// that same type from the map, including for the key argument to delete.
func TestUpstreamGo123MapKeys(t *testing.T) {
	t.Parallel()
	const goSetup = `
type Pair = [2]byte
type Key [2]byte
type Grid map[Pair]int
var m Grid
var shift uint
`
	const kmSetup = `
alias Pair = [2]byte;
type Key = distinct [2]byte;
type Grid = distinct Map<Pair,int>;
const m:Grid=nil;
let shift:uint=2;
`
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{
		{
			upstream: "check/expr3.go",
			topic:    "map-key-context",
			goSetup:  goSetup, kmSetup: kmSetup,
			cases: []upstreamGoTypeCase{
				{"read", "_=m[Pair{0,255}]", "_=m[[0,255]];", "", ""},
				{"checked read", "_,_=m[Pair{1,2}]", "const [v,ok]=m[[1,2]];", "", ""},
				{"write", "m[Pair{1,2}]=4", "m[[1,2]]=4;", "", ""},
				{"compound write", "m[Pair{1,2}]+=3", "m[[1,2]]+=3;", "", ""},
				{"runtime shift", "m[Pair{1<<shift,255>>shift}]=1", "m[[1<<shift,255>>shift]]=1;", "", ""},
				{"empty array", "var a map[[0]int]int; _=a[[0]int{}]", "const a:Map<[0]int,int>=nil; _=a[[]];", "", ""},
				{"nested array", "var a map[[2]Pair]int; _=a[[2]Pair{{1,2},{3,4}}]", "const a:Map<[2]Pair,int>=nil; _=a[[[1,2],[3,4]]];", "", ""},
				{"named array key", "var a map[Key]int; _=a[Key{1,2}]", "const a:Map<Key,int>=nil; _=a[[1,2]];", "", ""},
				{"typed key", "k:=Pair{1,2}; _=m[k]", "const k:Pair=[1,2]; _=m[k];", "", ""},
				{"element overflow", "_=m[Pair{0,256}] // want-error", "_=m[[0,256]]; // want-error", "overflows", "cannot be represented"},
				{"negative element", "m[Pair{-1,0}]=0 // want-error", "m[[-1,0]]=0; // want-error", "overflows", "cannot be represented"},
				{"too many elements", "_=m[Pair{1,2,3}] // want-error", "_=m[[1,2,3]]; // want-error", "out of bounds", "fixed array literal"},
				{"typed int element", "_=m[Pair{int(1),2}] // want-error", "_=m[[int(1),2]]; // want-error", "cannot use", "cannot use"},
				{"bound slice", "k:=[]byte{1,2}; _=m[k] // want-error", "const k:byte[]=[1,2]; _=m[k]; // want-error", "cannot use", "cannot use"},
				{"invalid shift", "_=m[Pair{256<<shift,0}] // want-error", "_=m[[256<<shift,0]]; // want-error", "overflows", "overflows"},
			},
		},
		{
			upstream: "check/builtins0.go",
			topic:    "delete-key-context",
			goSetup:  goSetup, kmSetup: kmSetup,
			cases: []upstreamGoTypeCase{
				{"named array key", "var a map[Key]int; delete(a,Key{1,2})", "const a:Map<Key,int>=nil; delete(a,[1,2]);", "", ""},
				{"named map", "delete(m,Pair{0,255})", "delete(m,[0,255]);", "", ""},
				{"deferred delete", "defer delete(m,Pair{1,2})", "defer delete(m,[1,2]);", "", ""},
				{"runtime shift", "delete(m,Pair{1<<shift,2})", "delete(m,[1<<shift,2]);", "", ""},
				{"nested array", "var a map[[2]Pair]int; delete(a,[2]Pair{{1,2},{3,4}})", "const a:Map<[2]Pair,int>=nil; delete(a,[[1,2],[3,4]]);", "", ""},
				{"empty array", "var a map[[0]int]int; delete(a,[0]int{})", "const a:Map<[0]int,int>=nil; delete(a,[]);", "", ""},
				{"scalar shift", "var a map[byte]int; delete(a,1<<shift)", "const a:Map<byte,int>=nil; delete(a,1<<shift);", "", ""},
				{"scalar shift overflow", "var a map[byte]int; delete(a,256<<shift) // want-error", "const a:Map<byte,int>=nil; delete(a,256<<shift); // want-error", "overflows", "overflows"},
				{"floating key shift", "var a map[float64]int; delete(a,1<<shift) // want-error", "const a:Map<float64,int>=nil; delete(a,1<<shift); // want-error", "must be integer", "must be integer"},
				{"element overflow", "delete(m,Pair{0,256}) // want-error", "delete(m,[0,256]); // want-error", "overflows", "cannot be represented"},
				{"too many elements", "delete(m,Pair{0,1,2}) // want-error", "delete(m,[0,1,2]); // want-error", "out of bounds", "fixed array literal"},
				{"invalid shift", "delete(m,Pair{256<<shift,0}) // want-error", "delete(m,[256<<shift,0]); // want-error", "overflows", "overflows"},
				{"bound slice", "k:=[]byte{1,2}; delete(m,k) // want-error", "const k:byte[]=[1,2]; delete(m,k); // want-error", "cannot use", "cannot use"},
			},
		},
	})
}

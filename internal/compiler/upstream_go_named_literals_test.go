package compiler

import "testing"

// Compare each fresh literal with its explicitly typed Go counterpart.
// Values bound before the assignment keep their independently inferred type.
func TestUpstreamGo123NamedLiterals(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/expr3.go",
		topic:    "named-collection-literals",
		goSetup: `
type Packet [2]byte
type Frame Packet
type Buffer []byte
type List[T any] []T
type Row[T any] [2]T
type Flags []any
type Empty [0]int
func take(p Packet, b Buffer) {}
func id[T any](x T) T { return x }
var shift uint
`,
		kmSetup: `
type Packet = distinct [2]byte;
type Frame = distinct Packet;
type Buffer = distinct byte[];
type List<T> = distinct T[];
type Row<T> = distinct [2]T;
type Flags = distinct interface{}[];
type Empty = distinct [0]int;
function take(p:Packet,b:Buffer):void{}
function id<T>(x:T):T{return x;}
let shift:uint=3;
`,
		cases: []upstreamGoTypeCase{
			{"fixed", "var _ Packet=Packet{0,255}", "const p:Packet=[0,255];", "", ""},
			{"derived", "var _ Frame=Frame{255,0}", "const p:Frame=[255,0];", "", ""},
			{"zero length", "var _ Empty=Empty{}", "const p:Empty=[];", "", ""},
			{"slice", "var _ Buffer=Buffer{0,255}", "const b:Buffer=[0,255];", "", ""},
			{"empty nonnil slice", "var _ Buffer=Buffer{}", "const b:Buffer=[];", "", ""},
			{"assignment", "var b Buffer; b=Buffer{42}; _=b", "let b:Buffer=nil; b=[42];", "", ""},
			{"call", "take(Packet{1,2},Buffer{3})", "take([1,2],[3]);", "", ""},
			{"deferred call", "defer take(Packet{1,2},Buffer{})", "defer take([1,2],[]);", "", ""},
			{"return", "_=func()Packet{return Packet{1,2}}", "const f=():Packet=>[1,2];", "", ""},
			{"parameterized slice", "var _ List[byte]=List[byte]{1,2}", "const xs:List<byte>=[1,2];", "", ""},
			{"nested arrays", "var _ Row[Packet]=Row[Packet]{{1,2},{3,4}}", "const xs:Row<Packet>=[[1,2],[3,4]];", "", ""},
			{"nested slices", "var _ List[Buffer]=List[Buffer]{{},nil,{255}}", "const xs:List<Buffer>=[[],nil,[255]];", "", ""},
			{"generic call", "_=id[Packet](Packet{1,2})", "_=id<Packet>([1,2]);", "", ""},
			{"mixed interface elements", "var _ Flags=Flags{1,true,nil}", "const xs:Flags=[1,true,nil];", "", ""},
			{"equal right", "var p Packet; _=p==Packet{1,2}", "const p:Packet=[0,0]; _=p==[1,2];", "", ""},
			{"equal left", "var p Packet; _=Packet{1,2}==p", "const p:Packet=[0,0]; _=[1,2]==p;", "", ""},
			{"array with shifts", "var _ Packet=Packet{1<<shift,255>>shift}", "const p:Packet=[1<<shift,255>>shift];", "", ""},
			{"append element", "var b []Packet; _=append(b,Packet{1,2})", "const b:Packet[]=nil; _=append(b,[1,2]);", "", ""},
			{"spread nested", "var b []Packet; _=append(b,[]Packet{{1,2}}...)", "const b:Packet[]=nil; _=append(b,[[1,2]]...);", "", ""},
			{"copy nested", "var b []Buffer; copy(b,[]Buffer{{1},{}})", "const b:Buffer[]=nil; copy(b,[[1],[]]);", "", ""},
			{"map assignment", "var m map[int]Packet; m[1]=Packet{1,2}", "const m:Map<int,Packet>=nil; m[1]=[1,2];", "", ""},
			{"send", "var ch chan Buffer; ch<-Buffer{4}", "const ch=goChannel<Buffer>(1); ch<-[4];", "", ""},
			{"overflow", "var _ Packet=Packet{0,256} // want-error", "const p:Packet=[0,256]; // want-error", "overflows", "cannot be represented"},
			{"underflow", "var _ Buffer=Buffer{-1} // want-error", "const b:Buffer=[-1]; // want-error", "overflows", "cannot be represented"},
			{"overflow before shift", "var _ Packet=Packet{256<<shift,1} // want-error", "const p:Packet=[256<<shift,1]; // want-error", "overflows", "overflows"},
			{"typed integer", "var _ Buffer=Buffer{int(1)} // want-error", "const b:Buffer=[int(1)]; // want-error", "cannot use", "cannot use"},
			{"excess elements", "var _ Packet=Packet{1,2,3} // want-error", "const p:Packet=[1,2,3]; // want-error", "out of bounds", "fixed array literal"},
			{"nested excess", "var _ List[Packet]=List[Packet]{{0,1,2}} // want-error", "const xs:List<Packet>=[[0,1,2]]; // want-error", "out of bounds", "fixed array literal"},
			{"nil element", "var _ Packet=Packet{nil,0} // want-error", "const p:Packet=[nil,0]; // want-error", "cannot use", "cannot use"},
			{"slice variable", "xs:=[]byte{1,2}; var _ Packet=xs // want-error", "const xs:byte[]=[1,2]; const p:Packet=xs; // want-error", "cannot use", "cannot use"},
			{"typed slice cannot narrow", "a:=[]int{1}; var _ Buffer=a // want-error", "const a=[1]; const b:Buffer=a; // want-error", "cannot use", "cannot use"},
			{"distinct names", "var f Frame; var _ Packet=f // want-error", "const f:Frame=[0,0]; const p:Packet=f; // want-error", "cannot use", "cannot use"},
			{"slice comparison", "var b Buffer; _=b==Buffer{} // want-error", "const b:Buffer=nil; _=b==[]; // want-error", "can only be compared", "not comparable"},
		},
	}})
}

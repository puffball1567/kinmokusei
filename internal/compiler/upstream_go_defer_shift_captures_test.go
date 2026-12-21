package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123DeferShiftCapturesTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream:  "check/shifts.go",
		topic:     "runtime shift context in defers with inaccessible Go type arguments",
		goSetup:   privateDeferInferenceAPI + "\nvar n,count int\nvar f float64\nfunc note(int){}\n",
		kmSetup:   "import go ops from \"example.com/defer-private-inference\";\nlet n=1;let count=2;let f:float64=1;function note(v:int):void{}",
		prepareKM: preparePrivateDeferInferenceModule,
		cases: []upstreamGoTypeCase{
			{"ordinary defer", `defer Shift(Seed(n),Item(n),1.0<<count,Step,n,note)`, `defer ops.Shift(ops.Seed(n),ops.Item(n),1.0<<count,ops.Step,n,note);`, "", ""},
			{"private type from an earlier argument", `defer Shift(Seed(n),Item(n),1.0<<count,Step,n,note)`, `try{defer ops.Shift(ops.Seed(n),ops.Item(n),1.0<<count,ops.Step,n,note);}finally{}`, "", ""},
			{"typed Go constant supplies the context", `defer Shift(FixedDigit,Item(n),127<<count,Step,n,note)`, `try{defer ops.Shift(ops.FixedDigit,ops.Item(n),127<<count,ops.Step,n,note);}finally{}`, "", ""},
			{"minimum signed value", `defer Shift(Seed(n),Missing(),-128<<count,Step,n,note)`, `try{defer ops.Shift(ops.Seed(n),ops.Missing(),-128<<count,ops.Step,n,note);}finally{}`, "", ""},
			{"bitwise combination keeps private type", `defer Shift(Seed(n),Item(n),(1<<count)|(2<<count),Step,n,note)`, `try{defer ops.Shift(ops.Seed(n),ops.Item(n),(1<<count)|(2<<count),ops.Step,n,note);}finally{}`, "", ""},
			{"public width with a separate private type argument", `defer Offset(Seed(n),Item(n),1.0<<count,note)`, `try{defer ops.Offset(ops.Seed(n),ops.Item(n),1.0<<count,note);}finally{}`, "", ""},
			{"a different private type provided earlier", `defer ShiftUnsigned(Seed(n),Item(n),Octet(n),255<<count,note)`, `try{defer ops.ShiftUnsigned(ops.Seed(n),ops.Item(n),ops.Octet(n),255<<count,note);}finally{}`, "", ""},
			{"multiple variadic shifts", `defer ManyShift(Seed(n),Item(n),note,1.0<<count,2<<count)`, `try{defer ops.ManyShift(ops.Seed(n),ops.Item(n),note,1.0<<count,2<<count);}finally{}`, "", ""},
			{"signed operand overflow", `defer Shift(Seed(n),Item(n),128<<count,Step,n,note) // want-error`, `try{defer ops.Shift(ops.Seed(n),ops.Item(n),128<<count,ops.Step,n,note);}finally{} // want-error`, "overflows", "overflows"},
			{"unsigned operand overflow", `defer ShiftUnsigned(Seed(n),Item(n),Octet(n),256<<count,note) // want-error`, `try{defer ops.ShiftUnsigned(ops.Seed(n),ops.Item(n),ops.Octet(n),256<<count,note);}finally{} // want-error`, "overflows", "overflows"},
			{"public operand overflow", `defer Offset(Seed(n),Item(n),32768<<count,note) // want-error`, `try{defer ops.Offset(ops.Seed(n),ops.Item(n),32768<<count,note);}finally{} // want-error`, "overflows", "overflows"},
			{"floating count is invalid", `defer Shift(Seed(n),Item(n),1<<f,Step,n,note) // want-error`, `try{defer ops.Shift(ops.Seed(n),ops.Item(n),1<<f,ops.Step,n,note);}finally{} // want-error`, "must be integer", "requires integer operands"},
			{"later argument supplies the private type", `defer ShiftFirst(1.0<<count,Item(n),Seed(n),Step,note)`, `try{defer ops.ShiftFirst(1.0<<count,ops.Item(n),ops.Seed(n),ops.Step,note);}finally{}`, "", ""},
			{"later typed constant supplies the context", `defer ShiftFirst(-128<<count,Missing(),FixedDigit,Step,note)`, `try{defer ops.ShiftFirst(-128<<count,ops.Missing(),ops.FixedDigit,ops.Step,note);}finally{}`, "", ""},
			{"plain defer with a later type source", `defer ShiftFirst(127<<count,Missing(),Seed(n),Step,note)`, `defer ops.ShiftFirst(127<<count,ops.Missing(),ops.Seed(n),ops.Step,note);`, "", ""},
			{"two early shifts share one later type source", `defer ShiftPair(1.0<<count,2<<count,Item(n),Seed(n),note)`, `try{defer ops.ShiftPair(1.0<<count,2<<count,ops.Item(n),ops.Seed(n),note);}finally{}`, "", ""},
			{"shift inside an integer expression", `defer ShiftFirst((1<<count)|(2<<count),Item(n),Seed(n),Step,note)`, `try{defer ops.ShiftFirst((1<<count)|(2<<count),ops.Item(n),ops.Seed(n),ops.Step,note);}finally{}`, "", ""},
			{"later unsigned private argument", `defer ShiftUnsignedFirst(Seed(n),Item(n),255<<count,Octet(n),note)`, `try{defer ops.ShiftUnsignedFirst(ops.Seed(n),ops.Item(n),255<<count,ops.Octet(n),note);}finally{}`, "", ""},
			{"later variadic type source", `defer ShiftTail(1<<count,Item(n),note,Seed(n),2<<count)`, `try{defer ops.ShiftTail(1<<count,ops.Item(n),note,ops.Seed(n),2<<count);}finally{}`, "", ""},
			{"signed overflow with a later type source", `defer ShiftFirst(128<<count,Item(n),Seed(n),Step,note) // want-error`, `try{defer ops.ShiftFirst(128<<count,ops.Item(n),ops.Seed(n),ops.Step,note);}finally{} // want-error`, "overflows", "overflows"},
			{"unsigned overflow with a later type source", `defer ShiftUnsignedFirst(Seed(n),Item(n),256<<count,Octet(n),note) // want-error`, `try{defer ops.ShiftUnsignedFirst(ops.Seed(n),ops.Item(n),256<<count,ops.Octet(n),note);}finally{} // want-error`, "overflows", "overflows"},
			{"mismatched interface with a later type source", `defer ShiftFirst(1<<count,n,Seed(n),Step,note) // want-error`, `try{defer ops.ShiftFirst(1<<count,n,ops.Seed(n),ops.Step,note);}finally{} // want-error`, "missing method Count", "missing method Count"},
			{"private empty interface defaults to int", `defer BoxShift(Seed(n),Item(n),1<<count,0,note)`, `try{defer ops.BoxShift(ops.Seed(n),ops.Item(n),1<<count,0,note);}finally{}`, "", ""},
			{"private empty interface keeps a rune default", `defer BoxShift(Seed(n),Item(n),Letter<<count,0,note)`, `try{defer ops.BoxShift(ops.Seed(n),ops.Item(n),ops.Letter<<count,0,note);}finally{}`, "", ""},
			{"public interface and private callback inference", `defer BoxWithCallback(Seed(n),Item(n),1<<count,Step,note)`, `try{defer ops.BoxWithCallback(ops.Seed(n),ops.Item(n),1<<count,ops.Step,note);}finally{}`, "", ""},
			{"typed operand keeps its Go type", `defer BoxShift(Seed(n),Item(n),Octet(n)<<count,0,note)`, `try{defer ops.BoxShift(ops.Seed(n),ops.Item(n),ops.Octet(n)<<count,0,note);}finally{}`, "", ""},
			{"boxed bitwise combination", `defer BoxShift(Seed(n),Item(n),(1<<count)|(2<<count),0,note)`, `try{defer ops.BoxShift(ops.Seed(n),ops.Item(n),(1<<count)|(2<<count),0,note);}finally{}`, "", ""},
			{"heterogeneous boxed variadic shifts", `defer BoxTail(Seed(n),note,1<<count,Letter<<count,int8(1)<<count)`, `try{defer ops.BoxTail(ops.Seed(n),note,1<<count,ops.Letter<<count,int8(1)<<count);}finally{}`, "", ""},
			{"floating left operand cannot default to integer", `defer BoxShift(Seed(n),Item(n),1.0<<count,0,note) // want-error`, `try{defer ops.BoxShift(ops.Seed(n),ops.Item(n),1.0<<count,0,note);}finally{} // want-error`, "must be integer", "must be integer"},
			{"left operand overflows default int", `defer BoxShift(Seed(n),Item(n),TooWide<<count,0,note) // want-error`, `try{defer ops.BoxShift(ops.Seed(n),ops.Item(n),ops.TooWide<<count,0,note);}finally{} // want-error`, "overflows", "overflows"},
			{"shift result cannot supply a method interface", `defer BoxShift(Seed(n),1<<count,1<<count,0,note) // want-error`, `try{defer ops.BoxShift(ops.Seed(n),1<<count,1<<count,0,note);}finally{} // want-error`, "missing method Count", "missing method Count"},
		},
	}})
}

func TestUpstreamGo123DeferShiftCapturesRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	preparePrivateDeferModule(t, root, "defer-shift-captures.test")
	const source = `
import go ops from "example.com/defer-private-inference";
import go __kinmokuseiDeferShiftType_int8 from "strconv";
export function Run(n:int,bits:int,note:(v:int)=>void):void {
 let count=bits;
 const stableBits=max(bits,0);
 const seed=():int=>{note(11);return n;};
 const read=():int=>{note(20);return count;};
 const after=():int=>{count=4;note(30);return n+3;};
 try {
  defer ops.ManyShift(ops.Seed(n),ops.Item(n),note,1<<stableBits,2<<stableBits);
  defer ops.Offset(ops.Seed(n),ops.Missing(),257<<stableBits,note);
  defer ops.ShiftUnsigned(ops.Seed(n),ops.Missing(),ops.Octet(n),255<<stableBits,note);
  note(10);
  defer ops.Shift(ops.Seed(seed()),ops.Item(n),1.0<<read(),ops.Step,after(),note);
 } finally {note(40);}
 note(50);
}
export function RunLater(n:int,bits:int,note:(v:int)=>void):void {
 note(len(__kinmokuseiDeferShiftType_int8.Itoa(n)));
 let count=bits;
 const stableBits=max(bits,0);
 const read=():int=>{note(20);return count;};
 const later=():int=>{count=4;note(30);return n;};
 try {
  defer ops.ShiftPair(1.0<<stableBits,2<<stableBits,ops.Item(n),ops.Seed(n),note);
  defer ops.ShiftUnsignedFirst(ops.Seed(n),ops.Missing(),255<<stableBits,ops.Octet(n),note);
  defer ops.ShiftTail(1<<stableBits,ops.Item(n),note,ops.Seed(n),2<<stableBits);
  note(10);
  defer ops.ShiftFirst(1.0<<read(),ops.Item(n),ops.Seed(later()),ops.Step,note);
 } finally {note(40);}
 note(50);
}
export function RunBoxed(n:int,bits:int,note:(v:int)=>void):void {
 let count=bits;
 const stable=max(bits,0);
 const read=():int=>{note(20);return count;};
 const later=():int=>{count=4;note(30);return n;};
 try {
  defer ops.BoxTail(ops.Seed(n),note,1<<stable,ops.Letter<<stable,int8(1)<<stable);
  defer ops.BoxWithCallback(ops.Seed(n),ops.Item(n),1<<stable,ops.Step,note);
  defer ops.BoxShift(ops.Seed(n),ops.Missing(),ops.Octet(3)<<stable,0,note);
  note(10);
  defer ops.BoxShift(ops.Seed(n),ops.Item(n),1<<read(),later(),note);
 } finally {note(40);}
 note(50);
}
`
	entry := []string{filepath.Join(root, "entry.km")}
	if err := os.WriteFile(entry[0], []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo(entry, "captures")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	mapped, diagnostics, err := EmitGoWithSourceMap(entry, "captures")
	if err != nil || len(diagnostics) != 0 || !bytes.Equal(mapped.GoSource, generated) {
		t.Fatalf("source-mapped emit: %v %v", err, diagnostics)
	}
	for _, name := range []string{"ops.digit", "ops.octet", "ops.view", "ops.payload"} {
		if bytes.Contains(generated, []byte(name)) {
			t.Fatalf("generated capture named %s", name)
		}
	}
	const reference = `package reference
import ops "example.com/defer-private-inference"
import "strconv"
func Run(n,bits int,note func(int)){
 count:=bits
 stableBits:=max(bits,0)
 seed:=func()int{note(11);return n}
 read:=func()int{note(20);return count}
 after:=func()int{count=4;note(30);return n+3}
 unfinished:=true
 defer ops.ManyShift(ops.Seed(n),ops.Item(n),note,1<<stableBits,2<<stableBits)
 defer ops.Offset(ops.Seed(n),ops.Missing(),257<<stableBits,note)
 defer ops.ShiftUnsigned(ops.Seed(n),ops.Missing(),ops.Octet(n),255<<stableBits,note)
 defer func(){if unfinished{note(40)}}()
 note(10)
 witness:=ops.Seed(seed())
 shift:=witness
 shift=1.0<<read()
 defer ops.Shift(witness,ops.Item(n),shift,ops.Step,after(),note)
 note(40)
 unfinished=false
 note(50)
}
func RunLater(n,bits int,note func(int)){
 note(len(strconv.Itoa(n)))
 count:=bits
 stableBits:=max(bits,0)
 read:=func()int{note(20);return count}
 later:=func()int{count=4;note(30);return n}
 unfinished:=true
 defer ops.ShiftPair(1.0<<stableBits,2<<stableBits,ops.Item(n),ops.Seed(n),note)
 defer ops.ShiftUnsignedFirst(ops.Seed(n),ops.Missing(),255<<stableBits,ops.Octet(n),note)
 defer ops.ShiftTail(1<<stableBits,ops.Item(n),note,ops.Seed(n),2<<stableBits)
 defer func(){if unfinished{note(40)}}()
 note(10)
 // Sequence the shift's panic before the later callback. The earlier
 // arithmetic itself has no lexical order guarantee relative to calls in Go.
 checkedBits:=read()
 _=uint(1)<<checkedBits
 defer ops.ShiftFirst(1.0<<checkedBits,ops.Item(n),ops.Seed(later()),ops.Step,note)
 note(40)
 unfinished=false
 note(50)
}
func RunBoxed(n,bits int,note func(int)){
 count:=bits
 stable:=max(bits,0)
 read:=func()int{note(20);return count}
 later:=func()int{count=4;note(30);return n}
 unfinished:=true
 defer ops.BoxTail(ops.Seed(n),note,1<<stable,ops.Letter<<stable,int8(1)<<stable)
 defer ops.BoxWithCallback(ops.Seed(n),ops.Item(n),1<<stable,ops.Step,note)
 defer ops.BoxShift(ops.Seed(n),ops.Missing(),ops.Octet(3)<<stable,0,note)
 defer func(){if unfinished{note(40)}}()
 note(10)
 shifted:=1<<read()
 defer ops.BoxShift(ops.Seed(n),ops.Item(n),shifted,later(),note)
 note(40)
 unfinished=false
 note(50)
}
`
	const comparison = `package captures_test
import (
 "fmt"
 "reflect"
 "testing"
 g "defer-shift-captures.test"
 r "defer-shift-captures.test/reference"
)
func collect(run func(int,int,func(int)),n,bits int)(events []int,cause string) {
 defer func(){if value:=recover();value!=nil{cause=fmt.Sprint(value)}}()
 run(n,bits,func(v int){events=append(events,v)})
 return
}
func TestRun(t *testing.T){
 for _,n:=range []int{-128,-5,0,12,127}{
  for _,bits:=range []int{-1,0,1,2,6,7,8,9,15,16,31,64,65}{
   gt,gp:=collect(g.Run,n,bits)
   wt,wp:=collect(r.Run,n,bits)
   if gp!=wp||!reflect.DeepEqual(gt,wt){t.Errorf("n=%d bits=%d: %v (%q), want %v (%q)",n,bits,gt,gp,wt,wp)}
   gt,gp=collect(g.RunLater,n,bits)
   wt,wp=collect(r.RunLater,n,bits)
   if gp!=wp||!reflect.DeepEqual(gt,wt){t.Errorf("later n=%d bits=%d: %v (%q), want %v (%q)",n,bits,gt,gp,wt,wp)}
   gt,gp=collect(g.RunBoxed,n,bits)
   wt,wp=collect(r.RunBoxed,n,bits)
   if gp!=wp||!reflect.DeepEqual(gt,wt){t.Errorf("boxed n=%d bits=%d: %v (%q), want %v (%q)",n,bits,gt,gp,wt,wp)}
  }
 }
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "defer-shift-captures.test", generated, reference, comparison, nil, nil)
}

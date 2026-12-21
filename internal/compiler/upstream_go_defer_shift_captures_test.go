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
		},
	}})
}

func TestUpstreamGo123DeferShiftCapturesRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	preparePrivateDeferModule(t, root, "defer-shift-captures.test")
	const source = `
import go ops from "example.com/defer-private-inference";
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
	for _, name := range []string{"ops.digit", "ops.octet", "ops.view"} {
		if bytes.Contains(generated, []byte(name)) {
			t.Fatalf("generated capture named %s", name)
		}
	}
	const reference = `package reference
import ops "example.com/defer-private-inference"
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
  }
 }
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "defer-shift-captures.test", generated, reference, comparison, nil, nil)
}

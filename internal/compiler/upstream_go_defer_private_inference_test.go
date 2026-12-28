package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const privateDeferInferenceAPI = `
type digit int8
type flag bool
type octet uint8
type view interface { Count() int }
type payload interface{}
type item struct { n int }
const FixedDigit digit = -3
const Letter = 'A'
const TooWide = 1<<64

func (i *item) Count() int {
 if i==nil {return -31}
 return i.n
}
func Item(n int) *item {return &item{n}}
func Missing() *item {return nil}
func Seed(n int) digit {return digit(n)}
func Octet(n int) octet {return octet(n)}
func Step[T ~int8](n T) T {return n+1}
func Abort(n int) *item {panic(n)}
func measure(v view) int {
 if v==nil {return -51}
 return v.Count()
}
func Record[T ~int8](n T,v view,show flag,k octet,step func(T)T,extra int,note func(int)) {
 note(int(step(n)))
 note(measure(v))
 if show {note(int(k))}
 note(extra)
}
func Many[T ~int8](n T,note func(int),values ...view) {
 note(int(n))
 for _,v:=range values {note(measure(v))}
}
func Items(n int) []view {return []view{Item(n),Missing(),nil}}
func Prefix[A ~int,B ~int8](a A,b B,v view,note func(int)) int {
 result:=int(a)+int(b)+measure(v)
 note(result)
 return result
}
func Catch[T ~int8](n T,v view,note func(int)){
 if value:=recover();value!=nil {note(value.(int));note(int(n)+measure(v))}
}
func Shift[T ~int8](n T,v view,x T,step func(T)T,end int,note func(int)) {
 note(int(step(n)));note(measure(v));note(int(x));note(end)
}
func Offset[T ~int8](n T,v view,x int16,note func(int)) {note(int(n)+measure(v));note(int(x))}
func ShiftUnsigned[T ~int8](n T,v view,witness,x octet,note func(int)) {
 note(int(n)+measure(v));note(int(witness));note(int(x))
}
func ManyShift[T ~int8](n T,v view,note func(int),xs ...T) {
 note(int(n)+measure(v))
 for _,x:=range xs {note(int(x))}
}
func ShiftFirst[T ~int8](x T,v view,n T,step func(T)T,note func(int)) {
 note(int(x));note(measure(v));note(int(step(n)))
}
func ShiftPair[T ~int8](x,y T,v view,n T,note func(int)) {
 note(int(x));note(int(y));note(measure(v));note(int(n))
}
func ShiftUnsignedFirst[T ~int8](n T,v view,x,witness octet,note func(int)) {
 note(int(n)+measure(v));note(int(x));note(int(witness))
}
func ShiftTail[T ~int8](x T,v view,note func(int),rest ...T) {
 note(int(x));note(measure(v))
 for _,v:=range rest {note(int(v))}
}
func notePayload(v any,note func(int)) {
 switch value:=v.(type) {
 case int: note(1);note(value)
 case rune: note(2);note(int(value))
 case int8: note(3);note(int(value))
 case octet: note(4);note(int(value))
 default: panic("unexpected shift value type")
 }
}
func BoxShift[T ~int8](n T,v view,x payload,end int,note func(int)) {
 note(int(n));note(measure(v));notePayload(x,note);note(end)
}
func BoxWithCallback[T ~int8](n T,v view,x any,step func(T)T,note func(int)) {
 note(int(step(n)));note(measure(v));notePayload(x,note)
}
func BoxTail[T ~int8](n T,note func(int),rest ...payload) {
 note(int(n))
 for _,v:=range rest {notePayload(v,note)}
}
`

func preparePrivateDeferInferenceModule(t *testing.T, root string) {
	t.Helper()
	preparePrivateDeferModule(t, root, "defer-private-inference.test")
}

func preparePrivateDeferModule(t *testing.T, root, module string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(root, "ops"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":     "module " + module + "\n\ngo 1.23\n\nrequire example.com/defer-private-inference v0.0.0\nreplace example.com/defer-private-inference => ./ops\n",
		"ops/go.mod": "module example.com/defer-private-inference\n\ngo 1.23\n",
		"ops/api.go": "package ops\n" + privateDeferInferenceAPI,
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUpstreamGo123DeferPrivateInferenceTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream:  "check/stmt0.go",
		topic:     "defer with private generic type arguments and interface parameters",
		goSetup:   privateDeferInferenceAPI + "\nvar n int\nfunc note(int){}\n",
		kmSetup:   "import go ops from \"example.com/defer-private-inference\";\nlet n=1;function note(v:int):void{}",
		prepareKM: preparePrivateDeferInferenceModule,
		cases: []upstreamGoTypeCase{
			{"ordinary defer", `defer Record(Seed(n),Item(n),n>0,255,Step,n,note)`, `defer ops.Record(ops.Seed(n),ops.Item(n),n>0,255,ops.Step,n,note);`, "", ""},
			{"exception frame", `defer Record(Seed(n),Item(n),n>0,255,Step,n,note)`, `try{defer ops.Record(ops.Seed(n),ops.Item(n),n>0,255,ops.Step,n,note);}finally{}`, "", ""},
			{"negated comparison with side-effecting operands", `defer Record(Seed(n),Missing(),!(int(Seed(n))>n),1<<7,Step,n,note)`, `try{defer ops.Record(ops.Seed(n),ops.Missing(),!(int(ops.Seed(n))>n),1<<7,ops.Step,n,note);}finally{}`, "", ""},
			{"inferred private byte returned by a function", `defer Record(Seed(n),Item(n),n==0,Octet(n),Step,n,note)`, `try{defer ops.Record(ops.Seed(n),ops.Item(n),n===0,ops.Octet(n),ops.Step,n,note);}finally{}`, "", ""},
			{"typed nil and nil in a variadic call", `defer Many(Seed(n),note,Item(n),Missing(),nil)`, `try{defer ops.Many(ops.Seed(n),note,ops.Item(n),ops.Missing(),nil);}finally{}`, "", ""},
			{"empty variadic tail", `defer Many(Seed(n),note)`, `try{defer ops.Many(ops.Seed(n),note);}finally{}`, "", ""},
			{"spread private interface slice", `defer Many(Seed(n),note,Items(n)...)`, `try{defer ops.Many(ops.Seed(n),note,ops.Items(n)...);}finally{}`, "", ""},
			{"partial type argument prefix", `defer Prefix[int](n,Seed(n),Item(n),note)`, `try{defer ops.Prefix<int>(n,ops.Seed(n),ops.Item(n),note);}finally{}`, "", ""},
			{"direct deferred recover", `defer Catch(Seed(n),Missing(),note)`, `try{defer ops.Catch(ops.Seed(n),ops.Missing(),note);}finally{}`, "", ""},
			{"concrete value lacks required method", `defer Many(Seed(n),note,n) // want-error`, `try{defer ops.Many(ops.Seed(n),note,n);}finally{} // want-error`, "missing method Count", "missing method Count"},
			{"untyped constant exceeds private byte", `defer Record(Seed(n),Item(n),n>0,256,Step,n,note) // want-error`, `try{defer ops.Record(ops.Seed(n),ops.Item(n),n>0,256,ops.Step,n,note);}finally{} // want-error`, "overflows", "overflows"},
			{"typed boolean cannot become private flag", `b:=n>0;defer Record(Seed(n),Missing(),b,0,Step,n,note) // want-error`, `const b=n>0;try{defer ops.Record(ops.Seed(n),ops.Missing(),b,0,ops.Step,n,note);}finally{} // want-error`, "cannot use", "cannot use"},
		},
	}})
}

func TestUpstreamGo123DeferPrivateInferenceRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	preparePrivateDeferInferenceModule(t, root)
	const source = `
import go ops from "example.com/defer-private-inference";
export function Run(n:int,limit:int,fail:boolean,note:(v:int)=>void):void {
 let current=n;
 let v=ops.Item(n);
 const next=():int=>{current++;note(current);return current;};
 defer ops.Many(ops.Seed(n),note);
 try {
  defer ops.Record(ops.Seed(next()),v,current<limit,255,ops.Step,next(),note);
  v=ops.Item(next());
  defer ops.Many(ops.Seed(next()),note,v,ops.Missing(),nil);
  defer ops.Many(ops.Seed(next()),note,ops.Items(next())...);
  defer ops.Prefix<int>(next(),ops.Seed(next()),v,note);
  defer ops.Catch(ops.Seed(n),v,note);
  if(fail) {defer ops.Record(ops.Seed(next()),ops.Abort(71),current<limit,7,ops.Step,next(),note);}
  note(100);
 } finally {note(200);}
 note(300);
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
	for _, name := range []string{"ops.digit", "ops.item", "ops.view", "ops.flag", "ops.octet"} {
		if bytes.Contains(generated, []byte(name)) {
			t.Fatalf("generated capture named %s", name)
		}
	}
	const reference = `package reference
import ops "example.com/defer-private-inference"
func Run(n,limit int,fail bool,note func(int)){
 current:=n
 v:=ops.Item(n)
 next:=func()int{current++;note(current);return current}
 defer ops.Many(ops.Seed(n),note)
 seed:=ops.Seed(next())
 // Read the comparison before the next call changes current.
 show:=current<limit
 defer ops.Record(seed,v,show==true,255,ops.Step,next(),note)
 v=ops.Item(next())
 defer ops.Many(ops.Seed(next()),note,v,ops.Missing(),nil)
 defer ops.Many(ops.Seed(next()),note,ops.Items(next())...)
 defer ops.Prefix[int](next(),ops.Seed(next()),v,note)
 defer ops.Catch(ops.Seed(n),v,note)
 unfinished:=true
 defer func(){if unfinished{note(200)}}()
 if fail {defer ops.Record(ops.Seed(next()),ops.Abort(71),current<limit,7,ops.Step,next(),note)}
 note(100)
 note(200)
 unfinished=false
 note(300)
}
`
	const comparison = `package captures_test
import (
 "reflect"
 "testing"
 g "defer-private-inference.test"
 r "defer-private-inference.test/reference"
)
func TestRun(t *testing.T){
 for _,n:=range []int{-16,0,2,126}{
  for _,delta:=range []int{-1,0,1,2,15}{
   for _,fail:=range []bool{false,true}{
    limit:=n+delta
    got:=record(g.Run,n,limit,fail)
    want:=record(r.Run,n,limit,fail)
    if !reflect.DeepEqual(got,want){
     t.Errorf("n=%d limit=%d fail=%t: %v, want %v",n,limit,fail,got,want)
    }
   }
  }
 }
}
func record(run func(int,int,bool,func(int)),n,limit int,fail bool)(events []int){
 run(n,limit,fail,func(v int){events=append(events,v)})
 return
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "defer-private-inference.test", generated, reference, comparison, nil, nil)
}

package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const privateDeferParameterAPI = `
type digit int8
type view interface { Count() int }
type item struct { n int }

func (i *item) Count() int {
 if i==nil {return -31}
 return i.n
}
func Item(n int,note func(int)) *item {note(n);return &item{n}}
func Missing() *item {return nil}
func Step[T ~int8](n T) T {return n+1}
func Wrong[T ~int64](n T) T {return n}
func Width(value digit) int {return int(value)}
func Fixed[T ~int](n T,v view,x digit,step func(digit)digit,note func(int)) int {
 result:=int(n)+measure(v)+Width(step(x))
 note(result)
 return result
}
func measure(v view) int {
 if v==nil {return -51}
 return v.Count()
}
func Many[T ~int](n T,note func(int),items ...view) {
 note(int(n))
 for _,v:=range items {note(measure(v))}
}
func Items(n int) []view {return []view{&item{n},Missing(),nil}}
func Prefix[A,B ~int](a A,b B,value view,note func(int)) (int,bool) {
 n:=int(a)+int(b)+measure(value)
 note(n)
 return n,n>0
}
`

func preparePrivateDeferParameterModule(t *testing.T, root string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(root, "ops"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":     "module defer-parameter-context.test\n\ngo 1.23\n\nrequire example.com/defer-parameter v0.0.0\nreplace example.com/defer-parameter => ./ops\n",
		"ops/go.mod": "module example.com/defer-parameter\n\ngo 1.23\n",
		"ops/api.go": "package ops\n" + privateDeferParameterAPI,
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUpstreamGo123DeferParameterContextTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream:  "check/stmt0.go",
		topic:     "generic defer with inaccessible parameter types",
		goSetup:   privateDeferParameterAPI + "\nvar n,shift int\nfunc note(int){}\n",
		kmSetup:   "import go ops from \"example.com/defer-parameter\";\nlet n=1;let shift=0;function note(v:int):void{}",
		prepareKM: preparePrivateDeferParameterModule,
		cases: []upstreamGoTypeCase{
			{"ordinary defer with inferred callback", `defer Fixed(n,Item(n,note),1.0<<shift,Step,note)`, `defer ops.Fixed(n,ops.Item(n,note),1.0<<shift,ops.Step,note);`, "", ""},
			{"inferred type argument and private shift", `defer Fixed(n,Item(n,note),1.0<<shift,Step,note)`, `try{defer ops.Fixed(n,ops.Item(n,note),1.0<<shift,ops.Step,note);}finally{}`, "", ""},
			{"all type arguments explicit", `defer Fixed[int](n,Item(n,note),1<<shift,Step,note)`, `try{defer ops.Fixed<int>(n,ops.Item(n,note),1<<shift,ops.Step,note);}finally{}`, "", ""},
			{"partially specified type arguments and two results", `defer Prefix[int](n,n,Item(n,note),note)`, `try{defer ops.Prefix<int>(n,n,ops.Item(n,note),note);}finally{}`, "", ""},
			{"compile-time constant infers a public type", `defer Fixed(12,Item(n,note),1.0<<shift,Step,note)`, `try{defer ops.Fixed(12,ops.Item(n,note),1.0<<shift,ops.Step,note);}finally{}`, "", ""},
			{"negative integer fits private parameter", `defer Fixed(n,Missing(),-128<<shift,Step,note)`, `try{defer ops.Fixed(n,ops.Missing(),-128<<shift,ops.Step,note);}finally{}`, "", ""},
			{"nil interface remains distinct from a typed nil", `defer Many(n,note,Missing(),nil)`, `try{defer ops.Many(n,note,ops.Missing(),nil);}finally{}`, "", ""},
			{"multiple concrete variadic values", `defer Many(n,note,Item(1,note),Item(2,note),Missing())`, `try{defer ops.Many(n,note,ops.Item(1,note),ops.Item(2,note),ops.Missing());}finally{}`, "", ""},
			{"empty variadic tail", `defer Many(n,note)`, `try{defer ops.Many(n,note);}finally{}`, "", ""},
			{"spread private interface slice", `defer Many(n,note,Items(n)...)`, `try{defer ops.Many(n,note,ops.Items(n)...);}finally{}`, "", ""},
			{"non-implementing concrete argument", `defer Fixed(n,n,1<<shift,Step,note) // want-error`, `try{defer ops.Fixed(n,n,1<<shift,ops.Step,note);}finally{} // want-error`, "missing method Count", "missing method Count"},
			{"incompatible callback bound", `defer Fixed(n,Missing(),1<<shift,Wrong,note) // want-error`, `try{defer ops.Fixed(n,ops.Missing(),1<<shift,ops.Wrong,note);}finally{} // want-error`, "does not satisfy", "private Go type"},
			{"left operand overflows private integer type", `defer Fixed(n,Missing(),128<<shift,Step,note) // want-error`, `try{defer ops.Fixed(n,ops.Missing(),128<<shift,ops.Step,note);}finally{} // want-error`, "overflows", "overflows"},
			{"variadic element type is checked", `defer Many(n,note,n) // want-error`, `try{defer ops.Many(n,note,n);}finally{} // want-error`, "missing method Count", "missing method Count"},
		},
	}})
}

func TestUpstreamGo123DeferParameterContextRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	preparePrivateDeferParameterModule(t, root)
	const source = `
import go ops from "example.com/defer-parameter";
export function Direct(n:int,shift:int,note:(event:int)=>void):void {
 defer ops.Fixed(n,ops.Item(n+1,note),1.0<<shift,ops.Step,note);
 note(n+2);
}
export function Deferred(n:int,shift:int,note:(event:int)=>void):void {
 let current=n;
 const next=():int=>{current++;note(current);return current;};
 defer ops.Many(n,note);
 try {
  defer ops.Prefix<int>(next(),next(),ops.Item(next(),note),note);
  defer ops.Many(n,note,ops.Item(next(),note),ops.Missing(),nil);
  defer ops.Many(n,note,ops.Items(next())...);
  defer ops.Fixed(next(),ops.Item(next(),note),1.0<<shift,ops.Step,note);
  note(n+100);
 } finally {note(n+200);}
 note(n+300);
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
	for _, name := range []string{"ops.view", "ops.item", "ops.digit"} {
		if bytes.Contains(generated, []byte(name)) {
			t.Fatalf("generated call spelled private Go type %s", name)
		}
	}
	const reference = `package reference
import ops "example.com/defer-parameter"
func shiftCount(n int) int {
 // Check the shift at its evaluation point, after enabling the source
 // argument callbacks. Go does not specify a shift's order relative to calls.
 _ = uint(1)<<n
 return n
}
func Direct(n,shift int,note func(int)){
 defer ops.Fixed(n,ops.Item(n+1,note),1.0<<shiftCount(shift),ops.Step,note)
 note(n+2)
}
func Deferred(n,shift int,note func(int)){
 current:=n
 next:=func()int{current++;note(current);return current}
 defer ops.Many(n,note)
 defer ops.Prefix[int](next(),next(),ops.Item(next(),note),note)
 defer ops.Many(n,note,ops.Item(next(),note),ops.Missing(),nil)
 defer ops.Many(n,note,ops.Items(next())...)
 left:=true
 defer func(){if left{note(n+200)}}()
 defer ops.Fixed(next(),ops.Item(next(),note),1.0<<shiftCount(shift),ops.Step,note)
 note(n+100)
 note(n+200)
 left=false
 note(n+300)
}
`
	const comparison = `package captures_test
import (
 "fmt"
 "reflect"
 "testing"
 g "defer-parameter-context.test"
 r "defer-parameter-context.test/reference"
)
func trace(run func(int,int,func(int)),n,shift int)(events []int,cause string){
 defer func(){if value:=recover();value!=nil {cause=fmt.Sprint(value)}}()
 run(n,shift,func(v int){events=append(events,v)})
 return
}
func TestDeferred(t *testing.T){
 for _,n:=range []int{-21,0,13,62}{
  for _,shift:=range []int{-2,-1,0,1,6,7,8,15,62,63,64,65}{
   gt,gp:=trace(g.Direct,n,shift)
   wt,wp:=trace(r.Direct,n,shift)
   if gp!=wp || !reflect.DeepEqual(gt,wt){
    t.Errorf("plain n=%d shift=%d: %v (%q), want %v (%q)",n,shift,gt,gp,wt,wp)
   }
   gt,gp=trace(g.Deferred,n,shift)
   wt,wp=trace(r.Deferred,n,shift)
   if gp!=wp || !reflect.DeepEqual(gt,wt){
    t.Errorf("try n=%d shift=%d: %v (%q), want %v (%q)",n,shift,gt,gp,wt,wp)
   }
  }
 }
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "defer-parameter-context.test", generated, reference, comparison, nil, nil)
}

package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const deferInterfaceAPI = `
type digit int8
type Reading interface { Value() int }
type reading struct { n int }
func (r *reading) Value() int {
 if r == nil { return -1 }
 return r.n
}
func Read(n int) *reading { return &reading{n} }
func Missing() *reading { return nil }
func Seed() digit { return 3 }
func Increment[T ~int8](n T) T { return n+1 }
func Payload(v any) int {
 switch x := v.(type) {
 case int: return x
 case digit: return 100+int(x)
 case *reading: return 200+x.Value()
 case nil: return 300
 }
 panic("unexpected dynamic value")
}
func Fixed[T ~int8](before any,seed,value T,after any,note func(int)) int {
 n := Payload(before)+int(seed)+int(value)+Payload(after)
 note(n)
 return n
}
func Named[T ~int8](seed T,v Reading,note func(int)) { note(int(seed)+v.Value()) }
func Anonymous[T ~int8](seed T,v interface{Value() int},note func(int)){note(int(seed)+v.Value())}
func Many[T ~int8](seed T,note func(int),values ...any) {
 note(int(seed))
 for _,v := range values { note(Payload(v)) }
}
func Pack(n int) []any { return []any{n,Missing(),nil} }
func Prefix[A ~int,B ~int8](a A,b B,v any,note func(int)) { note(int(a)+int(b)+Payload(v)) }
func WithCallback[T ~int8](seed T,v any,step func(T)T,note func(int)) {
 note(int(step(seed))+Payload(v))
}
`

func prepareGenericDeferInterfaceModule(t *testing.T, root string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(root, "ops"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":     "module defer-interfaces.test\n\ngo 1.23\n\nrequire example.com/defer-ops v0.0.0\nreplace example.com/defer-ops => ./ops\n",
		"ops/go.mod": "module example.com/defer-ops\n\ngo 1.23\n",
		"ops/api.go": "package ops\n" + deferInterfaceAPI,
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUpstreamGo123GenericDeferInterfaceTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream:  "check/stmt0.go",
		topic:     "interface assignment in generic deferred calls",
		goSetup:   deferInterfaceAPI + "\nvar n,shift int\nfunc note(int){}\n",
		kmSetup:   "import go ops from \"example.com/defer-ops\";\nlet n=3;let shift=2;function note(n:int):void{}",
		prepareKM: prepareGenericDeferInterfaceModule,
		cases: []upstreamGoTypeCase{
			{"plain defer with a private callback type", `defer WithCallback(Seed(),n,Increment,note)`, `defer ops.WithCallback(ops.Seed(),n,ops.Increment,note);`, "", ""},
			{"interfaces before and after a private shift", `defer Fixed(n,Seed(),1.0<<shift,n,note)`, `try{defer ops.Fixed(n,ops.Seed(),1.0<<shift,n,note);}finally{}`, "", ""},
			{"typed nil and nil", `defer Fixed(Missing(),Seed(),1<<shift,nil,note)`, `try{defer ops.Fixed(ops.Missing(),ops.Seed(),1<<shift,nil,note);}finally{}`, "", ""},
			{"named interface", `defer Named(Seed(),Read(n),note)`, `try{defer ops.Named(ops.Seed(),ops.Read(n),note);}finally{}`, "", ""},
			{"anonymous interface", `defer Anonymous(Seed(),Read(n),note)`, `try{defer ops.Anonymous(ops.Seed(),ops.Read(n),note);}finally{}`, "", ""},
			{"nonempty variadic tail", `defer Many(Seed(),note,n,Seed(),Missing(),nil)`, `try{defer ops.Many(ops.Seed(),note,n,ops.Seed(),ops.Missing(),nil);}finally{}`, "", ""},
			{"empty variadic tail", `defer Many(Seed(),note)`, `try{defer ops.Many(ops.Seed(),note);}finally{}`, "", ""},
			{"expanded interface slice", `defer Many(Seed(),note,Pack(n)...)`, `try{defer ops.Many(ops.Seed(),note,ops.Pack(n)...);}finally{}`, "", ""},
			{"partial explicit type arguments", `defer Prefix[int](n,Seed(),n,note)`, `try{defer ops.Prefix<int>(n,ops.Seed(),n,note);}finally{}`, "", ""},
			{"interface assignment and private callback inference", `defer WithCallback(Seed(),n,Increment,note)`, `try{defer ops.WithCallback(ops.Seed(),n,ops.Increment,note);}finally{}`, "", ""},
			{"private shift overflow", `defer Fixed(n,Seed(),128<<shift,n,note) // want-error`, `try{defer ops.Fixed(n,ops.Seed(),128<<shift,n,note);}finally{} // want-error`, "overflows", "overflows"},
			{"concrete type lacks the interface method", `defer Named(Seed(),n,note) // want-error`, `try{defer ops.Named(ops.Seed(),n,note);}finally{} // want-error`, "missing method Value", "missing method Value"},
			{"expanded concrete slice cannot supply interface elements", `a:=[]int{n};defer Many(Seed(),note,a...) // want-error`, `const a:int[]=[n];try{defer ops.Many(ops.Seed(),note,a...);}finally{} // want-error`, "cannot use", "cannot use"},
		},
	}})
}

func TestUpstreamGo123GenericDeferInterfaceRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	prepareGenericDeferInterfaceModule(t, root)
	const source = `
import go ops from "example.com/defer-ops";
export function Run(n:int,shift:int,note:(n:int)=>void):void {
 let current=n;
 const next=():int=>{note(current);current++;return current;};
 defer ops.Many(ops.Seed(),note);
 try {
  defer ops.Named(ops.Seed(),ops.Missing(),note);
  defer ops.Anonymous(ops.Seed(),ops.Read(next()),note);
  defer ops.Many(ops.Seed(),note,ops.Pack(next())...);
  defer ops.Many(ops.Seed(),note,next(),ops.Seed(),ops.Missing(),nil);
  defer ops.Prefix<int>(n,ops.Seed(),next(),note);
  defer ops.WithCallback(ops.Seed(),next(),ops.Increment,note);
  defer ops.Fixed(next(),ops.Seed(),1.0<<shift,next(),note);
  note(10);
 } finally {note(20);}
 note(30);
}
`
	entry := []string{filepath.Join(root, "entry.km")}
	if err := os.WriteFile(entry[0], []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo(entry, "defers")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	mapped, diagnostics, err := EmitGoWithSourceMap(entry, "defers")
	if err != nil || len(diagnostics) != 0 || !bytes.Equal(mapped.GoSource, generated) {
		t.Fatalf("source-mapped emit: %v %v", err, diagnostics)
	}
	if bytes.Contains(generated, []byte("ops.digit")) || bytes.Contains(generated, []byte("ops.reading")) {
		t.Fatal("defer capture used a private Go name")
	}
	const reference = `package reference
import ops "example.com/defer-ops"
func shiftCount(n int) int {
 // Explicitly sequence a negative count before the next callback.
 // Go does not order a shift itself relative to a later call.
 _ = uint(1)<<n
 return n
}
func Run(n,shift int,note func(int)){
 current:=n
 next:=func()int{note(current);current++;return current}
 defer ops.Many(ops.Seed(),note)
 defer ops.Named(ops.Seed(),ops.Missing(),note)
 defer ops.Anonymous(ops.Seed(),ops.Read(next()),note)
 defer ops.Many(ops.Seed(),note,ops.Pack(next())...)
 defer ops.Many(ops.Seed(),note,next(),ops.Seed(),ops.Missing(),nil)
 defer ops.Prefix[int](n,ops.Seed(),next(),note)
 defer ops.WithCallback(ops.Seed(),next(),ops.Increment,note)
 // The source finally executes on either normal completion or an argument panic.
 active:=true
 defer func(){if active{note(20)}}()
 defer ops.Fixed(next(),ops.Seed(),1.0<<shiftCount(shift),next(),note)
 // On the success path, finally precedes ordinary function exit.
 note(10)
 note(20)
 active=false
 note(30)
}
`
	const comparison = `package defers_test
import (
 "fmt"
 "reflect"
 "testing"
 g "defer-interfaces.test"
 r "defer-interfaces.test/reference"
)
func record(run func(int,int,func(int)),n,shift int)(events []int, failure string){
 defer func(){if value:=recover();value!=nil{failure=fmt.Sprint(value)}}()
 run(n,shift,func(i int){events=append(events,i)})
 return
}
func TestRun(t *testing.T){
 for _,n:=range []int{-9,0,3,30}{
  for _,shift:=range []int{-2,-1,0,1,6,7,8,15,63,64,65}{
   got,problem:=record(g.Run,n,shift)
   want,cause:=record(r.Run,n,shift)
   if problem!=cause || !reflect.DeepEqual(got,want){
    t.Errorf("n=%d shift=%d: got %v (%q), want %v (%q)",n,shift,got,problem,want,cause)
   }
  }
 }
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "defer-interfaces.test", generated, reference, comparison, nil, nil)
}

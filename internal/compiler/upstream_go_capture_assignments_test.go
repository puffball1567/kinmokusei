package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const goCaptureAssignmentAPI = `
type amount int8
type Slice []int
type OtherSlice []int
type Table map[int]int
type Array [2]int
type Duplex chan int
type Apply func(int) int

func Seed(n int) amount { return amount(n) }
func Int(n amount) int { return int(n) }
func Values(n int) Slice { return Slice{n,n+1} }
func Map(n int) Table { return Table{1:n} }
func Pair(n int) Array { return Array{n,n+1} }
func Channel() Duplex { return make(Duplex,1) }
func Scale(n int) Apply { return func(v int) int { return n*v } }
func Next[T ~int8](n T) T { return n+1 }

func Change[T ~int8](n T, xs []int, table map[int]int, out chan<- int) T {
 xs[0] += int(n)
 table[1] += xs[0]
 out <- table[1]
 return T(xs[0]+table[1])
}
func Inputs(n int, xs Slice, table Table, out Duplex, note func(int)) (amount,Slice,Table,Duplex) {
 note(1)
 return Seed(n),xs,table,out
}
func From[T ~int8](n T, in <-chan int) T { return n+T(<-in) }
func Named[T ~int8](n T, xs Slice) T { return n+T(len(xs)) }
func WithArray[T ~int8](n T, a [2]int) T { return n+T(a[0]+a[1]) }
func WithFunction[T ~int8](n T, apply func(int)int) T { return T(apply(int(n))) }
func Sum[T ~int8](n T, xs ...int) T {
 for _,x := range xs { n+=T(x) }
 return n
}
func Join[T ~int8](n T, slices ...[]int) T {
 for _,s := range slices { n+=T(s[0]) }
 return n
}
func JoinInputs(n int) (amount,Slice,Slice) { return Seed(n),Values(n+1),Values(n+2) }
func Deferred[T ~int8](n T, xs []int, snapshot [2]int, next func(T)T, note func(int)) {
 note(int(next(n)))
 note(xs[0])
 note(snapshot[0])
}
`

func prepareGoCaptureAssignmentModule(t *testing.T, root string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(root, "ops"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":     "module capture-assignments.test\n\ngo 1.23\n\nrequire example.com/capture-assignments v0.0.0\nreplace example.com/capture-assignments => ./ops\n",
		"ops/go.mod": "module example.com/capture-assignments\n\ngo 1.23\n",
		"ops/api.go": "package ops\n" + goCaptureAssignmentAPI,
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUpstreamGo123CaptureAssignmentsTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream:  "check/expr3.go",
		topic:     "Go assignment conversions at Task launch and defer registration",
		goSetup:   goCaptureAssignmentAPI + "\nvar n int\nfunc note(int){}\n",
		kmSetup:   "import go ops from \"example.com/capture-assignments\";\nlet n=1;function note(v:int):void{}",
		prepareKM: prepareGoCaptureAssignmentModule,
		cases: []upstreamGoTypeCase{
			{"ordinary call control", `go Change(Seed(n),Values(n),Map(n),Channel())`, `go ops.Change(ops.Seed(n),ops.Values(n),ops.Map(n),ops.Channel());`, "", ""},
			{"typed slice, map and channel", `go Change(Seed(n),Values(n),Map(n),Channel())`, `_=await go ops.Change(ops.Seed(n),ops.Values(n),ops.Map(n),ops.Channel());`, "", ""},
			{"typed conversions inside forwarded results", `go Change(Inputs(n,Values(n),Map(n),Channel(),note))`, `_=await go ops.Change(ops.Inputs(n,ops.Values(n),ops.Map(n),ops.Channel(),note));`, "", ""},
			{"receive direction from a named channel", `go From(Seed(n),Channel())`, `_=await go ops.From(ops.Seed(n),ops.Channel());`, "", ""},
			{"unnamed slice to named parameter", `go Named(Seed(n),[]int{n})`, `const v:int[]=[n];_=await go ops.Named(ops.Seed(n),v);`, "", ""},
			{"named fixed array", `go WithArray(Seed(n),Pair(n))`, `_=await go ops.WithArray(ops.Seed(n),ops.Pair(n));`, "", ""},
			{"defined function value", `go WithFunction(Seed(n),Scale(n))`, `_=await go ops.WithFunction(ops.Seed(n),ops.Scale(n));`, "", ""},
			{"spread a named slice", `go Sum(Seed(n),Values(n)...)`, `_=await go ops.Sum(ops.Seed(n),ops.Values(n)...);`, "", ""},
			{"forward named variadic slice elements", `go Join(JoinInputs(n))`, `_=await go ops.Join(ops.JoinInputs(n));`, "", ""},
			{"defer generic callback with named slice and array", `defer Deferred(Seed(n),Values(n),Pair(n),Next,note)`, `try{defer ops.Deferred(ops.Seed(n),ops.Values(n),ops.Pair(n),ops.Next,note);}finally{}`, "", ""},
			{"defer with spread", `defer Sum(Seed(n),Values(n)...)`, `try{defer ops.Sum(ops.Seed(n),ops.Values(n)...);}finally{}`, "", ""},
			{"defer with forwarded results", `defer Change(Inputs(n,Values(n),Map(n),Channel(),note))`, `try{defer ops.Change(ops.Inputs(n,ops.Values(n),ops.Map(n),ops.Channel(),note));}finally{}`, "", ""},
			{"distinct names forbid implicit assignment", `var s OtherSlice;go Named(Seed(n),s) // want-error`, `const s=ops.OtherSlice([n]);_=await go ops.Named(ops.Seed(n),s); // want-error`, "cannot use", "cannot use"},
			{"send-only channel cannot become receive-only", `var out chan<- int;go From(Seed(n),out) // want-error`, `const out:GoSendChannel<int>=ops.Channel();_=await go ops.From(ops.Seed(n),out); // want-error`, "cannot use", "cannot use"},
			{"slice element conversion is not implicit", `var xs []int8;go Join(Seed(n),xs) // want-error`, `const xs:int8[]=[];_=await go ops.Join(ops.Seed(n),xs); // want-error`, "cannot use", "cannot use"},
		},
	}})
}

func TestUpstreamGo123CaptureAssignmentsRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	prepareGoCaptureAssignmentModule(t, root)
	const source = `
import go ops from "example.com/capture-assignments";
export function Concurrent(n:int,note:(event:int)=>void):[7]int {
 const xs=ops.Values(n);
 const table=ops.Map(n);
 const out=ops.Channel();
 const direct=go ops.Change(ops.Seed(n),xs,table,out);
 const a=ops.Int(await direct);
 const first=<-out;
 const next=go ops.Change(ops.Inputs(n+1,xs,table,out,note));
 const b=ops.Int(await next);
 const second=<-out;
 const sum=go ops.Sum(ops.Seed(n),xs...);
 const c=ops.Int(await sum);
 const joined=go ops.Join(ops.JoinInputs(n));
 const d=ops.Int(await joined);
 out<-42;
 const receive=go ops.From(ops.Seed(n),out);
 return [a,first,b,second,c,d,ops.Int(await receive)];
}
export function Deferred(n:int,note:(event:int)=>void):void {
 let xs=ops.Values(n);
 let value=ops.Pair(n);
 try {
  defer ops.Deferred(ops.Seed(n),xs,value,ops.Next,note);
  xs[0]=n+10;
  value[0]=n+20;
  xs=ops.Values(n+30);
  note(xs[0]);
 } finally {note(n+40);}
 note(value[0]);
}
`
	entry := []string{filepath.Join(root, "entry.km")}
	if err := os.WriteFile(entry[0], []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo(entry, "capture")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	mapped, diagnostics, err := EmitGoWithSourceMap(entry, "capture")
	if err != nil || len(diagnostics) != 0 || !bytes.Equal(mapped.GoSource, generated) {
		t.Fatalf("source-mapped emit: %v %v", err, diagnostics)
	}
	if bytes.Contains(generated, []byte("ops.amount")) {
		t.Fatal("capture named a private Go type")
	}
	const reference = `package reference
import ops "example.com/capture-assignments"
func change(n int,xs []int,table map[int]int,out chan<- int)<-chan int {
 done:=make(chan int,1)
 go func(){done<-ops.Int(ops.Change(ops.Seed(n),xs,table,out))}()
 return done
}
func Concurrent(n int,note func(int))[7]int {
 xs,table,out:=ops.Values(n),ops.Map(n),ops.Channel()
 n0:=ops.Seed(n)
 a:=<-change(n,xs,table,out)
 first:=<-out
 v,s,m,ch:=ops.Inputs(n+1,xs,table,out,note)
 b:=<-change(ops.Int(v),s,m,ch)
 second:=<-out
 done:=make(chan int,1)
 go func(xs []int){done<-ops.Int(ops.Sum(n0,xs...))}(xs)
 c:=<-done
 u,x,y:=ops.JoinInputs(n)
 go func(x,y []int){done<-ops.Int(ops.Join(u,x,y))}(x,y)
 d:=<-done
 out<-42
 go func(in <-chan int){done<-ops.Int(ops.From(n0,in))}(out)
 return [7]int{a,first,b,second,c,d,<-done}
}
func Deferred(n int,note func(int)){
 xs,value:=ops.Values(n),ops.Pair(n)
 defer ops.Deferred(ops.Seed(n),xs,value,ops.Next,note)
 xs[0]=n+10
 value[0]=n+20
 xs=ops.Values(n+30)
 note(xs[0])
 note(n+40)
 note(value[0])
}
`
	const comparison = `package capture_test
import (
 "reflect"
 "testing"
 g "capture-assignments.test"
 r "capture-assignments.test/reference"
)
func TestCapture(t *testing.T){
 for n:=-33;n<=33;n++{
  var got,want []int
  gv:=g.Concurrent(n,func(v int){got=append(got,v)})
  wv:=r.Concurrent(n,func(v int){want=append(want,v)})
  if gv!=wv || !reflect.DeepEqual(got,want){t.Errorf("task n=%d: %v %v, want %v %v",n,gv,got,wv,want)}
  got,want=nil,nil
  g.Deferred(n,func(v int){got=append(got,v)})
  r.Deferred(n,func(v int){want=append(want,v)})
  if !reflect.DeepEqual(got,want){t.Errorf("defer n=%d: %v, want %v",n,got,want)}
 }
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "capture-assignments.test", generated, reference, comparison, nil, nil)
}

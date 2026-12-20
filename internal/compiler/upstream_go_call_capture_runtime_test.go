package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpstreamGo123ContextualCallCapturesRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "native"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":        "module contextual-captures.test\n\ngo 1.23\n\nrequire example.com/capturefixture v0.0.0\nreplace example.com/capturefixture => ./native\n",
		"native/go.mod": "module example.com/capturefixture\n\ngo 1.23\n",
		"native/capture.go": `package capturefixture
type hiddenFlag bool
func Flag(mark bool) hiddenFlag {return hiddenFlag(mark)}
func Bias(n int) int {return n+40}
func Score(mark hiddenFlag,n int) int {if mark{return 100+n};return n}
func Generic[T ~bool](seed,value T,n int) int {return Score(hiddenFlag(seed&&value),n)}
func Report(visit func(int),marks ...hiddenFlag){for _,mark:=range marks{visit(Score(mark,30))}}
func Send(out chan<- int,mark hiddenFlag){out<-Score(mark,60)}
func Map() map[hiddenFlag]int {return map[hiddenFlag]int{false:7,true:9}}
`,
		"entry.km": `
import go __kinmokuseiDeferCapture0 from "example.com/capturefixture";
type Flag=distinct boolean;
constraint Flags=~boolean;

function score(mark:Flag,n:int):int {if(mark){return 100+n;}return n;}
function generic<T extends Flags>(seed:T,value:T,n:int):int {return score(Flag(seed&&value),n);}

export function Deferred(initial:int,limit:int,shift:uint,visit:(n:int)=>void):void {
  let current=initial;
  const flip=():int=>{visit(1);current=-current;return current+9;};
  const report=(mark:Flag,n:int):void=>{visit(score(mark,n));};
  const table=__kinmokuseiDeferCapture0.Map();
  const observe=():void=>{visit(len(table));};
  defer observe();
  defer report(current<limit,flip());
  try {
    defer report(!(current<limit),__kinmokuseiDeferCapture0.Bias(current));
    defer __kinmokuseiDeferCapture0.Report(visit,current<limit,!(current<limit));
    defer __kinmokuseiDeferCapture0.Report(visit,(1<<shift)===uint64(1));
    defer delete(table,(current<limit)&&(initial!==0));
    current=initial+5;
    visit(2);
  } finally {visit(3);}
  visit(4);
}

export function Concurrent(initial:int,limit:int,visit:(n:int)=>void):[4]int {
  let current=initial;
  const flip=():int=>{visit(1);current=-current;return current+9;};
  const a=go __kinmokuseiDeferCapture0.Score(current<limit,flip());
  const first=await a;
  current=initial;
  const b=go __kinmokuseiDeferCapture0.Generic(__kinmokuseiDeferCapture0.Flag(true),!(current<limit),flip());
  const second=await b;
  current=initial;
  const enabled:Flag=true;
  const c=go generic(enabled,current<limit,flip());
  const third=await c;
  const out=goChannel<int>(1);
  go __kinmokuseiDeferCapture0.Send(out,current<limit);
  const fourth=<-out;
  return [first,second,third,fourth];
}
`,
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	generated, diagnostics, err := EmitGo([]string{filepath.Join(root, "entry.km")}, "captures")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit captured boolean arguments: %v %v", err, diagnostics)
	}
	if strings.Contains(string(generated), ".hiddenFlag") {
		t.Fatal("generated capture named the private Go boolean type")
	}

	const reference = `package reference
import native "example.com/capturefixture"
type Flag bool
func score(mark Flag,n int)int{if mark{return 100+n};return n}
func generic[T ~bool](seed,value T,n int)int{return score(Flag(seed&&value),n)}

func Deferred(initial,limit int,shift uint,visit func(int)){
  current:=initial
  flip:=func()int{visit(1);current=-current;return current+9}
  report:=func(mark Flag,n int){visit(score(mark,n))}
  table:=native.Map()
  defer func(){visit(len(table))}()
  mark:=Flag(current<limit)
  defer report(mark,flip())
  defer report(!(current<limit),native.Bias(current))
  defer native.Report(visit,current<limit,!(current<limit))
  defer native.Report(visit,(1<<shift)==uint64(1))
  defer delete(table,(current<limit)&&(initial!=0))
  current=initial+5
  visit(2)
  visit(3)
  visit(4)
}

func task(run func()int)int{
  out:=make(chan int,1)
  go func(){out<-run()}()
  return <-out
}
func Concurrent(initial,limit int,visit func(int))[4]int{
  current:=initial
  flip:=func()int{visit(1);current=-current;return current+9}
  mark,n:=native.Flag(current<limit),flip()
  first:=task(func()int{return native.Score(mark,n)})
  current=initial
  seed,mark,n:=native.Flag(true),native.Flag(!(current<limit)),flip()
  second:=task(func()int{return native.Generic(seed,mark,n)})
  current=initial
  // Save the earlier read before the later argument changes current.
  ready:=Flag(current<limit)
  n=flip()
  third:=task(func()int{return generic(Flag(true),ready,n)})
  out:=make(chan int,1)
  go native.Send(out,current<limit)
  return [4]int{first,second,third,<-out}
}
`
	const comparison = `package captures_test

import(
 "reflect"
 "testing"
 g "contextual-captures.test"
 r "contextual-captures.test/reference"
)
func TestDeferred(t *testing.T){
 for _,initial:=range []int{-5,0,5}{
  for _,limit:=range []int{-5,-1,0,7}{
   for _,shift:=range []uint{0,1,63,64,65}{
    var got,want []int
    g.Deferred(initial,limit,shift,func(n int){got=append(got,n)})
    r.Deferred(initial,limit,shift,func(n int){want=append(want,n)})
    if !reflect.DeepEqual(got,want){t.Errorf("initial %d limit %d shift %d: %v != %v",initial,limit,shift,got,want)}
   }
  }
 }
}
func TestConcurrent(t *testing.T){
 for _,initial:=range []int{-5,0,5}{
  for _,limit:=range []int{-5,-1,0,7}{
   var gt,rt []int
   got:=g.Concurrent(initial,limit,func(n int){gt=append(gt,n)})
   want:=r.Concurrent(initial,limit,func(n int){rt=append(rt,n)})
   if got!=want||!reflect.DeepEqual(gt,rt){t.Errorf("initial %d limit %d: %v %v != %v %v",initial,limit,got,gt,want,rt)}
  }
 }
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "contextual-captures.test", generated, reference, comparison, nil, nil)
}

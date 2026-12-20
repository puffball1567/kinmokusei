package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123PrivateTaskShiftRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	preparePrivateTaskShiftModule(t, root)
	entry := filepath.Join(root, "entry.km")
	const source = `
import go ops from "example.com/task-shift-ops";

export function Run(count:int, mode:int, log:int[]):int {
  const read=():int=>{log[0]=10*log[0]+1;return count;};
  const later=():int=>{log[0]=10*log[0]+2;return 17;};
  const job=go ops.Now(log,1.0<<read(),later(),mode);
  log[1]=1;
  const result=await job;
  log[1]=2;
  return result;
}

export function Forms(count:int, visit:(event:int)=>void):[9]int {
  const bits=():int=>{visit(1);return count;};
  const receiver=():ops.Counter=>{visit(3);return ops.Counter{Seed:13};};
  const found=go ops.ObservedFactory(9,visit)(1.0<<bits());
  const first=await found;
  const method=go receiver().Add(1<<bits());
  const second=await method;
  const listed=go ops.Join(1<<bits(),2<<bits(),3);
  const third=await listed;
  const spread=go ops.Join(1<<bits(),ops.Tail()...);
  const fourth=await spread;
  const bound=go ops.WithCallback(1.0<<bits(),ops.Step);
  const fifth=await bound;
  const f=ops.CallbackFirst;
  const prefix=go f(ops.Step,1<<bits());
  const sixth=await prefix;
  const output=goChannel<int>(1);
  const sent=go ops.Send(output,1<<bits());
  await sent;
  const seventh=<-output;
  const boxed=go ops.ValueWithAny(1<<bits(),19);
  const eighth=await boxed;
  const packed=go ops.Hidden(1<<bits());
  return [first,second,third,fourth,fifth,sixth,seventh,eighth,ops.Value(await packed)];
}

export function Wide(count:int):uint64 {
  const job=go ops.Wide((1<<63)<<count);
  return await job;
}
`
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{entry}, "privateshifts")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit Task shifts: %v %v", err, diagnostics)
	}
	mapped, diagnostics, err := EmitGoWithSourceMap([]string{entry}, "privateshifts")
	if err != nil || len(diagnostics) != 0 || !bytes.Equal(mapped.GoSource, generated) || len(mapped.SourceMap.Mappings) == 0 {
		t.Fatalf("mapped emission: %v %v", err, diagnostics)
	}
	for _, name := range [][]byte{[]byte(".digits"), []byte(".wide")} {
		if bytes.Contains(generated, name) {
			t.Fatalf("generated code names an inaccessible Go type %q", name)
		}
	}

	const reference = `package reference
import ops "example.com/task-shift-ops"

type number int8
type outcome struct { n int; failure any }

func work(out chan<- outcome,log []int,n number,tail,mode int){
 var result outcome
 defer func(){result.failure=recover();out<-result}()
 log[2]=int(n)
 if mode==1{panic(int(n))}
 log[3]=tail
 result.n=int(n)+tail
}
func Run(count,mode int,log []int)int{
 out:=make(chan outcome,1)
 read:=func()int{log[0]=10*log[0]+1;return count}
 later:=func()int{log[0]=10*log[0]+2;return 17}
 // Evaluate the shift before the following argument, then launch.
 var shifted number=1.0<<read()
 go work(out,log,shifted,later(),mode)
 log[1]=1
 result:=<-out
 if result.failure!=nil{panic(result.failure)}
 log[1]=2
 return result.n
}

func Forms(count int,visit func(int))[9]int{
 bits:=func()int{visit(1);return count}
 factory:=func()func(number)int{visit(2);return func(n number)int{return 9+int(n)}}
 receiver:=func()ops.Counter{visit(3);return ops.Counter{Seed:13}}
 first:=factory()(1.0<<bits())
 second:=receiver().Add(1<<bits())
 third:=ops.Join(1<<bits(),2<<bits(),3)
 fourth:=ops.Join(1<<bits(),ops.Tail()...)
 fifth:=ops.WithCallback(1.0<<bits(),ops.Step)
 f:=ops.CallbackFirst
 sixth:=f(ops.Step,1<<bits())
 out:=make(chan int,1)
 go ops.Send(out,1<<bits())
 seventh:=<-out
 eighth:=ops.ValueWithAny(1<<bits(),19)
 ninth:=ops.Value(ops.Hidden(1<<bits()))
 return [9]int{first,second,third,fourth,fifth,sixth,seventh,eighth,ninth}
}

func Wide(count int)uint64{return ops.Wide((1<<63)<<count)}
`
	const comparison = `package privateshifts_test
import (
 "fmt"
 "reflect"
 "testing"
 g "private-task-shift.test"
 r "private-task-shift.test/reference"
)

type observation struct{ log [4]int; result int; failure string }
func observe(run func(int,int,[]int)int,count,mode int)(o observation){
 o.log=[4]int{0,0,999,999}
 defer func(){if failure:=recover();failure!=nil{o.failure=fmt.Sprint(failure)}}()
 o.result=run(count,mode,o.log[:])
 return
}

func TestPhases(t *testing.T){
 for _,count:=range []int{-2,-1,0,1,6,7,8,31,63,64}{
  for _,mode:=range []int{0,1}{
   got,want:=observe(g.Run,count,mode),observe(r.Run,count,mode)
   if got!=want{t.Errorf("count %d mode %d: %+v != %+v",count,mode,got,want)}
  }
 }
}

func TestFormsAndWidth(t *testing.T){
 for _,count:=range []int{0,1,6,7,8,31,63,64,65}{
  var generatedEvents,referenceEvents []int
  got:=g.Forms(count,func(event int){generatedEvents=append(generatedEvents,event)})
  want:=r.Forms(count,func(event int){referenceEvents=append(referenceEvents,event)})
  if got!=want||!reflect.DeepEqual(generatedEvents,referenceEvents){
   t.Errorf("count %d: %v %v != %v %v",count,got,generatedEvents,want,referenceEvents)
  }
  if got,want:=g.Wide(count),r.Wide(count);got!=want{
   t.Errorf("wide count %d: %d != %d",count,got,want)
  }
 }
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "private-task-shift.test", generated, reference, comparison, nil, nil)
}

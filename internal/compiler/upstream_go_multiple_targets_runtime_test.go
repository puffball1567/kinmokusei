package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123MultipleTargetsRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "stores.km")
	const input = `
struct Cell { public Value:int; }
struct Link { *Cell; }

function note(trace:*int,event:int):void { *trace=*trace*10+event; }

export function Store(output:*[3]int,trace:*int,mode:int,failure:int):void {
  const first=():int=>{note(trace,1);return 0;};
  const last=():int=>{note(trace,2);return failure;};
  const pair=():(int,int)=>{note(trace,3);return 17,20/(failure+1);};
  if(mode===0){ [output[first()],output[last()]]=pair();return; }
  if(mode===1){
    const ptr=():*int=>{note(trace,2);if(failure===1){return nil;}return &output[1];};
    [output[first()],*ptr()]=pair();
    return;
  }
  if(mode===2){
    let values:Map<int,int>={};
    if(failure===1){values=nil;}
    [output[first()],values[last()]]=pair();
    output[1]=values[0];
    return;
  }
  if(mode===3){
    let cell=Cell{Value:11};
    const receiver=():Link=>{note(trace,2);if(failure===1){return Link{Cell:nil};}return Link{Cell:&cell};};
    [output[first()],receiver().Value]=pair();
    output[1]=cell.Value;
    return;
  }
  [output[first()],output[first()]]=pair();
}

export function Replace(trace:*int):[5]int {
  const first=[11];
  const second=[13];
  const rows=[first];
  const index=():int=>{note(trace,1);return 0;};
  const replace=():int=>{note(trace,2);rows[0]=second;return 0;};
  const pair=():(int,int)=>{note(trace,3);return 17,19;};
  [rows[index()][replace()],second[0]]=pair();
  let i=0;
  let values:[2]int=[23,29];
  [i,values[i]]=pair();
  return [first[0],second[0],i,values[0],values[1]];
}

export function Receive(ch:GoReceiveChannel<int>,values:Map<int,int>, key:int):[4]int {
  let cell=Cell{Value:11};
  let open=false;
  [cell.Value,open]=<-ch;
  let result=0;
  let found=false;
  [result,found]=values[key];
  let flags=0;
  if(open){flags+=1;}
  if(found){flags+=2;}
  let i=0;
  const step=():(int,int)=>{return cell.Value+result,i+1;};
  for(;i<3;[values[key+1],i]=step()){}
  return [cell.Value,result,flags,values[key+1]];
}

class Base { constructor(public n:int){} }
class Child extends Base { constructor(n:int){ super(n); } }
class Holder {
  public first:Base;
  public second:Base;
  constructor() { [this.first,this.second]=children(); }
  public set value(n:int) { this.first=new Base(this.first.n*10+n); }
  public static set output(n:int) { staticOutput=n; }
}
let staticOutput=0;
function children():(Child,Child) { return new Child(2),new Child(3); }
export function Properties(trace:*int):[4]int {
  staticOutput=0;
  const holder=new Holder();
  const receiver=():Holder=>{note(trace,1);return holder;};
  const pair=():(int,int)=>{note(trace,2);return 5,7;};
  [receiver().value,receiver().value]=pair();
  const before=holder.first.n;
  [Holder.output,holder.second.n]=pair();
  return [before,holder.first.n,holder.second.n,staticOutput];
}
`
	if err := os.WriteFile(entry, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{entry}, "stores")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit multiple stores: %v %v", err, diagnostics)
	}

	const reference = `package reference

type cell struct{ value int }
type link struct{ *cell }
func note(trace *int,event int) { *trace=*trace*10+event }

func Store(output *[3]int,trace *int,mode,failure int) {
  first:=func()int{note(trace,1);return 0}
  last:=func()int{note(trace,2);return failure}
  pair:=func()(int,int){note(trace,3);return 17,20/(failure+1)}
  switch mode {
  case 0: output[first()],output[last()]=pair()
  case 1:
    ptr:=func()*int{note(trace,2);if failure==1{return nil};return &output[1]}
    output[first()],*ptr()=pair()
  case 2:
    values:=map[int]int{}
    if failure==1{values=nil}
    output[first()],values[last()]=pair()
    output[1]=values[0]
  case 3:
    value:=cell{11}
    receiver:=func()link{note(trace,2);if failure==1{return link{}};return link{&value}}
    output[first()],receiver().value=pair()
    output[1]=value.value
  default: output[first()],output[first()]=pair()
  }
}

func Replace(trace *int) [5]int {
  first,second:=[]int{11},[]int{13}
  rows:=[][]int{first}
  index:=func()int{note(trace,1);return 0}
  replace:=func()int{note(trace,2);rows[0]=second;return 0}
  pair:=func()(int,int){note(trace,3);return 17,19}
  rows[index()][replace()],second[0]=pair()
  i:=0
  values:=[2]int{23,29}
  i,values[i]=pair()
  return [5]int{first[0],second[0],i,values[0],values[1]}
}

func Receive(ch <-chan int, values map[int]int,key int) [4]int {
  c:=cell{11}
  var open,found bool
  var result int
  c.value,open=<-ch
  result,found=values[key]
  flags:=0
  if open{flags+=1}
  if found{flags+=2}
  i:=0
  step:=func()(int,int){return c.value+result,i+1}
  for ;i<3;values[key+1],i=step(){}
  return [4]int{c.value,result,flags,values[key+1]}
}

type holder struct{ first,second *cell }
func (h *holder) set(n int){h.first=&cell{h.first.value*10+n}}
func Properties(trace *int) [4]int {
  h:=&holder{&cell{2},&cell{3}}
  receiver:=func()*holder{note(trace,1);return h}
  pair:=func()(int,int){note(trace,2);return 5,7}
  first,second:=receiver(),receiver()
  a,b:=pair()
  first.set(a)
  second.set(b)
  before:=h.first.value
  output,n:=pair()
  h.second.value=n
  return [4]int{before,h.first.value,h.second.value,output}
}
`
	const comparison = `package stores_test
import (
  "testing"
  g "multiple-store-targets.test"
  r "multiple-store-targets.test/reference"
)

type observation struct{ values [3]int; trace int; failed bool }
func observe(store func(*[3]int,*int,int,int), mode,failure int)(o observation) {
  o.values=[3]int{11,13,15}
  defer func(){o.failed=recover()!=nil}()
  store(&o.values,&o.trace,mode,failure)
  return
}

func TestParallelWrites(t *testing.T){
  for mode:=0;mode<5;mode++{
    for _,failure:=range []int{-1,0,1,2,3}{
      got,want:=observe(g.Store,mode,failure),observe(r.Store,mode,failure)
      if got!=want{t.Errorf("mode %d failure %d: %+v != %+v",mode,failure,got,want)}
    }
  }
}
func TestTargetsAndProperties(t *testing.T){
  traceG,traceR:=0,0
  if got,want:=g.Replace(&traceG),r.Replace(&traceR);got!=want||traceG!=traceR{
    t.Errorf("replaced rows: %v (%d) != %v (%d)",got,traceG,want,traceR)
  }
  traceG,traceR=0,0
  if got,want:=g.Properties(&traceG),r.Properties(&traceR);got!=want||traceG!=traceR{
    t.Errorf("properties: %v (%d) != %v (%d)",got,traceG,want,traceR)
  }
}
func TestCheckedSourcesAndLoopPost(t *testing.T){
  makeInput:=func(open bool,value int) <-chan int {
    ch:=make(chan int,1)
    if open{ch<-value}else{close(ch)}
    return ch
  }
  for _,open:=range []bool{false,true}{
    for _,key:=range []int{0,1}{
      for _,value:=range []int{0,7,17}{
        mg,mr:=map[int]int{0:value},map[int]int{0:value}
        got,want:=g.Receive(makeInput(open,value),mg,key),r.Receive(makeInput(open,value),mr,key)
        if got!=want||mg[key+1]!=mr[key+1]{t.Errorf("receive %t %d %d: %v != %v",open,key,value,got,want)}
      }
    }
  }
}
`
	runGeneratedGoDifferentialTest(t, root, "multiple-store-targets.test", generated, reference, comparison)
}

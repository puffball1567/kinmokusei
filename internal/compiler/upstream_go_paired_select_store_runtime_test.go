package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123PairedSelectStoreRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "paired.km")
	const source = `
import go __kinmokuseiSelectValue0 from "strconv";
import go __kinmokuseiSelectBase0_0 from "strings";
import go __kinmokuseiSelectReceiver0 from "bytes";
import go __kinmokuseiSelectChecked0 from "math";

struct State { public Open:boolean; }
struct Item { public State:State; public Flags:[1]boolean; }
struct Counter { public Count:int; }
class Target {
  constructor(public count:int) {}
  public set value(n:int) { this.count=this.count*10+n; }
}

export function Store(input:GoReceiveChannel<int>, output:*int, rows:Item[], grid:*[1]Item, mode:int, offset:int, visit:(step:int)=>void):void {
  const channel=():GoReceiveChannel<int>=>{visit(1);return input;};
  const destination=():*int=>{visit(2);return output;};
  const index=():int=>{visit(3);return offset;};
  if(mode===0){
    select {
      case [*destination(),rows[index()].State.Open] = <-channel() { visit(4); }
      default { visit(5); }
    }
    return;
  }
  if(mode===1){
    select {
      case [*destination(),grid[index()].State.Open] = <-channel() { visit(4); }
      default { visit(5); }
    }
    return;
  }
  if(mode===3){
    select {
      case [*destination(),grid[0].Flags[index()]] = <-channel() { visit(4); }
      default { visit(5); }
    }
    return;
  }
  const cells=[Counter{Count:*output}];
  const finish=():void=>{*output=cells[0].Count;};
  defer finish();
  select {
    case [cells[index()].Count,rows[0].State.Open] = <-channel() { visit(4); }
    default { visit(5); }
  }
}

export function Aliases(input:GoReceiveChannel<int>):int {
  const values=[1];
  const flags=[false];
  select {
    case [values[0],flags[len(__kinmokuseiSelectValue0.Itoa(3))-1]] = <-input {
      if(flags[0]) { return len(__kinmokuseiSelectBase0_0.Repeat("x",values[0])); }
      return -1;
    }
    default { return 0; }
  }
}

export function Setter(input:GoReceiveChannel<int>):int {
  const target=new Target(1);
  const flags=[false];
  select {
    case [target.value,flags[0]] = <-input {
      if(flags[0]) { return target.count+__kinmokuseiSelectReceiver0.IndexByte([byte(120)],byte(120)); }
      return target.count;
    }
    default { return 0; }
  }
}

alias Callback=()=>int;
export function Checked(input:GoReceiveChannel<Callback>):int {
  let current:Callback=()=>41;
  let open=false;
  select {
    case [current,open] = <-input {
      if(open) { return current()+int(__kinmokuseiSelectChecked0.Abs(-2.0)); }
      return -1;
    }
    default { return 0; }
  }
}

interface Reader { function read():int; }
class Derived implements Reader {
  constructor(public n:int) {}
  public function read():int { return this.n; }
}
export function Upcast(n:int,state:int):int {
  const input=goChannel<Derived>(1);
  if(state===1){input <- new Derived(n);}
  if(state===2){closeGoChannel(input);}
  let current:Reader|null=null;
  let open=false;
  select {
    case [current,open] = <-input {
      if(open) { return current.read()+len(__kinmokuseiSelectValue0.Itoa(n)); }
      return -1;
    }
    default { return 0; }
  }
}
`
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{entry}, "paired")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit paired receive targets: %v %v", err, diagnostics)
	}

	const reference = `package reference

import ("strconv";"strings";"bytes";"math")
type state struct{ open bool }
type item struct{ state state; flags [1]bool }
type counter struct{ count int }

func Store(input <-chan int,output *int,rows []item,grid *[1]item,mode,offset int,visit func(int)){
  channel:=func()<-chan int{visit(1);return input}
  destination:=func()*int{visit(2);return output}
  index:=func()int{visit(3);return offset}
  switch mode {
  case 0:
    select {
    case *destination(),rows[index()].state.open=<-channel():visit(4)
    default:visit(5)
    }
  case 1:
    select {
    case *destination(),grid[index()].state.open=<-channel():visit(4)
    default:visit(5)
    }
  case 3:
    select {
    case *destination(),grid[0].flags[index()]=<-channel():visit(4)
    default:visit(5)
    }
  default:
    cells:=[]counter{{*output}}
    defer func(){*output=cells[0].count}()
    select {
    case cells[index()].count,rows[0].state.open=<-channel():visit(4)
    default:visit(5)
    }
  }
}
func RunStore(input <-chan int,output *int,useGrid bool,mode,offset int,visit func(int),save func(bool,bool)){
  rows:=[]item{{state{true},[1]bool{true}}}
  grid:=[1]item{{state{true},[1]bool{true}}}
  defer func(){save(rows[0].state.open,grid[0].state.open&&grid[0].flags[0])}()
  var ptr *[1]item
  if useGrid{ptr=&grid}
  Store(input,output,rows,ptr,mode,offset,visit)
}
func Aliases(input <-chan int) int {
  values,flags:=[]int{1},[]bool{false}
  select {
  case values[0],flags[len(strconv.Itoa(3))-1]=<-input:
    if flags[0]{return len(strings.Repeat("x",values[0]))}
    return -1
  default:return 0
  }
}
func Setter(input <-chan int) int {
  target:=1
  flags:=[]bool{false}
  select {
  case value,open:=<-input:
    target=target*10+value
    flags[0]=open
    if flags[0]{return target+bytes.IndexByte([]byte("x"),120)}
    return target
  default:return 0
  }
}
func Checked(input <-chan func()int)int{
 select {
 case current,open:=<-input:
   if !open{return -1}
   if current==nil{panic("nil callback")}
   return current()+int(math.Abs(-2))
 default:return 0
 }
}
type reader interface{read()int}
type derived struct{n int}
func(d *derived)read()int{return d.n}
func Upcast(n,state int)int{
 input:=make(chan *derived,1)
 if state==1{input<-&derived{n}}
 if state==2{close(input)}
 select {
 case value,open:=<-input:
   if !open{return -1}
   var current reader=value
   return current.read()+len(strconv.Itoa(n))
 default:return 0
 }
}
`
	const comparison = `package paired_test
import (
 "reflect"
 "testing"
 g "paired-select-store.test"
 r "paired-select-store.test/reference"
)

type result struct { trace []int; output,unread int; row,grid,failed bool }
func makeInput(state int) <-chan int {
 ch:=make(chan int,1)
 if state==1{ch<-47}
 if state==2{close(ch)}
 return ch
}
func observe(generated,present bool,mode,offset,state int)(res result){
 input:=makeInput(state)
 res.output=11
 visit:=func(step int){res.trace=append(res.trace,step)}
 save:=func(row,grid bool){res.row,res.grid=row,grid}
 defer func(){res.failed=recover()!=nil;res.unread=len(input)}()
 if generated{
  rows:=[]g.Item{{State:g.State{Open:true},Flags:[1]bool{true}}}
  grid:=[1]g.Item{{State:g.State{Open:true},Flags:[1]bool{true}}}
  defer func(){save(rows[0].State.Open,grid[0].State.Open&&grid[0].Flags[0])}()
  var ptr *[1]g.Item
  if present{ptr=&grid}
  g.Store(input,&res.output,rows,ptr,mode,offset,visit)
 }else{
  r.RunStore(input,&res.output,present,mode,offset,visit,save)
 }
 return
}
func TestStores(t *testing.T){
 for mode:=0;mode<4;mode++{for _,offset:=range []int{-1,0,1}{for state:=0;state<3;state++{for _,present:=range []bool{false,true}{
   got,want:=observe(true,present,mode,offset,state),observe(false,present,mode,offset,state)
   if !reflect.DeepEqual(got,want){t.Errorf("mode %d offset %d channel %d present %t: %+v != %+v",mode,offset,state,present,got,want)}
 }}}}
}
func TestNamesInTargetsAndBodies(t *testing.T){
 for state:=0;state<3;state++{
  if got,want:=g.Aliases(makeInput(state)),r.Aliases(makeInput(state));got!=want{t.Errorf("aliases state %d: %d != %d",state,got,want)}
  if got,want:=g.Setter(makeInput(state)),r.Setter(makeInput(state));got!=want{t.Errorf("setter state %d: %d != %d",state,got,want)}
  if got,want:=g.Upcast(47,state),r.Upcast(47,state);got!=want{t.Errorf("upcast state %d: %d != %d",state,got,want)}
 }
}
func TestValidationFlag(t *testing.T){
 observe:=func(run func(<-chan func()int)int,state int)(value int,failed bool){
  ch:=make(chan func()int,1)
  switch state{
   case 1:ch<-func()int{return 7}
   case 2:close(ch)
   case 3:ch<-nil
  }
  defer func(){failed=recover()!=nil}()
  value=run(ch)
  return
 }
 for state:=0;state<4;state++{
  got,gFailed:=observe(g.Checked,state)
  want,rFailed:=observe(r.Checked,state)
  if got!=want||gFailed!=rFailed{t.Errorf("checked state %d: (%d,%t) != (%d,%t)",state,got,gFailed,want,rFailed)}
 }
}
`
	runGeneratedGoDifferentialTest(t, root, "paired-select-store.test", generated, reference, comparison)
}

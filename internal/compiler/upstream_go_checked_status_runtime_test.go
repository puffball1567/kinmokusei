package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123CheckedStatusRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "native"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":        "module checked-status.test\n\ngo 1.23\n\nrequire example.com/status v0.0.0\nreplace example.com/status => ./native\n",
		"native/go.mod": "module example.com/status\n\ngo 1.23\n",
		"native/slot.go": `package status
type privateFlag bool
type Slot struct{ Ready privateFlag }
func New() *Slot { return &Slot{true} }
func Read(s *Slot) bool { return bool(s.Ready) }
`,
		"entry.km": `
import go native from "example.com/status";
export type Flag=distinct boolean;
constraint Flags=~boolean;
alias Callback=()=>int;

function bit(ok:boolean):int { if(ok){return 1;}return 0; }
class Holder {
  public active:Flag=true;
  constructor(private visit:(n:int)=>void) {}
  public set status(flag:Flag) { this.visit(4);this.active=flag; }
}

export function Lookup(values:Map<int,int>,key:int,input:interface{},visit:(n:int)=>void):[6]int {
  const target=new Holder(visit);
  let value=41;
  const source=():Map<int,int>=>{visit(1);return values;};
  const index=():int=>{visit(2);return key;};
  [value,target.status]=source()[index()];
  const load=():interface{}=>{visit(3);return input;};
  let detected=31;
  let ok:Flag=true;
  [detected,ok]=load() as? int;
  let boxed:interface{}=nil;
  [_,boxed]=values[key];
  const [_,inferred]=values[key];
  return [value,bit(boolean(target.active)),detected,bit(boolean(ok)),bit(boxed as! boolean),bit(inferred)];
}

export function Receive(input:GoReceiveChannel<int>,form:int,visit:(n:int)=>void):[2]int {
  let value=41;
  const source=():GoReceiveChannel<int>=>{visit(1);return input;};
  if(form===0){
    const target=native.New();
    select { case [value,target.Ready] = <-source() { visit(3); } default { visit(5); } }
    return [value,bit(native.Read(target))];
  }
  if(form===2){
    let open:Flag=false;
    [value,open]=<-source();
    visit(3);
    return [value,bit(boolean(open))];
  }
  const holder=new Holder(visit);
  const receiver=():Holder=>{visit(2);return holder;};
  select { case [value,receiver().status] = <-source() { visit(3); } default { visit(5); } }
  return [value,bit(boolean(holder.active))];
}

export function Guarded(input:interface{}):[2]int {
  let callback:Callback=()=>41;
  let ok:Flag=false;
  [callback,ok]=input as? Callback;
  let result=-1;
  if(ok){result=callback();}
  let present:Flag=false;
  [_,present]=input as? Callback;
  return [result,bit(boolean(present))];
}

export function CheckedReceive(input:GoReceiveChannel<Callback>):int {
  let callback:Callback=()=>41;
  let open:Flag=false;
  select {
    case [callback,open] = <-input { if(open){return callback();}return -1; }
    default { return -2; }
  }
}

export function Generic<T extends Flags>(input:GoReceiveChannel<int>):T {
  const output:T[]=[false];
  select { case [_,output[0]] = <-input {} default {} }
  return output[0];
}
`,
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	generated, diagnostics, err := EmitGo([]string{filepath.Join(root, "entry.km")}, "checkedstatus")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit checked statuses: %v %v", err, diagnostics)
	}

	const reference = `package reference

import native "example.com/status"
type Flag bool
func bit(value bool)int{if value{return 1};return 0}

func Lookup(values map[int]int,key int,input any,visit func(int)) [6]int {
  source:=func()map[int]int{visit(1);return values}
  index:=func()int{visit(2);return key}
  var active Flag
  value,active:=source()[index()]
  visit(4)
  load:=func()any{visit(3);return input}
  var ok Flag
  detected,ok:=load().(int)
  var boxed any
  _,boxed=values[key]
  _,inferred:=values[key]
  return [6]int{value,bit(bool(active)),detected,bit(bool(ok)),bit(boxed.(bool)),bit(inferred)}
}

func Receive(input <-chan int,form int,visit func(int)) [2]int {
  value:=41
  source:=func()<-chan int{visit(1);return input}
  if form==0{
    target:=native.New()
    select {case value,target.Ready=<-source():visit(3);default:visit(5)}
    return [2]int{value,bit(native.Read(target))}
  }
  if form==2{
    var open Flag
    value,open=<-source()
    visit(3)
    return [2]int{value,bit(bool(open))}
  }
  active:=Flag(true)
  receiver:=func()func(Flag){
    visit(2)
    return func(flag Flag){visit(4);active=flag}
  }
  select {
  case received,open:=<-source():
    store:=receiver()
    value=received
    store(open==true)
    visit(3)
  default:visit(5)
  }
  return [2]int{value,bit(bool(active))}
}

func Guarded(input any) [2]int {
  callback,ok:=input.(func()int)
  present:=ok&&callback!=nil
  if !present{return [2]int{-1,0}}
  return [2]int{callback(),1}
}

func CheckedReceive(input <-chan func()int)int{
  select {
  case callback,open:=<-input:
    if !open{return -1}
    if callback==nil{panic("nil callback")}
    return callback()
  default:return -2
  }
}

func Generic[T ~bool](input <-chan int)T{
  var output [1]T
  select {case _,output[0]=<-input:default:}
  return output[0]
}
`

	const comparison = `package checkedstatus_test

import (
  "reflect"
  "testing"
  g "checked-status.test"
  r "checked-status.test/reference"
)

func TestLookupAndAssertion(t *testing.T){
  for _,values:=range []map[int]int{nil,{}, {0:0,1:9}}{
    for _,key:=range []int{0,1,2}{
      for _,input:=range []any{nil,0,12,true}{
        var gotTrace,wantTrace []int
        got:=g.Lookup(values,key,input,func(n int){gotTrace=append(gotTrace,n)})
        want:=r.Lookup(values,key,input,func(n int){wantTrace=append(wantTrace,n)})
        if got!=want||!reflect.DeepEqual(gotTrace,wantTrace){
          t.Errorf("map %v key %d input %v: %v %v != %v %v",values,key,input,got,gotTrace,want,wantTrace)
        }
      }
    }
  }
}

func makeInput(state int) <-chan int {
  ch:=make(chan int,1)
  switch state{
  case 1:ch<-0
  case 2:ch<-29
  case 3:close(ch)
  case 4:ch<-29;close(ch)
  }
  return ch
}
func TestReceiveAndSelect(t *testing.T){
  for state:=0;state<5;state++{
    for form:=0;form<3;form++{
      if form==2&&state==0{continue}
      var gotTrace,wantTrace []int
      cg,cr:=makeInput(state),makeInput(state)
      got:=g.Receive(cg,form,func(n int){gotTrace=append(gotTrace,n)})
      want:=r.Receive(cr,form,func(n int){wantTrace=append(wantTrace,n)})
      if got!=want||len(cg)!=len(cr)||!reflect.DeepEqual(gotTrace,wantTrace){
        t.Errorf("state %d form %d: %v %v != %v %v",state,form,got,gotTrace,want,wantTrace)
      }
    }
    if g.Generic[g.Flag](makeInput(state))!=g.Flag(r.Generic[r.Flag](makeInput(state))){
      t.Errorf("generic flag differs with channel state %d",state)
    }
  }
}
func TestNonNullAssertionStatus(t *testing.T){
  for _,input:=range []any{nil,1,(func()int)(nil),func()int{return 0},func()int{return 19}}{
    if got,want:=g.Guarded(input),r.Guarded(input);got!=want{
      t.Errorf("input %T: %v != %v",input,got,want)
    }
  }
}
func TestStatusGuardsCheckedReceive(t *testing.T){
  observe:=func(run func(<-chan func()int)int,state int)(result int,panicked bool){
    input:=make(chan func()int,1)
    switch state{
    case 1:input<-func()int{return 23}
    case 2:close(input)
    case 3:input<-nil
    }
    defer func(){panicked=recover()!=nil}()
    result=run(input)
    return
  }
  for state:=0;state<4;state++{
    got,gPanicked:=observe(g.CheckedReceive,state)
    want,rPanicked:=observe(r.CheckedReceive,state)
    if got!=want||gPanicked!=rPanicked{t.Errorf("state %d: (%d,%t) != (%d,%t)",state,got,gPanicked,want,rPanicked)}
  }
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "checked-status.test", generated, reference, comparison, nil, nil)
}

package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123SingleSelectStoreRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "selected.km")
	const source = `
import go __kinmokuseiSelectValue0 from "strconv";
import go __kinmokuseiSelectBase0_0 from "strings";

struct Cell { public value:int; }
alias Row = [1]int;
alias RecordRow = [1]Cell;

function note(log:*int, event:int):void { *log=*log*10+event; }

export function Store(input:GoReceiveChannel<int>, form:int, missing:int, log:*int):int {
  const receive=():GoReceiveChannel<int>=>{note(log,1);return input;};
  const outer=():int=>{note(log,2);if(missing===2){return 1;}return 0;};
  const inner=():int=>{note(log,3);if(missing===3){return 1;}return 0;};
  if(form===0){
    let data:Row=[11];
    const pointer=():*Row=>{note(log,6);if(missing===1){return nil;}return &data;};
    select {
      case (*pointer())[outer()] = <-receive() { note(log,4); }
      default { note(log,5); }
    }
    return data[0];
  }
  if(form===1){
    let row=[11];
    let data=[row];
    if(missing===1){data=nil;}
    select {
      case data[outer()][inner()] = <-receive() { note(log,4); }
      default { note(log,5); }
    }
    return row[0];
  }
  if(form===2){
    let data:[1]RecordRow=[[Cell{value:11}]];
    const pointer=():*[1]RecordRow=>{note(log,6);if(missing===1){return nil;}return &data;};
    select {
      case (*pointer())[outer()][inner()].value = <-receive() { note(log,4); }
      default { note(log,5); }
    }
    return data[0][0].value;
  }
  let data:Map<int,int>={0:11};
  if(missing===1){data=nil;}
  select {
    case data[outer()] = <-receive() { note(log,4); }
    default { note(log,5); }
  }
  return data[0];
}

export function ReplaceRow(input:GoReceiveChannel<int>, log:*int):[2]int {
  const first=[11];
  const second=[13];
  const rows=[first];
  const outer=():int=>{note(log,1);return 0;};
  const inner=():int=>{note(log,2);rows[0]=second;return 0;};
  select { case rows[outer()][inner()] = <-input { note(log,3); } default { note(log,4); } }
  return [first[0],second[0]];
}

export function Aliases(input:GoReceiveChannel<int>):int {
  const values=[[0]];
  select {
    case values[0][len(__kinmokuseiSelectValue0.Itoa(7))-1] = <-input {
      return len(__kinmokuseiSelectBase0_0.Repeat("x",values[0][0]))+len(__kinmokuseiSelectValue0.Itoa(values[0][0]));
    }
    default { return -1; }
  }
}
`
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{entry}, "selected")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit select stores: %v %v", err, diagnostics)
	}

	const reference = `package reference

import ("strconv";"strings")

type cell struct { value int }
func note(log *int, event int){*log=*log*10+event}
func Store(input <-chan int, form,missing int, log *int) int {
  receive:=func()<-chan int{note(log,1);return input}
  outer:=func()int{note(log,2);if missing==2{return 1};return 0}
  inner:=func()int{note(log,3);if missing==3{return 1};return 0}
  switch form {
  case 0:
    data:=[1]int{11}
    pointer:=func()*[1]int{note(log,6);if missing==1{return nil};return &data}
    select {
    case (*pointer())[outer()] = <-receive(): note(log,4)
    default: note(log,5)
    }
    return data[0]
  case 1:
    row:=[]int{11}
    data:=[][]int{row}
    if missing==1{data=nil}
    select {
    case data[outer()][inner()] = <-receive(): note(log,4)
    default: note(log,5)
    }
    return row[0]
  case 2:
    data:=[1][1]cell{{{value:11}}}
    pointer:=func()*[1][1]cell{note(log,6);if missing==1{return nil};return &data}
    select {
    case (*pointer())[outer()][inner()].value = <-receive(): note(log,4)
    default: note(log,5)
    }
    return data[0][0].value
  }
  data:=map[int]int{0:11}
  if missing==1{data=nil}
  select {
  case data[outer()] = <-receive(): note(log,4)
  default: note(log,5)
  }
  return data[0]
}
func ReplaceRow(input <-chan int, log *int) [2]int {
  first,second:=[]int{11},[]int{13}
  rows:=[][]int{first}
  outer:=func()int{note(log,1);return 0}
  inner:=func()int{note(log,2);rows[0]=second;return 0}
  select {case rows[outer()][inner()] = <-input:note(log,3);default:note(log,4)}
  return [2]int{first[0],second[0]}
}
func Aliases(input <-chan int) int {
  values:=[][]int{{0}}
  select {
  case values[0][len(strconv.Itoa(7))-1] = <-input:
    return len(strings.Repeat("x",values[0][0]))+len(strconv.Itoa(values[0][0]))
  default:return -1
  }
}
`
	const comparison = `package selected_test

import (
  "fmt"
  "testing"
  g "single-select-store.test"
  r "single-select-store.test/reference"
)

func channel(state int) chan int {
  if state==0{return nil}
  input:=make(chan int,1)
  if state==2 || state==4{input<-7}
  if state>=3{close(input)}
  return input
}

type outcome struct { value, log, unread int; failure string }

func observe(run func(<-chan int,int,int,*int)int,state,form,missing int) (out outcome) {
  input:=channel(state)
  defer func(){if p:=recover();p!=nil{out.failure=fmt.Sprint(p)};out.unread=len(input)}()
  out.value=run(input,form,missing,&out.log)
  return
}

func TestStore(t *testing.T) {
  for state:=0;state<5;state++ {
    for form:=0;form<4;form++ {
      for missing:=0;missing<4;missing++ {
        got,want:=observe(g.Store,state,form,missing),observe(r.Store,state,form,missing)
        if got!=want { t.Errorf("store (%d,%d,%d): %+v != %+v",state,form,missing,got,want) }
      }
    }
    log,baseline:=0,0
    if got,want:=g.ReplaceRow(channel(state),&log),r.ReplaceRow(channel(state),&baseline); got!=want||log!=baseline {
      t.Errorf("replace row %d: (%v,%d) != (%v,%d)",state,got,log,want,baseline)
    }
    if got,want:=g.Aliases(channel(state)),r.Aliases(channel(state)); got!=want {
      t.Errorf("aliases %d: %d != %d",state,got,want)
    }
  }
}
`
	runGeneratedGoDifferentialTest(t, root, "single-select-store.test", generated, reference, comparison)
}

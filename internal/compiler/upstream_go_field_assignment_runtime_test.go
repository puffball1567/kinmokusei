package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123FieldAssignmentRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "fields.km")
	const source = `
import go image from "image";

struct Cell { public amount:int; }
struct Value { Cell; }
struct Link { *Cell; }
struct Chain { *Link; }
struct Foreign { *image.Point; }

export function Store(form:int, missing:int, divisor:int, trace:*int):int {
  let cell=Cell{amount:11};
  let point=image.Point{X:13,Y:0};
  const rhs=():int=>{*trace=*trace*10+2;return 70/divisor;};
  const target=():*Cell=>{
    *trace=*trace*10+1;
    if(missing!==0){return nil;}
    return &cell;
  };
  if(form===0){target().amount=rhs();return cell.amount;}
  if(form===1){(*target()).amount=rhs();return cell.amount;}
  if(form===2){
    const link=():Link=>Link{Cell:target()};
    link().amount=rhs();
    return cell.amount;
  }
  if(form===3 || form===7){
    let link=Link{Cell:&cell};
    if(missing===1){link.Cell=nil;}
    const chain=():Chain=>{
      *trace=*trace*10+1;
      if(missing===2){return Chain{Link:nil};}
      return Chain{Link:&link};
    };
    if(form===3){chain().amount=rhs();}
    else{chain().Link.Cell.amount=rhs();}
    return cell.amount;
  }
  if(form===4 || form===9){
    let value=Value{Cell:Cell{amount:11}};
    const pointer=():*Value=>{
      *trace=*trace*10+1;
      if(missing!==0){return nil;}
      return &value;
    };
    if(form===4){pointer().amount=rhs();}
    else{pointer().Cell.amount=rhs();}
    return value.amount;
  }
  if(form===8){
    let cells=[cell];
    if(missing===1){cells=nil;}
    const index=():int=>{*trace=*trace*10+1;if(missing===2){return 1;}return 0;};
    cells[index()].amount=rhs();
    return cells[0].amount;
  }
  if(form===10){
    let cells:[1][1]Cell=[[cell]];
    const row=():int=>{*trace=*trace*10+1;return missing;};
    const column=():int=>{*trace=*trace*10+2;return 0;};
    cells[row()][column()].amount=7;
    return cells[0][0].amount;
  }
  const imported=():*image.Point=>{
    *trace=*trace*10+1;
    if(missing!==0){return nil;}
    return &point;
  };
  if(form===5){imported().X=rhs();return point.X;}
  const foreign=():Foreign=>Foreign{Point:imported()};
  foreign().X=rhs();
  return point.X;
}

export function Snapshot(compound:boolean, trace:*int):int[] {
  let first=Cell{amount:11};
  let second=Cell{amount:13};
  let link=Link{Cell:&first};
  const target=():*Link=>{*trace=*trace*10+1;return &link;};
  const rhs=():int=>{
    *trace=*trace*10+2;
    link.Cell=&second;
    first.amount=21;
    return 7;
  };
  if(compound){target().amount+=rhs();}
  else{target().amount=rhs();}
  return [first.amount,second.amount];
}
`
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{entry}, "fieldstore")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit field stores: %v %v", err, diagnostics)
	}

	const reference = `package reference

import "image"

type cell struct{ amount int }
type value struct{ cell }
type link struct{ *cell }
type chain struct{ *link }
type foreign struct{ *image.Point }

func Store(form,missing,divisor int,trace *int) int {
  storage:=cell{amount:11}
  point:=image.Point{X:13}
  rhs:=func()int{*trace=*trace*10+2;return 70/divisor}
  target:=func()*cell{
    *trace=*trace*10+1
    if missing!=0{return nil}
    return &storage
  }
  switch form {
  case 0:
    target().amount=rhs()
    return storage.amount
  case 1:
    (*target()).amount=rhs()
    return storage.amount
  case 2:
    get:=func()link{return link{target()}}
    get().amount=rhs()
    return storage.amount
  case 3,7:
    node:=link{&storage}
    if missing==1{node.cell=nil}
    get:=func()chain{
      *trace=*trace*10+1
      if missing==2{return chain{}}
      return chain{&node}
    }
    if form==3{get().amount=rhs()}else{get().link.cell.amount=rhs()}
    return storage.amount
  case 4,9:
    v:=value{cell{amount:11}}
    get:=func()*value{
      *trace=*trace*10+1
      if missing!=0{return nil}
      return &v
    }
    if form==4{get().amount=rhs()}else{get().cell.amount=rhs()}
    return v.amount
  case 8:
    cells:=[]cell{storage}
    if missing==1{cells=nil}
    index:=func()int{*trace=*trace*10+1;if missing==2{return 1};return 0}
    cells[index()].amount=rhs()
    return cells[0].amount
  case 10:
    cells:=[1][1]cell{{storage}}
    row:=func()int{*trace=*trace*10+1;return missing}
    column:=func()int{*trace=*trace*10+2;return 0}
    cells[row()][column()].amount=7
    return cells[0][0].amount
  }
  imported:=func()*image.Point{
    *trace=*trace*10+1
    if missing!=0{return nil}
    return &point
  }
  if form==5 {
    imported().X=rhs()
  } else {
    get:=func()foreign{return foreign{imported()}}
    get().X=rhs()
  }
  return point.X
}

func Snapshot(compound bool,trace *int) []int {
  first,second:=cell{11},cell{13}
  current:=link{&first}
  target:=func()*link{*trace=*trace*10+1;return &current}
  rhs:=func()int{
    *trace=*trace*10+2
    current.cell=&second
    first.amount=21
    return 7
  }
  if compound {
    saved:=target().cell
    old:=saved.amount
    saved.amount=old+rhs()
  } else {
    target().amount=rhs()
  }
  return []int{first.amount,second.amount}
}
`
	const comparison = `package fieldstore_test

import (
  "fmt"
  "slices"
  "testing"
  g "field-assignment.test"
  r "field-assignment.test/reference"
)

type outcome struct{ value, trace int; failure string }

func observe(call func(int,int,int,*int)int, form,missing,divisor int) (result outcome) {
  defer func(){if p:=recover();p!=nil{result.failure=fmt.Sprint(p)}}()
  result.value=call(form,missing,divisor,&result.trace)
  return
}

func TestStores(t *testing.T) {
  for form:=0;form<11;form++ {
    for missing:=0;missing<3;missing++ {
      for _, divisor:=range []int{0,2,-2} {
        got:=observe(g.Store,form,missing,divisor)
        want:=observe(r.Store,form,missing,divisor)
        if got!=want {
          t.Errorf("form %d missing %d divisor %d: %+v != %+v",form,missing,divisor,got,want)
        }
      }
    }
  }
}

func TestReceiverSnapshot(t *testing.T) {
  for _, compound:=range []bool{false,true} {
    gotTrace,wantTrace:=0,0
    got,want:=g.Snapshot(compound,&gotTrace),r.Snapshot(compound,&wantTrace)
    if !slices.Equal(got,want) || gotTrace!=wantTrace || gotTrace!=12 {
      t.Errorf("compound=%t: (%v,%d) != (%v,%d)",compound,got,gotTrace,want,wantTrace)
    }
  }
}
`
	runGeneratedGoDifferentialTest(t, root, "field-assignment.test", generated, reference, comparison)
}

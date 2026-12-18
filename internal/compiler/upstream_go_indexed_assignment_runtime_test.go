package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123IndexedAssignmentRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "store.km")
	const source = `
type Row = distinct [2]int;
type Grid = distinct [1]Row;
type Rows = distinct Row[];
type Numbers = distinct int[];
constraint Writable = ~int[] | ~*Row;

function mark(log:*int, event:int, value:int):int {
  *log=*log*10+event;
  return value;
}
function write<S extends Writable>(data:S, i:int, log:*int):void {
  data[mark(log,1,i)]=mark(log,2,7);
}

export function Store(form:int, outer:int, inner:int, missing:boolean, log:*int):int {
  const i=():int=>mark(log,1,outer);
  const j=():int=>mark(log,2,inner);
  const rhs=():int=>mark(log,3,7);
  if(form===0){
    let data:Numbers=[11,13];
    if(missing){data=nil;}
    data[i()]=rhs();
    return data[0]+data[1];
  }
  if(form===1){
    let data:Row=[11,13];
    data[i()]=rhs();
    return data[0]+data[1];
  }
  if(form===2){
    let data:Row=[11,13];
    let pointer:*Row=&data;
    if(missing){pointer=nil;}
    pointer[i()]=rhs();
    return data[0]+data[1];
  }
  if(form===3){
    let data:Grid=[[11,13]];
    data[i()][j()]=rhs();
    return data[0][0]+data[0][1];
  }
  if(form===4){
    let data:Rows=[[11,13]];
    if(missing){data=nil;}
    data[i()][j()]=rhs();
    return data[0][0]+data[0][1];
  }
  if(form===5){
    let data:int[][]=[[11,13]];
    if(missing){data=nil;}
    data[i()][j()]=rhs();
    return data[0][0]+data[0][1];
  }
  if(form===6){
    let data:Map<byte,int>={255:11};
    if(missing){data=nil;}
    data[255]=rhs();
    return data[255];
  }
  if(form===7){
    let data:Numbers=[11,13];
    if(missing){data=nil;}
    write(data,outer,log);
    return data[0]+data[1];
  }
  if(form===9){
    let data:Row=[11,13];
    let pointer:*Row=&data;
    if(missing){pointer=nil;}
    (*pointer)[i()]=7;
    return data[0]+data[1];
  }
  if(form===10){
    let data:Grid=[[11,13]];
    data[i()][j()]=7;
    return data[0][0]+data[0][1];
  }
  let data:Row=[11,13];
  let pointer:*Row=&data;
  if(missing){pointer=nil;}
  write(pointer,outer,log);
  return data[0]+data[1];
}

export function Snapshot(outer:int, log:*int):int[] {
  const first=[11,13];
  const second=[21,23];
  let active=first;
  let i=outer;
  const index=():int=>{active=second;return mark(log,1,i);};
  const rhs=():int=>{i=1;return mark(log,2,7);};
  active[index()]=rhs();
  return [first[0],first[1],second[0],second[1]];
}

export function ReplaceRow(compound:boolean, log:*int):int[] {
  const first=[11,13];
  const second=[21,23];
  const rows=[first];
  const i=():int=>mark(log,1,0);
  const j=():int=>mark(log,2,1);
  const rhs=():int=>{rows[0]=second;return mark(log,3,7);};
  if(compound){rows[i()][j()]+=rhs();}
  else{rows[i()][j()]=rhs();}
  return [first[0],first[1],second[0],second[1]];
}

export function Shift(index:int, log:*int):int {
  let data:Row=[11,13];
  const count=():int=>mark(log,1,index);
  data[1.0<<count()]=mark(log,2,7);
  return data[1];
}

export function LoopPost(index:int, log:*int):int {
  let data:Row=[11,13];
  let repeat=true;
  for(;repeat;data[index]=mark(log,2,7)) {
    repeat=false;
    _=mark(log,1,0);
  }
  return data[0]+data[1];
}

export function RightHandFailure(index:int, divisor:int, log:*int):int {
  let data:Row=[11,13];
  const rhs=():int=>{_=mark(log,2,0);return 100/divisor;};
  data[mark(log,1,index)]=rhs();
  return data[0]+data[1];
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "indexedstore")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit indexed stores: %v %v", err, diagnostics)
	}

	const reference = `package reference

type row [2]int
type grid [1]row
type rows []row
type numbers []int

func mark(log *int, event,value int) int {
  *log=*log*10+event
  return value
}
func write[S interface{~[]int|~*row}](data S,i int,log *int) {
  data[mark(log,1,i)]=mark(log,2,7)
}
func Store(form,outer,inner int,missing bool,log *int) int {
  i:=func() int { return mark(log,1,outer) }
  j:=func() int { return mark(log,2,inner) }
  rhs:=func() int { return mark(log,3,7) }
  switch form {
  case 0:
    data:=numbers{11,13}
    if missing { data=nil }
    data[i()]=rhs()
    return data[0]+data[1]
  case 1:
    data:=row{11,13}
    data[i()]=rhs()
    return data[0]+data[1]
  case 2:
    data:=row{11,13}
    p:=&data
    if missing { p=nil }
    p[i()]=rhs()
    return data[0]+data[1]
  case 3:
    data:=grid{{11,13}}
    data[i()][j()]=rhs()
    return data[0][0]+data[0][1]
  case 4:
    data:=rows{{11,13}}
    if missing { data=nil }
    data[i()][j()]=rhs()
    return data[0][0]+data[0][1]
  case 5:
    data:=[][]int{{11,13}}
    if missing { data=nil }
    data[i()][j()]=rhs()
    return data[0][0]+data[0][1]
  case 6:
    data:=map[byte]int{255:11}
    if missing { data=nil }
    data[255]=rhs()
    return data[255]
  case 7:
    data:=numbers{11,13}
    if missing { data=nil }
    write(data,outer,log)
    return data[0]+data[1]
  case 9:
    data:=row{11,13}
    p:=&data
    if missing { p=nil }
    (*p)[i()]=7
    return data[0]+data[1]
  case 10:
    data:=grid{{11,13}}
    data[i()][j()]=7
    return data[0][0]+data[0][1]
  default:
    data:=row{11,13}
    p:=&data
    if missing { p=nil }
    write(p,outer,log)
    return data[0]+data[1]
  }
}
func Snapshot(outer int,log *int) []int {
  first,second:=[]int{11,13},[]int{21,23}
  active,i:=first,outer
  target:=active
  index:=func() int { active=second; return mark(log,1,i) }
  rhs:=func() int { i=1; return mark(log,2,7) }
  target[index()]=rhs()
  return []int{first[0],first[1],active[0],active[1]}
}
func ReplaceRow(compound bool,log *int) []int {
  first,second:=[]int{11,13},[]int{21,23}
  rows:=[][]int{first}
  i:=func()int{return mark(log,1,0)}
  j:=func()int{return mark(log,2,1)}
  rhs:=func()int{rows[0]=second;return mark(log,3,7)}
  if compound {
    row := rows[i()]
    col := j()
    previous := row[col]
    row[col] = previous + rhs()
  } else {
    rows[i()][j()]=rhs()
  }
  return []int{first[0],first[1],second[0],second[1]}
}
func Shift(index int, log *int) int {
  data:=row{11,13}
  count:=func() int { return mark(log,1,index) }
  // Match source-order evaluation of the complete, int-context index.
  var position int=1.0<<count()
  data[position]=mark(log,2,7)
  return data[1]
}
func LoopPost(index int,log *int) int {
  data:=row{11,13}
  repeat:=true
  for ;repeat;data[index]=mark(log,2,7) {
    repeat=false
    _=mark(log,1,0)
  }
  return data[0]+data[1]
}
func RightHandFailure(index,divisor int,log *int) int {
  data:=row{11,13}
  rhs:=func()int{_=mark(log,2,0);return 100/divisor}
  data[mark(log,1,index)]=rhs()
  return data[0]+data[1]
}
`

	const comparison = `package indexedstore_test

import (
  "fmt"
  "slices"
  "testing"

  g "indexed-assignment.test"
  r "indexed-assignment.test/reference"
)

type observation struct { value, log int; failure string }

func execute(f func(*int)int) (out observation) {
  defer func(){if p:=recover();p!=nil{out.failure=fmt.Sprint(p)}}()
  out.value=f(&out.log)
  return
}

func TestStores(t *testing.T) {
  for form:=0;form<11;form++ {
    for _, outer:=range []int{-1,0,1,2} {
      for _, inner:=range []int{-1,0,1,2} {
        for _, missing:=range []bool{false,true} {
          got:=execute(func(log *int)int{return g.Store(form,outer,inner,missing,log)})
          want:=execute(func(log *int)int{return r.Store(form,outer,inner,missing,log)})
          if got!=want {
            t.Errorf("store (%d,%d,%d,%t): %+v != %+v",form,outer,inner,missing,got,want)
          }
        }
      }
    }
  }
}

func TestSnapshotAndIntegerContext(t *testing.T) {
  for _, index:=range []int{0,1} {
    gotLog,wantLog:=0,0
    got,want:=g.Snapshot(index,&gotLog),r.Snapshot(index,&wantLog)
    if !slices.Equal(got,want) || gotLog!=wantLog || gotLog!=12 {
      t.Errorf("snapshot %d: (%v,%d) != (%v,%d)",index,got,gotLog,want,wantLog)
    }
  }
  for _, compound:=range []bool{false,true} {
    gotLog,wantLog:=0,0
    got,want:=g.ReplaceRow(compound,&gotLog),r.ReplaceRow(compound,&wantLog)
    if !slices.Equal(got,want) || gotLog!=wantLog || gotLog!=123 {
      t.Errorf("replace row (compound=%t): (%v,%d) != (%v,%d)",compound,got,gotLog,want,wantLog)
    }
  }
  for _, index:=range []int{-1,0,1,2,70} {
    got:=execute(func(log *int)int{return g.Shift(index,log)})
    want:=execute(func(log *int)int{return r.Shift(index,log)})
    if got!=want { t.Errorf("shift %d: %+v != %+v",index,got,want) }
    got=execute(func(log *int)int{return g.LoopPost(index,log)})
    want=execute(func(log *int)int{return r.LoopPost(index,log)})
    if got!=want { t.Errorf("for post %d: %+v != %+v",index,got,want) }
    for _, divisor:=range []int{0,2} {
      got=execute(func(log *int)int{return g.RightHandFailure(index,divisor,log)})
      want=execute(func(log *int)int{return r.RightHandFailure(index,divisor,log)})
      if got!=want { t.Errorf("right hand failure (%d,%d): %+v != %+v",index,divisor,got,want) }
    }
  }
}
`
	runGeneratedGoDifferentialTest(t, root, "indexed-assignment.test", generated, reference, comparison)
}

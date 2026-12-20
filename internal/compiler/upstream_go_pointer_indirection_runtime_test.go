package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123PointerIndirectionRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	const module = "module pointer-indirection.test\n\ngo 1.23\n"
	if err := os.Mkdir(filepath.Join(root, "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string]string{
		"go.mod": module,
		"api/shape.go": `package api

type PointsAt[E any] interface { ~*E }
type Counter int
type CounterPointer *Counter

func Open(n int) CounterPointer {
  value := Counter(n)
  return &value
}
`,
		"entry.km": `
import go api from "pointer-indirection.test/api";

constraint Pointer<E> = ~*E;
type LeftPointer = distinct *int;
type RightPointer = distinct *int;
constraint Exact = LeftPointer | RightPointer;
struct Box<E> { public value:E; }
type BoxPointer<E> = distinct *Box<E>;

function exchange<E,P extends Pointer<E>>(p:P, value:E):E {
  const previous=*p;
  *p=value;
  return previous;
}
function add<P extends Exact>(p:P, delta:int):int {
  *p+=delta;
  return *p;
}
function updateBox<E,P extends Pointer<Box<E>>>(p:P,v:E):Box<E> {
  const old=*p;
  (*p).value=v;
  return old;
}
function external<E,P extends api.PointsAt<E>>(p:P,value:E):*E {
  *p=value;
  return &*p;
}

export function Shared(n:int):int[] {
  let value=n;
  const a=LeftPointer(&value);
  const b=RightPointer(&value);
  const old=exchange<int>(a,n+1);
  const next=add(b,2);
  const later=add(a,4);
  let box=Box<int>{value:n};
  const before=updateBox<int>(BoxPointer<int>(&box),n+8);
  const counter=api.Open(n);
  const externalAlias=external<api.Counter>(counter,api.Counter(n+16));
  *externalAlias+=1;
  return [old,next,later,value,before.value,box.value,int(*counter)];
}

function updateOrdered<P extends Pointer<int>>(target:()=>P, rhs:()=>int):void {
  *target()=rhs();
}
function load<P extends Pointer<int>>(p:P):int { return *p; }
function pointee<P extends Pointer<int>>(p:P):*int { return &*p; }

export function Ordered(n:int, mode:int, trace:int[]):int[] {
  let first=n;
  let second=n+1;
  let pointer:LeftPointer=nil;
  if (mode<0) { pointer=LeftPointer(&first); }
  const target=():LeftPointer=>{trace[0]++;return pointer;};
  const rhs=():int=>{trace[1]++;pointer=LeftPointer(&second);return n+10;};
  if (mode===0) { _=load(target()); }
  else if (mode===1) { _=pointee(target()); }
  else { updateOrdered<LeftPointer>(target,rhs); }
  return [first,second];
}

alias Callback = ()=>int;
constraint CallbackSlot = ~*Callback;
export function ReadCallback<P extends CallbackSlot>(p:P):int { return (*p)(); }
export function RepairCallback<P extends CallbackSlot>(p:P,value:Callback):int {
  *p=value;
  return (*p)();
}
`,
	} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	generated, diagnostics, err := EmitGo([]string{filepath.Join(root, "entry.km")}, "pointerindirection")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit pointer indirection package: %v %v", err, diagnostics)
	}

	const reference = `package reference

type leftPointer *int
type rightPointer *int
type box[T any] struct { value T }
type boxPointer[T any] *box[T]
type counter int
type counterPointer *counter

func exchange[E any,P ~*E](p P,v E) E {
  old:=*p
  *p=v
  return old
}
func add[P interface{leftPointer|rightPointer}](p P,n int) int {
  *p+=n
  return *p
}
func update[E any,P ~*box[E]](p P,v E) box[E] {
  old:=*p
  (*p).value=v
  return old
}
func external[E any,P ~*E](p P,n E) *E {
  *p=n
  return &*p
}
func Shared(n int) []int {
  value:=n
  a,b:=leftPointer(&value),rightPointer(&value)
  old:=exchange(a,n+1)
  next:=add(b,2)
  later:=add(a,4)
  stored:=box[int]{n}
  copied:=update(boxPointer[int](&stored),n+8)
  total:=counter(n)
  p:=counterPointer(&total)
  same:=external(p,counter(n+16))
  *same++
  return []int{old,next,later,value,copied.value,stored.value,int(*p)}
}
func Ordered(n,mode int,trace []int) []int {
  first,second:=n,n+1
  var ptr leftPointer
  if mode<0 { ptr=&first }
  target:=func()leftPointer{trace[0]++;return ptr}
  rhs:=func()int{trace[1]++;ptr=&second;return n+10}
  switch mode {
  case 0: _=*target()
  case 1: _=&*target()
  default: *target()=rhs()
  }
  return []int{first,second}
}
func RepairCallback(slot *func()int, value func()int) int {
  *slot=value
  return (*slot)()
}
`

	const comparison = `package pointerindirection_test

import (
  "fmt"
  "reflect"
  "slices"
  "strings"
  "testing"

  g "pointer-indirection.test"
  r "pointer-indirection.test/reference"
)

type observation struct {
  values []int
  trace [2]int
  failure string
}

func observe(run func(int,int,[]int)[]int,n,mode int) (o observation) {
  defer func(){if p:=recover();p!=nil{o.failure=fmt.Sprint(p)}}()
  o.values=run(n,mode,o.trace[:])
  return
}

func TestShared(t *testing.T) {
  for _, n:=range []int{-32,-1,0,1,32} {
    if got,want:=g.Shared(n),r.Shared(n); !slices.Equal(got,want) {
      t.Errorf("shared %d: %v != %v",n,got,want)
    }
    for _, mode:=range []int{-1,0,1,2} {
      got,want:=observe(g.Ordered,n,mode),observe(r.Ordered,n,mode)
      if !reflect.DeepEqual(got,want) || (mode>=0)!=(got.failure!="") {
        t.Errorf("ordered (%d,%d): %+v != %+v",n,mode,got,want)
      }
    }
  }
}

func TestWriteToEmptyCallbackSlot(t *testing.T) {
  var generated, baseline func()int
  candidate:=func()int{return 61}
  got,want:=g.RepairCallback(&generated,candidate),r.RepairCallback(&baseline,candidate)
  if got!=want || generated==nil || generated()!=baseline() {
    t.Errorf("repair: %d != %d",got,want)
  }
  generated=nil
  defer func(){
    if p:=recover(); p==nil || !strings.Contains(fmt.Sprint(p),"non-null reference read failed") {
      t.Errorf("read from Go-written nil: %v",p)
    }
  }()
  _=g.ReadCallback(&generated)
}
`
	runGeneratedGoDifferentialTestWithModule(t, root, "pointer-indirection.test", module, generated, reference, comparison)
}

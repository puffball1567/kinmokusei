package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123AssignabilityRequirementsRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "assign.km")
	const source = `
type List = distinct int[];
type Pair = distinct [2]int;
type Index = distinct Map<int,int>;
type Writer = distinct GoSendChannel<int>;
type Add = distinct (n:int)=>int;
constraint SliceShape = ~int[];
constraint ArrayShape = ~[2]int;
constraint ChannelShape = ~GoChannel<int> | ~GoReceiveChannel<int>;

function assignSlice<T extends SliceShape>(n:int[]):T { return n; }
function assignArray<T extends ArrayShape>(n:[2]int):T { return n; }
function assignReadEnd<T extends ChannelShape>(n:T):GoReceiveChannel<int> { return n; }

export function Storage(n:int):int[] {
  let original:int[] = [n,n+1];
  let shared = assignSlice<List>(original);
  shared[0] = n+2;
  let originalPair:[2]int = [n,n+1];
  let copied = assignArray<Pair>(originalPair);
  copied[0] = n+3;
  let names:Map<int,int> = {0:n};
  let named:Index = names;
  named[0] = n+4;
  return [original[0],shared[0],originalPair[0],copied[0],names[0],named[0]];
}

export function Direction(n:int):int[] {
  const queue = goChannel<int>(2);
  const writeEnd:Writer = queue;
  const readEnd = assignReadEnd(queue);
  writeEnd <- n;
  writeEnd <- n+1;
  closeGoChannel(writeEnd);
  const first = <-readEnd;
  const second = <-readEnd;
  const [_,open] = <-readEnd;
  let ended = 0;
  if (!open) { ended = 1; }
  return [first,second,ended,cap(readEnd)];
}

export function Callback(n:int):int[] {
  let calls = 0;
  const apply:Add = (x:int):int=>{ calls++; return x+n; };
  const callback:(x:int)=>int = apply;
  const first = callback(2);
  const second = apply(3);
  return [first,second,calls];
}

export interface Reader<V> { function read():V; }
interface Store<V> extends Reader<V> { function write(v:V):void; }
class Cell implements Store<int> {
  constructor(private n:int) {}
  public function read():int { return this.n; }
  public function write(v:int):void { this.n = v; }
}
function widen<V,T extends Store<V>>(value:T):Reader<V> { return value; }
function asPair<V,T extends Reader<V>>(value:T):(T,V) { return value,value.read(); }
function forward<V,T extends Reader<V>>(value:T):(Reader<V>,V) { return asPair<V,T>(value); }

export function AsReader<T extends Reader<int>>(value:T):Reader<int> { return value; }
export function ForwardReader<T extends Reader<int>>(value:T):(Reader<int>,int) {
  return withFlag<T>(value);
}
function withFlag<T>(value:T):(T,int) { return value,1; }
export function ViaBound(n:int):int[] {
  const cell = new Cell(n);
  const reader = widen<int,Cell>(cell);
  const [also,initial] = forward<int,Cell>(cell);
  cell.write(n+5);
  return [initial,reader.read(),also.read(),AsReader<Cell>(cell).read()];
}
`
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{entry}, "assignability")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}

	const reference = `package reference

type list []int
type pair [2]int
type index map[int]int
type writer chan<- int
type add func(int) int

func namedSlice[T ~[]int](v []int) T { return v }
func namedPair[T ~[2]int](v [2]int) T { return v }
func receiveEnd[T interface{~chan int|~<-chan int}](v T) <-chan int { return v }

func Storage(n int) []int {
 original := []int{n,n+1}
 shared := namedSlice[list](original)
 shared[0] = n+2
 array := [2]int{n,n+1}
 copied := namedPair[pair](array)
 copied[0] = n+3
 names := map[int]int{0:n}
 var named index = names
 named[0] = n+4
 return []int{original[0],shared[0],array[0],copied[0],names[0],named[0]}
}

func Direction(n int) []int {
 queue := make(chan int,2)
 var send writer = queue
 receive := receiveEnd(queue)
 send <- n
 send <- n+1
 close(send)
 first,second := <-receive,<-receive
 _,open := <-receive
 ended := 0
 if !open { ended = 1 }
 return []int{first,second,ended,cap(receive)}
}

func Callback(n int) []int {
 calls := 0
 var named add = func(x int) int { calls++; return x+n }
 var unnamed func(int)int = named
 return []int{unnamed(2),named(3),calls}
}

type reader[V any] interface{ Read() V }
type store[V any] interface{ reader[V]; Write(V) }
type cell struct{ n int }
func (c *cell) Read() int { return c.n }
func (c *cell) Write(v int) { c.n = v }
func asReader[V any,T store[V]](value T) reader[V] { return value }
func asPair[V any,T reader[V]](value T) (T,V) { return value,value.Read() }
func forward[V any,T reader[V]](value T) (reader[V],V) { return asPair[V,T](value) }

func ViaBound(n int) []int {
 c := &cell{n}
 first := asReader[int](c)
 also,initial := forward[int](c)
 c.Write(n+5)
 return []int{initial,first.Read(),also.Read(),c.Read()}
}

type nilReader struct{}
func (*nilReader) Read() int { return -17 }
func NilReaderValue() int {
 var pointer *nilReader
 var boxed reader[int] = pointer
 return boxed.Read()
}
`
	const comparison = `package assignability_test

import(
 "slices"
 "testing"
 g "assignability-requirements.test"
 r "assignability-requirements.test/reference"
)

func TestAssignmentValues(t *testing.T) {
 for _, n := range []int{-7,0,9} {
  if got,want := g.Storage(n),r.Storage(n); !slices.Equal(got,want) {
   t.Errorf("copies and shared storage for %d: got %v, want %v",n,got,want)
  }
  if got,want := g.Direction(n),r.Direction(n); !slices.Equal(got,want) {
   t.Errorf("channel direction and close for %d: got %v, want %v",n,got,want)
  }
  if got,want := g.Callback(n),r.Callback(n); !slices.Equal(got,want) {
   t.Errorf("function assignment and invocation count for %d: got %v, want %v",n,got,want)
  }
  if got,want := g.ViaBound(n),r.ViaBound(n); !slices.Equal(got,want) {
   t.Errorf("interface boxing and tuple forwarding for %d: got %v, want %v",n,got,want)
  }
 }
}

func TestNativeInterfaceRequiresNonNull(t *testing.T) {
 var absent g.Reader[int]
 for _, publish := range []struct{ name string; call func() }{
  {"single result",func(){g.AsReader[g.Reader[int]](absent)}},
  {"forwarded results",func(){g.ForwardReader[g.Reader[int]](absent)}},
 } {
  t.Run(publish.name,func(t *testing.T){
   defer func(){ if recover()==nil { t.Error("publishing a nil Reader through a generic return must panic") } }()
   publish.call()
  })
 }
}

type nilReader struct{}
func (*nilReader) Read() int { return -17 }
func TestTypedNilKeepsDynamicMethodSet(t *testing.T) {
 var value *nilReader
 if got,want := g.AsReader(value).Read(),r.NilReaderValue(); got!=want {
  t.Errorf("typed nil dispatch: got %d, want %d",got,want)
 }
}
`
	runGeneratedGoDifferentialTest(t, root, "assignability-requirements.test", generated, reference, comparison)
}

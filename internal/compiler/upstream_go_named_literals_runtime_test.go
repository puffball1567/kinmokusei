package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123NamedLiteralsRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "literals.km")
	const source = `
import go net from "net";
type Packet = distinct [2]byte;
type Buffer = distinct byte[];
type Row<T> = distinct [2]T;
type List<T> = distinct T[];
type Frame = distinct Packet;
type Tree = distinct Tree[];
type Steps = distinct Transform[];
alias Transform = (x:byte)=>byte;
constraint Block = ~[2]byte;
constraint Slice<E> = ~E[];
function id<T>(x:T):T{return x;}
function block<P extends Block>(x:byte):P {return [x,255];}
function repeat<E,S extends Slice<E>>(x:E):S {return [x,x];}
public function total(this:Packet):int {return int(this[0])+int(this[1]);}
function publish(p:Packet, b:Buffer, trace:(i:int)=>void):void {
  trace(p.total());
  trace(len(b));
}

export function Storage(n:byte):int[] {
  const p:Packet=[n,1];
  let copied=p;
  copied[1]=2;
  const xs:Buffer=[n,1];
  const shared=xs;
  shared[1]=3;
  const rows:Row<Packet>=[[n,4],[n,5]];
  const lists:List<Buffer>=[[],nil,[n,6]];
  const other:Frame=[n,7];
  const nested:Tree=[[],[[]]];
  let mask=0;
  if (lists[0] !== nil) { mask+=1; }
  if (lists[1] === nil) { mask+=2; }
  if (p === [n,1] && [n,7] === other) { mask+=4; }
  if (nested[1][0] !== nil) { mask+=8; }
  return [p.total(),copied.total(),int(xs[1]),rows[1].total(),int(lists[2][1]),mask];
}

export function Calls(n:byte):int[] {
  const a=block<Packet>(n);
  const b=repeat<byte,Buffer>(n);
  const c=id<Packet>([n,3]);
  const steps:Steps=[id,(x)=>x+byte(1)];
  const ip:net.IP=[127,0,0,n];
  const queue=goChannel<Packet>(1);
  queue <- [n,4];
  const d=<-queue;
  const m=makeMap<int,Packet>();
  m[0]=[n,5];
  const r:List<Packet>=[];
  const values=append(r,[n,6],m[0]);
  copy(values,[[n,7]]);
  return [a.total(),int(b[1]),c.total(),int(steps[1](steps[0](n))),int(ip[3]),d.total(),values[0].total(),values[1].total()];
}

export function Order(n:byte, shift:int, trace:(i:int)=>void):void {
  const next=(x:int):byte=>{trace(x);return n;};
  defer publish([next(1),255],[next(2)],trace);
  const p:Packet=[next(3),1<<shift];
  publish(p,[],trace);
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{path}, "literals")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap([]string{path}, "literals")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("mapped emission: %v %v", err, ds)
	}
	const reference = `package reference

import "net"

type packet [2]byte
type buffer []byte
type row[T any] [2]T
type list[T any] []T
type frame packet
type tree []tree
type steps []func(byte)byte
func id[T any](x T) T { return x }
func block[P ~[2]byte](x byte) P { return P{x,255} }
func repeat[E any,S ~[]E](x E) S { return S{x,x} }
func (p packet) total() int { return int(p[0])+int(p[1]) }

func Storage(n byte) []int {
	p:=packet{n,1}
	q:=p
	q[1]=2
	xs:=buffer{n,1}
	alias:=xs
	alias[1]=3
	rows:=row[packet]{{n,4},{n,5}}
	lists:=list[buffer]{{},nil,{n,6}}
	f:=frame{n,7}
	nested:=tree{{},{{}}}
	mask:=0
	if lists[0]!=nil { mask|=1 }
	if lists[1]==nil { mask|=2 }
	if p==(packet{n,1}) && (frame{n,7})==f { mask|=4 }
	if nested[1][0]!=nil { mask|=8 }
	return []int{p.total(),q.total(),int(xs[1]),rows[1].total(),int(lists[2][1]),mask}
}

func Calls(n byte) []int {
	a,b:=block[packet](n),repeat[byte,buffer](n)
	c:=id(packet{n,3})
	fs:=steps{id[byte],func(x byte)byte{return x+1}}
	ip:=net.IP{127,0,0,n}
	queue:=make(chan packet,1)
	queue<-packet{n,4}
	d:=<-queue
	m:=map[int]packet{0:{n,5}}
	values:=append(list[packet]{},packet{n,6},m[0])
	copy(values,[]packet{{n,7}})
	return []int{a.total(),int(b[1]),c.total(),int(fs[1](fs[0](n))),int(ip[3]),d.total(),values[0].total(),values[1].total()}
}

func Order(n byte, shift int, trace func(int)) {
	next:=func(i int)byte{trace(i);return n}
	publish:=func(p packet,b buffer){trace(p.total()); trace(len(b))}
	defer publish(packet{next(1),255},buffer{next(2)})
	p:=packet{next(3),1<<shift}
	publish(p,buffer{})
}
`
	const comparison = `package literals_test

import (
	g "named-literals.test"
	r "named-literals.test/reference"
	"reflect"
	"testing"
)

func observe(f func(byte,int,func(int)), n byte, s int) (trace []int, failure string) {
	defer func(){
		if cause:=recover(); cause!=nil { failure=cause.(error).Error() }
	}()
	f(n,s,func(x int){trace=append(trace,x)})
	return
}

func TestLiterals(t *testing.T) {
	for i:=0; i<256; i++ {
		n:=byte(i)
		if got,want:=g.Storage(n),r.Storage(n); !reflect.DeepEqual(got,want) {
			t.Fatalf("storage %d: %v want %v",i,got,want)
		}
		if got,want:=g.Calls(n),r.Calls(n); !reflect.DeepEqual(got,want) {
			t.Fatalf("calls %d: %v want %v",i,got,want)
		}
		for _,s:=range []int{-1,0,1,7,8,31,32,63,64} {
			got,panicGot:=observe(g.Order,n,s)
			want,panicWant:=observe(r.Order,n,s)
			if panicGot!=panicWant || !reflect.DeepEqual(got,want) {
				t.Fatalf("order n=%d shift=%d: %v %q want %v %q",n,s,got,panicGot,want,panicWant)
			}
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "named-literals.test", generated, reference, comparison)
}

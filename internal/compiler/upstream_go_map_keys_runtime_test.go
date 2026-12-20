package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123MapKeysRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "keys.km")
	const source = `
alias Pair = [2]byte;
constraint Tables = ~Map<Pair,int>;
function drop<T extends Tables>(m:T, n:byte, shift:int):void {
  delete(m,[n,1<<shift]);
}
export function Probe(m:Map<Pair,int>, n:byte, shift:int, op:int, trace:(x:int)=>void):(int,boolean) {
  const table = ():Map<Pair,int> => { trace(1); return m; };
  const first = ():byte => { trace(2); return n; };
  const count = ():int => { trace(3); return shift; };
  const value = ():int => { trace(4); return 17; };
  if (op == 0) {
    const [v,ok]=table()[[first(),1<<count()]];
    return v,ok;
  }
  if (op == 1) { table()[[first(),1<<count()]]=value(); }
  if (op == 2) { table()[[first(),1<<count()]]+=value(); }
  if (op == 3) { delete(table(),[first(),1<<count()]); }
  if (op == 4) {
    defer delete(table(),[first(),1<<count()]);
    trace(5);
  }
  if (op == 5) { drop(table(),first(),count()); }
  if (op == 6) {
    const ch = goChannel<int>(1);
    ch <- value();
    select {
      case table()[[first(),1<<count()]] = <-ch { trace(5); }
    }
  }
  const [v,ok]=m[[n,1<<shift]];
  return v,ok;
}

type Code = distinct [2]byte;
export function Named(n:byte):int[] {
  const m=makeMap<Code,int>();
  m[[n,255]]=17;
  const x=m[[n,255]];
  delete(m,[n,255]);
  return [x,len(m)];
}

class Base { constructor(public id:int){} }
class Child extends Base { constructor(n:int){super(n);} }
export function Identity(n:int):int[] {
  const m=makeMap<Base,int>();
  const child=new Child(n);
  const base:Base=child;
  m[child]=n;
  m[base]+=2;
  const a=m[child];
  const b=m[new Child(n)];
  delete(m,child);
  return [a,b,len(m)];
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{path}, "keys")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap([]string{path}, "keys")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("mapped emission: %v %v", err, ds)
	}

	const reference = `package reference

type pair = [2]byte
func drop[M ~map[pair]int](m M, n byte, s int) {
	delete(m, pair{n, 1<<s})
}
func Probe(m map[pair]int, n byte, s, op int, note func(int)) (int, bool) {
	table := func() map[pair]int { note(1); return m }
	first := func() byte { note(2); return n }
	count := func() int { note(3); return s }
	value := func() int { note(4); return 17 }
	switch op {
	case 0:
		v, ok := table()[pair{first(), 1<<count()}]
		return v, ok
	case 1:
		table()[pair{first(), 1<<count()}] = value()
	case 2:
		table()[pair{first(), 1<<count()}] += value()
	case 3:
		delete(table(), pair{first(), 1<<count()})
	case 4:
		defer delete(table(), pair{first(), 1<<count()})
		note(5)
	case 5:
		drop(table(), first(), count())
	case 6:
		ch := make(chan int, 1)
		ch <- value()
		select {
		case table()[pair{first(), 1<<count()}] = <-ch:
			note(5)
		}
	}
	v, ok := m[pair{n, 1<<s}]
	return v, ok
}

type code [2]byte
func Named(n byte) []int {
	m:=map[code]int{{n,255}:17}
	x:=m[code{n,255}]
	delete(m,code{n,255})
	return []int{x,len(m)}
}

type base struct { id int }
type child struct { base }
func Identity(n int) []int {
	m := make(map[*base]int)
	c := &child{base{n}}
	b := &c.base
	m[&c.base] = n
	m[b] += 2
	a, other := m[&c.base], m[&base{n}]
	delete(m, &c.base)
	return []int{a,other,len(m)}
}
`
	const comparison = `package keys_test

import (
	g "map-keys.test"
	r "map-keys.test/reference"
	"reflect"
	"testing"
)

type table = map[[2]byte]int
type result struct {
	entries table
	value int
	present bool
	trace []int
	failure string
}
func observe(probe func(table, byte, int, int, func(int))(int,bool), seed, shift, op int, n byte) (out result) {
	key := [2]byte{n,1<<max(shift,0)}
	switch seed {
	case 1: out.entries = table{}
	case 2: out.entries = table{key:0}
	case 3: out.entries = table{key:42, {^n,0}:7}
	}
	defer func(){
		if cause:=recover(); cause!=nil { out.failure=cause.(error).Error() }
	}()
	out.value,out.present=probe(out.entries,n,shift,op,func(i int){out.trace=append(out.trace,i)})
	return
}
func TestKeys(t *testing.T) {
	for _, n := range []byte{0,1,128,255} {
		for seed:=0; seed<4; seed++ {
			for _, shift := range []int{-1,0,1,7,8,63,64} {
				for op:=0; op<7; op++ {
					got,want:=observe(g.Probe,seed,shift,op,n),observe(r.Probe,seed,shift,op,n)
					if !reflect.DeepEqual(got,want) {
						t.Fatalf("n=%d seed=%d shift=%d op=%d: %#v want %#v",n,seed,shift,op,got,want)
					}
				}
			}
		}
	}
	for i:=0; i<256; i++ {
		if got,want:=g.Named(byte(i)),r.Named(byte(i)); !reflect.DeepEqual(got,want) {
			t.Fatalf("named %d: %v want %v",i,got,want)
		}
	}
	for n:=-32; n<=32; n++ {
		if got,want:=g.Identity(n),r.Identity(n); !reflect.DeepEqual(got,want) {
			t.Fatalf("identity %d: %v want %v",n,got,want)
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "map-keys.test", generated, reference, comparison)
}

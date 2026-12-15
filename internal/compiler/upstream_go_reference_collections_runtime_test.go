package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123ReferenceCollectionsRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "refs.km")
	const source = `
interface Reader { function read():int; }
class Item implements Reader {
  constructor(public n:int) {}
  public virtual function read():int {return this.n;}
}
class Double extends Item {
  constructor(n:int){super(n);}
  public override function read():int {return 2*this.n;}
}
type Items = distinct Item[];
type List<T> = distinct T[];
type Pair<T> = distinct [2]T;
type Table<K,V> = distinct Map<K,V>;
type Queue<T> = distinct GoChannel<T>;
alias Maybe = Item|null;
function first<T>(xs:List<T>):T {return xs[0];}
function wrap<T>(x:T):List<T> {return [x];}

export function Storage(n:int):int[] {
  const a=new Double(n);
  const b=new Item(n);
  const raw:Item[]=[a,b];
  const items:Items=raw;
  const xs=List<Item>(raw);
  const pair:Pair<Reader>=[items[0],b];
  let copied=pair;
  copied[0]=b;
  first(xs).n+=3;
  const before=pair[0].read();
  items[0]=b;
  const refs:List<Reader>=[a,b];
  return [before,copied[0].read(),first(refs).read(),first(wrap(a)).read(),xs[0].read(),raw[0].read()];
}

export function Identity(n:int):int[] {
  const a=new Item(n);
  const b=new Item(n);
  const m=make[Table<Item,Reader>]();
  m[a]=new Double(n);
  m[b]=b;
  const count=len(m);
  a.n++;
  let result=0;
  const [r,ok]=m[a];
  if(ok){result=r.read();}
  delete(m,b);
  const q=make[Queue<Item>](1);
  q<-a;
  closeGoChannel(q);
  const [x,open]=<-q;
  if(open){x.n+=5;}
  return [count,result,len(m),a.n,b.n];
}

export function Optional(n:int):int[] {
  const xs:List<Maybe>=[null,new Item(n)];
  const view=xs[1:];
  const v=first(view);
  let result=0;
  if(v!==null){result=v.read();}
  clear(view);
  let mask=0;
  if(xs[0]===null){mask+=1;}
  if(xs[1]===null){mask+=2;}
  return [result,mask];
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{path}, "refs")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap([]string{path}, "refs")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("mapped emission: %v %v", err, ds)
	}
	const reference = `package reference

type item struct{ n int; double bool }
func (x *item) read() int {
	if x.double { return 2*x.n }
	return x.n
}
type reader interface { read() int }
type items []*item
type list[T any] []T
type pair[T any] [2]T
type table[K comparable,V any] map[K]V
type queue[T any] chan T
func first[T any](xs list[T]) T { return xs[0] }
func wrap[T any](x T) list[T] { return list[T]{x} }

func Storage(n int) []int {
	a,b:=&item{n,true},&item{n,false}
	raw:=[]*item{a,b}
	var shared items=raw
	xs:=list[*item](raw)
	p:=pair[reader]{shared[0],b}
	copied:=p
	copied[0]=b
	first(xs).n+=3
	before:=p[0].read()
	shared[0]=b
	refs:=list[reader]{a,b}
	return []int{before,copied[0].read(),first(refs).read(),first(wrap(a)).read(),xs[0].read(),raw[0].read()}
}

func Identity(n int) []int {
	a,b:=&item{n,false},&item{n,false}
	m:=table[*item,reader]{a:&item{n,true},b:b}
	count:=len(m)
	a.n++
	result:=0
	if r,ok:=m[a];ok { result=r.read() }
	delete(m,b)
	q:=make(queue[*item],1)
	q<-a
	close(q)
	if x,open:=<-q;open { x.n+=5 }
	return []int{count,result,len(m),a.n,b.n}
}

func Optional(n int) []int {
	xs:=list[*item]{nil,{n,false}}
	view:=xs[1:]
	result:=0
	if v:=first(view);v!=nil { result=v.read() }
	clear(view)
	mask:=0
	if xs[0]==nil { mask+=1 }
	if xs[1]==nil { mask+=2 }
	return []int{result,mask}
}
`
	const comparison = `package refs_test

import (
	"slices"
	"testing"
	g "reference-collections.test"
	r "reference-collections.test/reference"
)

func TestCollections(t *testing.T) {
	for n:=-128;n<128;n++ {
		if got,want:=g.Storage(n),r.Storage(n);!slices.Equal(got,want) {
			t.Fatalf("storage(%d) = %v, want %v",n,got,want)
		}
		if got,want:=g.Identity(n),r.Identity(n);!slices.Equal(got,want) {
			t.Fatalf("identity(%d) = %v, want %v",n,got,want)
		}
		if got,want:=g.Optional(n),r.Optional(n);!slices.Equal(got,want) {
			t.Fatalf("optional(%d) = %v, want %v",n,got,want)
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "reference-collections.test", generated, reference, comparison)
}

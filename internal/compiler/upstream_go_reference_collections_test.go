package compiler

import "testing"

// Class values use pointer identity in Go. The handwritten side keeps the
// pointer and interface types explicit, including in the negative cases.
func TestUpstreamGo123ReferenceCollections(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/expr3.go",
		topic:    "defined-reference-collections",
		goSetup: `
type Item struct{ n int }
func (x *Item) Read() int { return x.n }
type Reader interface { Read() int }
type Other struct{ n int }
type Items []*Item
type Readers []Reader
type Scores map[*Item]int
type Duo [2]Reader
type IDs []*Item
type Box[T any] struct { value T }
func wrap[T any](x T) List[T] { return List[T]{x} }
type List[T any] []T
type Pair[T any] [2]T
type Table[K comparable,V any] map[K]V
type Queue[T any] chan T
func first[T any](xs List[T]) T { return xs[0] }
var x = &Item{7}
`,
		kmSetup: `
interface Reader { function read():int; }
class Item implements Reader {
  constructor(public n:int){}
  public function read():int {return this.n;}
}
class Other {constructor(public n:int){}}
type Items=distinct Item[];
type Readers=distinct Reader[];
type Scores=distinct Map<Item,int>;
type Duo=distinct [2]Reader;
type IDs=distinct Item[];
class Box<T> { constructor(public value:T){} }
function wrap<T>(x:T):List<T>{return [x];}
type List<T>=distinct T[];
type Pair<T>=distinct [2]T;
type Table<K,V>=distinct Map<K,V>;
type Queue<T>=distinct GoChannel<T>;
function first<T>(xs:List<T>):T{return xs[0];}
const x=new Item(7);
`,
		cases: []upstreamGoTypeCase{
			{"class slice", "a:=Items{x}; _=a[0].n", "const a:Items=[x]; _=a[0].n;", "", ""},
			{"interface slice", "a:=Readers{x}; _=a[0].Read()", "const a:Readers=[x]; _=a[0].read();", "", ""},
			{"class key", "a:=make(Scores); a[x]=3; delete(a,x)", "const a=make[Scores](); a[x]=3; delete(a,x);", "", ""},
			{"generic slice", "a:=List[*Item]{x}; _=a[0].Read()", "const a:List<Item>=[x]; _=a[0].read();", "", ""},
			{"generic interface", "a:=List[Reader]{x}; _=a[0].Read()", "const a:List<Reader>=[x]; _=a[0].read();", "", ""},
			{"generic array", "a:=Pair[*Item]{x,x}; a[1].n=2", "const a:Pair<Item>=[x,x]; a[1].n=2;", "", ""},
			{"typed map", "a:=make(Table[*Item,Reader]); a[x]=x; _,_=a[x]", "const a=make[Table<Item,Reader>](); a[x]=x; const [v,ok]=a[x];", "", ""},
			{"named channel", "q:=make(Queue[*Item],1); q<-x; close(q)", "const q=make[Queue<Item>](1); q<-x; closeGoChannel(q);", "", ""},
			{"nested collections", "a:=List[Pair[*Item]]{{x,x}}; _=a[0][0].n", "const a:List<Pair<Item>>=[[x,x]]; _=a[0][0].n;", "", ""},
			{"unnamed slice assignment", "a:=[]*Item{x}; var _ Items=a", "const a:Item[]=[x]; const b:Items=a;", "", ""},
			{"explicit conversion", "a:=[]*Item{x}; _=Items(a)", "const a:Item[]=[x]; _=Items(a);", "", ""},
			{"generic conversion", "a:=[]*Item{x}; _=List[*Item](a)", "const a:Item[]=[x]; _=List<Item>(a);", "", ""},
			{"inferred argument", "var _ *Item=first(List[*Item]{x})", "const a:List<Item>=[x]; const b:Item=first(a);", "", ""},
			{"explicit argument", "var _ Reader=first[Reader](List[Reader]{x})", "const b:Reader=first<Reader>([x]);", "", ""},
			{"reslice", "a:=List[*Item]{x}; var _ List[*Item]=a[:]", "const a:List<Item>=[x]; const b:List<Item>=a[:];", "", ""},
			{"unnamed map", "m:=make(map[*Item]int); var _ Scores=m", "const m=make[Map<Item,int>](); const a:Scores=m;", "", ""},
			{"unnamed array", "a:=[2]Reader{x,x}; var _ Duo=a", "const a:[2]Reader=[x,x]; const b:Duo=a;", "", ""},
			{"return unnamed", "a:=Items{x}; var _ []*Item=a", "const a:Items=[x]; const b:Item[]=a;", "", ""},
			{"named conversion", "a:=Items{x}; _=IDs(a)", "const a:Items=[x]; _=IDs(a);", "", ""},
			{"nested inference", "var _ *Item=first(wrap(x))", "const b:Item=first(wrap(x));", "", ""},
			{"generic class", "b:=&Box[*Item]{x}; var _ *Item=first(wrap(b)).value", "const b=new Box<Item>(x); const c:Item=first(wrap(b)).value;", "", ""},
			{"inferred interface", "a:=List[Reader]{x}; var _ Reader=first(a)", "const a:List<Reader>=[x]; const b:Reader=first(a);", "", ""},
			{"inferred nested slice", "a:=[]*Item{x}; var _ *Item=first(wrap(a))[0]", "const a:Item[]=[x]; const b:Item=first(wrap(a))[0];", "", ""},
			{"wrong array", "a:=[2]*Item{x,x}; var _ Duo=a // want-error", "const a:[2]Item=[x,x]; const b:Duo=a; // want-error", "cannot use", "cannot use"},
			{"wrong map conversion", "m:=make(map[*Other]int); _=Scores(m) // want-error", "const m=make[Map<Other,int>](); _=Scores(m); // want-error", "cannot convert", "cannot convert"},
			{"invariant generic class", "a:=wrap(&Box[*Item]{x}); var _ List[*Box[Reader]]=a // want-error", "const a=wrap(new Box<Item>(x)); const b:List<Box<Reader>>=a; // want-error", "cannot use", "cannot use"},
			{"wrong class", "_=Items{&Other{7}} // want-error", "const a:Items=[new Other(7)]; // want-error", "cannot use", "cannot use"},
			{"wrong interface", "_=Readers{&Other{7}} // want-error", "const a:Readers=[new Other(7)]; // want-error", "does not implement", "cannot use"},
			{"wrong map key", "var a Scores; _=a[&Other{7}] // want-error", "const a:Scores=nil; _=a[new Other(7)]; // want-error", "cannot use", "cannot use"},
			{"different named types", "var a Items; var _ List[*Item]=a // want-error", "const a:Items=[]; const b:List<Item>=a; // want-error", "cannot use", "cannot use"},
			{"different instances", "var a List[*Item]; var _ List[*Other]=a // want-error", "const a:List<Item>=[]; const b:List<Other>=a; // want-error", "cannot use", "cannot use"},
			{"invariant interfaces", "var a List[*Item]; var _ List[Reader]=a // want-error", "const a:List<Item>=[]; const b:List<Reader>=a; // want-error", "cannot use", "cannot use"},
			{"wrong send", "var a Queue[*Item]; a<- &Other{7} // want-error", "const a=make[Queue<Item>](1); a<-new Other(7); // want-error", "cannot use", "cannot use"},
			{"slice key", "var _ Table[[]*Item,int] // want-error", "const a:Table<Item[],int>=nil; // want-error", "does not satisfy comparable", "does not satisfy comparable"},
		},
	}})
}

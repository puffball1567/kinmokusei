package sema

import (
	gotoken "go/token"
	gotypes "go/types"
	"strings"
	"testing"
)

func TestComparableDependencyThroughInstantiatedStruct(t *testing.T) {
	t.Parallel()
	any := gotypes.NewInterfaceType(nil, nil).Complete()
	pending := gotypes.NewTypeParam(gotypes.NewTypeName(gotoken.NoPos, nil, "T", nil), any)
	for _, pointer := range []bool{false, true} {
		element := gotypes.NewTypeParam(gotypes.NewTypeName(gotoken.NoPos, nil, "E", nil), any)
		var field gotypes.Type = element
		if pointer {
			field = gotypes.NewPointer(field)
		}
		named := gotypes.NewNamed(gotypes.NewTypeName(gotoken.NoPos, nil, "Holder", nil), gotypes.NewStruct([]*gotypes.Var{
			gotypes.NewField(gotoken.NoPos, nil, "value", field, false),
		}, nil), nil)
		named.SetTypeParams([]*gotypes.TypeParam{element})
		instance, err := gotypes.Instantiate(nil, named, []gotypes.Type{pending}, false)
		if err != nil {
			t.Fatal(err)
		}
		depends := comparableDependsOnParameter(instance, map[gotypes.Type]gotypes.Type{}, func(parameter *gotypes.TypeParam) bool {
			return parameter == pending
		}, map[gotypes.Type]bool{})
		if depends == pointer {
			t.Fatalf("pointer=%v depends=%v", pointer, depends)
		}
	}
}

func TestRecursiveComparableConstraintBoundary(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		source string
		reject bool
	}{
		{`constraint Pair<E>=comparable&~[0]E;function use<A extends Pair<A>>():void{}`, true},
		{`constraint Pair<E>=comparable&~[1]E;constraint Alias<E>=Pair<E>;function use<A extends Alias<A>>():void{}`, true},
		{`constraint Pair<E>=comparable&~[1]E;function use<A extends Pair<B>,B extends Pair<A>>():void{}`, true},
		{`constraint Alternatives<E>=~int|~[1]E;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(x:A):A{return x+x;}`, false},
		{`constraint Alternatives<E>=~[2]int|~[1]E;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(x:A):int{return x[0];}`, false},
		{`type Score=distinct int;constraint Alternatives<E>=Score|~[1]E;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(x:A):A{return x+x;}`, false},
		{`struct Box<E>{value:E;}constraint Alternatives<E,F>=~[1]E|Box<F>|~int;constraint Choice<E,F>=comparable&Alternatives<E,F>;function use<A extends Choice<A,int[]>>(x:A):A{return x+x;}`, false},
		{`struct Link<E>{value:*E;}constraint Alternatives<E>=int|~[1]E|Link<E>;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>():void{}`, true},
		{`interface Peer<E>{function same(other:E):boolean;}constraint Alternatives<E>=~int|~[1]E;constraint Choice<E>=comparable&Alternatives<E>&Peer<E>;function use<A extends Choice<A>>(a:A,b:A):boolean{return a.same(b);}`, false},
		{`interface Peer<E>{function same(other:E):boolean;}constraint Alternatives<E>=~int|~[1]E;constraint Choice<E,F>=comparable&Alternatives<E>&Peer<F>;function use<A extends Choice<A,B>,B>(a:A,b:B):boolean{return a.same(b);}`, true},
		{`constraint Alternatives<E>=~[2]int|~[1]E|~GoChannel<E>;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(a:A,b:A):boolean{return a===b;}`, false},
		{`constraint Alternatives<E,F>=~[2]F|~[1]E;constraint Choice<E,F>=comparable&Alternatives<E,F>;function use<A extends Choice<A,B>,B extends comparable>():void{}`, true},
		{`constraint Alternatives<E>=int|~[1]E|~*E;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(a:A,b:A):boolean{return a===b;}`, false},
		{`constraint Alternatives<E,F>=int|~[1]E|~*F;constraint Choice<E,F>=comparable&Alternatives<E,F>;function use<A extends Choice<A,B>,B>():void{}`, true},
		{`struct Box<E>{value:E;}constraint Alternatives<E>=~[1]E|~*Box<Box<E>>;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(a:A,b:A):boolean{return a===b;}`, false},
		{`struct Box<E>{value:E;}constraint Alternatives<E,F>=~[1]E|~*Box<F>;constraint Choice<E,F>=comparable&Alternatives<E,F>;function use<A extends Choice<A,B>,B>():void{}`, true},
		{`struct Node<E>{next:*E;}constraint Alternatives<E>=~[1]E|~[2]Node<E>;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(a:A,b:A):boolean{return a===b;}`, false},
		{`struct Node<E>{next:E;}constraint Alternatives<E>=~[1]E|~[2]Node<E>;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>():void{}`, true},
		{`struct Node<E>{next:*E;values:int[];}constraint Alternatives<E>=~[1]E|~[2]Node<E>|~int;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(x:A):A{return x+x;}`, false},
		{`struct Node<E>{next:*E;}constraint Alternatives<E,F>=~[1]E|~[2]Node<F>;constraint Choice<E,F>=comparable&Alternatives<E,F>;function use<A extends Choice<A,B>,B>():void{}`, true},
		{`constraint Pointer<E>=comparable&~*E;function use<A extends Pointer<A>>():void{}`, false},
		{`constraint Pair<E>=comparable&~[1]E;function use<E extends comparable,A extends Pair<E>>():void{}`, false},
		{`constraint Pointer<E>=comparable&~*E;constraint Pair<E>=comparable&~[1]E;function use<A extends Pointer<B>,B extends Pair<A>>(a:B,b:B):boolean{return a===b;}`, false},
		{`constraint Channel<E>=comparable&~GoChannel<E>;constraint Pair<E>=comparable&~[1]E;function use<A extends Channel<B>,B extends Pair<A>>(a:B,b:B):boolean{return a===b;}`, false},
		{`constraint Pointer<E>=comparable&~*E;constraint Pair<E>=comparable&~[1]E;function use<A extends Pointer<B>,C extends Pair<A>,B extends Pair<C>>(a:B,b:B):boolean{return a===b;}`, false},
	} {
		t.Run(test.source, func(t *testing.T) {
			diagnostics := strings.Join(checkSource(t, test.source), "\n")
			if test.reject && !strings.Contains(diagnostics, "recursive comparable type-set bound cannot be resolved") || !test.reject && diagnostics != "" {
				t.Fatalf("diagnostics=%s", diagnostics)
			}
		})
	}
}

func TestSourceConstraintStorageCompletion(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ source, want string }{
		{`struct Holder<E>{value:E;}constraint Box<E>=comparable&Holder<E>;function use<A extends Box<A>>():void{}`, "recursive comparable type-set bound cannot be resolved"},
		{`struct Holder<E>{value:E;}constraint Box<E>=Holder<E>;`, ""},
		{`struct Holder{value:int;}constraint Box=comparable&Holder;`, ""},
		{`struct Holder<E>{value:E;}constraint Box<E>=comparable&~[1]Holder<E>;`, ""},
		{`struct Holder<E>{value:E;}constraint Box<E>=comparable&Holder<E>;constraint Pointer<E>=~*E;struct Pair<P extends Pointer<S>,S extends Box<P>>{value:S;}`, ""},
		{`struct Holder<E>{value:E;}constraint Box<E>=comparable&Holder<*E>;constraint Array<E>=comparable&~[1]E;struct Pair<P extends Box<S>,S extends Array<P>>{value:S;public function same(other:S):boolean{return this.value===other;}}`, ""},
		{`struct Holder<E>{value:E;}constraint Box<E>=comparable&Holder<E>;constraint Array<E>=comparable&~[1]E;struct Pair<P extends Box<S>,S extends Array<P>>{value:S;}`, "recursive comparable type-set bound cannot be resolved"},
		{`constraint Alternatives<E>=int|~[1]E;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(x:A):A{return x;}type Score=distinct int;function bad(x:Score):Score{return use(x);}`, "does not satisfy"},
		{`constraint Alternatives<E>=bstring|~[1]E;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(x:A):A{return x;}function bad(x:string):string{return use(x);}`, "type parameter constraint"},
		{`constraint Alternatives<E>=[2]int|~[1]E;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(x:A):A{return x;}type Score=distinct [2]int;function bad(x:Score):Score{return use(x);}`, "does not satisfy"},
		{`constraint Alternatives<E>=[2]bstring|~[1]E;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(x:A):A{return x;}function bad(x:[2]string):[2]string{return use(x);}`, "type parameter constraint"},
		{`struct Key{value:int;}struct Other{value:int;}constraint Alternatives<E>=Key|~[1]E;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(x:A):A{return x;}function bad(x:Other):Other{return use(x);}`, "does not satisfy"},
		{`struct Key<E>{value:E;}constraint Alternatives<E>=Key<bstring>|~[1]E;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(x:A):A{return x;}function bad(x:Key<string>):Key<string>{return use(x);}`, "type parameter constraint"},
		{`interface Reader{function read():int;}constraint Alternatives<E>=~int|~[1]E;constraint Choice<E>=comparable&Alternatives<E>&Reader;function use<A extends Choice<A>>(x:A):int{return x.read();}function bad(x:int):int{return use(x);}`, "does not satisfy"},
		{`interface Reader{function read():string;}constraint Alternatives<E>=~int|~[1]E;constraint Choice<E>=comparable&Alternatives<E>&Reader;function use<A extends Choice<A>>(x:A):string{return x.read();}type Score=distinct int;public function read(this:Score):bstring{return b"score";}function bad(x:Score):string{return use(x);}`, "does not satisfy"},
		{`interface Peer<E>{function same(other:E):boolean;}constraint Alternatives<E>=~int|~[1]E;constraint Choice<E>=comparable&Alternatives<E>&Peer<E>;function use<A extends Choice<A>>(x:A,y:A):boolean{return x.same(y);}type Score=distinct int;public function same(this:Score,other:Score):boolean{return this===other;}function run(x:Score,y:Score):boolean{return use(x,y);}`, ""},
		{`interface Peer<E>{function same(other:E):boolean;}constraint Alternatives<E>=~int|~[1]E;constraint Choice<E>=comparable&Alternatives<E>&Peer<E>;function use<A extends Choice<A>>(x:A,y:A):boolean{return x.same(y);}type Score=distinct int;public function same(this:Score,other:int):boolean{return other===0;}function bad(x:Score,y:Score):boolean{return use(x,y);}`, "does not satisfy"},
		{`constraint Alternatives<E>=~[1]E|~*E;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(a:A,b:A):boolean{return a===b;}function bad(a:*int,b:*int):boolean{return use(a,b);}`, "does not satisfy"},
		{`constraint Alternatives<E>=~[1]E|*E;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(a:A,b:A):boolean{return a===b;}type Link=distinct *Link;function bad(a:Link,b:Link):boolean{return use(a,b);}`, "does not satisfy"},
		{`constraint Alternatives<E>=~[1]E|~GoSendChannel<E>;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(a:A,b:A):boolean{return a===b;}type Inbox=distinct GoReceiveChannel<Inbox>;function bad(a:Inbox,b:Inbox):boolean{return use(a,b);}`, "does not satisfy"},
		{`struct Box<E>{value:E;}constraint Alternatives<E>=~[1]E|~*Box<E>;constraint Choice<E>=comparable&Alternatives<E>;function use<A extends Choice<A>>(a:A,b:A):boolean{return a===b;}type Link=distinct *Box<Link>;type Other=distinct *Box<Link>;function bad(a:Other,b:Other):boolean{return use(a,b);}`, "does not satisfy"},
	} {
		t.Run(test.source, func(t *testing.T) {
			diagnostics := strings.Join(checkSource(t, test.source), "\n")
			if test.want == "" && diagnostics != "" || test.want != "" && !strings.Contains(diagnostics, test.want) {
				t.Fatalf("diagnostics=%s", diagnostics)
			}
		})
	}
}

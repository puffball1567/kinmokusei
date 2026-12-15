package sema

import (
	"strings"
	"testing"
)

func TestReferenceCollectionContracts(t *testing.T) {
	t.Parallel()
	const setup = `
interface Readable { function read():int; }
class Base implements Readable {
  constructor(public n:int){}
  public virtual function read():int{return this.n;}
}
class Child extends Base {
  constructor(n:int){super(n);}
  public override function read():int{return 2*this.n;}
}
alias Maybe=Base|null;
type List<T>=distinct T[];
type Table<K,V>=distinct Map<K,V>;
type Items=distinct Base[];
type Optional=distinct Maybe[];
type Index=distinct Map<Base,Maybe>;
`
	for _, tc := range []struct{ name, body, want string }{
		{"upcast in literal", "function f():List<Base>{return [new Child(3)];}", ""},
		{"interface in literal", "function f():List<Readable>{return [new Base(1)];}", ""},
		{"nullable literal", "function f():List<Maybe>{return [null,new Child(1)];}", ""},
		{"explicit null", "function f():List<Base>{return [null];}", "cannot use null"},
		{"raw nil", "function f():Items{return [nil];}", "cannot use nil"},
		{"generic non-null allocation", "function f():List<Base>{return make[List<Base>](2);}", "zero value"},
		{"direct non-null allocation", "function f():Items{return make[Items](1);}", "zero value"},
		{"empty initialized length", "function f():Items{return make[Items](0,4);}", ""},
		{"nullable allocation", "function f():List<Maybe>{return make[List<Maybe>](2);}", ""},
		{"non-null interface allocation", "function f():List<Readable>{return make[List<Readable>](1);}", "zero value"},
		{"non-null clear", "function f(a:List<Base>):void{clear(a);}", "zero values"},
		{"nullable clear", "function f(a:Optional):void{clear(a);}", ""},
		{"non-null copy", "function f(a:Items,b:List<Maybe>):void{copy(a,b);}", "does not match"},
		{"non-null append", "function f(a:List<Base>,b:Optional):void{_=append(a,b...);}", "does not match"},
		{"invariant assignment", "function f(a:List<Maybe>):List<Base>{return a;}", "cannot use"},
		{"invariant conversion", "function f(a:List<Maybe>):Items{return Items(a);}", "cannot convert"},
		{"invariant source slice", "function f(a:Maybe[]):Items{return a;}", "cannot use"},
		{"child slice", "function f(a:Child[]):Items{return a;}", "cannot use"},
		{"map key", "function f(m:Index):void{delete(m,null);}", "cannot use null"},
		{"map accepts nullable key", "function f(m:Table<Maybe,int>):void{delete(m,null);}", ""},
		{"map rejects missing guard", "function f(m:Table<int,Base>):Base{return m[1];}", "cannot use"},
		{"map checks value", "function f(m:Table<int,Base>):void{m[1]=null;}", "cannot use null"},
		{"nullable reslice", "function f(a:List<Maybe>):Base{return a[:][0];}", "cannot use"},
		{"nullable range", "function f(a:Optional):void{for(const v of a){_=v.read();}}", "nullable"},
		{"nullable channel", "type Mail<T>=distinct GoChannel<T>;function f(m:Mail<Maybe>):void{m<-null;}", ""},
		{"non-null channel", "type Mail<T>=distinct GoChannel<T>;function f(m:Mail<Base>):void{m<-null;}", "cannot use null"},
		{"mixed range", "constraint S=Items|Optional;function f<T extends S>(a:T):void{for(const v of a){_=v.read();}}", "consistent source contracts"},
		{"mixed write", "constraint S=Optional|Items;function f<T extends S>(a:T):void{a[0]=null;}", "cannot be indexed"},
		{"mixed reslice preserves T", "constraint S=Optional|Items;function f<T extends S>(a:T):T{return a[:];}", ""},
		{"mixed reslice read", "constraint S=Items|Optional;function f<T extends S>(a:T):Base{return a[:][0];}", "cannot be indexed"},
		{"mixed fixed view", "type A=distinct [2]Base;type B=distinct [2]Maybe;constraint S=A|B;function f<T extends S>(a:T):Base[]{return a[:];}", "cannot be sliced"},
		{"same contract", "constraint S=Items|List<Base>;function f<T extends S>(a:T):Base{return a[0];}", ""},
		{"nullable source conversion", "function f(a:Maybe[]):Items{return Items(a);}", "cannot convert"},
		{"nullable key conversion", "function f(a:Map<Maybe,Maybe>):Index{return Index(a);}", "cannot convert"},
		{"nested nullability", "function f(a:List<Maybe[]>):List<Base[]>{return a;}", "cannot use"},
		{"inferred result", "function wrap<T>(x:T):List<T>{return [x];} function f(x:Maybe):List<Base>{return wrap(x);}", "cannot use"},
		{"direct class", "type Other=distinct Base;", "cannot yet be used"},
		{"direct interface", "type Other=distinct Readable;", "cannot yet be used"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(checkSource(t, setup+tc.body), "\n")
			if tc.want == "" && got != "" || tc.want != "" && !strings.Contains(got, tc.want) {
				t.Fatalf("diagnostics=%q, want %q", got, tc.want)
			}
		})
	}
}

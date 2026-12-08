package sema

import (
	gotypes "go/types"
	"strings"
	"testing"
)

func TestParameterConstraintDisjointIntersections(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, input, want string }{
		{"slice array", `constraint A<E>=~E[]|~[2]E;constraint B<E>=~E[]|~[3]E;constraint C<E>=A<E>&B<E>;function first<E,T extends C<E>>(xs:T):E{return xs[0];}function use(xs:int[]):int{return first(xs);}`, ""},
		{"channel directions", `constraint S<E>=~GoChannel<E>|~GoSendChannel<E>;constraint R<E>=~GoChannel<E>|~GoReceiveChannel<E>;constraint C<E>=S<E>&R<E>;function relay<E,T extends C<E>>(ch:T,x:E):E{ch<-x;const [value,open]=<-ch;if(!open){throw new Exception("closed");}return value;}`, ""},
		{"named exact", `type A<E>=distinct E[];type B<E>=distinct E[];constraint X<E>=A<E>|B<E>;constraint Y<E>=A<E>;constraint Z<E>=X<E>&Y<E>;function first<E,T extends Z<E>>(xs:T):E{return xs[0];}`, ""},
		{"named argument shapes", `type A<E>=distinct E[];constraint X<E>=A<E[]>|A<[2]E>;constraint Z<E>=X<E>&A<E[]>;`, ""},
		{"named underlying overlap", `type A<E>=distinct E[];constraint X<E>=A<E>|~[2]E;constraint Z<E>=X<E>&~E[];function first<E,T extends Z<E>>(xs:T):E{return xs[0];}`, ""},
		{"map slice", `constraint A<E>=~Map<string,E>|~E[];constraint C<E>=A<E>&~Map<string,E>;function get<E,T extends C<E>>(m:T):E{const [value,ok]=m["key"];if(!ok){throw new Exception("missing");}return value;}`, ""},
		{"nested pointer", `constraint A<E>=~*E[]|~*[2]E;constraint C<E>=A<E>&~*E[];`, ""},
		{"different array lengths", `constraint A<E>=~[2]E|~[3]E;constraint C<E>=A<E>&~[2]E;`, ""},
		{"nested channel directions", `constraint A<E>=~GoSendChannel<E>[]|~GoReceiveChannel<E>[];constraint C<E>=A<E>&~GoSendChannel<E>[];`, ""},
		{"nested fixed scalar", `constraint A<E>=~Map<int,E>[]|~Map<string,E>[];constraint C<E>=A<E>&~Map<int,E>[];`, ""},
		{"function arity", `alias One<E>=(v:E)=>E;alias Two<E>=(v:E,n:int)=>E;constraint A<E>=~One<E>|~Two<E>;constraint C<E>=A<E>&~(other:E)=>E;function keep<E,F extends C<E>>(fn:F):F{return fn;}`, ""},
		{"function results", `constraint A<E>=~(v:E)=>(E,int)|~(v:E)=>(E,string);constraint C<E>=A<E>&~(v:E)=>(E,int);`, ""},
		{"function variadic", `alias Fixed<E>=(v:E[])=>int;alias Rest<E>=(...v:E[])=>int;constraint A<E>=~Fixed<E>|~Rest<E>;constraint C<E>=A<E>&~Rest<E>;`, ""},
		{"record names", `constraint A<E>=~{value:E,left:int}|~{value:E,right:int};constraint C<E>=A<E>&~{left:int,value:E};`, ""},
		{"record arity", `constraint A<E>=~{value:E}|~{value:E,extra:int};constraint C<E>=A<E>&~{value:E};`, ""},
		{"record tags", `constraint C<E>=~{value:E}&~{Value:E};`, "no common types"},
		{"nested function field", `constraint A<E>=~{fn:(v:E)=>int}|~{fn:(v:E)=>boolean};constraint C<E>=A<E>&~{fn:(v:E)=>int};`, ""},
		{"function substitution matches", `constraint C<E>=~(v:E)=>int&~(other:string)=>int;function read<F extends C<string>>(f:F):int{return f("sample");}`, ""},
		{"record substitution matches", `constraint C<E>=~{value:E}&~{value:int};function keep<T extends C<int>>(x:T):T{return x;}`, ""},
		{"disjoint function intersection", `constraint C<E>=~(v:E)=>int&~(v:E,n:int)=>int;`, "no common types"},
		{"function nullable conflict", `class Item{}alias One<E>=(v:E)=>int;alias Two<E>=(v:E,n:int)=>int;constraint A<E>=~One<E>|~Two<E>;constraint C=A<Item>&~(v:Item|null)=>int;`, "incompatible nullable"},
		{"function nullable argument mismatch", `class Item{}alias One<E>=(v:E)=>int;alias Two<E>=(v:E,n:int)=>int;constraint A<E>=~One<E>|~Two<E>;constraint C<E>=A<E>&~One<E>;function use<T extends C<Item>>(f:T):void{}function bad(f:One<Item|null>):void{use(f);}`, "nullable type information does not match"},
		{"record text conflict", `constraint A<E>=~{value:E}|~{other:E};constraint C=A<string>&~{value:bstring};`, "incompatible nullable"},
		{"empty shapes", `constraint C<E>=~E[]&~[2]E;`, "no common types"},
		{"nested slice identity", `constraint C<E>=~E[][]&~E[];`, "no common types"},
		{"named identity", `type Box<E>=distinct E[];constraint C<E>=~E[]&~Box<E>[];`, "no common types"},
		{"callback identity", `alias Callback<E>=(value:E)=>int;constraint C<E>=~E[]&~Callback<E>[];`, "no common types"},
		{"record identity", `constraint C<E>=~E[]&~{value:E}[];`, "no common types"},
		{"same field parameter requires incompatible types", `constraint C<E>=~{left:E,right:E}&~{left:int,right:bstring};`, "no common types"},
		{"same function parameter spans input and output", `constraint C<E>=~(value:E)=>E&~(value:int)=>bstring;`, "no common types"},
		{"same parameter spans map key and value", `constraint C<E extends comparable>=~Map<E,E>&~Map<int,bstring>;`, "no common types"},
		{"incompatibility through another parameter", `constraint C<E,F>=~{first:E,second:E,third:F}&~{first:F,second:int,third:bstring};`, "no common types"},
		{"recursive identity through another parameter", `constraint C<E,F>=~{left:E,right:F}&~{left:F[],right:E};`, "no common types"},
		{"shared fields can match after substitution", `constraint C<E>=~{left:E,right:E}&~{left:int,right:int};function keep<S extends C<int>>(x:S):S{return x;}`, ""},
		{"shared fields can remain unresolved", `constraint C<E>=~{left:E,right:E}&~{left:int,right:int};function keep<E,S extends C<E>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"rejected alternative cannot constrain another alternative", `constraint A<E>=~{left:E,right:E}|int;constraint B=~{left:int,right:bstring}|~{left:bstring,right:bstring}|int;constraint C<E>=A<E>&B;function keep<E,S extends C<E>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"shared fields admit a consistent chain", `constraint C<E,F>=~{first:E,second:E,third:F}&~{first:F,second:int,third:int};function keep<S extends C<int,int>>(x:S):S{return x;}`, ""},
		{"scalar bound excludes a fixed element", `constraint Integral=~int|~int64;constraint C<E extends Integral>=~E[]&~bstring[];`, "no common types"},
		{"different scalar bounds cannot share an element", `constraint Integral=~int|~int64;constraint Text=~bstring;constraint C<E extends Integral,F extends Text>=~E[]&~F[];`, "no common types"},
		{"incompatible scalar bounds reach one parameter", `constraint Integral=~int;constraint Text=~bstring;constraint C<E extends Integral,F extends Text,G>=~{left:E,right:F}&~{left:G,right:G};`, "no common types"},
		{"overlapping scalar bounds remain unresolved", `constraint Integral=~int|~int64;constraint Other=~int64|~float32;constraint C<E,F>=~E[]&~F[];function keep<E extends Integral,F extends Other,S extends C<E,F>>(v:S):S{return v;}`, "type-set overlap still depends on unresolved type arguments"},
		{"a scalar bound can admit a distinct named type", `type Score=distinct int;constraint Integral=~int;constraint C<E>=~E[]&~Score[];function keep<E extends Integral,S extends C<E>>(v:S):S{return v;}`, "type-set overlap still depends on unresolved type arguments"},
		{"scalar bounds remove only conflicting alternatives", `constraint Integral=~int|~int64;constraint Text=~bstring;constraint A<E>=~E[]|int;constraint C<E,F>=A<E>&A<F>;function twice<E extends Integral,F extends Text,S extends C<E,F>>(x:S):S{return x*2;}`, ""},
		{"exact bounds distinguish names with the same storage", `type Score=distinct int;type Count=distinct int;constraint Scores=Score;constraint Counts=Count;constraint C<E extends Scores,F extends Counts>=~E[]&~F[];`, "no common types"},
		{"exact bound excludes another named element", `type Score=distinct int;type Count=distinct int;constraint Scores=Score;constraint C<E extends Scores>=~E[]&~Count[];`, "no common types"},
		{"fixed collection bounds exclude different array lengths", `constraint Pair=~[2]int;constraint Triple=~[3]int;constraint A<E>=~E[]|int;constraint C<E,F>=A<E>&A<F>;function twice<E extends Pair,F extends Triple,S extends C<E,F>>(x:S):S{return x*2;}`, ""},
		{"fixed collection bounds keep possible named overlap", `type Pair=distinct [2]int;constraint P=Pair;constraint Q=~[2]int;constraint C<E,F>=~E[]&~F[];function keep<E extends P,F extends Q,S extends C<E,F>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"concrete generic bounds exclude different array elements", `constraint Pair<T>=~[2]T;constraint C<E extends Pair<int>,F extends Pair<bstring>>=~E[]&~F[];`, "no common types"},
		{"closed deferred intersection supplies its surviving bound", `constraint Options<T>=~T[]|int;constraint Bound<T>=Options<T>&~int[];constraint C<E extends Bound<int>>=~E[]&~bstring[];`, "no common types"},
		{"specialized bounds keep possible named overlap", `type Pair<T>=distinct [2]T;constraint Exact<T>=Pair<T>;constraint Underlying<T>=~[2]T;constraint C<E,F>=~E[]&~F[];function keep<E extends Exact<int>,F extends Underlying<int>,S extends C<E,F>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"dependent collection bounds may overlap after substitution", `constraint Pair<T>=~[2]T;constraint C<E,F>=~E[]&~F[];function keep<T,E extends Pair<T>,F extends Pair<int>,S extends C<E,F>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"open type argument can be nested inside a composite", `constraint Pair<T>=~[2]T;constraint C<E,F>=~E[]&~F[];function keep<T,E extends Pair<T[]>,F extends Pair<int[]>,S extends C<E,F>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"symbolic bounds with different array lengths", `constraint Pair<T>=~[2]T;constraint Triple<T>=~[3]T;constraint A<E>=~E[]|int;constraint C<E,F>=A<E>&A<F>;function twice<T,U,E extends Pair<T>,F extends Triple<U>,S extends C<E,F>>(x:S):S{return x*2;}`, ""},
		{"symbolic bound excludes a fixed array length", `alias Triple=[3]int;constraint Pair<T>=~[2]T;constraint C<T,E extends Pair<T>>=~E[]&~Triple[];`, "no common types"},
		{"symbolic arguments still share one type across a record", `constraint R<T,U>=~{A:T,B:U};constraint C<T,E extends R<T,T>,F extends R<int,bstring>>=~E[]&~F[];`, "no common types"},
		{"a shared union alternative keeps symbolic overlap possible", `constraint A<T>=~[2]T|~T[];constraint B<T>=~[3]T|~T[];constraint C<E,F>=~E[]&~F[];function keep<T,U,E extends A<T>,F extends B<U>,S extends C<E,F>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"a symbolic bound may match a fixed union through any alternative", `constraint A<T>=~[2]T|~[3]T;constraint B=~[3]int|~[4]int;constraint C<E,F>=~E[]&~F[];function keep<T,E extends A<T>,F extends B,S extends C<E,F>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"exact unions must agree across three parameters", `type A=distinct int;type B=distinct int;type C=distinct int;constraint AB=A|B;constraint BC=B|C;constraint AC=A|C;constraint X<E extends AB,F extends BC,G extends AC,H>=~{a:E,b:F,c:G}&~{a:H,b:H,c:H};`, "no common types"},
		{"symbolic union pairs can overlap without a shared type", `constraint AB<T>=~[2]T|~[3]T;constraint BC<T>=~[3]T|~[4]T;constraint AC<T>=~[2]T|~[4]T;constraint X<T,E extends AB<T>,F extends BC<T>,G extends AC<T>,H>=~{a:E,b:F,c:G}&~{a:H,b:H,c:H};`, "no common types"},
		{"symbolic bindings must agree across three bounds", `constraint Shape<A,B>=~{X:A,Y:B};constraint X<T,U,V,E extends Shape<T,int>,F extends Shape<bstring,U>,G extends Shape<V,V>,H>=~{a:E,b:F,c:G}&~{a:H,b:H,c:H};`, "no common types"},
		{"a bound respects equations from the original candidate pair", `constraint Pair<T>=~[2]T;constraint X<T,E extends Pair<T>>=~{X:E,Y:T}&~{X:[2]int,Y:bstring};`, "no common types"},
		{"another symbolic alternative can satisfy all three bounds", `constraint A<T>=~[2]T|~[3]T;constraint B<T>=~[3]T|~[4]T;constraint X<E,F,G,H>=~{a:E,b:F,c:G}&~{a:H,b:H,c:H};function keep<T,E extends A<T>,F extends A<T>,G extends B<T>,H,S extends X<E,F,G,H>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"a bound can agree with equations from the original candidate pair", `constraint Pair<T>=~[2]T;constraint X<E,T>=~{X:E,Y:T}&~{X:[2]int,Y:int};function keep<T,E extends Pair<T>,S extends X<E,T>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"comparable bound excludes slice element", `constraint X<E extends comparable>=~E[]&~int[][];`, "no common types"},
		{"comparable bound excludes a named map element", `type M=distinct Map<int,bstring>;constraint X<E extends comparable>=~E[]&~M[];`, "no common types"},
		{"comparable bound excludes a record containing a callback", `alias Record={call:(x:int)=>int};constraint X<E extends comparable>=~E[]&~Record[];`, "no common types"},
		{"comparable and slice bounds cannot share one type", `constraint Key=comparable;constraint Slice<T>=~T[];constraint X<T,E extends Key,F extends Slice<T>>=~E[]&~F[];`, "no common types"},
		{"an array element bound follows a substitution", `constraint Pair<T>=~[2]T;constraint X<T,E extends comparable,F extends Pair<T>>=~{X:E,Y:T}&~{X:F,Y:int[]};`, "no common types"},
		{"pointer to slice still satisfies comparable", `alias Pointer=*int[];constraint X<E>=~E[]&~Pointer[];function keep<E extends comparable,S extends X<E>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"only noncomparable alternatives are excluded", `constraint Both<T>=~T[]|~[2]T;constraint X<E,F>=~E[]&~F[];function keep<T,E extends comparable,F extends Both<T>,S extends X<E,F>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"matching pointer fields can force a noncomparable value field", `constraint Shape<A,B>=~{Value:A,Ref:*B};constraint X<T,U,E extends Shape<T,T>,F extends Shape<U,int[]>,H extends comparable>=~{A:E,B:F}&~{A:H,B:H};`, "no common types"},
		{"joint matches can force a noncomparable value field", `constraint Shape<A,B,C>=~{Value:A,First:*B,Second:*C};constraint X<T,U,V,W,Y,Z,E extends Shape<T,T,U>,F extends Shape<V,W,W>,G extends Shape<Y,Z,int[]>,H extends comparable>=~{A:E,B:F,C:G}&~{A:H,B:H,C:H};`, "no common types"},
		{"a comparable alternative can survive a rejected match", `constraint Shape<A,B>=~{Value:A,Ref:*B};constraint Options<U>=~{Value:U,Ref:*int[]}|~{Value:U,Ref:*int};constraint X<E,F,H>=~{A:E,B:F}&~{A:H,B:H};function keep<T,U,E extends Shape<T,T>,F extends Options<U>,H extends comparable,S extends X<E,F,H>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"slice hidden behind a pointer is still comparable after a match", `constraint Shape<T>=~{Value:*T};constraint X<E,F,H>=~{A:E,B:F}&~{A:H,B:H};function keep<T,E extends Shape<T>,F extends Shape<int[]>,H extends comparable,S extends X<E,F,H>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"nested substitution must satisfy its scalar bound", `constraint Integer=~int;constraint Shape<T>=~{Value:T};constraint X<T extends Integer,E extends Shape<T>,F extends Shape<bstring>>=~E[]&~F[];`, "no common types"},
		{"nested parameters forced equal must share a permitted type", `constraint Integer=~int;constraint Text=~bstring;constraint Shape<T>=~{Value:T};constraint X<T extends Integer,U extends Text,E extends Shape<T>,F extends Shape<U>>=~E[]&~F[];`, "no common types"},
		{"nested substitution must satisfy its comparable bound", `constraint Shape<T>=~{Value:*T};constraint X<T extends comparable,E extends Shape<T>,F extends Shape<int[]>>=~E[]&~F[];`, "no common types"},
		{"other alternatives remain available after a nested bound rejects a match", `constraint Integer=~int;constraint Shape<T>=~{Value:T};constraint Options=~{Value:bstring}|~{Value:int};constraint X<E,F>=~E[]&~F[];function keep<T extends Integer,E extends Shape<T>,F extends Options,S extends X<E,F>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"nested underlying constraint accepts a named argument", `type Score=distinct int;constraint Integer=~int;constraint Shape<T>=~{Value:T};constraint X<E,F>=~E[]&~F[];function keep<T extends Integer,E extends Shape<T>,F extends Shape<Score>,S extends X<E,F>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"a nested dependent bound uses both substitutions from the match", `constraint Pair<T>=~[2]T;constraint Shape<T,A>=~{First:T,Second:A};constraint X<T,A extends Pair<T>,E extends Shape<T,A>,F extends Shape<int,[2]bstring>>=~E[]&~F[];`, "no common types"},
		{"nested parameters must have compatible dependent bounds", `constraint Pair<T>=~[2]T;constraint Triple<T>=~[3]T;constraint Shape<A>=~{Value:A};constraint X<T,U,A extends Pair<T>,B extends Triple<U>,E extends Shape<A>,F extends Shape<B>>=~E[]&~F[];`, "no common types"},
		{"a nested dependent bound allows a consistent substitution", `constraint Pair<T>=~[2]T;constraint Shape<T,A>=~{First:T,Second:A};constraint X<E,F>=~E[]&~F[];function keep<T,A extends Pair<T>,E extends Shape<T,A>,F extends Shape<int,[2]int>,S extends X<E,F>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"a failed dependent substitution leaves other alternatives available", `constraint Pair<T>=~[2]T;constraint Shape<T,A>=~{First:T,Second:A};constraint Options=~{First:int,Second:[2]bstring}|~{First:int,Second:[2]int};constraint X<E,F>=~E[]&~F[];function keep<T,A extends Pair<T>,E extends Shape<T,A>,F extends Options,S extends X<E,F>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"nested parameters require one match across three dependent bounds", `constraint AB<T>=~[2]T|~[3]T;constraint BC<T>=~[3]T|~[4]T;constraint AC<T>=~[2]T|~[4]T;constraint Shape<A,B,C>=~{A:A,B:B,C:C};constraint X<T,A extends AB<T>,B extends BC<T>,C extends AC<T>,D,E extends Shape<A,B,C>,F extends Shape<D,D,D>>=~E[]&~F[];`, "no common types"},
		{"nested parameters keep a match shared by three dependent bounds", `constraint AB<T>=~[2]T|~[3]T;constraint BC<T>=~[3]T|~[4]T;constraint Shape<A,B,C>=~{A:A,B:B,C:C};constraint X<E,F>=~E[]&~F[];function keep<T,A extends AB<T>,B extends BC<T>,C extends AB<T>,D,E extends Shape<A,B,C>,F extends Shape<D,D,D>,S extends X<E,F>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"different field bounds must agree on a shared element type", `constraint Pair<T>=~[2]T;constraint X<T,A extends Pair<T>,B extends Pair<T>>=~{Left:A,Right:B}&~{Left:[2]int,Right:[2]bstring};`, "no common types"},
		{"nested matches share dependent field substitutions", `constraint Pair<T>=~[2]T;constraint Shape<A,B>=~{Left:A,Right:B};constraint X<T,A extends Pair<T>,B extends Pair<T>,E extends Shape<A,B>,F extends Shape<[2]int,[2]bstring>>=~E[]&~F[];`, "no common types"},
		{"different field bounds can use the same element type", `constraint Pair<T>=~[2]T;constraint X<A,B>=~{Left:A,Right:B}&~{Left:[2]int,Right:[2]int};function keep<T,A extends Pair<T>,B extends Pair<T>,S extends X<A,B>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"a later alternative can satisfy both nested field bounds", `alias Record={A:int,B:bstring};constraint Options<T>=~{A:T,B:bstring}|~{A:int,B:T};constraint Pair<T>=~[2]T;constraint Shape<A,B>=~{Left:A,Right:B};constraint X<E,F>=~E[]&~F[];function keep<T,A extends Options<T>,B extends Pair<T>,E extends Shape<A,B>,F extends Shape<Record,[2]bstring>,S extends X<E,F>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"a concrete field and linked fields must agree on the same substitution", `constraint Pair<T>=~[2]T;constraint Shape<A,B,C>=~{A:A,B:B,C:C};constraint X<T,A extends Pair<T>,B extends Pair<T>,C extends Pair<bstring>,D,E extends Shape<A,B,C>,F extends Shape<[2]int,D,D>>=~E[]&~F[];`, "no common types"},
		{"a concrete field can resolve the linked parameter itself", `constraint Pair<T>=~[2]T;constraint Shape<A,B>=~{A:A,B:B};constraint X<T,A extends Pair<T>,B extends Pair<bstring>,E extends Shape<A,B>,F extends Shape<[2][2]int,T>>=~E[]&~F[];`, "no common types"},
		{"a concrete field and linked fields can share a viable substitution", `constraint Pair<T>=~[2]T;constraint Shape<A,B,C>=~{A:A,B:B,C:C};constraint X<E,F>=~E[]&~F[];function keep<T,A extends Pair<T>,B extends Pair<T>,C extends Pair<int>,D,E extends Shape<A,B,C>,F extends Shape<[2]int,D,D>,S extends X<E,F>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"a later concrete alternative can satisfy linked fields", `alias Record={A:int,B:bstring};constraint Options<T>=~{A:T,B:bstring}|~{A:int,B:T};constraint Pair<T>=~[2]T;constraint Shape<A,B,C>=~{A:A,B:B,C:C};constraint X<E,F>=~E[]&~F[];function keep<T,A extends Options<T>,B extends Pair<T>,C extends Pair<bstring>,D,E extends Shape<A,B,C>,F extends Shape<Record,D,D>,S extends X<E,F>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"a field match merges formerly separate linked bounds", `constraint Fn<T,U>=~(value:T)=>U;constraint Integer=~int;constraint Text=~bstring;constraint Shape<A,B,C>=~{A:A,B:B,C:C};constraint X<T,U,V,A extends Fn<T,U>,B extends Integer,C extends Text,E extends Shape<A,B,C>,F extends Shape<(value:V)=>V,T,U>>=~E[]&~F[];`, "no common types"},
		{"merged linked bounds can preserve a shared alternative", `constraint Fn<T,U>=~(value:T)=>U;constraint First=~int|~int64;constraint Second=~int64|~bstring;constraint Shape<A,B,C>=~{A:A,B:B,C:C};constraint X<E,F>=~E[]&~F[];function keep<T,U,V,A extends Fn<T,U>,B extends First,C extends Second,E extends Shape<A,B,C>,F extends Shape<(value:V)=>V,T,U>,S extends X<E,F>>(x:S):S{return x;}`, "type-set overlap still depends on unresolved type arguments"},
		{"empty direction", `constraint C<E>=~GoSendChannel<E>&~GoReceiveChannel<E>;`, "no common types"},
		{"excluded array", `constraint A<E>=~E[]|~[2]E;constraint C<E>=A<E>&~E[];function f<E,T extends C<E>>(xs:T):void{}function bad(xs:[2]int):void{f<int,[2]int>(xs);}`, "does not satisfy"},
		{"dependent map keys", `constraint C<K extends comparable,E>=~Map<K,E>&~Map<int,E>;function drop<M extends C<int,string>>(m:M):void{delete(m,1);}`, ""},
		{"dependent nested", `constraint C<E,F>=~*E[]&~*F[];function keep<T extends C<int,int>>(x:T):T{return x;}`, ""},
		{"named dependent arguments", `type A<E>=distinct E[];constraint C<E>=A<E>&A<int>;function keep<S extends C<int>>(xs:S):S{return xs;}function use(xs:A<int>):A<int>{return keep(xs);}`, ""},
		{"nullable shape", `class Item{}alias Maybe=Item|null;constraint A<E>=~E[]|~[2]E;constraint B<E>=A<E>&~E[];function get<E,T extends B<E>>(xs:T):E{return xs[0];}function bad(xs:Maybe[]):Item{return get(xs);}`, "cannot use"},
		{"nullable conflict", `class Item{}alias Maybe=Item|null;constraint A<E>=~E[]|~[2]E;constraint C=A<Item>&~Maybe[];`, "incompatible nullable"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := strings.Join(checkSource(t, test.input), "\n")
			if test.want == "" && got != "" || test.want != "" && !strings.Contains(got, test.want) {
				t.Fatalf("diagnostics=%s want=%q", got, test.want)
			}
		})
	}
}

func TestJointConstraintSearchRestoresBindingsAndKeepsUndecidedMatches(t *testing.T) {
	t.Parallel()
	any := gotypes.NewInterfaceType(nil, nil).Complete()
	element := gotypes.NewTypeParam(gotypes.NewTypeName(0, nil, "E", nil), any)
	array := func(length int64, elem gotypes.Type) *gotypes.Term {
		return gotypes.NewTerm(true, gotypes.NewArray(elem, length))
	}
	i, s := gotypes.Typ[gotypes.Int], gotypes.Typ[gotypes.String]
	sets := [][]*gotypes.Term{{array(2, element), array(3, element)}, {array(2, s), array(3, i)}, {array(3, i)}}
	bindings := constraintTypeBindings{}
	attempts := 100
	if !bindings.mayChooseCommonTerm(nil, sets, false, &attempts) {
		t.Fatal("the second alternative must remain available after the first one fails")
	}
	if len(bindings.values) != 0 || len(bindings.parameters) != 0 {
		t.Fatal("the search must restore bindings after a successful match")
	}
	sets[2][0] = array(3, s)
	if bindings.mayChooseCommonTerm(nil, sets, false, &attempts) {
		t.Fatal("no alternative can match every restriction")
	}
	attempts = 2
	if !bindings.mayChooseCommonTerm(nil, sets, false, &attempts) {
		t.Fatal("running out of attempts must leave the match undecided")
	}
	if len(bindings.values) != 0 || len(bindings.parameters) != 0 {
		t.Fatal("the search must restore bindings even when it runs out of attempts")
	}
}

func TestNestedConstraintSearchHonorsSharedLimit(t *testing.T) {
	t.Parallel()
	any := gotypes.NewInterfaceType(nil, nil).Complete()
	element := gotypes.NewTypeParam(gotypes.NewTypeName(0, nil, "E", nil), any)
	bound := func(first, second int64) constraintBoundTerms {
		return constraintBoundTerms{symbolic: true, terms: []*gotypes.Term{
			gotypes.NewTerm(true, gotypes.NewArray(element, first)),
			gotypes.NewTerm(true, gotypes.NewArray(element, second)),
		}}
	}
	bounds := []constraintBoundTerms{bound(2, 3), bound(3, 4), bound(2, 4)}
	bindings := &constraintTypeBindings{}
	attempts := 1
	if intersectConstraintBounds(bounds, bindings, &attempts).empty() || attempts != 0 {
		t.Fatalf("interrupted search should retain the candidate and consume its allowance, got %d remaining", attempts)
	}
	if intersectConstraintBounds(bounds, bindings, &attempts).empty() {
		t.Fatal("the follow-up must preserve the candidate after the shared allowance is exhausted")
	}
	if !intersectConstraintBounds(bounds, bindings, nil).empty() {
		t.Fatal("a complete search should prove that no length satisfies all three bounds")
	}
}

func TestConstraintValueBoundsShareSubstitutions(t *testing.T) {
	t.Parallel()
	any := gotypes.NewInterfaceType(nil, nil).Complete()
	element := gotypes.NewTypeParam(gotypes.NewTypeName(0, nil, "E", nil), any)
	pair := func(elem gotypes.Type) *gotypes.Term { return gotypes.NewTerm(false, gotypes.NewArray(elem, 2)) }
	bound := constraintBoundTerms{terms: []*gotypes.Term{pair(element)}, symbolic: true}
	checks := []constraintValueBound{{bound: bound, value: pair(gotypes.Typ[gotypes.Int])}, {bound: bound, value: pair(gotypes.Typ[gotypes.String])}}
	bindings := &constraintTypeBindings{}
	cache := constraintBoundTermCache{}
	attempts := 1
	if !cache.maySatisfyValueBounds(bindings, checks, nil, &attempts) || len(bindings.parameters) != 0 {
		t.Fatal("an interrupted search must keep the candidate and roll back its substitution")
	}
	attempts = 2
	if cache.maySatisfyValueBounds(bindings, checks, nil, &attempts) || len(bindings.parameters) != 0 {
		t.Fatal("both matches require the same element type, and a failed search must roll back")
	}
}

// Every proven exclusion must still be disjoint after independently replacing
// both parameters. This guards against confusing assignment with type identity.
func TestConstraintDisjointnessSurvivesSubstitution(t *testing.T) {
	t.Parallel()
	any := gotypes.NewInterfaceType(nil, nil).Complete()
	e := gotypes.NewTypeParam(gotypes.NewTypeName(0, nil, "E", nil), any)
	f := gotypes.NewTypeParam(gotypes.NewTypeName(0, nil, "F", nil), any)
	i, s := gotypes.Typ[gotypes.Int], gotypes.Typ[gotypes.String]
	named := func(name string) *gotypes.Named {
		return gotypes.NewNamed(gotypes.NewTypeName(0, nil, name, nil), gotypes.NewSlice(i), nil)
	}
	a, b := named("A"), named("B")
	patterns := []gotypes.Type{e, f, i, s, a, b}
	generic := gotypes.NewNamed(gotypes.NewTypeName(0, nil, "Box", nil), gotypes.NewSlice(e), nil)
	generic.SetTypeParams([]*gotypes.TypeParam{e})
	for _, argument := range []gotypes.Type{e, f, gotypes.NewSlice(e), gotypes.NewArray(e, 2)} {
		instance, err := gotypes.Instantiate(nil, generic, []gotypes.Type{argument}, false)
		if err != nil {
			t.Fatal(err)
		}
		patterns = append(patterns, instance)
	}
	for _, value := range []gotypes.Type{e, f, i} {
		patterns = append(patterns, gotypes.NewSlice(value), gotypes.NewArray(value, 2), gotypes.NewArray(value, 3),
			gotypes.NewPointer(value), gotypes.NewMap(s, value), gotypes.NewChan(gotypes.SendRecv, value),
			gotypes.NewChan(gotypes.SendOnly, value), gotypes.NewChan(gotypes.RecvOnly, value),
			gotypes.NewSlice(gotypes.NewMap(i, value)), gotypes.NewSlice(gotypes.NewMap(s, value)))
	}
	structure := func(name string, pkg *gotypes.Package, value gotypes.Type, tag string, embedded bool) *gotypes.Struct {
		return gotypes.NewStruct([]*gotypes.Var{gotypes.NewField(0, pkg, name, value, embedded)}, []string{tag})
	}
	for _, value := range []gotypes.Type{e, f, i} {
		patterns = append(patterns,
			gotypes.NewSignatureType(nil, nil, nil, gotypes.NewTuple(gotypes.NewVar(0, nil, "x", value)), nil, false),
			gotypes.NewSignatureType(nil, nil, nil, gotypes.NewTuple(gotypes.NewVar(0, nil, "y", value)), nil, false),
			gotypes.NewSignatureType(nil, nil, nil, gotypes.NewTuple(gotypes.NewVar(0, nil, "xs", gotypes.NewSlice(value))), nil, true),
			gotypes.NewSignatureType(nil, nil, nil, nil, gotypes.NewTuple(gotypes.NewVar(0, nil, "result", value)), false),
			structure("Value", nil, value, `json:"value"`, false),
			structure("Value", nil, value, `json:"other"`, false),
			structure("hidden", gotypes.NewPackage("example.test/one", "same"), value, "", false),
			structure("hidden", gotypes.NewPackage("example.test/two", "same"), value, "", false),
		)
	}
	patterns = append(patterns, structure("A", nil, a, "", true), structure("A", nil, a, "", false))
	patterns = append(patterns, gotypes.NewSlice(gotypes.NewSlice(e)), gotypes.NewArray(gotypes.NewPointer(e), 2))
	for _, pair := range [][2]gotypes.Type{
		{e, e}, {e, f}, {f, e}, {i, i}, {i, s}, {s, i}, {e, gotypes.NewSlice(f)}, {gotypes.NewSlice(e), f},
	} {
		patterns = append(patterns, gotypes.NewStruct([]*gotypes.Var{
			gotypes.NewField(0, nil, "Left", pair[0], false),
			gotypes.NewField(0, nil, "Right", pair[1], false),
		}, nil))
	}
	recursive := gotypes.NewNamed(gotypes.NewTypeName(0, nil, "Recursive", nil), nil, nil)
	recursive.SetUnderlying(gotypes.NewSlice(recursive))
	arguments := []gotypes.Type{i, s, a, recursive, gotypes.NewSlice(i), gotypes.NewArray(i, 2), gotypes.NewChan(gotypes.SendOnly, i)}
	for _, left := range patterns {
		for _, right := range patterns {
			for _, tilde := range [][2]bool{{false, false}, {true, false}, {false, true}, {true, true}} {
				a, b := gotypes.NewTerm(tilde[0], left), gotypes.NewTerm(tilde[1], right)
				if !constraintTermsProvablyDisjoint(a, b) {
					continue
				}
				for _, x := range arguments {
					for _, y := range arguments {
						bindings := map[gotypes.Type]gotypes.Type{e: x, f: y}
						l := gotypes.NewTerm(a.Tilde(), substituteConstraintType(a.Type(), bindings))
						r := gotypes.NewTerm(b.Tilde(), substituteConstraintType(b.Type(), bindings))
						if typeSetTermsOverlap(l, r) {
							t.Fatalf("%s and %s overlap after E=%s F=%s", a, b, x, y)
						}
					}
				}
			}
		}
	}
}

package sema

import (
	gotoken "go/token"
	gotypes "go/types"
	"strings"
	"testing"
)

func TestConstraintIntersectionSemanticMatrix(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, source, want string }{
		{"union intersection", `constraint Both=A&B; constraint A=~int|~string; constraint B=~int|~int8; function twice<T extends Both>(x:T):T{return x*2;} function use():int{return twice(3);}`, ""},
		{"reject excluded type", `constraint A=~int|~string; constraint B=~int|~int8; constraint Both=A&B; function keep<T extends Both>(x:T):T{return x;} function bad(x:int8):int8{return keep(x);}`, "does not satisfy"},
		{"exact left", `type Score=distinct int; constraint Only=Score&~int; function keep<T extends Only>(x:T):T{return x;} function use():Score{return keep(Score(3));}`, ""},
		{"exact right", `type Score=distinct int; constraint Only=~int&Score; function keep<T extends Only>(x:T):T{return x;} function bad(x:int):int{return keep(x);}`, "does not satisfy"},
		{"repeat and reuse", `constraint A=~int|~string; constraint Both=A&A&A; constraint More=Both|~boolean; function keep<T extends More>(x:T):T{return x;}`, ""},
		{"repeat generic union", `constraint A<E>=~E[]|~[2]E; constraint Both<E>=A<E>&A<E>;`, ""},
		{"reordered generic union", `constraint A<E>=~E[]|~[2]E; constraint B<E>=~[2]E|~E[]; constraint Both<E>=A<E>&B<E>;`, ""},
		{"overlap in containing union", `constraint Both=~int&int; constraint Bad=Both|int;`, "overlaps an earlier term"},
		{"empty", `constraint Bad=~int&string;`, "no common types"},
		{"empty stays empty", `constraint Bad=int&string&int;`, "no common types"},
		{"cycle", `constraint A=B&int; constraint B=A&int;`, "constraint declaration cycle"},
		{"invalid reference", `constraint A=Missing&int;`, "unknown type"},
		{"invalid underlying", `constraint A=~int; constraint B=~A&A;`, "cannot name a constraint"},
		{"interface operand", `import go io from "io"; constraint A=io.Reader&~int;`, ""},
		{"generic inference", `constraint Base<E>=~E[]; constraint Slice<E>=Base<E>&~E[]; function copy<S extends Slice<E>,E>(xs:S):E[]{let result:E[]=[];for(const x of xs){result=append(result,x);}return result;} function use(xs:int[]):int[]{return copy(xs);}`, ""},
		{"concrete generic intersection", `constraint Base<E>=~E[]; constraint Slice=Base<int>&~int[]; function use<S extends Slice>(xs:S):int{let total=0;for(const x of xs){total+=x;}return total;}`, ""},
		{"dependent match", `constraint Slice<E>=~E[]&~int[]; function first<S extends Slice<int>>(xs:S):int{return xs[0];} function use(xs:int[]):int{return first(xs);}`, ""},
		{"dependent match alongside concrete", `constraint A<E>=~E[]|int; constraint B=~int[]|int; constraint Both<E>=A<E>&B; function keep<S extends Both<int>>(x:S):S{return x;} function use(xs:int[]):int[]{return keep(xs);}`, ""},
		{"dependent match drops one alternative", `constraint A<E>=~E[]|int; constraint B=~int[]|int; constraint Both<E>=A<E>&B; function twice<S extends Both<boolean>>(x:S):S{return x*2;}`, ""},
		{"alternatives overlap after substitution", `constraint A<E>=~E[]|int[]; constraint Both<E>=A<E>&~int[]&~int[]; function first<S extends Both<int>>(xs:S):int{return xs[0];}`, ""},
		{"dependent match in composition", `constraint Both<E>=~E[]&~int[]; constraint Slice=Both<int>&~int[]; function first<S extends Slice>(xs:S):int{return xs[0];}`, ""},
		{"shared element", `constraint Both<E,F>=~E[]&~F[]; function first<E,S extends Both<E,E>>(xs:S):E{return xs[0];} function use(xs:int[]):int{return first(xs);}`, ""},
		{"shared element in composition", `constraint Both<E,F>=~E[]&~F[]; constraint Same<E>=Both<E,E>&~E[]; function first<E,S extends Same<E>>(xs:S):E{return xs[0];}`, ""},
		{"shared callback", `constraint Both<E,F>=~(value:E)=>E&~(value:F)=>F; function call<E,Fn extends Both<E,E>>(f:Fn,x:E):E{return f(x);}`, ""},
		{"shared element preserves concrete nullability", `class Leaf{} alias Maybe=Leaf|null; constraint Both<E,F>=~E[]&~F[]; function first<E,S extends Both<E,E>>(xs:S):E{return xs[0];} function bad(xs:Maybe[]):Leaf{return first<Leaf,Maybe[]>(xs);}`, "does not match S type parameter constraint"},
		{"shared record", `constraint Both<E,F>=~{value:E}&~{value:F}; function keep<E,T extends Both<E,E>>(x:T):T{return x;}`, ""},
		{"unused type parameter does not affect overlap", `constraint Both<E,F>=~E[]&~int[]; function first<F,S extends Both<int,F>>(xs:S):int{return xs[0];}`, ""},
		{"recursive symbolic equation has no common types", `constraint Both<E,F>=~E[]&~F[]; function keep<E,S extends Both<E,E[]>>(xs:S):S{return xs;}`, "no common types"},
		{"recursive symbolic alternative leaves int", `constraint A<E>=~E[]|int; constraint Both<E,F>=A<E>&A<F>; function twice<E,S extends Both<E,E[]>>(x:S):S{return x*2;}`, ""},
		{"nested distinct parameters may still match", `constraint Both<E,F>=~E[]&~F[]; function keep<E,F,S extends Both<E,F[]>>(xs:S):S{return xs;}`, "type-set overlap still depends on unresolved type arguments"},
		{"different symbolic elements", `constraint Both<E,F>=~E[]&~F[]; function keep<E,F,S extends Both<E,F>>(xs:S):S{return xs;}`, "type-set overlap still depends on unresolved type arguments"},
		{"disjoint symbolic alternatives leave int", `constraint A<E>=~E[]|int; constraint Both<E,F>=A<E>&A<F>; function twice<E,S extends Both<[2]E,E[]>>(x:S):S{return x*2;}`, ""},
		{"dependent match empty after substitution", `constraint Both<E>=~E[]&~int[]; function bad<S extends Both<int8>>(xs:S):S{return xs;}`, "no common types"},
		{"symbolic and fixed elements", `constraint Both<E>=~E[]&~int[]; function bad<E,S extends Both<E>>(xs:S):S{return xs;}`, "type-set overlap still depends on unresolved type arguments"},
		{"dependent match filters comparable", `constraint Both<E>=~[2]E&~[2]int&comparable; function same<S extends Both<int>>(a:S,b:S):boolean{return a===b;}`, ""},
		{"comparable shared pointers", `constraint Both<E,F>=~*E&~*F&comparable; function same<P extends Both<E,E>,E>(a:P,b:P):boolean{return a===b;}`, ""},
		{"comparable shared channels", `constraint Both<E,F>=~GoChannel<E>&~GoChannel<F>&comparable; function same<C extends Both<E,E>,E>(a:C,b:C):boolean{return a===b;}`, ""},
		{"comparable shared pointer fields", `struct Holder<E>{public value:*E;} constraint Both<E,F>=Holder<E>&Holder<F>&comparable; function same<H extends Both<E,E>,E>(a:H,b:H):boolean{return a===b;}`, ""},
		{"comparable closed operand", `constraint Key=comparable; constraint Both<E,F>=~*E&~*F&Key; function same<E,P extends Both<E,E>>(a:P,b:P):boolean{return a===b;}`, ""},
		{"comparable irrelevant parameter", `constraint Both<E,F>=~[2]E&~[2]int&comparable; function same<F,A extends Both<int,F>>(a:A,b:A):boolean{return a===b;}`, ""},
		{"comparable shared union excludes slice", `constraint Either<E>=~*E|~E[]; constraint Both<E,F>=Either<E>&Either<F>&comparable; function same<E,P extends Both<E,E>>(a:P,b:P):boolean{return a===b;} function bad(xs:int[]):boolean{return same<int,int[]>(xs,xs);}`, "does not satisfy"},
		{"comparable shared slice is still empty", `constraint Both<E,F>=~E[]&~F[]&comparable; function bad<E,S extends Both<E,E>>(a:S):S{return a;}`, "no common types"},
		{"comparable with an earlier shared parameter", `constraint Both<E,F>=~[2]E&~[2]F&comparable; function same<E extends comparable,S extends Both<E,E>>(a:S,b:S):boolean{return a===b;} function use(a:[2]int,b:[2]int):boolean{return same(a,b);}`, ""},
		{"comparable nested value storage", `struct Holder<E>{public value:E;} constraint Both<E,F>=Holder<Holder<E>>&Holder<Holder<F>>&comparable; function same<E extends comparable,S extends Both<E,E>>(a:S,b:S):boolean{return a===b;}`, ""},
		{"comparable with a later shared parameter", `constraint Both<E,F>=~[2]E&~[2]F&comparable; export function same<S extends Both<E,E>,E extends comparable>(a:S,b:S):boolean{return a===b;}`, "bound is unavailable for value storage"},
		{"comparable with a later nested parameter", `struct Holder<E>{public value:E;} constraint Both<E,F>=Holder<Holder<E>>&Holder<Holder<F>>&comparable; export function same<S extends Both<E,E>,E extends comparable>(a:S,b:S):boolean{return a===b;}`, "bound is unavailable for value storage"},
		{"comparable with an unconstrained earlier parameter", `constraint Both<E,F>=~[2]E&~[2]F&comparable; function same<E,S extends Both<E,E>>(a:S,b:S):boolean{return a===b;}`, "no common types"},
		{"comparable with a self-dependent parameter", `constraint Both<E,F>=~[2]E&~[2]F&comparable; export function same<E extends Both<E,E>>(a:E,b:E):boolean{return a===b;}`, "bound is unavailable for value storage"},
		{"comparable with an unfinished earlier parameter", `constraint Both<E,F>=~[2]E&~[2]F&comparable; constraint Pointer<E>=~*E; export function same<E extends Pointer<S>,S extends Both<E,E>>(a:S,b:S):boolean{return a===b;}`, "bound is unavailable for value storage"},
		{"comparable value intersection as a symbolic operand", `constraint Both<E,F>=~[2]E&~[2]F&comparable; constraint Same<E extends comparable>=Both<E,E>&~[2]E; function equal<E extends comparable,A extends Same<E>>(a:A,b:A):boolean{return a===b;}`, ""},
		{"comparable value intersection with a numeric operand bound", `constraint Numeric=~int|~int64; constraint Both<E,F>=~[2]E&~[2]F&comparable; constraint Same<E extends Numeric>=Both<E,E>&~[2]E; function equal<E extends Numeric,A extends Same<E>>(a:A,b:A):boolean{return a===b;}`, ""},
		{"comparable operand rejects a changing comparable type set", `constraint Options<E>=~[2]E|int; constraint Both<E,F>=Options<E>&Options<F>&comparable; constraint Same<E>=Both<E,E>;`, "comparable constraint operand requires a comparable bound for E"},
		{"comparable operand compares an earlier parameter after removing its term", `constraint Options<E>=~[2]E|int; constraint Both<E,F>=Options<E>&Options<F>&comparable; constraint Scalar<E extends comparable>=Both<E,E>&int; constraint Same<E extends comparable>=Scalar<E>; export function twice<E extends comparable,A extends Same<E>>(a:A):A{return a*2;}`, ""},
		{"comparable operand diagnoses later parameter after removing its term", `constraint Options<E>=~[2]E|int; constraint Both<E,F>=Options<E>&Options<F>&comparable; constraint Scalar<E extends comparable>=Both<E,E>&int; constraint Same<E extends comparable>=Scalar<E>; export function keep<A extends Same<E>,E extends comparable>(a:A):A{return a;}`, "bound is unavailable for value storage"},
		{"comparable operand permits later parameter behind a pointer", `constraint Both<E,F>=~[2]E&~[2]F&comparable; constraint Same<E extends comparable>=Both<E,E>; export function equal<A extends Same<*E>,E>(a:A,b:A):boolean{return a===b;}`, ""},
		{"generic comparable operand with earlier value bound", `constraint Choices<E>=~[2]E|~*E; constraint Checked<E>=Choices<E>&comparable; constraint Both<E,F>=Checked<E>&~*F; export function same<E extends comparable,P extends Both<E,E>>(a:P,b:P):boolean{return a===b;}`, ""},
		{"generic comparable operand with later value bound", `constraint Choices<E>=~[2]E|~*E; constraint Checked<E>=Choices<E>&comparable; constraint Both<E,F>=Checked<E>&~*F; export function keep<P extends Both<E,E>,E extends comparable>(p:P):P{return p;}`, "bound is unavailable for value storage"},
		{"generic comparable operand with a transitive hidden value bound", `constraint Choices<E>=~[2]E|~*E; constraint Checked<E>=Choices<E>&comparable; constraint Narrow<E>=Checked<E>&~*E; constraint Both<E,F>=Narrow<E>&~*F; export function keep<P extends Both<E,E>,E extends comparable>(p:P):P{return p;}`, "bound is unavailable for value storage"},
		{"generic comparable operand behind a pointer", `constraint Checked<E>=comparable&~*E; constraint Both<E,F>=Checked<E>&~*F; export function same<P extends Both<E,E>,E>(a:P,b:P):boolean{return a===b;}`, ""},
		{"dependent match empty through comparable", `constraint Both<E>=~E[]&~int[]&comparable; function bad<S extends Both<int>>(a:S):S{return a;}`, "no common types"},
		{"deferred nullable shape mismatch", `class Leaf{} alias Maybe=Leaf|null; constraint Both<E>=~E[]&~Leaf[]; function bad<S extends Both<Maybe>>(xs:S):S{return xs;}`, "incompatible nullable source types"},
		{"deferred nullable range", `class Leaf{public value:int=1;} alias Maybe=Leaf|null; constraint Both<E>=~E[]&~Maybe[]; function bad<S extends Both<Maybe>>(xs:S):int{for(const x of xs){return x.value;}return 0;}`, "nullable"},
		{"deferred nullable index", `class Leaf{public value:int=1;} alias Maybe=Leaf|null; constraint Both<E>=~E[]&~Maybe[]; function bad<S extends Both<Maybe>>(xs:S):int{return xs[0].value;}`, "nullable"},
		{"deferred nullable argument", `class Leaf{} alias Maybe=Leaf|null; constraint Both<E>=~E[]&~Leaf[]; function first<S extends Both<Leaf>>(xs:S):Leaf{return xs[0];} function bad(xs:Maybe[]):Leaf{return first(xs);}`, "nullable type information"},
		{"deferred text mismatch", `constraint Both<E>=~E[]&~string[]; function bad<S extends Both<bstring>>(xs:S):S{return xs;}`, "incompatible nullable source types"},
		{"deferred callback Result mismatch", `constraint Both<E>=~()=>Result<E>&~()=>(int,error); function bad<F extends Both<int>>(fn:F):F{return fn;}`, "incompatible callback Result effects"},
		{"nullable preserved", `class Leaf{public value:int=1;} alias Maybe=Leaf|null; constraint A=~Maybe[]; constraint B=A&A; function bad<S extends B>(xs:S):int{for(const x of xs){return x.value;}return 0;}`, "nullable"},
		{"nullable shape conflict", `class Leaf{} alias Maybe=Leaf|null; constraint A=~Leaf[]; constraint B=~Maybe[]; constraint Bad=A&B;`, "incompatible nullable source types"},
		{"nullable exact conflict", `class Leaf{} alias Maybe=Leaf|null; constraint A=Leaf[]&~Maybe[];`, "incompatible nullable source types"},
		{"generic nullable conflict", `class Leaf{} alias Maybe=Leaf|null; constraint A<E>=~E[]; constraint Bad=A<Leaf>&A<Maybe>;`, "incompatible nullable source types"},
		{"runtime misuse", `constraint A=int&~int; function bad(x:A):void{}`, "can only be used after 'extends'"},
	} {
		t.Run(test.name, func(t *testing.T) {
			diagnostics := checkSource(t, test.source)
			if test.want == "" && len(diagnostics) != 0 || test.want != "" && !strings.Contains(strings.Join(diagnostics, "\n"), test.want) {
				t.Fatalf("diagnostics=%v want=%q", diagnostics, test.want)
			}
		})
	}
}

func TestConstraintIntersectionOperandLimit(t *testing.T) {
	t.Parallel()
	source := "constraint A=" + strings.Repeat("~int&", 100) + "~int;"
	if diagnostics := checkSource(t, source); len(diagnostics) != 0 {
		t.Fatalf("intersection operands are not union terms: %v", diagnostics)
	}
}

func TestConstraintIntersectionParameterDetection(t *testing.T) {
	t.Parallel()
	any := gotypes.NewInterfaceType(nil, nil).Complete()
	parameter := gotypes.NewTypeParam(gotypes.NewTypeName(gotoken.NoPos, nil, "E", nil), any)
	variable := func(value gotypes.Type) *gotypes.Var { return gotypes.NewVar(gotoken.NoPos, nil, "value", value) }
	signature := func(value gotypes.Type) *gotypes.Signature {
		return gotypes.NewSignatureType(nil, nil, nil, gotypes.NewTuple(variable(value)), gotypes.NewTuple(), false)
	}
	named := gotypes.NewNamed(gotypes.NewTypeName(gotoken.NoPos, nil, "Box", nil), gotypes.NewSlice(parameter), nil)
	named.SetTypeParams([]*gotypes.TypeParam{parameter})
	instance, err := gotypes.Instantiate(nil, named, []gotypes.Type{parameter}, false)
	if err != nil {
		t.Fatal(err)
	}
	methodInterface := gotypes.NewInterfaceType([]*gotypes.Func{gotypes.NewFunc(gotoken.NoPos, nil, "Read", signature(parameter))}, nil).Complete()
	for _, value := range []gotypes.Type{
		parameter, instance, gotypes.NewSlice(parameter), gotypes.NewArray(parameter, 2),
		gotypes.NewPointer(parameter), gotypes.NewChan(gotypes.RecvOnly, parameter),
		gotypes.NewMap(gotypes.Typ[gotypes.String], parameter), signature(parameter),
		gotypes.NewStruct([]*gotypes.Var{variable(parameter)}, nil), methodInterface,
		gotypes.NewInterfaceType(nil, []gotypes.Type{methodInterface}).Complete(),
	} {
		if !constraintTypeHasParameters(value) {
			t.Errorf("missed parameter in %s", value)
		}
	}
	recursive := gotypes.NewNamed(gotypes.NewTypeName(gotoken.NoPos, nil, "Node", nil), nil, nil)
	recursive.SetUnderlying(gotypes.NewStruct([]*gotypes.Var{variable(gotypes.NewPointer(recursive))}, nil))
	concrete, err := gotypes.Instantiate(nil, named, []gotypes.Type{gotypes.Typ[gotypes.Int]}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []gotypes.Type{recursive, concrete, any, signature(gotypes.Typ[gotypes.Int]), gotypes.NewStruct(nil, nil)} {
		if constraintTypeHasParameters(value) {
			t.Errorf("spurious parameter in %s", value)
		}
	}
}

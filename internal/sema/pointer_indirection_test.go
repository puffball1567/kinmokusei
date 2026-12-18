package sema

import (
	"strings"
	"testing"
)

func TestPointerIndirectionSourceContracts(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, source, want string }{
		{
			"guarded nullable pointer parameter",
			`constraint P=~*int;function use<T extends P>(p:T|null):int{if(p===null){return 0;}return *p;}`,
			"",
		},
		{
			"unguarded nullable pointer parameter",
			`constraint P=~*int;function use<T extends P>(p:T|null):int{return *p;}`,
			"must be checked against null",
		},
		{
			"nullable callback pointee",
			`alias F=()=>int;alias Maybe=F|null;constraint P=~*Maybe;function use<T extends P>(p:T):Maybe{return *p;}`,
			"",
		},
		{
			"nullable callback cannot become non-null",
			`alias F=()=>int;alias Maybe=F|null;type Ptr=distinct *Maybe;function use(p:Ptr):F{return *p;}`,
			"cannot use",
		},
		{
			"pointer alternatives with different callback qualifiers",
			`alias F=()=>int;alias Maybe=F|null;type A=distinct *F;type B=distinct *Maybe;constraint P=A|B;function use<T extends P>(p:T):void{_=*p;}`,
			"same pointee type",
		},
		{
			"verified text and raw bytes remain distinct",
			`type A=distinct *string;type B=distinct *bstring;constraint P=A|B;function use<T extends P>(p:T):void{_=*p;}`,
			"same pointee type",
		},
		{
			"direct defined pointer preserves verified text",
			`type Text=distinct *string;function use(p:Text):string{return *p;}`,
			"",
		},
		{
			"definite text is preserved in a bounded pointer",
			`constraint Text=~*string;function use<T extends Text>(p:T):string{return *p;}`,
			"",
		},
		{
			"preserve callback Result contract",
			`alias F=()=>Result<int>;constraint P=~*F;function use<T extends P>(p:T):Result<int>{return (*p)();}function run(p:*F):Result<int>{return use(p);}`,
			"",
		},
		{
			"callback Result and raw results cannot share an indirection",
			`alias F=()=>Result<int>;alias G=()=>(int,error);type A=distinct *F;type B=distinct *G;constraint P=A|B;function use<T extends P>(p:T):void{_=*p;}`,
			"same pointee type",
		},
		{
			"raw callback pointer cannot enter a Result bound",
			`alias F=()=>Result<int>;alias G=()=>(int,error);constraint P=~*F;function use<T extends P>(p:T):Result<int>{return (*p)();}function bad(p:*G):Result<int>{return use(p);}`,
			"callback Result effects",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			diagnostics := strings.Join(checkSource(t, test.source), "\n")
			if test.want == "" && diagnostics != "" || test.want != "" && !strings.Contains(diagnostics, test.want) {
				t.Fatalf("diagnostics = %q, want %q", diagnostics, test.want)
			}
		})
	}
}

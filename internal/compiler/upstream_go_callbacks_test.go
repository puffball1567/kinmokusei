package compiler

import (
	"fmt"
	"testing"
)

// Independent counterparts to Go 1.23.12 src/internal/types/testdata.
// Direction can narrow for a channel argument. A channel nested inside
// a callback signature instead participates in function type identity.
func TestUpstreamGo123CallbackChannels(t *testing.T) {
	t.Parallel()
	type direction struct{ label, goType, kmType string }
	directions := []direction{
		{"Both", "chan ", "GoChannel"},
		{"Read", "<-chan ", "GoReceiveChannel"},
		{"Write", "chan<- ", "GoSendChannel"},
	}
	group := upstreamGoTypeGroup{upstream: "examples/functions.go", topic: "channel-direction"}
	for _, d := range directions {
		group.goSetup += fmt.Sprintf("func use%[1]s[T any](ch %[2]sT) {}\nfunc pass%[1]s[T any](f func(%[2]sT)) {}\nfunc on%[1]s(ch %[2]sint) {}\n", d.label, d.goType)
		group.kmSetup += fmt.Sprintf("function use%[1]s<T>(ch:%[2]s<T>):void{}\nfunction pass%[1]s<T>(f:(ch:%[2]s<T>)=>void):void{}\nfunction on%[1]s(ch:%[2]s<int>):void{}\n", d.label, d.kmType)
	}
	for _, arg := range directions {
		for _, param := range directions {
			direct := upstreamGoTypeCase{
				name:   "channel " + arg.label + " to " + param.label,
				goBody: fmt.Sprintf("var ch %sint; use%s(ch)", arg.goType, param.label),
				kmBody: fmt.Sprintf("const ch:%s<int>=nil;use%s(ch);", arg.kmType, param.label),
			}
			nested := upstreamGoTypeCase{
				name:   "callback " + arg.label + " to " + param.label,
				goBody: fmt.Sprintf("pass%s(on%s)", param.label, arg.label),
				kmBody: fmt.Sprintf("pass%s(on%s);", param.label, arg.label),
			}
			if arg != param {
				nested.goBody += " // want-error"
				nested.kmBody += " // want-error"
				nested.goError, nested.kmError = "does not match", "cannot use"
				if arg.label != "Both" {
					direct.goBody += " // want-error"
					direct.kmBody += " // want-error"
					direct.goError, direct.kmError = "cannot use", "cannot use"
				}
			}
			group.cases = append(group.cases, direct, nested)
		}
	}
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{group})
}

func TestUpstreamGo123CallbackTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{
		{
			upstream: "fixedbugs/issue59958.go",
			goSetup: `
func install(f func(int) []byte) {}
func build[A,B any](a A) []B { return nil }
func tagged[A,Tag,B any](a A) []B { return nil }
`,
			kmSetup: `
function install(f:(n:int)=>byte[]):void{}
function build<A,B>(a:A):B[]{return [];}
function tagged<A,Tag,B>(a:A):B[]{return [];}
`,
			cases: []upstreamGoTypeCase{
				{"infer input and result", "install(build)", "install(build);", "", ""},
				{"infer only result", "install(build[int])", "install(build<int>);", "", ""},
				{"explicit input and result", "install(build[int,byte])", "install(build<int,byte>);", "", ""},
				{"supply unused middle parameter", "install(tagged[int,bool])", "install(tagged<int,boolean>);", "", ""},
				{"fully specified with unused parameter", "install(tagged[int,bool,byte])", "install(tagged<int,boolean,byte>);", "", ""},
				{"function annotation supplies both", "var f func(int)[]byte=build;_=f", "const f:(v:int)=>byte[]=build;", "", ""},
				{"function annotation completes prefix", "var f func(int)[]byte=build[int];_=f", "const f:(v:int)=>byte[]=build<int>;", "", ""},
				{"defer completes prefix", "defer install(build[int])", "defer install(build<int>);", "", ""},
				{"go completes prefix", "go install(tagged[int,bool])", "go install(tagged<int,boolean>);", "", ""},
				{"no evidence for middle parameter", "install(tagged) // want-error", "install(tagged); // want-error", "cannot infer", "cannot infer"},
				{"prefix still leaves middle unknown", "install(tagged[int]) // want-error", "install(tagged<int>); // want-error", "cannot infer", "cannot infer"},
				{"wrong explicit input", "install(build[bool]) // want-error", "install(build<boolean>); // want-error", "does not match", "cannot infer generic function value"},
				{"wrong explicit return", "install(build[int,int]) // want-error", "install(build<int,int>); // want-error", "cannot use", "cannot use"},
			},
		},
		{
			upstream: "fixedbugs/issue60747.go",
			goSetup: `
type Score int
func echo[T any](x T)T{return x}
func use(f func(int) int){}
`,
			kmSetup: `
type Score=distinct int;
function echo<T>(x:T):T{return x;}
function use(f:(n:int)=>int):void{}
`,
			cases: []upstreamGoTypeCase{
				{"matching defined type", "var f func(Score)Score=echo;_=f", "const f:(x:Score)=>Score=echo;", "", ""},
				{"matching returned callback", "_=func()func(int)int{return echo}", "const f=():(x:int)=>int=>{return echo;};", "", ""},
				{"input and result disagree", "var f func(int)bool=echo;_=f // want-error", "const f:(x:int)=>boolean=echo; // want-error", "does not match", "cannot infer generic function value"},
				{"underlying identity is insufficient", "var f func(Score)int=echo;_=f // want-error", "const f:(x:Score)=>int=echo; // want-error", "does not match", "cannot infer generic function value"},
				{"inconsistent result in returned function", "_=func()func(int)bool{return echo} // want-error", "const f=():(x:int)=>boolean=>{return echo;}; // want-error", "does not match", "cannot infer generic function value"},
				{"incompatible explicit instantiation", "use(echo[Score]) // want-error", "use(echo<Score>); // want-error", "cannot use", "cannot use"},
			},
		},
		{
			upstream: "examples/functions.go", topic: "slice-and-variadic",
			goSetup: `
type Row []int
func consume[T any](xs []T){}
func push[T any](xs []T, v T){}
func fold[K,V any](key K, first V, tail ...V) V{return first}
`,
			kmSetup: `
type Row=distinct int[];
function consume<T>(xs:T[]):void{}
function push<T>(xs:T[],v:T):void{}
function fold<K,V>(key:K,first:V,...tail:V[]):V{return first;}
`,
			cases: []upstreamGoTypeCase{
				{"explicit type supplies nil context", "consume[int](nil)", "consume<int>(nil);", "", ""},
				{"typed nil slice determines element", "var xs []byte; consume(xs)", "const xs:byte[]=nil;consume(xs);", "", ""},
				{"defined slice determines element", "consume(Row{1,2})", "consume(Row([1,2]));", "", ""},
				{"literal after nil determines element", "push(nil,4)", "push(nil,4);", "", ""},
				{"untyped nil alone gives no evidence", "consume(nil) // want-error", "consume(nil); // want-error", "cannot infer", "cannot infer"},
				{"wrong slice element for prefix", "consume[byte](Row{}) // want-error", "consume<byte>(Row([1])); // want-error", "cannot use", "cannot use"},
				{"invalid typed peer", "push(Row{},byte(2)) // want-error", "push(Row([1]),byte(2)); // want-error", "does not match", "cannot use"},
				{"empty variadic tail", "var n int=fold(true,3);_=n", "const n:int=fold(true,3);", "", ""},
				{"typed first value constrains literals", "var n byte=fold(true,byte(1),0,255);_=n", "const n:byte=fold(true,byte(1),0,255);", "", ""},
				{"typed last value constrains literals", "var n byte=fold(true,255,0,byte(1));_=n", "const n:byte=fold(true,255,0,byte(1));", "", ""},
				{"prefix with defined slice spread", "fold[bool](true,7,Row{1,2}...)", "fold<boolean>(true,7,Row([1,2])...);", "", ""},
				{"overflow in tail", "fold(true,byte(1),256) // want-error", "fold(true,byte(1),256); // want-error", "overflows", "overflow"},
				{"overflow before typed anchor", "fold(true,256,byte(1)) // want-error", "fold(true,256,byte(1)); // want-error", "overflows", "overflow"},
				{"negative constant in unsigned tail", "fold[bool,byte](true,0,-1) // want-error", "fold<boolean,byte>(true,0,-1); // want-error", "overflows", "overflow"},
				{"typed conflict in spread", "fold(true,byte(1),Row{}...) // want-error", "fold(true,byte(1),Row([2])...); // want-error", "does not match", "cannot use"},
				{"missing fixed argument", "fold(true) // want-error", "fold(true); // want-error", "not enough", "expects at least"},
			},
		},
	})
}

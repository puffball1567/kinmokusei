package compiler

import "testing"

// Each probe uses a result-bearing local function. A missing return is a
// property of the syntax, even for a branch that cannot run at runtime.
func TestUpstreamGo123Termination(t *testing.T) {
	t.Parallel()
	valid := func(name, goBody, kmBody string) upstreamGoTypeCase {
		return upstreamGoTypeCase{name, "_ = func(n int, ch chan int) int { " + goBody + " }", "const run = (n:int, ch:GoChannel<int>):int => { " + kmBody + " };", "", ""}
	}
	missing := func(name, goBody, kmBody string) upstreamGoTypeCase {
		pair := valid(name, goBody, kmBody)
		pair.goBody += " // want-error"
		pair.kmBody += " // want-error"
		pair.goError = "missing return"
		pair.kmError = "may complete without returning int"
		return pair
	}
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{
		{upstream: "check/stmt1.go", topic: "blocks-and-branches", cases: []upstreamGoTypeCase{
			valid("return", "return n", "return n;"),
			valid("trailing empty statements", "{return n;;;}; ;", "{return n;;;}; ;"),
			valid("both branches", "if n>0{return 1}else{return 2}", "if(n>0){return 1;}else{return 2;}"),
			valid("else if chain", "if n>0{return 1}else if n<0{return -1}else{return 0}", "if(n>0){return 1;}else if(n<0){return -1;}else{return 0;}"),
			valid("labeled return", "goto end;end:return n", "goto end;end:return n;"),
			valid("backward goto", "again: n--;if n<=0{return n};goto again", "again:n--;if(n<=0){return n;}goto again;"),
			valid("labeled goto", "again:goto again", "again:goto again;"),
			valid("goto in one arm", "again: if n<=0{return n}else{n--;goto again}", "again:if(n<=0){return n;}else{n--;goto again;}"),
			valid("goto from nested block", "start:n--;if n==0{return n};{goto start}", "start:n--;if(n===0){return n;}{goto start;}"),
			missing("empty", "", ""),
			missing("empty block", "{}", "{}"),
			missing("condition without else", "if n>0{return n}", "if(n>0){return n;}"),
			missing("constant true still needs else", "if true{return n}", "if(true){return n;}"),
			missing("else returns only", "if n>0{}else{return n}", "if(n>0){}else{return n;}"),
			missing("trailing assignment", "return n;n=0", "return n;n=0;"),
			missing("trailing empty block", "return n;{}", "return n;{}"),
			missing("jump to end label", "goto end;return n;end:", "goto end;return n;end:"),
			missing("jump to empty statement", "goto end;return n;end:;", "goto end;return n;end:;"),
			missing("early goto skips return", "goto end;return n;end: {}", "goto end;return n;end: {}"),
			missing("conditional goto", "again:n--;if n>0{goto again}", "again:n--;if(n>0){goto again;}"),
		}},
		{upstream: "check/stmt1.go", topic: "unconditional-loops", cases: []upstreamGoTypeCase{
			valid("empty forever", "for {}", "for (;;) {}"),
			valid("braced shorthand", "for {return n}", "for {return n;}"),
			valid("explicit empty clauses", "for ;; {return n}", "for (;;) {return n;}"),
			valid("continue only", "for {continue}", "for (;;) {continue;}"),
			valid("labeled continue", "outer:for {continue outer}", "outer:for (;;) {continue outer;}"),
			valid("eventual return", "for {if n<=0{return n};n--}", "for (;;) {if(n<=0){return n;}n--;}"),
			valid("initializer and post", "for i:=0;;i++ {if i==n{return i}}", "for(let i=0;;i++){if(i===n){return i;}}"),
			valid("inner loop break", "for {for {break};return n}", "for (;;) {for (;;) {break;} return n;}"),
			valid("inner switch break", "for {switch n{case 1:break};return n}", "for (;;) {switch(n){case 1 {break;}} return n;}"),
			valid("inner select break", "for {select{default:break};return n}", "for (;;) {select{default {break;}} return n;}"),
			valid("inner label break", "for {inner:for {break inner};return n}", "for (;;) {inner:for (;;) {break inner;} return n;}"),
			valid("callback break is independent", "for {func(){for {break}}();return n}", "for (;;) {const f=():void=>{for (;;){break;}};f();return n;}"),
			valid("conditional return or loop", "if n>0{return n}else{for {}}", "if(n>0){return n;}else{for (;;) {}}"),
			missing("conditional loop", "for n>0{return n}", "for(;n>0;){return n;}"),
			missing("constant condition is explicit", "for true{return n}", "for(;true;){return n;}"),
			missing("while true has condition", "for true{return n}", "while(true){return n;}"),
			missing("range may be empty", "for range n{return n}", "for(const _ of n){return n;}"),
			missing("constant range remains range", "for range 1{return n}", "for(const _ of 1){return n;}"),
			missing("break", "for {break}", "for (;;) {break;}"),
			missing("unreachable break", "for {return n;break}", "for (;;) {return n;break;}"),
			missing("break in false branch", "for {if false {break};return n}", "for (;;) {if(false){break;}return n;}"),
			missing("nested break to outer", "outer:for {for {break outer};return n}", "outer:for (;;) {for (;;) {break outer;}return n;}"),
			missing("switch breaks loop", "outer:for {switch n{case 1:break outer};return n}", "outer:for (;;) {switch(n){case 1 {break outer;}}return n;}"),
			missing("select breaks loop", "outer:for {select{default:break outer};return n}", "outer:for (;;) {select{default {break outer;}}return n;}"),
		}},
		{upstream: "check/stmt1.go", topic: "switch-and-select", cases: []upstreamGoTypeCase{
			valid("complete switch", "switch n{case 0:return 0;default:return n}", "switch(n){case 0 {return 0;} default {return n;}}"),
			valid("default loops", "switch n{case 0:return n;default:for {}}", "switch(n){case 0 {return n;}default {for (;;) {}}}"),
			valid("switch goes backward", "start:n--;switch n{case 0:return n;default:goto start}", "start:n--;switch(n){case 0 {return n;}default {goto start;}}"),
			valid("unreachable fallthrough", "switch n{case 0:return 0;fallthrough;default:return n}", "switch(n){case 0 {return 0;fallthrough;} default {return n;}}"),
			valid("fallthrough into loop", "switch n{case 0:fallthrough;default:for {return n}}", "switch(n){case 0 {fallthrough;}default {for (;;) {return n;}}}"),
			valid("implicit fallthrough into loop", "switch n{case 0:fallthrough;default:for {return n}}", "switch(n){case 0:default:for (;;) {return n;}}"),
			valid("type switch loops", "var v any=n;switch v.(type){case int:for {};default:return n}", "const v:interface{}=n;switch(v){case const _ as int {for (;;) {}}default {return n;}}"),
			valid("empty select", "select{}", "select{}"),
			valid("receive with no default", "select{case <-ch:return n}", "select{case <-ch {return n;}}"),
			valid("select loops", "select{case <-ch:return n;default:for {}}", "select{case <-ch {return n;}default {for (;;) {}}}"),
			valid("select retry", "again:select{case <-ch:return n;default:goto again}", "again:select{case <-ch {return n;}default {goto again;}}"),
			valid("break nested loop in select", "select{default:for {break};return n}", "select{default {for (;;) {break;}return n;}}"),
			missing("no default", "switch n{case 1:return n}", "switch(n){case 1 {return n;}}"),
			missing("break before return", "switch n{default:break;return n}", "switch(n){default {break;return n;}}"),
			missing("case with no return", "switch n{case 1:default:return n}", "switch(n){case 1 {}default {return n;}}"),
			missing("type switch without default", "var v any=n;switch v.(type){case int:return n}", "const v:interface{}=n;switch(v){case const _ as int {return n;}}"),
			missing("type switch labeled break", "var v any=n;stop:switch v.(type){default:for {break stop};return n}", "const v:interface{}=n;stop:switch(v){default const rest {for (;;) {break stop;}return n;}}"),
			missing("select break", "select{default:break}", "select{default {break;}}"),
			missing("select break in nested loop", "stop:select{default:for {break stop};return n}", "stop:select{default {for (;;) {break stop;}return n;}}"),
			missing("nonreturning receive body", "select{case <-ch:;default:return n}", "select{case <-ch {}default {return n;}}"),
		}},
	})
}

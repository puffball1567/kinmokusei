package compiler

import "testing"

// Keep diagnostics on the branch line. In particular, an illegal jump
// must not be accepted just because its source is statically unreachable.
func TestUpstreamGo123Labels(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{
		{upstream: "check/gotos.go", topic: "scope", cases: []upstreamGoTypeCase{
			{"forward after declaration", "v:=1;goto end;end:_=v", "let v=1;goto end;end:_=v;", "", ""},
			{"skip inner declaration", "goto end;{v:=1;_=v};end:return", "goto end;{let v=1;_=v;}end:return;", "", ""},
			{"outward jump", "{goto end};end:return", "{goto end;}end:return;", "", ""},
			{"backward across variable", "again: {};x:=1;if x<0{goto again}", "again:{} let x=1;if(x<0){goto again;}", "", ""},
			{"jump to end of nested block", "{goto end;end:}", "{goto end;end:}", "", ""},
			{"explicit empty statement", "goto end;end:;return", "goto end;end:;return;", "", ""},
			{"two end labels", "if true{goto a};goto b;a:b:", "if(true){goto a;}goto b;a:b:", "", ""},
			{"out of loop", "for {goto end};end:", "for (;;) {goto end;} end:", "", ""},
			{"out of select", "select{default:goto end};end:", "select{default {goto end;}} end:", "", ""},
			{"out of switch", "switch {default:goto end};end:", "switch {default {goto end;}} end:", "", ""},
			{"jump over variable", "goto end;v:=1;end:_=v // want-error", "goto end;let v=1;end:_=v; // want-error", "jumps over variable declaration", "jumps over declaration"},
			{"outward across variable", "{goto end};x:=1;end:_=x // want-error", "{goto end;}let x=1;end:_=x; // want-error", "jumps over variable declaration", "jumps over declaration"},
			{"dead jump over declaration", "if false{goto end};x:=1;end:_=x // want-error", "if(false){goto end;}let x=1;end:_=x; // want-error", "jumps over variable declaration", "jumps over declaration"},
			{"jump into block", "goto target;{target:return} // want-error", "goto target;{target:return;} // want-error", "jumps into block", "cannot jump into a nested block"},
			{"jump between siblings", "{goto target};{target:return} // want-error", "{goto target;}{target:return;} // want-error", "jumps into block", "cannot jump into a nested block"},
			{"jump into for", "goto target;for {target:break} // want-error", "goto target;for (;;) {target:break;} // want-error", "jumps into block", "cannot jump into a nested block"},
			{"jump into switch", "goto target;switch {default:target:break} // want-error", "goto target;switch {default {target:break;}} // want-error", "jumps into block", "cannot jump into a nested block"},
			{"jump into select", "goto target;select{default:target:break} // want-error", "goto target;select {default {target:break;}} // want-error", "jumps into block", "cannot jump into a nested block"},
		}},
		{upstream: "check/labels.go", topic: "targets", cases: []upstreamGoTypeCase{
			{"loop break", "loop:for{break loop}", "loop:for (;;) {break loop;}", "", ""},
			{"loop continue", "loop:for{continue loop}", "loop:for (;;) {continue loop;}", "", ""},
			{"switch break", "stop:switch {default:break stop}", "stop:switch {default {break stop;}}", "", ""},
			{"select break", "stop:select{default:break stop}", "stop:select{default {break stop;}}", "", ""},
			{"jump into stacked loop label", "goto entry;entry:loop:for{break loop}", "goto entry;entry:loop:for (;;) {break loop;}", "", ""},
			{"blank label", "_:return", "_:return;", "", ""},
			{"blank label preserves guard", "_=func(p *int)int{if p!=nil{_:return *p};return 0}", "const f=(p:*int|null):int=>{if(p!==null){_:return *p;}return 0;};", "", ""},
			{"repeated blank labels", "_:{};_:{}", "_:{} _:{}", "", ""},
			{"blank at block end", "_:", "_:", "", ""},
			{"blank loop", "_:for{break}", "_:for {break;}", "", ""},
			{"goto blank label", "goto _;_:return // want-error", "goto _;_:return; // want-error", "not declared", "undefined label"},
			{"unused label", "idle:return // want-error", "idle:return; // want-error", "declared and not used", "declared but not used"},
			{"missing goto", "goto nowhere // want-error", "goto nowhere; // want-error", "not declared", "undefined label"},
			{"continue to switch", "for {goto stop;stop:switch {default:continue stop}} // want-error", "for (;;) {goto stop;stop:switch {default {continue stop;}}} // want-error", "invalid continue label", "must target a loop"},
			{"continue to select", "for {goto stop;stop:select{default:continue stop}} // want-error", "for (;;) {goto stop;stop:select{default {continue stop;}}} // want-error", "invalid continue label", "must target a loop"},
			{"break to block", "for {goto bad;bad:{break bad}} // want-error", "for (;;) {goto bad;bad:{break bad;}} // want-error", "invalid break label", "must target a loop, switch, or select"},
			{"break to previous loop", "{prev:for{break prev}};for{break prev} // want-error", "{prev:for (;;) {break prev;}}for (;;) {break prev;} // want-error", "invalid break label", "does not enclose"},
			{"continue to previous loop", "{prev:for{break prev}};for{continue prev} // want-error", "{prev:for (;;) {break prev;}}for (;;) {continue prev;} // want-error", "invalid continue label", "does not enclose"},
		}},
	})
}

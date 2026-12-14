package compiler

import "testing"

// Compare the switch rules exercised by Go's check/stmt0.go using
// independent source programs. In particular, a label is not a block.
func TestUpstreamGo123Switch(t *testing.T) {
	t.Parallel()
	const placement = "fallthrough may only be used as the final statement"
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{
		{
			upstream: "check/stmt0.go", topic: "switch-transfers",
			cases: []upstreamGoTypeCase{
				{"empty switch", "switch 0 {}", "switch (0) {}", "", ""},
				{"case enters default", "switch 1 {case 1: fallthrough; default:}", "switch (1) {case 1 {fallthrough;} default {}}", "", ""},
				{"default enters case", "switch 0 {default: fallthrough; case 2:}", "switch (0) {default {fallthrough;} case 2 {}}", "", ""},
				{"trailing empty statements", "switch 0 {case 0: fallthrough;;; default:}", "switch (0) {case 0 {fallthrough;;; } default {}}", "", ""},
				{"direct label", "switch 1 {case 1: goto next; next: fallthrough; default:}", "switch (1) {case 1 {goto next; next: fallthrough;} default {}}", "", ""},
				{"stacked labels", "switch 0 {case 0: if true {goto a};goto b;a:b:fallthrough;default:}", "switch (0) {case 0 {if (true) {goto a;} goto b; a:b:fallthrough;} default {}}", "", ""},
				{"colon label", "switch 1 {case 1:goto next;next:fallthrough;default:}", "switch (1) {case 1:goto next;next:fallthrough;default:}", "", ""},
				{"label in middle default", "switch 9 {case 0:break;default:goto next; next:fallthrough;case 1:}", "switch (9) {case 0 {break;} default {goto next; next:fallthrough;} case 1 {}}", "", ""},
				{"skip from nested block", "switch 0 {case 0:{goto next};next:fallthrough;case 2:}", "switch (0) {case 0 {{goto next;} next:fallthrough;} case 2 {}}", "", ""},
				{"outside switch", "fallthrough // want-error", "fallthrough; // want-error", "fallthrough statement out of place", placement},
				{"final case", "switch 0 {case 0:fallthrough} // want-error", "switch (0) {case 0 {fallthrough;}} // want-error", "cannot fallthrough final case", placement},
				{"labeled final default", "switch 0 {case 1:default:goto end;end:fallthrough} // want-error", "switch (0) {case 1 {} default {goto end;end:fallthrough;}} // want-error", "cannot fallthrough final case", placement},
				{"nested block", "switch 0 {case 0:{fallthrough};default:} // want-error", "switch (0) {case 0 {{fallthrough;}} default {}} // want-error", "fallthrough statement out of place", placement},
				{"nested labeled branch", "switch 1 {case 1:{goto next;next:fallthrough};default:} // want-error", "switch (1) {case 1 {{goto next;next:fallthrough;}} default {}} // want-error", "fallthrough statement out of place", placement},
				{"nested if", "switch 0 {case 0:if true {fallthrough};default:} // want-error", "switch (0) {case 0 {if (true) {fallthrough;}} default {}} // want-error", "fallthrough statement out of place", placement},
				{"before break", "switch 0 {case 0:fallthrough;break;default:} // want-error", "switch (0) {case 0 {fallthrough;break;} default {}} // want-error", "fallthrough statement out of place", placement},
				{"before empty block", "switch 0 {case 0:fallthrough;{};default:} // want-error", "switch (0) {case 0 {fallthrough;{}} default {}} // want-error", "fallthrough statement out of place", placement},
				{"unused label", "switch 1 {case 1: next:fallthrough; default:} // want-error", "switch (1) {case 1 {next:fallthrough;} default {}} // want-error", "declared and not used", "declared but not used"},
				{"goto across cases", "switch 0 {case 0:goto next; case 1:next:fallthrough;default:} // want-error", "switch (0) {case 0 {goto next;} case 1 {next:fallthrough;} default {}} // want-error", "jumps into block", "cannot jump into a nested block"},
				{"jump over declaration", "switch 1 {case 1:goto next; n:=1;_=n;next:fallthrough;default:} // want-error", "switch (1) {case 1 {goto next;let n=1;next:fallthrough;} default {}} // want-error", "jumps over variable declaration", "jumps over declaration"},
			},
		},
		{
			upstream: "check/stmt0.go", topic: "switch-operands",
			goSetup: "func pair()(int,bool){return 2,true}\ntype Flag bool\n",
			kmSetup: "function pair(): (int,boolean) {return 2,true;}\ntype Flag=distinct boolean;\n",
			cases: []upstreamGoTypeCase{
				{"tagless comparisons", "switch {case 2>1, false:}", "switch {case 2>1, false {}}", "", ""},
				{"integer as float label", "switch 1.0 {case 2:}", "switch (1.0) {case 2 {}}", "", ""},
				{"integral float as integer label", "switch 1 {case 1.0:}", "switch (1) {case 1.0 {}}", "", ""},
				{"maximum uint64 label", "switch uint64(1) {case (1<<64)-1:}", "switch (uint64(1)) {case (1<<64)-1 {}}", "", ""},
				{"large integer as float label", "switch 1.0 {case 1<<63:}", "switch (1.0) {case 1<<63 {}}", "", ""},
				{"repeated boolean", "switch true {case false:case false:}", "switch (true) {case false {} case false {}}", "", ""},
				{"repeated array", "var a [2]int;switch a {case [2]int{1,2}:case [2]int{1,2}:}", "const a:[2]int=[1,2];switch (a) {case [1,2] {} case [1,2] {}}", "", ""},
				{"repeated pointer nil", "var p *int; switch p {case nil:case nil:}", "const p:*int=nil;switch (p) {case nil {} case nil {}}", "", ""},
				{"repeated channel", "var c chan int; switch c {case nil:case c,c:}", "const c:GoChannel<int>=nil;switch (c) {case nil {} case c,c {}}", "", ""},
				{"repeated slice nil", "var s []int; switch s {case nil:case nil:}", "const s:int[]=[];switch (s) {case nil {} case nil {}}", "", ""},
				{"two defaults", "switch 1 {default:default:} // want-error", "switch (1) {default {} default {}} // want-error", "multiple defaults", "at most one default"},
				{"nil tag", "switch nil {} // want-error", "switch (nil) {} // want-error", "untyped nil", "cannot infer a concrete type"},
				{"untyped integer tag overflow", "switch 1<<64 {} // want-error", "switch (1<<64) {} // want-error", "overflows", "overflows"},
				{"integer case overflow", "switch 1 {case 1<<100:} // want-error", "switch (1) {case 1<<100 {}} // want-error", "overflows", "cannot be represented"},
				{"unsigned negative", "switch uint8(1) {case -1:} // want-error", "switch (uint8(1)) {case -1 {}} // want-error", "overflows", "cannot be represented"},
				{"tagless numeric case", "switch {case 1:} // want-error", "switch {case 1 {}} // want-error", "cannot convert", "cannot use"},
				{"typed int mismatch", "var i int;switch int32(1) {case i:} // want-error", "let i=1;switch (int32(1)) {case i {}} // want-error", "mismatched types", "cannot use int as int32"},
				{"float defaults before case", "var i int;switch 1.0 {case i:} // want-error", "let i=1;switch (1.0) {case i {}} // want-error", "mismatched types", "cannot use int as float"},
				{"tagless defined boolean", "var b Flag;switch {case b:} // want-error", "let b=Flag(true);switch {case b {}} // want-error", "mismatched types", "cannot use Flag"},
				{"comparison defaults to bool", "var b Flag;switch 0==0 {case b:} // want-error", "let b=Flag(true);switch (0===0) {case b {}} // want-error", "mismatched types", "cannot use Flag"},
				{"multiple results as tag", "switch pair() {} // want-error", "switch (pair()) {} // want-error", "multiple-value", "multiple"},
				{"multiple results as case", "switch 2 {case pair():} // want-error", "switch (2) {case pair() {}} // want-error", "multiple-value", "multiple"},
			},
		},
		{
			upstream: "check/stmt0.go", topic: "switch-constant-identity",
			cases: []upstreamGoTypeCase{
				switchDuplicate("grouped case", "0", "1, 3, 5", "2, 3"),
				switchDuplicate("parenthesized case", "1", "8", "(8)"),
				switchDuplicate("integer folding", "1", "4 * 3", "6 + 6"),
				switchDuplicate("integer division", "1", "11 / 10", "1"),
				switchDuplicate("uint64 maximum", "uint64(1)", "(1<<64)-1", "18446744073709551615"),
				switchDuplicate("byte aliases", "byte(1)", "byte(2)", "uint8(2)"),
				switchDuplicate("positive and negative zero", "0.0", "0.0", "-0.0"),
				switchDuplicate("float32 rounding", "float32(1)", "16777217", "16777216"),
				switchDuplicate("float64 rounding", "float64(1)", "9007199254740993.0", "9007199254740992.0"),
				switchDuplicate("fractional division", "1.0", "11.0 / 10", "1.1"),
				switchDuplicate("concatenated text", "\"\"", "\"a\" + \"b\"", "\"ab\""),
				switchDuplicate("byte length", "1", "len(\"橙\")", "3"),
				{"integer division stays distinct", "switch 1.0 {case 11/10: case 1.1:}", "switch (1.0) {case 11/10 {} case 1.1 {}}", "", ""},
				{"distinct float32 neighbors", "switch float32(1) {case 16777216:case 16777218:}", "switch (float32(1)) {case 16777216 {} case 16777218 {}}", "", ""},
				{"distinct text normalization", "switch \"\" {case \"é\":case \"e\u0301\":}", "switch (\"\") {case \"é\" {} case \"e\u0301\" {}}", "", ""},
				{"repeated variable labels", "v:=1;switch 1 {case v:case v:}", "let v=1;switch (1) {case v {} case v {}}", "", ""},
			},
		},
	})
}

func switchDuplicate(name, subject, first, second string) upstreamGoTypeCase {
	return upstreamGoTypeCase{
		name,
		"switch " + subject + " {\ncase " + first + ": // previous-case\ncase " + second + ": // want-error\n}",
		"switch (" + subject + ") {\ncase " + first + " {}\ncase " + second + " {} // want-error\n}",
		"duplicate case", "duplicate value switch case",
	}
}

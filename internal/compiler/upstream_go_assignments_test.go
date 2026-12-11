package compiler

import "testing"

func TestUpstreamGo123AssignmentTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{
		{
			upstream: "check/stmt0.go",
			topic:    "multiple-assignment",
			goSetup: `
func empty() {}
func one() int { return 5 }
func pair() (int, bool) { return 5, true }
func triple() (int, bool, uint16) { return 5, false, 13 }
type Count int
func defined() (Count, bool) { return 8, true }
`,
			kmSetup: `
function empty(): void {}
function one(): int { return 5; }
function pair(): (int, boolean) { return 5, true; }
function triple(): (int, boolean, uint16) { return 5, false, 13; }
type Count = distinct int
function defined(): (Count, boolean) { return Count(8), true; }
`,
			cases: []upstreamGoTypeCase{
				{"declaration preserves individual result types", `n, ok := pair(); var _ int = n; var _ bool = ok`, `const [n, ok] = pair(); const value: int = n; const present: boolean = ok;`, "", ""},
				{"existing bindings accept mixed result types", `n, ok := 0, false; n, ok = pair(); _, _ = n, ok`, `let n = 0; let ok = false; [n, ok] = pair();`, "", ""},
				{"existing bindings may discard the middle result", `var n int; var code uint16; n, _, code = triple(); _, _ = n, code`, `let n = 0; let code: uint16 = 0; [n, _, code] = triple();`, "", ""},
				{"all results may be explicitly discarded", `_, _, _ = triple()`, `[_, _, _] = triple();`, "", ""},
				{"multiple assignment can target a name more than once", `n := 0; produce := func() (int, int) { return 1, 2 }; n, n = produce(); _ = n`, `let n = 0; const produce = (): (int, int) => { return 1, 2; }; [n, n] = produce();`, "", ""},
				{"assignment retains defined result type", `var n Count; n, _ = defined(); _ = n`, `let n = Count(0); [n, _] = defined();`, "", ""},
				{"two results cannot initialize three names", `a, b, c := pair(); _, _, _ = a, b, c // want-error`, `const [a, b, c] = pair(); // want-error`, "assignment mismatch", "multiple binding count mismatch"},
				{"three results cannot initialize two names", `a, b := triple(); _, _ = a, b // want-error`, `const [a, b] = triple(); // want-error`, "assignment mismatch", "multiple binding count mismatch"},
				{"discarded slots still count toward assignment arity", `n := 0; n, _, _ = pair(); _ = n // want-error`, `let n = 0; [n, _, _] = pair(); // want-error`, "assignment mismatch", "multiple binding count mismatch"},
				{"pair is not one scalar initializer", `var _ int = pair() // want-error`, `const value: int = pair(); // want-error`, "multiple-value", "multiple"},
				{"single result is not destructurable", `a, b := one(); _, _ = a, b // want-error`, `const [a, b] = one(); // want-error`, "assignment mismatch", "requires a multiple-return value"},
				{"void call cannot initialize a scalar", `var _ int = empty() // want-error`, `const value: int = empty(); // want-error`, "used as value", "void"},
				{"assignment rejects mismatched individual result type", `n := 0; wrong := 0; n, wrong = pair(); _, _ = n, wrong // want-error`, `let n = 0; let wrong = 0; [n, wrong] = pair(); // want-error`, "as int", "as int"},
				{"assignment rejects implicit conversion from defined result", `var n int; n, _ = defined(); _ = n // want-error`, `let n = 0; [n, _] = defined(); // want-error`, "as int", "as int"},
				{"parallel assignment cannot write to a constant", `const n = 0; ok := false; n, ok = pair(); _ = ok // want-error`, `const n = 0; let ok = false; [n, ok] = pair(); // want-error`, "cannot assign", "cannot assign to const"},
				{"undefined name is rejected in parallel assignment", `ok := false; missing, ok = pair(); _ = ok // want-error`, `let ok = false; [missing, ok] = pair(); // want-error`, "undefined", "undefined name"},
			},
		},
		{
			upstream: "check/stmt0.go",
			topic:    "return-and-call-forwarding",
			goSetup: `
func pair() (byte, bool) { return 6, true }
func take(n byte, ok bool) {}
func collect(head byte, tail ...bool) {}
func only(n byte) {}
func extra(n byte, ok bool, more int) {}
func wrong(n byte, ok int) {}
`,
			kmSetup: `
function pair(): (byte, boolean) { return 6, true; }
function take(n: byte, ok: boolean): void {}
function collect(head: byte, ...tail: boolean[]): void {}
function only(n: byte): void {}
function extra(n: byte, ok: boolean, more: int): void {}
function wrong(n: byte, ok: int): void {}
`,
			cases: []upstreamGoTypeCase{
				{"return a sole multi-result call", `_ = func() (byte, bool) { return pair() }`, `const f = (): (byte, boolean) => { return pair(); };`, "", ""},
				{"explicit result slots contextualize byte constant", `_ = func(ok bool) (byte, bool) { return 255, ok }`, `const f = (ok: boolean): (byte, boolean) => { return 255, ok; };`, "", ""},
				{"named result slots may use bare return", `_ = func() (n byte, ok bool) { n = 4; return }`, `const f = (): (n: byte, ok: boolean) => { n = 4; return; };`, "", ""},
				{"bare return needs named result slots", `_ = func() (byte, bool) { return } // want-error`, `const f = (): (byte, boolean) => { return; }; // want-error`, "not enough return values", "return"},
				{"one result is too few", `_ = func() (byte, bool) { return 4 } // want-error`, `const f = (): (byte, boolean) => { return 4; }; // want-error`, "not enough return values", "as (byte, boolean)"},
				{"three results are too many", `_ = func() (byte, bool) { return 4, true, 6 } // want-error`, `const f = (): (byte, boolean) => { return 4, true, 6; }; // want-error`, "too many return values", "multiple result count mismatch"},
				{"extra value is invalid for void function", `_ = func() { return 4 } // want-error`, `const f = (): void => { return 4; }; // want-error`, "too many return values", "return"},
				{"incompatible individual return slot", `_ = func() (byte, bool) { return 4, 6 } // want-error`, `const f = (): (byte, boolean) => { return 4, 6; }; // want-error`, "as bool", "as boolean"},
				{"call accepts a sole multiple-result argument", `take(pair())`, `take(pair());`, "", ""},
				{"variadic call accepts a sole multiple-result argument", `collect(pair())`, `collect(pair());`, "", ""},
				{"deferred call accepts a sole multiple-result argument", `defer take(pair())`, `defer take(pair());`, "", ""},
				{"goroutine accepts a sole multiple-result argument", `go take(pair())`, `go take(pair());`, "", ""},
				{"returned values cannot fill too few parameters", `only(pair()) // want-error`, `only(pair()); // want-error`, "too many arguments", "got 2 values for 1 parameters"},
				{"returned values cannot fill too many parameters", `extra(pair()) // want-error`, `extra(pair()); // want-error`, "not enough arguments", "got 2 values for 3 parameters"},
				{"forwarding keeps the boolean result type", `wrong(pair()) // want-error`, `wrong(pair()); // want-error`, "as int", "as int"},
				{"multiple results cannot mix with extra argument values", `collect(2, pair()) // want-error`, `collect(2, pair()); // want-error`, "multiple-value", "multiple"},
			},
		},
		{
			upstream: "check/stmt0.go",
			topic:    "defer-and-go",
			goSetup: `
func note(int) {}
func value() int { return 4 }
func collect(n byte, tail ...int) {}
`,
			kmSetup: `
function note(n: int): void {}
function value(): int { return 4; }
function collect(n: byte, ...tail: int[]): void {}
`,
			cases: []upstreamGoTypeCase{
				{"defer ordinary call", `defer note(3)`, `defer note(3);`, "", ""},
				{"go ordinary call", `go note(3)`, `go note(3);`, "", ""},
				{"defer ordinary return value may be ignored", `defer value()`, `defer value();`, "", ""},
				{"go ordinary return value may be ignored", `go value()`, `go value();`, "", ""},
				{"defer accepts variadic expansion", `values := []int{3, 4}; defer collect(8, values...)`, `const values = [3, 4]; defer collect(8, values...);`, "", ""},
				{"go accepts a typed variadic spread", `values := []int{3, 4}; go collect(8, values...)`, `const values = [3, 4]; go collect(8, values...);`, "", ""},
				{"defer close accepts a send-only channel", `var c chan<- int; defer close(c)`, `const c: GoSendChannel<int> = nil; defer closeGoChannel(c);`, "", ""},
				{"go close accepts a bidirectional channel", `var c chan int; go close(c)`, `const c: GoChannel<int> = nil; go closeGoChannel(c);`, "", ""},
				{"defer delete accepts a map key", `var m map[int]int; defer delete(m, 5)`, `const m: Map<int, int> = nil; defer delete(m, 5);`, "", ""},
				{"defer clear accepts a slice", `values := []int{2, 4}; defer clear(values)`, `const values = [2, 4]; defer clear(values);`, "", ""},
				{"go clear accepts a map", `var m map[int]int; go clear(m)`, `const m: Map<int, int> = nil; go clear(m);`, "", ""},
				{"defer rejects a conversion", `defer byte(4) // want-error`, `defer byte(4); // want-error`, "not conversion", "type conversions are not calls"},
				{"go rejects a conversion", `go byte(4) // want-error`, `go byte(4); // want-error`, "not conversion", "type conversions are not calls"},
				{"defer rejects ignored len result", `var ch chan int; defer len(ch) // want-error`, `const ch: GoChannel<int> = nil; defer len(ch); // want-error`, "discards result", "cannot discard the result of len"},
				{"go rejects ignored cap result", `var ch chan int; go cap(ch) // want-error`, `const ch: GoChannel<int> = nil; go cap(ch); // want-error`, "discards result", "cannot discard the result of cap"},
				{"defer cannot close receive-only channel", `var c <-chan int; defer close(c) // want-error`, `const c: GoReceiveChannel<int> = nil; defer closeGoChannel(c); // want-error`, "receive-only", "receive-only"},
				{"defer does not relax argument arity", `defer note() // want-error`, `defer note(); // want-error`, "not enough arguments", "expects 1 arguments"},
				{"go does not relax argument types", `go note(false) // want-error`, `go note(false); // want-error`, "as int", "as int"},
			},
		},
	})
}

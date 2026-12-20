package compiler

import "testing"

// Exercise the multiple-result and variadic call rules from expr3.go
// with generic consumers. Kinmokusei detaches each result to mirror go f(...).
func TestUpstreamGo123GenericTaskTuples(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/expr3.go",
		topic:    "generic-task-forwarding",
		goSetup: `
type Qty int
func pair() (Qty, Qty) { return 2, 3 }
func three() (Qty, Qty, Qty) { return 1, 2, 3 }
func mixed() (int, Qty) { return 2, 3 }
func flags() (bool, bool) { return true, false }
func same[T ~int](x, y T) T { return x }
func last[A, B any](x A, y B) B { return y }
func many[T any](xs ...T) T { return xs[0] }
func tail[T any](x, y T, rest ...T) T { return y }
func need[T any](x, y, z T, rest ...T) T { return z }
func first[T any](x T) T { return x }
`,
		kmSetup: `
type Qty = distinct int;
constraint Integer = ~int;
function pair():(Qty, Qty) { return Qty(2), Qty(3); }
function three():(Qty, Qty, Qty) { return Qty(1), Qty(2), Qty(3); }
function mixed():(int, Qty) { return 2, Qty(3); }
function flags():(boolean, boolean) { return true, false; }
function same<T extends Integer>(x:T, y:T):T { return x; }
function last<A,B>(x:A, y:B):B { return y; }
function many<T>(...xs:T[]):T { return xs[0]; }
function tail<T>(x:T, y:T, ...rest:T[]):T { return y; }
function need<T>(x:T, y:T, z:T, ...rest:T[]):T { return z; }
function first<T>(x:T):T { return x; }
`,
		cases: []upstreamGoTypeCase{
			{"defined arguments", "go same(pair())", "const t=go same(pair()); detach t;", "", ""},
			{"explicit defined argument", "go same[Qty](pair())", "const t=go same<Qty>(pair()); detach t;", "", ""},
			{"distinct slots", "go last(mixed())", "const t=go last(mixed()); detach t;", "", ""},
			{"partial prefix", "go last[int](mixed())", "const t=go last<int>(mixed()); detach t;", "", ""},
			{"both slots explicit", "go last[int,Qty](mixed())", "const t=go last<int,Qty>(mixed()); detach t;", "", ""},
			{"variadic defined elements", "go many(pair())", "const t=go many(pair()); detach t;", "", ""},
			{"variadic bool elements", "go many[bool](flags())", "const t=go many<boolean>(flags()); detach t;", "", ""},
			{"variadic three elements", "go many(three())", "const t=go many(three()); detach t;", "", ""},
			{"empty tail", "go tail(pair())", "const t=go tail(pair()); detach t;", "", ""},
			{"nonempty tail", "go tail(three())", "const t=go tail(three()); detach t;", "", ""},
			{"all fixed slots filled", "go need(three())", "const t=go need(three()); detach t;", "", ""},
			{"too few fixed slots", "go need(pair()) // want-error", "const t=go need(pair()); detach t; // want-error", "not enough arguments", "got 2 values for 4 parameters"},
			{"too many for unary", "go first(pair()) // want-error", "const t=go first(pair()); detach t; // want-error", "too many arguments", "got 2 values for 1 parameters"},
			{"too many for binary", "go same(three()) // want-error", "const t=go same(three()); detach t; // want-error", "too many arguments", "got 3 values for 2 parameters"},
			{"constraint mismatch", "go same(flags()) // want-error", "const t=go same(flags()); detach t; // want-error", "does not satisfy", "does not satisfy"},
			{"different defined types", "go same(mixed()) // want-error", "const t=go same(mixed()); detach t; // want-error", "cannot use", "from result 2"},
			{"conflicting variadic elements", "go many(mixed()) // want-error", "const t=go many(mixed()); detach t; // want-error", "cannot use", "from result 2"},
			{"conflicting fixed prefix", "go tail(mixed()) // want-error", "const t=go tail(mixed()); detach t; // want-error", "cannot use", "from result 2"},
			{"wrong explicit first slot", "go last[Qty,Qty](mixed()) // want-error", "const t=go last<Qty,Qty>(mixed()); detach t; // want-error", "cannot use", "from result 1"},
			{"wrong explicit second slot", "go last[int,int](mixed()) // want-error", "const t=go last<int,int>(mixed()); detach t; // want-error", "cannot use", "from result 2"},
			{"extra leading argument", "go many[Qty](Qty(0), pair()) // want-error", "const t=go many<Qty>(Qty(0),pair()); detach t; // want-error", "multiple-value", "multiple"},
			{"extra trailing argument", "go many[Qty](pair(), Qty(0)) // want-error", "const t=go many<Qty>(pair(),Qty(0)); detach t; // want-error", "multiple-value", "multiple"},
		},
	}})
}

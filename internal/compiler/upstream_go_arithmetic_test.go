package compiler

import "testing"

func TestUpstreamGo123ArithmeticTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/expr1.go",
		topic:    "named numbers and operand representability",
		goSetup: `type Count uint8
type Delta int8
type Amount float32
type Other uint8
func count() Count { return 3 }
func delta() Delta { return -4 }
func amount() Amount { return 0.5 }
const high = 1<<8
const low = -1<<7`,
		kmSetup: `type Count = distinct uint8;
type Delta = distinct int8;
type Amount = distinct float32;
type Other = distinct uint8;
function count():Count { return 3; }
function delta():Delta { return -4; }
function amount():Amount { return 0.5; }
const high=1<<8;
const low=-1<<7;`,
		cases: []upstreamGoTypeCase{
			{"left byte endpoint keeps type", `var _ Count = (high-1)+count()`, `const value:Count=(high-1)+count();`, "", ""},
			{"right byte endpoint keeps type", `var _ Count = count()+(high-1)`, `const value:Count=count()+(high-1);`, "", ""},
			{"left signed endpoint keeps type", `var _ Delta = low-delta()`, `const value:Delta=low-delta();`, "", ""},
			{"right signed endpoint keeps type", `var _ Delta = delta()-low`, `const value:Delta=delta()-low;`, "", ""},
			{"integral untyped float", `var _ Count=2.0*count()`, `const value:Count=2.0*count();`, "", ""},
			{"untyped integer in float expression", `var _ Amount=(1<<80)*amount()`, `const value:Amount=(1<<80)*amount();`, "", ""},
			{"left integral dividend", `var _ Count=100/count()`, `const value:Count=100/count();`, "", ""},
			{"left byte overflow", `_=high+count() // want-error`, `_=high+count(); // want-error`, "overflows", "cannot be represented"},
			{"right byte overflow", `_=count()+high // want-error`, `_=count()+high; // want-error`, "overflows", "cannot be represented"},
			{"left negative unsigned", `_=-1*count() // want-error`, `_=-1*count(); // want-error`, "overflows", "cannot be represented"},
			{"right negative unsigned", `_=count()*-1 // want-error`, `_=count()*-1; // want-error`, "overflows", "cannot be represented"},
			{"left signed underflow", `_=(low-1)-delta() // want-error`, `_=(low-1)-delta(); // want-error`, "overflows", "cannot be represented"},
			{"right signed underflow", `_=delta()-(low-1) // want-error`, `_=delta()-(low-1); // want-error`, "overflows", "cannot be represented"},
			{"left quotient overflow", `_=high/count() // want-error`, `_=high/count(); // want-error`, "overflows", "cannot be represented"},
			{"left remainder overflow", `_=high%count() // want-error`, `_=high%count(); // want-error`, "overflows", "cannot be represented"},
			{"left bit mask overflow", `_=high&^count() // want-error`, `_=high&^count(); // want-error`, "overflows", "cannot be represented"},
			{"right bit mask overflow", `_=count()&^high // want-error`, `_=count()&^high; // want-error`, "overflows", "cannot be represented"},
			{"left integer too large for float", `_=(1<<128)*amount() // want-error`, `_=(1<<128)*amount(); // want-error`, "overflows", "overflows"},
			{"right integer too large for float", `_=amount()*(1<<128) // want-error`, `_=amount()*(1<<128); // want-error`, "overflows", "overflows"},
			{"fractional literal in integer expression", `_=count()+0.25 // want-error`, `_=count()+0.25; // want-error`, "truncated", "truncated"},
			{"nominal mismatch", `var x Other; _=count()+x // want-error`, `let x:Other=0; _=count()+x; // want-error`, "mismatched types", "cannot mix"},
			{"typed float remainder", `_=amount()%2 // want-error`, `_=amount()%2; // want-error`, "not defined", "requires integer"},
		},
	}, {
		upstream: "check/expr1.go",
		topic:    "generic operand representability",
		goSetup: `type Narrow interface{ ~uint8|~uint16 }
type Mixed interface{ ~int8|~float32 }
type Small int8
func one[T Narrow](x T) T { return 255 + x }
func two[T Mixed](x T) T { return x * 127 }`,
		kmSetup: `constraint Narrow = ~uint8 | ~uint16;
constraint Mixed = ~int8 | ~float32;
type Small = distinct int8;
function one<T extends Narrow>(x:T):T { return 255+x; }
function two<T extends Mixed>(x:T):T { return x*127; }`,
		cases: []upstreamGoTypeCase{
			{"one constant fits both unsigned widths", `var _ uint8=one(uint8(1)); var _ uint16=one(uint16(2))`, `const a:uint8=one(uint8(1)); const b:uint16=one(uint16(2));`, "", ""},
			{"one constant fits integer and float", `var _ Small=two(Small(1)); var _ float32=two(float32(2))`, `const a:Small=two(Small(1)); const b:float32=two(float32(2));`, "", ""},
		},
	}, {
		upstream: "check/expr1.go",
		topic:    "generic left operand overflow before instantiation",
		goSetup: `type Narrow interface{ ~uint8|~uint16 }
func bad[T Narrow](x T) T { return 256+x } // want-error`,
		kmSetup: `constraint Narrow = ~uint8 | ~uint16;
function bad<T extends Narrow>(x:T):T { return 256+x; } // want-error`,
		cases: []upstreamGoTypeCase{{name: "one unsigned alternative overflows", goError: "cannot convert", kmError: "overflows uint8"}},
	}, {
		upstream: "check/expr1.go",
		topic:    "generic right operand overflow before instantiation",
		goSetup: `type Narrow interface{ ~uint8|~uint16 }
func bad[T Narrow](x T) T { return x+256 } // want-error`,
		kmSetup: `constraint Narrow = ~uint8 | ~uint16;
function bad<T extends Narrow>(x:T):T { return x+256; } // want-error`,
		cases: []upstreamGoTypeCase{{name: "one unsigned alternative overflows", goError: "cannot convert", kmError: "overflows uint8"}},
	}, {
		upstream: "check/expr1.go",
		topic:    "generic bitwise signed underflow",
		goSetup: `type Narrow interface{ ~int8|~int16 }
func bad[T Narrow](x T) T { return x & -129 } // want-error`,
		kmSetup: `constraint Narrow = ~int8 | ~int16;
function bad<T extends Narrow>(x:T):T { return x & -129; } // want-error`,
		cases: []upstreamGoTypeCase{{name: "one signed alternative underflows", goError: "cannot convert", kmError: "overflows int8"}},
	}, {
		upstream: "check/expr1.go",
		topic:    "generic mixed numeric representability",
		goSetup: `type Mixed interface{ ~int8|~float32 }
func bad[T Mixed](x T) T { return x*128 } // want-error`,
		kmSetup: `constraint Mixed = ~int8 | ~float32;
function bad<T extends Mixed>(x:T):T { return x*128; } // want-error`,
		cases: []upstreamGoTypeCase{{name: "floating alternative alone is insufficient", goError: "cannot convert", kmError: "overflows int8"}},
	}, {
		upstream: "check/expr1.go",
		topic:    "constant and runtime divisors and shift counts",
		goSetup:  `func numerator() int { return 7 }`,
		kmSetup:  `function numerator():int { return 7; }`,
		cases: []upstreamGoTypeCase{
			{"constant integer zero quotient", `const z=2-2; _=numerator()/z // want-error`, `const z=2-2; _=numerator()/z; // want-error`, "division by zero", "divisor cannot be zero"},
			{"constant integer zero remainder", `const z=2-2; _=numerator()%z // want-error`, `const z=2-2; _=numerator()%z; // want-error`, "division by zero", "divisor cannot be zero"},
			{"constant integer zero compound quotient", `x:=numerator(); x/=0 // want-error`, `let x=numerator(); x/=0; // want-error`, "division by zero", "divisor cannot be zero"},
			{"mutable runtime zero divisor", `n:=0; _=numerator()/n`, `let n=0; _=numerator()/n;`, "", ""},
			{"immutable loop initializer zero divisor", `for n:=0; n<=0; { _=numerator()/n; break }`, `for (const n=0; n<=0; ) { _=numerator()/n; break; }`, "", ""},
			{"immutable loop initializer zero remainder", `for n:=0; n<=0; { x:=numerator(); x%=n; break }`, `for (const n=0; n<=0; ) { let x=numerator(); x%=n; break; }`, "", ""},
			{"immutable loop initializer negative shift", `for n:=-1; n<0; { _=numerator()<<n; break }`, `for (const n=-1; n<0; ) { _=numerator()<<n; break; }`, "", ""},
			{"immutable copy of loop divisor", `for n:=0; n<=0; { z:=n; _=numerator()/z; break }`, `for (const n=0; n<=0; ) { const z=n; _=numerator()/z; break; }`, "", ""},
			{"typed float runtime division by zero", `x:=float32(numerator()); var _ float32=x/0`, `const x:float32=float32(numerator()); const result:float32=x/0;`, "", ""},
			{"constant float division by zero", `_=float32(1)/0 // want-error`, `_=float32(1)/0; // want-error`, "division by zero", "division by zero"},
		},
	}})
}

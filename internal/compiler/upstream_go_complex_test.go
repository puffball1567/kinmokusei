package compiler

import "testing"

// These cases distinguish constants that can still take their destination
// type from calls whose typed operands already fixed their precision.
func TestUpstreamGo123Complex(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{
		{upstream: "check/builtins0.go", topic: "complex-arguments",
			goSetup: `type Sample float32
type Level float64
func pair()(float32,float32){return 1,-2}
func mixed()(float32,float64){return 1,-2}
func triplet()(float32,float32,float32){return 1,2,3}
`,
			kmSetup: `type Sample=distinct float32;
type Level=distinct float64;
function pair():(float32,float32){return 1,-2;}
function mixed():(float32,float){return 1,-2;}
function triplet():(float32,float32,float32){return 1,2,3;}
`,
			cases: []upstreamGoTypeCase{
				{"integer components", "var _ complex64=complex(4,-7)", "const z:complex64=complex(4,-7);", "", ""},
				{"decimal components", "var _ complex128=complex(-1.25,0.125)", "const z:complex128=complex(-1.25,0.125);", "", ""},
				{"both zero imaginary", "var _ complex64=complex(0i,0i)", "const z:complex64=complex(0i,0i);", "", ""},
				{"exact real expression", "var _ complex64=complex(7+0i,2.5)", "const z:complex64=complex(7+0i,2.5);", "", ""},
				{"typed left", "var x float32;var _ complex64=complex(x,1.5)", "let x:float32=0;const z:complex64=complex(x,1.5);", "", ""},
				{"typed right", "var x float32;var _ complex64=complex(1.5,x)", "let x:float32=0;const z:complex64=complex(1.5,x);", "", ""},
				{"defined single", "var x Sample;var _ complex64=complex(x,x)", "let x:Sample=0;const z:complex64=complex(x,x);", "", ""},
				{"defined double", "var x Level;var _ complex128=complex(1,x)", "let x:Level=0;const z:complex128=complex(1,x);", "", ""},
				{"untyped constant chain", "const x=7.25;const y=x+1;var _ complex64=complex(x,y)", "const x=7.25;const y=x+1;const z:complex64=complex(x,y);", "", ""},
				{"two results", "var _ complex64=complex(pair())", "const z:complex64=complex(pair());", "", ""},
				{"no arguments", "_=complex() // want-error", "_=complex(); // want-error", "not enough arguments", "expects 2 arguments"},
				{"one argument", "_=complex(2) // want-error", "_=complex(2); // want-error", "not enough arguments", "expects 2 arguments"},
				{"three results", "_=complex(triplet()) // want-error", "_=complex(triplet()); // want-error", "too many arguments", "expects 2 arguments"},
				{"mixed results", "_=complex(mixed()) // want-error", "_=complex(mixed()); // want-error", "mismatched types", "mismatched types"},
				{"typed int left", "var n int;_=complex(n,0) // want-error", "let n:int=0;_=complex(n,0); // want-error", "expected floating-point", "expected floating-point"},
				{"typed int right", "var n int;_=complex(0,n) // want-error", "let n:int=0;_=complex(0,n); // want-error", "expected floating-point", "expected floating-point"},
				{"typed constant int", "const n int=1;_=complex(n,0) // want-error", "const n:int=1;_=complex(n,0); // want-error", "expected floating-point", "expected floating-point"},
				{"typed complex component", "var z complex64;_=complex(z,0) // want-error", "let z:complex64=0;_=complex(z,0); // want-error", "expected floating-point", "expected floating-point"},
				{"mixed widths", "_=complex(float32(1),float64(2)) // want-error", "_=complex(float32(1),float(2)); // want-error", "mismatched types", "mismatched types"},
				{"defined left and basic right", "var x Sample;_=complex(x,float32(2)) // want-error", "let x:Sample=0;_=complex(x,float32(2)); // want-error", "mismatched types", "mismatched types"},
				{"basic left and defined right", "var x Level;_=complex(float64(1),x) // want-error", "let x:Level=0;_=complex(float(1),x); // want-error", "mismatched types", "mismatched types"},
				{"nonreal component", "_=complex(1i,0) // want-error", "_=complex(1i,0); // want-error", "mismatched types", "mismatched types"},
				{"runtime shift", "var n uint;_=complex(1<<n,0) // want-error", "let n:uint=1;_=complex(1<<n,0); // want-error", "must be integer", "must be integer"},
				{"spread", "var a []float32;_=complex(a...) // want-error", "let a:float32[]=[];_=complex(a...); // want-error", "invalid use of ...", "does not accept spread"},
			}},
		{upstream: "check/builtins0.go", topic: "complex-destination", cases: []upstreamGoTypeCase{
			{"real complex to int", "var _ int=complex(9,0)", "const v:int=complex(9,0);", "", ""},
			{"real complex to float", "var _ float32=complex(1.5,0)", "const v:float32=complex(1.5,0);", "", ""},
			{"complex sum to int", "var _ int=2.0+complex(7,0i)", "const v:int=2.0+complex(7,0i);", "", ""},
			{"zero imaginary after cancellation", "var _ byte=complex(255,2)-2i", "const v:byte=complex(255,2)-2i;", "", ""},
			{"complex quotient to int", "var _ int=complex(8,4)/complex(2,1)", "const v:int=complex(8,4)/complex(2,1);", "", ""},
			{"constant alias to byte", "const z=complex(255,0);var _ byte=z", "const z=complex(255,0);const v:byte=z;", "", ""},
			{"typed result stays single", "var _ complex64=complex(float32(1),2)", "const v:complex64=complex(float32(1),2);", "", ""},
			{"fraction to int", "var _ int=complex(1.75,0) // want-error", "const v:int=complex(1.75,0); // want-error", "cannot use", "cannot use"},
			{"nonreal to float", "var _ float32=complex(4,1) // want-error", "const v:float32=complex(4,1); // want-error", "cannot use", "cannot use"},
			{"imaginary overflow", "var _ complex64=complex(0,1<<160) // want-error", "const v:complex64=complex(0,1<<160); // want-error", "overflows", "overflows"},
			{"real overflow", "var _ complex64=complex(1<<160,0) // want-error", "const v:complex64=complex(1<<160,0); // want-error", "overflows", "overflows"},
			{"implicit widening", "var _ complex128=complex(float32(1),2) // want-error", "const v:complex128=complex(float32(1),2); // want-error", "cannot use", "cannot use"},
			{"implicit narrowing", "var _ complex64=complex(float64(1),2) // want-error", "const v:complex64=complex(float(1),2); // want-error", "cannot use", "cannot use"},
		}},
		{upstream: "check/builtins0.go", topic: "real-imag",
			goSetup: `type Tone complex64
type Wave complex128
func signals()(complex64,complex64){return 0,1}
`,
			kmSetup: `type Tone=distinct complex64;
type Wave=distinct complex128;
function signals():(complex64,complex64){return 0,1;}
`,
			cases: []upstreamGoTypeCase{
				{"real integer", "var _ int=real(13)", "const v:int=real(13);", "", ""},
				{"imag decimal", "var _ byte=imag(6.5)", "const v:byte=imag(6.5);", "", ""},
				{"real byte", "var _ byte=real(254+0.5i)", "const v:byte=real(254+0.5i);", "", ""},
				{"imag byte", "var _ byte=imag(0.5+254i)", "const v:byte=imag(0.5+254i);", "", ""},
				{"real to complex", "var _ complex64=real(0.25+9i)", "const v:complex64=real(0.25+9i);", "", ""},
				{"imag to complex", "var _ complex128=imag(3+1.25i)", "const v:complex128=imag(3+1.25i);", "", ""},
				{"real single", "var z Tone;var _ float32=real(z)", "let z:Tone=0;const v:float32=real(z);", "", ""},
				{"imag double", "var z Wave;var _ float64=imag(z)", "let z:Wave=0;const v:float=imag(z);", "", ""},
				{"nested projection", "var _ int=real(complex(imag(5i),0))", "const n:int=real(complex(imag(5i),0));", "", ""},
				{"single rounding", "const z complex64=16777217+16777217i;var _ float32=real(z)-imag(z)", "const z:complex64=16777217+16777217i;const v:float32=real(z)-imag(z);", "", ""},
				{"negative byte", "var _ byte=imag(-2i) // want-error", "const v:byte=imag(-2i); // want-error", "cannot use", "cannot use"},
				{"real fraction", "var _ int=real(1.75+1i) // want-error", "const v:int=real(1.75+1i); // want-error", "cannot use", "cannot use"},
				{"real missing", "_=real() // want-error", "_=real(); // want-error", "not enough arguments", "expects 1 argument"},
				{"imag missing", "_=imag() // want-error", "_=imag(); // want-error", "not enough arguments", "expects 1 argument"},
				{"real multiple results", "_=real(signals()) // want-error", "_=real(signals()); // want-error", "too many arguments", "expects 1 argument"},
				{"imag multiple results", "_=imag(signals()) // want-error", "_=imag(signals()); // want-error", "too many arguments", "expects 1 argument"},
				{"real of typed float", "var x float32;_=real(x) // want-error", "let x:float32=0;_=real(x); // want-error", "expected complex", "expected complex"},
				{"imag of typed integer", "var x int;_=imag(x) // want-error", "let x:int=0;_=imag(x); // want-error", "expected complex", "expected complex"},
				{"imaginary shift", "var n uint;_=imag(1<<n) // want-error", "let n:uint=1;_=imag(1<<n); // want-error", "must be integer", "must be integer"},
			}},
	})
}

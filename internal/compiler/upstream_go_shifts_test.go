package compiler

import "testing"

// These pairs exercise the constant-versus-runtime distinction in Go's shift
// regression suite, including signed counts and narrow contextual types.
func TestUpstreamGo123ShiftTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{
		{
			upstream: "check/shifts.go",
			topic:    "constant-shifts",
			cases: []upstreamGoTypeCase{
				{"zero shifted by zero", "var _ byte = 0 << 0", "const value:byte=0<<0;", "", ""},
				{"named constant count", "const count = 5; var _ uint16 = 3 << count", "const count=5;const value:uint16=3<<count;", "", ""},
				{"integral floating left operand", "var _ int16 = 3.0 << 2", "const value:int16=3.0<<2;", "", ""},
				{"integral floating right operand", "var _ int16 = 3 << 2.0", "const value:int16=3<<2.0;", "", ""},
				{"integral complex right operand", "var _ int16 = 3 << (2 + 0i)", "const value:int16=3<<(2+0i);", "", ""},
				{"constant result in float context", "var _ float32 = 3 << 4", "const value:float32=3<<4;", "", ""},
				{"constant result in complex context", "var _ complex64 = 3.0 << 4", "const value:complex64=3.0<<4;", "", ""},
				{"negative integral count", "_ = 3 << -2 // want-error", "_=3<<-2; // want-error", "negative shift count", "negative"},
				{"negative floating constant count", "_ = 3 << -2.0 // want-error", "_=3<<-2.0; // want-error", "negative shift count", "negative"},
				{"fractional right operand", "_ = 3 << 2.25 // want-error", "_=3<<2.25; // want-error", "truncated", "truncated to uint"},
				{"byte context overflows constant result", "var _ byte = 8 << 6 // want-error", "const value:byte=8<<6; // want-error", "overflows", "cannot be represented as byte"},
			},
		},
		{
			upstream: "check/shifts.go",
			topic:    "runtime-shifts",
			goSetup:  `func count() uint { return 34 }`,
			kmSetup:  `function count():uint{return 34;}`,
			cases: []upstreamGoTypeCase{
				{"unsigned runtime count", "var _ int = 3 << count()", "const value:int=3<<count();", "", ""},
				{"signed runtime count", "var n int16 = -4; var _ int = 3 << n", "let n:int16=-4;const value:int=3<<n;", "", ""},
				{"narrow context determines shifted left type", "var _ int32 = 3 << count()", "const value:int32=3<<count();", "", ""},
				{"widening conversion determines shifted left type", "_ = uint64(3 << count())", "_=uint64(3<<count());", "", ""},
				{"integral floating operand adopts integer context", "var _ int = 3.0 << count()", "const value:int=3.0<<count();", "", ""},
				{"integer comparison with typed peer", "var peer byte = 4; _ = (1.0 << count()) == peer", "let peer:byte=4;_=(1.0<<count())==peer;", "", ""},
				{"floating result context rejects runtime shift", "var _ float32 = 3 << count() // want-error", "const value:float32=3<<count(); // want-error", "must be integer", "must be integer"},
				{"floating comparison peer rejects runtime shift", "_ = (3 << count()) == 1.0 // want-error", "_=(3<<count())==1.0; // want-error", "must be integer", "must be integer"},
				{"default floating operand rejects runtime shift", "_ = 3.0 << count() // want-error", "const value=3.0<<count(); // want-error", "must be integer", "must be integer"},
				{"typed count of noninteger kind", "var n float32 = 2; _ = 3 << n // want-error", "let n:float32=2;_=3<<n; // want-error", "must be integer", "integer"},
			},
		},
	})
}

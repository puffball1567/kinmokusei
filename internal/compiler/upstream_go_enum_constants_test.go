package compiler

import "testing"

// A typed Go constant is the storage counterpart of an integer enum
// member. Keep the destination nominal so even equal-width typed inputs
// require explicit conversions.
func TestUpstreamGo123EnumConstants(t *testing.T) {
	t.Parallel()
	var groups []upstreamGoTypeGroup
	for _, test := range []struct{ name, underlying, expression, goError, kmError string }{
		{"integral decimal", "int8", "-128.0", "", ""},
		{"decimal exponent", "uint16", "6.5e4", "", ""},
		{"hex float", "uint8", "0x1.fep7", "", ""},
		{"real component", "uint8", "real(255+0.125i)", "", ""},
		{"imaginary component", "int8", "imag(0.5-128i)", "", ""},
		{"zero imaginary", "int16", "complex(-32768,0)", "", ""},
		{"cancel imaginary", "int8", "(123+4i)-4i", "", ""},
		{"exact division", "int8", "complex(27,9)/complex(3,1)", "", ""},
		{"nested projection", "uint8", "real(complex(imag(12i),5))", "", ""},
		{"constant minimum", "uint8", "min(17,260)", "", ""},
		{"constant maximum", "uint16", "max(1,2,3.0)", "", ""},
		{"wide exact subtraction", "uint8", "real(complex(1<<110,9))-(1<<110)+7", "", ""},
		{"maximum uint64", "uint64", "real(complex((1<<64)-1,0))", "", ""},
		{"explicit conversion", "int8", "Code(real(complex64(5+2i)))", "", ""},
		{"rounded projection", "int8", "Code(real(complex64(16777217+1i))-16777216)", "", ""},
		{"string length", "uint8", "Code(len(\"花\"))", "", ""},
		{"fraction", "int8", "real(1.25+3i)", "cannot use", "cannot use"},
		{"nonzero imaginary", "uint8", "complex(9,0.125)", "cannot use", "cannot use"},
		{"overflow", "int8", "imag(128i)", "cannot use", "cannot use"},
		{"negative unsigned", "uint8", "imag(-1i)", "cannot use", "cannot use"},
		{"typed real", "int8", "real(complex64(7))", "cannot use", "cannot use"},
		{"typed integer", "int8", "int8(7)", "cannot use", "cannot use"},
	} {
		marker := ""
		if test.goError != "" {
			marker = " // want-error"
		}
		groups = append(groups, upstreamGoTypeGroup{
			upstream: "check/const1.go", topic: "nominal-integer/" + test.name,
			goSetup: "type Code " + test.underlying + "\nconst Entry Code=" + test.expression + marker,
			kmSetup: "enum Code: " + test.underlying + " { Entry=" + test.expression + " }" + marker,
			cases:   []upstreamGoTypeCase{{test.underlying, "", "", test.goError, test.kmError}},
		})
	}
	runUpstreamGoTypeChecks(t, groups)
}

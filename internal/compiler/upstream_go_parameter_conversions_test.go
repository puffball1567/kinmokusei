package compiler

import (
	"strings"
	"testing"
)

// Each bound lists the corresponding Go and Kinmokusei type set. The same
// expression must be valid for every member of the set in both languages.
func TestUpstreamGo123ParameterConversions(t *testing.T) {
	t.Parallel()

	bounds := map[string]string{
		"Byte":        "~uint8",
		"Integer":     "~int8 | ~int64",
		"Numeric":     "~int16 | ~float32",
		"TextInteger": "~string | ~int16",
		"Mixed":       "~int64 | ~float64 | ~bool",
		"Real":        "~float32 | ~float64",
		"Wide":        "~uint64 | ~float64",
	}
	cases := []struct {
		name, bound, expression, goError, kmError string
	}{
		{"implicit maximum", "Byte", "255", "", ""},
		{"implicit overflow", "Byte", "256", "cannot use", "cannot be represented"},
		{"implicit negative unsigned", "Byte", "-1", "cannot use", "cannot be represented"},
		{"implicit minimum", "Integer", "-128", "", ""},
		{"implicit union overflow", "Integer", "128", "cannot use", "cannot be represented"},
		{"implicit nonintegral", "Integer", "2.5", "cannot use", "cannot"},
		{"implicit integer into text union", "TextInteger", "69", "cannot use", "cannot use"},
		{"explicit integer into text union", "TextInteger", "T(69)", "", ""},
		{"explicit fractional into text union", "TextInteger", "T(2.5)", "cannot convert", "cannot convert"},
		{"explicit overflow", "Integer", "T(64 + 64)", "cannot convert", "cannot be converted"},
		{"explicit integral hexadecimal float", "Integer", "T(0x1.fcp6)", "", ""},
		{"explicit nonzero imaginary part", "Numeric", "T(7 + 1i)", "cannot convert", "cannot convert"},
		{"explicit zero imaginary part", "Numeric", "T(7 + 0i)", "", ""},
		{"explicit integer into boolean union", "Mixed", "T(4)", "cannot convert", "cannot convert"},
		{"explicit boolean into numeric union", "Mixed", "T(true)", "cannot convert", "cannot"},
		{"explicit unconstrained", "", "T(3)", "cannot convert", "cannot convert"},
		{"explicit floating point rounding", "Real", "T(0x1.000001p24)", "", ""},
		{"explicit float32 overflow", "Real", "T(1e39)", "cannot convert", "cannot convert"},
		{"explicit too wide for uint64", "Wide", "T(1 << 64)", "cannot convert", "cannot be converted"},
		{"untyped operand defaults before heterogeneous conversion", "Wide", "T((1 << 64) - 1)", "overflows int", "cannot be converted"},
		{"explicit typed uint64 maximum", "Wide", "T(uint64((1 << 64) - 1))", "", ""},
	}
	var groups []upstreamGoTypeGroup
	for _, tc := range cases {
		goBound, kmBound := "any", ""
		if tc.bound != "" {
			goBound = "interface{" + bounds[tc.bound] + "}"
			kmBound = " extends " + tc.bound
		}
		marker := ""
		if tc.goError != "" {
			marker = " // want-error"
		}
		// The diagnostic marker belongs to the return, where the compiler
		// checks representability against the entire type set.
		goSetup := "func convert[T " + goBound + "]() T {\nreturn " + tc.expression + marker + "\n}"
		kmSetup := "function convert<T" + kmBound + ">(): T {\nreturn " + tc.expression + ";" + marker + "\n}"
		if tc.bound != "" {
			kmSetup = "constraint " + tc.bound + " = " + strings.ReplaceAll(bounds[tc.bound], "~bool", "~boolean") + ";\n" + kmSetup
		}
		groups = append(groups, upstreamGoTypeGroup{
			upstream: "spec/conversions.go",
			topic:    "constant/" + tc.name,
			goSetup:  goSetup,
			kmSetup:  kmSetup,
			cases:    []upstreamGoTypeCase{{name: "type set", goError: tc.goError, kmError: tc.kmError}},
		})
	}

	groups = append(groups, []upstreamGoTypeGroup{
		{
			upstream: "spec/conversions.go",
			topic:    "conversion result is nonconstant",
			goSetup: `func convert[T ~uint8]() {
value := T(1)
_ = value
var _ [value]byte // want-error
}`,
			kmSetup: `constraint Byte = ~uint8;
function convert<T extends Byte>(): void {
const value = T(1);
_ = value;
let array: [value]byte = [1]; // want-error
}`,
			cases: []upstreamGoTypeCase{{name: "array length", goError: "invalid array length", kmError: "array length"}},
		},
		{
			upstream: "spec/conversions.go",
			topic:    "constant against a method-only bound",
			goSetup: `func convert[T interface{ Measure() int }]() T {
return T(1) // want-error
}`,
			kmSetup: `interface Measurable { function Measure(): int; }
function convert<T extends Measurable>(): T {
return T(1); // want-error
}`,
			cases: []upstreamGoTypeCase{{name: "method-only bound", goError: "cannot convert", kmError: "cannot convert"}},
		},
	}...)
	runUpstreamGoTypeChecks(t, groups)
}

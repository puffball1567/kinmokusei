package sema

import (
	gotypes "go/types"
	"strings"
	"testing"
)

func TestEnumSemanticSuccessMatrix(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"forward exact constant", `enum E:uint8{V=real(seed), Next}const seed=complex(254,1);`},
		{"typed forward projection", `enum E:uint8{V=E(real(seed))}const seed:complex64=7+2i;`},
		{"shared aliases", `const x=complex(4,3);const y=x+x;enum E{V=imag(y+y)+real(y)}`},
		{"constant array length", `let values:[3]int=[1,2,3];enum E{V=E(len(values)),W=E(cap(values))}`},
		{"projected array length", `enum E{V=imag(3i)}alias Row=[E.V]int;function row(a:Row):[3]int{return a;}`},
		{"string constants", `enum S:string { A="a"+"b", B="", C="🌸" } function f(s:S):int{return match(s){case S.A=>1, case S.B=>2, case S.C=>3}}`},
		{"inferred string", `enum S { A="a", B="b" } function f(s:S):string{return string(s)}`},
		{"default and explicit values", `enum Status { Pending, Running = 4, Complete, } function use(): Status { return Status.Complete; }`},
		{"fixed signed boundary", `enum Code: int8 { Minimum = -128, Zero = 0, Maximum = 127, } function use(value: Code): boolean { return value === Code.Maximum; }`},
		{"fixed unsigned boundary", `enum Code: uint16 { Empty, Maximum = 65535, } function use(): Code { return Code.Maximum; }`},
		{"switch and map key", `enum Status { Pending, Complete } function use(value: Status, values: Map<Status, string>): string { switch (value) { case Status.Pending { return "pending"; } default { return ""; } } }`},
		{"explicit constant arithmetic", `enum Code: int16 { First = 4 * 2, Second, } function use(): Code { return Code.Second; }`},
		{"value and pointer receiver methods", `enum Status: int8 { Pending, Running, Complete } public function active(this: Status): boolean { return this === Status.Running; } public function advance(this: *Status): Status { *this = Status(int8(*this) + int8(1)); return *this; } function use(): Status { let value = Status.Pending; value.advance(); return value; }`},
	} {
		t.Run(test.name, func(t *testing.T) {
			if diagnostics := checkSource(t, test.source); len(diagnostics) != 0 {
				t.Fatalf("diagnostics = %v", diagnostics)
			}
		})
	}
}

func TestEnumSemanticFailureMatrix(t *testing.T) {
	for _, test := range []struct{ name, source, want string }{
		{"implicit overflow after projection", `enum E:uint8 {V=real(255+2i),Next}`, "cannot be represented as E"},
		{"runtime component", `let z:complex64=4i;enum E{V=E(imag(z))}`, "integer constant expression"},
		{"immutable runtime result", `function read():complex64{return 3i;}const z=read();enum E{V=E(imag(z))}`, "integer constant expression"},
		{"shadowed builtin", `function real(z:complex128):int{return 7;}enum E{V=E(real(2i))}`, "integer constant expression"},
		{"member via conversion", `enum A{V=2}enum B{X=B(A.V)}`, "without enum-member references"},
		{"member via alias", `enum A{V=2}const a=int(A.V);enum B{X=B(max(a,3))}`, "without enum-member references"},
		{"empty", `enum Status {}`, "must declare at least one member"},
		{"duplicate member", `enum Status { Pending, Pending }`, `duplicate enum member "Pending"`},
		{"blank member", `enum Status { _ }`, "enum member name cannot be '_'"},
		{"generated name collision", `enum Status { Pending } const StatusPending: int = 1;`, "generated Go name"},
		{"unsupported underlying", `enum Status: boolean { Pending }`, "underlying type must be an integer type"},
		{"missing string", `enum Status: string { Pending }`, "require explicit constant values"},
		{"implicit string", `enum Status { Pending="p", Ready }`, "require explicit constant values"},
		{"wrong value", `enum Status: string { Pending=1 }`, "string enum initializer"},
		{"nonconstant string", `let next="p";enum Status: string { Pending=next }`, "string enum initializer"},
		{"raw bytes", `enum Status: string { Pending=b"ok" }`, "cannot use bstring as Status"},
		{"invalid bytes", `enum Status: string { Pending=b"\xff" }`, "string enum initializer"},
		{"missing case", `enum S { A="a", B="" } function f(s:S):int{return match(s){case S.A=>1}}`, "missing enum members: B"},
		{"duplicate case", `enum S { A="a", B="a" } function f(s:S):void{switch(s){case S.A{} case S.B{}}}`, "duplicate value switch case"},
		{"unknown member", `enum Status { Pending } function use(): Status { return Status.Missing; }`, `has no member "Missing"`},
		{"positive overflow", `enum Code: int8 { Invalid = 128 }`, "cannot be represented as Code"},
		{"negative overflow", `enum Code: uint16 { Invalid = -1 }`, "cannot be represented as Code"},
		{"nonconstant", `let next: int = 1; enum Code { Value = next }`, "initializer must be an integer constant expression"},
		{"enum reference initializer", `enum Code { First, Second = Code.First + 1 }`, "without enum-member references"},
		{"wrong assignment", `enum Status { Pending } function use(value: int): Status { return value; }`, "cannot use int as Status"},
	} {
		t.Run(test.name, func(t *testing.T) {
			diagnostics := checkSource(t, test.source)
			if !strings.Contains(strings.Join(diagnostics, "\n"), test.want) {
				t.Fatalf("diagnostics = %v, want %q", diagnostics, test.want)
			}
		})
	}
}

func TestEnumProjectedConstantUsesSelectedTarget(t *testing.T) {
	t.Parallel()
	for _, arch := range []string{"386", "amd64", "arm", "arm64"} {
		t.Run(arch, func(t *testing.T) {
			policy := GoInteropPolicy{Sizes: gotypes.SizesFor("gc", arch)}
			ds := checkSourceWithPolicy(t, `enum Limit { Wide=real(complex(1<<31,7)) }`, policy)
			if arch == "386" || arch == "arm" {
				if !strings.Contains(strings.Join(ds, " "), "cannot be represented as Limit") {
					t.Fatalf("expected 32-bit overflow, got %v", ds)
				}
			} else if len(ds) != 0 {
				t.Fatal(ds)
			}
		})
	}
}

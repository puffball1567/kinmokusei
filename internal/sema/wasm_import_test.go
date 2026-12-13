package sema

import (
	"strings"
	"testing"
)

func TestWasmImportContracts(t *testing.T) {
	t.Parallel()
	wasm := GoInteropPolicy{GOARCH: "wasm"}
	const directive = "//go:wasmimport host read\n"
	if messages := checkSource(t, directive+"function read(): int32"); !strings.Contains(strings.Join(messages, "\n"), "requires a wasm target") {
		t.Fatalf("native target diagnostics: %v", messages)
	}
	const valid = `//go:wasmimport host read
function read(a: int32, b: uint32, c: int64, d: uint64, e: float32, f: float64): uint32
function call(): uint32 { return read(1, 2, 3, 4, 5, 6) }`
	if messages := checkSourceWithPolicy(t, valid, wasm); len(messages) != 0 {
		t.Fatal(messages)
	}
	for _, test := range []struct{ input, want string }{
		{directive + "function read(x: int): void", "parameter type int"},
		{directive + "function read(x: *int32): void", "parameter type *int32"},
		{directive + "function read(): string", "result type string"},
		{directive + "function read(): (int32, int32)", "result type"},
		{directive + "function read<T>(x: T): T", "cannot be generic"},
		{directive + "function read(...x: int32[]): void", "rest parameters"},
		{directive + "function read(this: int32): void", "receivers"},
		{directive + "function main(): void", "cannot be WebAssembly imports"},
		{"//go:wasmimport gojs read\nfunction read(): void", "reserved for the Go runtime"},
	} {
		got := strings.Join(checkSourceWithPolicy(t, test.input, wasm), "\n")
		if !strings.Contains(got, test.want) {
			t.Errorf("%s: got %q, want %q", test.input, got, test.want)
		}
	}
}

func TestWasmHostContracts(t *testing.T) {
	t.Parallel()
	js := GoInteropPolicy{GOARCH: "wasm", GOOS: "js", GoVersion: "1.24"}
	wasi := GoInteropPolicy{GOARCH: "wasm", GOOS: "wasip1", GoVersion: "1.24.1"}
	old := GoInteropPolicy{GOARCH: "wasm", GOOS: "js", GoVersion: "1.23.12"}
	const exp = "//go:wasmexport callback\n"
	const imp = "//go:wasmimport host print\n"
	const valid = imp + `function printLabel(text: string, raw: bstring, active: boolean): boolean
//go:wasmexport callback
export function update(active: boolean): boolean {
  return printLabel("text", b"\xff", active)
}`
	for _, policy := range []GoInteropPolicy{js, wasi} {
		if got := checkSourceWithPolicy(t, valid, policy); len(got) > 0 {
			t.Fatal(got)
		}
	}
	for _, test := range []struct {
		policy      GoInteropPolicy
		input, want string
	}{
		{GoInteropPolicy{GoVersion: "1.24"}, exp + "function f(): void {}", "requires a wasm target"},
		{old, exp + "function f(): void {}", "requires go-version 1.24"},
		{old, imp + "function f(text: string): void", "requires go-version 1.24"},
		{old, imp + "function f(): boolean", "requires go-version 1.24"},
		{js, imp + "function f(): bstring", "result type bstring"},
		{js, exp + "function f(text: string): void {}", "parameter type string"},
		{js, exp + "function f(raw: bstring): void {}", "parameter type bstring"},
		{js, exp + "function f(): string { return \"x\" }", "result type string"},
		{js, exp + "function f(x: *int32): void {}", "parameter type *int32"},
		{js, exp + "function f(): int32 {}", "may complete without returning"},
		{js, exp + "function f<T>(x: T): T { return x }", "cannot be generic"},
		{js, exp + "function f(this: int32): void {}", "receivers"},
		{js, exp + "function main(): void {}", "cannot be WebAssembly exports"},
		{js, exp + "function f(): void {}\n" + exp + "function g(): void {}", "duplicate WebAssembly export callback"},
		{js, "//go:wasmexport run\nfunction f(): void {}", "reserved for the Go runtime"},
		{js, "//go:wasmexport mem\nfunction f(): void {}", "reserved for the Go runtime"},
		{wasi, "//go:wasmexport _start\nfunction f(): void {}", "reserved for the Go runtime"},
		{wasi, "//go:wasmexport memory\nfunction f(): void {}", "reserved for the Go runtime"},
	} {
		got := strings.Join(checkSourceWithPolicy(t, test.input, test.policy), "\n")
		if !strings.Contains(got, test.want) {
			t.Errorf("%s: got %q, want %q", test.input, got, test.want)
		}
	}
}

func TestWasmBorrowedMemory(t *testing.T) {
	t.Parallel()
	target := GoInteropPolicy{GOARCH: "wasm", GOOS: "wasip1", GoVersion: "1.24"}
	const header = `import go structs from "structs"
struct Point { structs.HostLayout; public x:float32; public y:float32; }
struct Rect { structs.HostLayout; public corners:[2]Point; }
`
	const directive = "//go:wasmimport host fill\n"
	for _, typ := range []string{"*byte", "*int32", "*[8]uint16", "*Point", "*[3]Point", "*Rect", "*[2][8]byte"} {
		if got := checkSourceWithPolicy(t, header+directive+"function fill(dst:"+typ+"):void", target); len(got) > 0 {
			t.Errorf("%s: %v", typ, got)
		}
	}
	for _, tc := range []struct{ extra, typ string }{
		{"", "*int"}, {"", "**int32"}, {"", "*string"}, {"", "*byte[]"}, {"", "*[4]*byte"}, {"", "Point"}, {"", "[4]byte"},
		{"struct Bad { public x:float32; }", "*Bad"},
		{"struct Bad { structs.HostLayout; public s:string; }", "*Bad"},
		{"struct Bad { structs.HostLayout; public p:*Point; }", "*Bad"},
		{"struct Bad { structs.HostLayout; public a:[2]byte[]; }", "*Bad"},
		{"struct HostLayout{} struct Bad{HostLayout;public x:int32;}", "*Bad"},
	} {
		got := checkSourceWithPolicy(t, header+tc.extra+"\n"+directive+"function fill(dst:"+tc.typ+"):void", target)
		if !strings.Contains(strings.Join(got, "\n"), "unsupported WebAssembly import parameter") {
			t.Errorf("%s: %v", tc.typ, got)
		}
	}
	if got := checkSourceWithPolicy(t, directive+"function fill():*byte", target); !strings.Contains(strings.Join(got, "\n"), "unsupported WebAssembly import result") {
		t.Errorf("pointer result: %v", got)
	}
}

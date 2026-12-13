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

package parser

import "testing"

func TestWasmImportSyntax(t *testing.T) {
	t.Parallel()
	for _, input := range []string{
		"//go:wasmimport host\nfunction f(): void;",
		"//go:wasmimport host name extra\nfunction f(): void;",
		"//go:wasmimport host name\nfunction f(): void {}",
		"//go:wasmimport host name\nconst x = 1",
		"//go:wasmimport host name\n\nfunction f(): void;",
		"//go:wasmimport host name\n//go:wasmimport host other\nfunction f(): void;",
		"//go:wasmimport host na\x01me\nfunction f(): void;",
		"function f(): void {\n//go:wasmimport host name\nfunction g(): void; }",
		"function f(): void;",
	} {
		if _, count := parseSource(t, input); count == 0 {
			t.Errorf("accepted %q", input)
		}
	}
	for _, input := range []string{
		"//go:wasmimport\thost\tname\r\nfunction f(): void\r\n",
		"// go:wasmimport host name\nfunction f(): void {}",
		"//go:wasmimported host name\nfunction f(): void {}",
	} {
		if _, count := parseSource(t, input); count != 0 {
			t.Errorf("unexpected diagnostics for %q", input)
		}
	}
}

func TestWasmExportSyntax(t *testing.T) {
	t.Parallel()
	for _, input := range []string{
		"//go:wasmexport\nfunction f(): void {}",
		"//go:wasmexport name other\nfunction f(): void {}",
		"//go:wasmexport name\nfunction f(): void;",
		"//go:wasmexport name\n\nfunction f(): void {}",
		"//go:wasmexport name\n//go:wasmimport host x\nfunction f(): void;",
		"//go:wasmexport name\nconst x = 1",
		"//go:wasmexport a\x01b\nfunction f(): void {}",
	} {
		if _, count := parseSource(t, input); count == 0 {
			t.Errorf("accepted %q", input)
		}
	}
	for _, input := range []string{
		"//go:wasmexport\tget-width\r\nexport function width(): int32 { return 1 }",
		"//go:wasmexported name\nconst x = 1",
		"// go:wasmexport name\nconst x = 1",
	} {
		if _, count := parseSource(t, input); count != 0 {
			t.Errorf("unexpected diagnostics for %q", input)
		}
	}
}

package stdlib

import (
	"strings"
	"testing"
)

func TestLookupUsesExactCanonicalPaths(t *testing.T) {
	browser, found := Lookup(BrowserImportPath)
	if !found || browser.ImportPath != BrowserImportPath || browser.VirtualPath == "" || !strings.Contains(browser.Contents, "export function nextFrame(") {
		t.Fatalf("invalid embedded browser source: %#v", browser)
	}
	wasm, found := Lookup(WasmImportPath)
	if !found || wasm.ImportPath != WasmImportPath || wasm.VirtualPath == "" || !strings.Contains(wasm.Contents, "function readHostBytes(") || !strings.Contains(wasm.Contents, "function readHostText(") {
		t.Fatalf("invalid embedded wasm source: %#v", wasm)
	}
	console, found := Lookup(ConsoleImportPath)
	if !found || console.ImportPath != ConsoleImportPath || console.VirtualPath == "" || !strings.Contains(console.Contents, "export { Console as console }") {
		t.Fatalf("invalid embedded console source: %#v", console)
	}
	input, found := Lookup(InputImportPath)
	if !found || input.ImportPath != InputImportPath || input.VirtualPath == "" || !strings.Contains(input.Contents, "function decodeInput<") || !strings.Contains(input.Contents, "function bindInput<") {
		t.Fatalf("invalid embedded input source: %#v", input)
	}
	source, ok := Lookup(HTTPImportPath)
	if !ok {
		t.Fatal("kinmokusei/http source is not embedded")
	}
	if source.ImportPath != HTTPImportPath || source.VirtualPath == "" ||
		!strings.Contains(source.Contents, "function fetch(") ||
		!strings.Contains(source.Contents, "class Context") ||
		!strings.Contains(source.Contents, "class App implements http.Handler") {
		t.Fatalf("invalid embedded HTTP source: %#v", source)
	}
	for _, invalid := range []string{"", "kinmokusei", "kinmokusei/HTTP", "kinmokusei/http/", "kinmokusei/../http", "./kinmokusei/http", "kinmokusei/Input", "kinmokusei/input/", "./kinmokusei/input", "kinmokusei/../input", "kinmokusei/Console", "kinmokusei/console/", "./kinmokusei/console", "kinmokusei/../console", "kinmokusei/Browser", "kinmokusei/browser/", "kinmokusei/Wasm", "kinmokusei/wasm/", "./kinmokusei/wasm", "kinmokusei/../wasm"} {
		if _, found := Lookup(invalid); found {
			t.Errorf("Lookup(%q) unexpectedly resolved", invalid)
		}
	}
}

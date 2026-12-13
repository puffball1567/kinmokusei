package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/puffball1567/kinmokusei/internal/attribution"
)

func TestBuildDirectWasmImports(t *testing.T) {
	root := t.TempDir()
	for name, contents := range map[string]string{
		"kinmokusei.toml": `
[project]
name = "web"
version = "0.1.0"
go-module = "example.com/web"
go-version = "1.23"

[target]
goos = "js"
goarch = "wasm"
cgo = "disabled"
`,
		"screen.km": `//go:wasmimport canvas get-width
export function width(): int32;
`,
		"main.km": `import { width } from "./screen"
//go:wasmimport host report
function report(x: int32): void

function main(): void { report(width()) }
`,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	source := filepath.Join(root, "main.km")
	generated := filepath.Join(root, "output.go")
	output := filepath.Join(root, "app.wasm")
	for _, args := range [][]string{
		{"deps", "lock", "--offline", root},
		{"check", source},
		{"emit-go", "-o", generated, "-source-map", generated + ".map.json", source},
		{"build", "-o", output, source},
	} {
		if status, stdout, stderr := captureRun(t, args...); status != 0 {
			t.Fatalf("%v: %s%s", args, stdout, stderr)
		}
	}
	code, err := os.ReadFile(generated)
	if err != nil {
		t.Fatal(err)
	}
	for _, declaration := range []string{
		"//go:wasmimport canvas get-width\nfunc width() int32\n",
		"//go:wasmimport host report\nfunc report(x int32)\n",
	} {
		if !strings.Contains(string(code), declaration) {
			t.Errorf("missing %q in generated code:\n%s", declaration, code)
		}
	}
	module, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"\x06canvas\x09get-width", "\x04host\x06report"} {
		if !bytes.Contains(module, []byte(name)) {
			t.Errorf("missing host import %q in compiled module", name)
		}
	}
}

func TestBuildWebAssemblyWithGoImport(t *testing.T) {
	root := t.TempDir()
	for _, directory := range []string{"bridge", "widget"} {
		if err := os.Mkdir(filepath.Join(root, directory), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, contents := range map[string]string{
		"kinmokusei.toml": `
[project]
name = "web"
version = "0.1.0"
go-module = "example.com/web"
go-version = "1.23"

[target]
goos = "js"
goarch = "wasm"
cgo = "disabled"
tags = "web_fixture"

[dependencies]
"example.com/widget" = "v0.1.0"

[replace]
"example.com/widget" = "widget"

[go.dependencies]
"example.com/bridge" = "v0.0.0"

[go.replacements]
"example.com/bridge" = "bridge"
`,
		"main.km": `import { Draw } from "example.com/widget";
function main(): void { Draw(); }`,
		"widget/kinmokusei.toml": `
[project]
name = "widget"
version = "0.1.0"
go-module = "example.com/widget"
go-version = "1.23"

[package]
entry = "index.km"
min-kinmokusei = "0.4.0"
backend = "go"
license = "MIT"

[target]
cgo = "auto"

[go.dependencies]
"example.com/bridge" = "v0.0.0"
`,
		"widget/go.mod":  "module example.com/widget\n\ngo 1.23\n",
		"widget/LICENSE": "MIT widget fixture license\n",
		"widget/index.km": `import go bridge from "example.com/bridge";
export function Draw(): void { bridge.Draw(3); }`,
		"bridge/go.mod":  "module example.com/bridge\n\ngo 1.23\n",
		"bridge/LICENSE": "MIT fixture license\n",
		"bridge/web_js_wasm.go": `//go:build web_fixture

package bridge

//go:wasmimport canvas draw
func Draw(value int32)
`,
	} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	source := filepath.Join(root, "main.km")
	output := filepath.Join(root, "main.wasm")
	for _, command := range [][]string{
		{"deps", "lock", "--offline", root},
		{"check", source},
		{"build", "-o", output, source},
	} {
		status, stdout, stderr := captureRun(t, command...)
		if status != 0 {
			t.Fatalf("%v exited %d: %s%s", command, status, stdout, stderr)
		}
	}
	module, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(module, []byte("\x00asm\x01\x00\x00\x00")) || !bytes.Contains(module, []byte("\x06canvas\x04draw")) {
		t.Fatal("build output is not a Wasm module with the expected host import")
	}
	notices := output + "-licenses"
	if err := verifyManagedNotices(notices); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(notices, "INDEX.json"))
	if err != nil {
		t.Fatal(err)
	}
	var index attribution.Index
	if err := json.Unmarshal(data, &index); err != nil {
		t.Fatal(err)
	}
	if index.GOOS != "js" || index.GOARCH != "wasm" || index.CGOEnabled || !slices.Equal(index.BuildTags, []string{"web_fixture"}) {
		t.Fatalf("wrong WebAssembly build identity: %+v", index)
	}
	digest := sha256.Sum256(module)
	if index.ExecutableSHA256 != hex.EncodeToString(digest[:]) {
		t.Fatal("attribution index was not bound to the WebAssembly output")
	}
	for _, modulePath := range []string{"example.com/widget", "example.com/bridge"} {
		if !slices.ContainsFunc(index.Components, func(component attribution.Component) bool {
			return component.Path == modulePath
		}) {
			t.Errorf("%s is missing from the attribution index", modulePath)
		}
	}
}

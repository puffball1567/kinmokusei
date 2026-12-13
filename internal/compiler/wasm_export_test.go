package compiler

import (
	"go/version"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/puffball1567/kinmokusei/internal/project"
)

func TestWasmHostRoundTripMatchesIndependentGo(t *testing.T) {
	t.Parallel()
	if version.Compare(runtime.Version(), "go1.24") < 0 {
		t.Skip("WebAssembly exports require Go 1.24")
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("WebAssembly execution requires Node.js")
	}
	root := t.TempDir()
	const input = `//go:wasmimport fixture callKM
function invoke(text: string, data: bstring, enabled: boolean, x: int32): boolean

//go:wasmexport km-check
function checkValue(enabled: boolean, x: int32): boolean {
    return enabled && x < 0
}

export function Probe(enabled: boolean, x: int32): boolean {
    return invoke("風🌼", b"\xff\x00", enabled, x)
}`
	const reference = `package reference
//go:wasmimport fixture callGo
func call(label string, bytes string, flag bool, value int32) bool

//go:wasmexport go-check
func test(flag bool, value int32) bool {
    if !flag { return false }
    return value < 0
}

func Probe(flag bool, value int32) bool {
    return call("風🌼", "\xff\x00", flag, value)
}`
	// Call the actual exports by host name while Go is running. Read the
	// strings synchronously from the current memory, before re-entering Go.
	const runner = `const { WASI } = require("node:wasi")
const { readFileSync } = require("node:fs")
const assert = require("node:assert/strict")
const wasi = new WASI({ version: "preview1", args: process.argv.slice(2), returnOnExit: true })
function invoke(name) {
  return (ptr, len, raw, count, flag, x) => {
    const memory = instance.exports.memory.buffer
    assert.deepEqual(Buffer.from(memory, ptr, len), Buffer.from("風🌼"))
    assert.deepEqual(Buffer.from(memory, raw, count), Buffer.from([255, 0]))
    assert.ok(flag === 0 || flag === 1)
    return instance.exports[name](flag, x)
  }
}
const instance = new WebAssembly.Instance(new WebAssembly.Module(readFileSync(process.argv[2])), {
  wasi_snapshot_preview1: wasi.wasiImport,
  fixture: { callKM: invoke("km-check"), callGo: invoke("go-check") }
})
process.exitCode = wasi.start(instance)
`
	const manifest = `[project]
name = "wasm-host"
version = "0.1.0"
go-module = "wasm-host.test"
go-version = "1.24"
[target]
goos = "wasip1"
goarch = "wasm"
cgo = "disabled"
`
	for name, data := range map[string]string{
		"kinmokusei.toml": manifest,
		"go.mod":          "module wasm-host.test\n\ngo 1.24\n",
		"entry.km":        input,
		"runner.cjs":      runner,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := project.LockDependencies(root, true); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{filepath.Join(root, "entry.km")}, "probe")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	const comparison = `package probe_test
import (
    "testing"
    g "wasm-host.test"
    r "wasm-host.test/reference"
)
func TestRoundTrip(t *testing.T) {
    for _, flag := range []bool{true, false} {
        for _, x := range []int32{-1<<31, -1, 0, 1<<31-1} {
            got, want := g.Probe(flag, x), r.Probe(flag, x)
            if got != want { t.Fatalf("(%t, %d): got %t, want %t", flag, x, got, want) }
            if got != (flag && x < 0) { t.Fatalf("unexpected result for (%t, %d)", flag, x) }
        }
    }
}`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "wasm-host.test", generated, reference, comparison,
		[]string{"test", "-exec=node runner.cjs", "."}, []string{"GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0"})
}

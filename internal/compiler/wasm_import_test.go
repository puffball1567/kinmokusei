package compiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/puffball1567/kinmokusei/internal/project"
)

func TestWasmImportsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("WebAssembly execution requires Node.js")
	}
	root := t.TempDir()
	const input = `//go:wasmimport fixture store
function store(a: int32, b: uint32, c: int64, d: uint64, e: float32, f: float64): void
//go:wasmimport fixture read
function read(): int64
export function Probe(a: int32, b: uint32, c: int64, d: uint64, e: float32, f: float64): int64 {
    store(a, b, c, d, e, f)
    return read()
}`
	// WASI supplies the Go test runner's system calls. Both packages use the
	// same host operations, and each probe replaces the entire stored value.
	const runner = `const { WASI } = require("node:wasi")
const { readFileSync } = require("node:fs")
const wasi = new WASI({ version: "preview1", args: process.argv.slice(2), returnOnExit: true })
let value
const fixture = {
  store(a, b, c, d, e, f) {
    value = BigInt(a) + 3n * BigInt(b >>> 0) + 5n * c + 7n * d + BigInt(8 * e + 16 * f)
  },
  read() { return value }
}
const moduleBytes = readFileSync(process.argv[2])
const instance = new WebAssembly.Instance(new WebAssembly.Module(moduleBytes), {
  wasi_snapshot_preview1: wasi.wasiImport, fixture
})
process.exitCode = wasi.start(instance)
`
	const manifest = `[project]
name = "wasm-import"
version = "0.1.0"
go-module = "wasm-import.test"
go-version = "1.23"
[target]
goos = "wasip1"
goarch = "wasm"
cgo = "disabled"
`
	for name, data := range map[string]string{
		"kinmokusei.toml": manifest,
		"go.mod":          "module wasm-import.test\n\ngo 1.23\n",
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
	const reference = `package reference
//go:wasmimport fixture store
func write(a int32, b uint32, c int64, d uint64, e float32, f float64)
//go:wasmimport fixture read
func load() int64
func Probe(a int32, b uint32, c int64, d uint64, e float32, f float64) int64 {
    write(a,b,c,d,e,f)
    return load()
}`
	const comparison = `package probe_test
import (
    "testing"
    g "wasm-import.test"
    r "wasm-import.test/reference"
)
func TestHost(t *testing.T) {
    for _, v := range []struct{ a int32; b uint32; c int64; d uint64; e float32; f float64 }{
        {1, 2, -3, 4, 0.5, -0.25},
        {-1<<31, 1<<32-1, -1<<63, 1<<64-1, -1.25, 2.125},
        {},
    } {
        got := g.Probe(v.a, v.b, v.c, v.d, v.e, v.f)
        want := r.Probe(v.a, v.b, v.c, v.d, v.e, v.f)
        if got != want { t.Fatalf("%+v: got %d, want %d", v, got, want) }
    }
}`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "wasm-import.test", generated, reference, comparison,
		[]string{"test", "-exec=node runner.cjs", "."}, []string{"GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0"})
}

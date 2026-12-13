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

func TestWasmMemoryMatchesIndependentGo(t *testing.T) {
	t.Parallel()
	if version.Compare(runtime.Version(), "go1.24") < 0 {
		t.Skip("Wasm memory parameters require Go 1.24")
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("Wasm execution requires Node.js")
	}
	const input = `import go structs from "structs"
import { readHostText, readHostBytes } from "kinmokusei/wasm"

struct Point { structs.HostLayout; public x:float32; public y:float32; }
//go:wasmimport fixture points
function points(out: *[2]Point): void
//go:wasmimport fixture read
function read(dst: *byte, capacity: uint32): uint32

export function Sum(): float32 {
  const p = new<[2]Point>()
  points(p)
  return p[0].x + p[0].y * 2 + p[1].x * 4 + p[1].y * 8
}
export function Text(n:int): Result<string> {
  return readHostText(makeSlice[byte](n), read)
}
export function Bytes(n:int): Result<bstring> {
  const data = makeSlice[byte](n)
  const value = readHostBytes(data, read)?
  data[0] = 99
  return ok(value)
}`
	const reference = `package reference
import ("structs"; "unicode/utf8"; "errors")

type Point struct { structs.HostLayout; X, Y float32 }
//go:wasmimport fixture points
func fill(p *[2]Point)
//go:wasmimport fixture read
func read(p *byte, n uint32) uint32

func Sum() float32 {
    var pair [2]Point
    fill(&pair)
    return (pair[0].X + 2*pair[0].Y) + 4*(pair[1].X + 2*pair[1].Y)
}
func Bytes(n int) (string,error) {
    if n<=0 {return "", errors.New("invalid capacity")}
    data:=make([]byte,n)
    size:=read(&data[0],uint32(n))
    if int(size)>len(data) { return "",errors.New("overflow") }
    return string(data[:size]),nil
}
func Text(n int)(string,error) {
    data,err:=Bytes(n)
    if err==nil && !utf8.ValidString(data) {return "",errors.New("invalid UTF-8")}
    return data,err
}`
	const runner = `const { WASI } = require("node:wasi")
const wasi = new WASI({version:"preview1", args: process.argv.slice(2), returnOnExit:true})
const fixture = {
  points(ptr) {
    const view = new DataView(instance.exports.memory.buffer, ptr, 16)
    ;[1.5, -2.25, 3, 4.5].forEach((v,i) => view.setFloat32(4*i,v,true))
  },
  read(ptr, capacity) {
    const data = new Uint8Array(instance.exports.memory.buffer, ptr, capacity)
    switch (capacity) {
      case 1: return 0
      case 2: data.set([255,0]); return 2
      case 3: return 4
      case 4: return -1
      case 5: data.set(Buffer.from("桜\0!")); return 5
      case 6: data.set([97]); return 1
      default: throw Error("unexpected call")
    }
  }
}
const bytes = require("node:fs").readFileSync(process.argv[2])
const instance = new WebAssembly.Instance(new WebAssembly.Module(bytes), {
  wasi_snapshot_preview1: wasi.wasiImport, fixture
})
process.exitCode = wasi.start(instance)
`
	const comparison = `package probe_test
import (
    "testing"
    g "wasm-memory.test"
    r "wasm-memory.test/reference"
)
func TestMemory(t *testing.T) {
    if got,want:=g.Sum(),r.Sum();got!=want || got!=45 { t.Fatalf("point layout: got %v, want %v",got,want) }
    for n:=0;n<=6;n++ {
        got,err:=g.Bytes(n)
        want,refErr:=r.Bytes(n)
        if got!=want || (err==nil)!=(refErr==nil) { t.Fatalf("bytes %d: got %q %v, want %q %v",n,got,err,want,refErr) }
        text,terr:=g.Text(n)
        expected,refTextErr:=r.Text(n)
        if text!=expected || (terr==nil)!=(refTextErr==nil) { t.Fatalf("text %d: got %q %v, want %q %v",n,text,terr,expected,refTextErr) }
    }
}`
	root := t.TempDir()
	const manifest = `[project]
name = "wasm-memory"
version = "0.1.0"
go-module = "wasm-memory.test"
go-version = "1.24"
[target]
goos = "wasip1"
goarch = "wasm"
cgo = "disabled"
`
	for name, data := range map[string]string{
		"kinmokusei.toml": manifest,
		"go.mod":          "module wasm-memory.test\n\ngo 1.24\n",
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
	runGeneratedGoDifferentialTestInExistingModule(t, root, "wasm-memory.test", generated, reference, comparison,
		[]string{"test", "-exec=node runner.cjs", "."}, []string{"GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0"})
}

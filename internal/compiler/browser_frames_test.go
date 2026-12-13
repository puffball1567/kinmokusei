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

func TestBrowserFramesMatchIndependentGo(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("browser frame test needs Node.js")
	}
	root := t.TempDir()
	const manifest = `[project]
name="browser-frames"
version="0.1.0"
go-module="browser-frames.test"
go-version="1.23"
[target]
goos="js"
goarch="wasm"
cgo="disabled"
`
	const input = `//km:if js && wasm
import {nextFrame} from "kinmokusei/browser"
export function Elapsed():float64 {
  const start = nextFrame()
  const end = nextFrame()
  return end-start
}
//km:else
import go desktop from "missing.test/desktop"
export function Elapsed():float64 {return desktop.elapsed()}
//km:endif`
	const reference = `package reference
import "syscall/js"
func Elapsed() float64 {
 frames:=make(chan float64, 2)
 callback:=js.FuncOf(func(_ js.Value, args []js.Value) any {
   frames <- args[0].Float()
   return nil
 })
 defer callback.Release()
 request:=js.Global().Get("requestAnimationFrame")
 request.Invoke(callback)
 first:=<-frames
 request.Invoke(callback)
 return (<-frames)-first
}`
	const runner = `globalThis.crypto ??= require("node:crypto").webcrypto
require(process.env.KM_WASM_EXEC)
const assert = require("node:assert/strict")
const go = new Go()
go.argv = process.argv.slice(2)
go.exit = code => { process.exitCode = code }
const times = [101.25, 117.75, 130.25, 146.75]
let count = 0
globalThis.requestAnimationFrame = callback => {
  const n = count++
  setImmediate(() => callback(times[n]))
  return n
}
const bytes = require("node:fs").readFileSync(process.argv[2])
const instance = new WebAssembly.Instance(new WebAssembly.Module(bytes), go.importObject)
const timer = setTimeout(() => { throw Error("frame wait never resumed") }, 15000)
go.run(instance).then(() => {
  clearTimeout(timer)
  assert.equal(count, 4)
  process.exit(process.exitCode ?? 0) // The Go test timeout can keep Node alive.
})
`
	const comparison = `package probe_test
import (
 "testing"
 g "browser-frames.test"
 r "browser-frames.test/reference"
)
func TestFrames(t *testing.T){
 got,want:=g.Elapsed(),r.Elapsed()
 if got!=want||got!=16.5{t.Fatalf("elapsed = %v, want %v",got,want)}
}`
	for name, src := range map[string]string{"kinmokusei.toml": manifest, "entry.km": input, "runner.cjs": runner, "go.mod": "module browser-frames.test\n\ngo 1.23\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := project.LockDependencies(root, true); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{filepath.Join(root, "entry.km")}, "probe")
	if err != nil || len(ds) > 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	dir := "lib"
	if version.Compare(runtime.Version(), "go1.24") < 0 {
		dir = "misc"
	}
	script := filepath.Join(runtime.GOROOT(), dir, "wasm", "wasm_exec.js")
	if _, err := os.Stat(script); os.IsNotExist(err) {
		t.Skip("toolchain omits wasm_exec.js")
	}
	runGeneratedGoDifferentialTestInExistingModule(t, root, "browser-frames.test", generated, reference, comparison,
		[]string{"test", "-exec=node runner.cjs", "."}, []string{"GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0", "KM_WASM_EXEC=" + script})
}

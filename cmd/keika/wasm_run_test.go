package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/version"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/puffball1567/kinmokusei/internal/attribution"
)

func wasmProject(t *testing.T, goos, minimum, input string) string {
	t.Helper()
	root := t.TempDir()
	manifest := fmt.Sprintf(`[project]
name = "fixture"
version = "0.1.0"
go-module = "example.com/fixture"
go-version = %q
[target]
goos = %q
goarch = "wasm"
cgo = "disabled"
`, minimum, goos)
	for name, source := range map[string]string{"kinmokusei.toml": manifest, "main.km": input} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if status, stdout, stderr := captureRun(t, "deps", "lock", "--offline", root); status != 0 {
		t.Fatalf("lock: %s%s", stdout, stderr)
	}
	return filepath.Join(root, "main.km")
}

func TestRunWasmCommands(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("Wasm execution requires Node.js")
	}
	const input = `import go fmt from "fmt"
import go os from "os"
function main(): void {
  fmt.Println("hello")
  fmt.Fprintln(os.Stderr, "wasm stderr")
  os.Exit(37)
}`
	for _, goos := range []string{"wasip1", "js"} {
		t.Run(goos, func(t *testing.T) {
			source := wasmProject(t, goos, "1.23", input)
			// Go's js/wasm startup area is smaller than this environment variable.
			t.Setenv("KEIKA_WASM_LARGE_TEST_ENV", strings.Repeat("a", 9000))
			status, out, errout := captureRun(t, "run", source)
			if goos == "js" && status == 1 && strings.Contains(errout, "wasm_exec_node.js missing") {
				for _, dir := range []string{"lib", "misc"} {
					if _, err := os.Stat(filepath.Join(runtime.GOROOT(), dir, "wasm", "wasm_exec_node.js")); err == nil {
						t.Fatalf("failed to locate installed JS runner: %s", errout)
					}
				}
				t.Skip("Go distribution omits the Node.js runner")
			}
			if status != 37 || strings.TrimSpace(out) != "hello" || strings.TrimSpace(errout) != "wasm stderr" {
				t.Fatalf("run: status=%d out=%q err=%q", status, out, errout)
			}
		})
	}
}

func TestRunWasmCustomHost(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("requires Node.js")
	}
	source := wasmProject(t, "wasip1", "1.23", `//go:wasmimport host report
function report(x: int32): void
function main(): void { report(42) }`)
	const host = `const {WASI} = require("node:wasi")
const wasi = new WASI({version:"preview1",returnOnExit:true})
const bytes = require("node:fs").readFileSync(process.argv[2])
const instance = new WebAssembly.Instance(new WebAssembly.Module(bytes), {
  wasi_snapshot_preview1: wasi.wasiImport,
  host: {report: x => console.log(process.argv[1], x)}
})
process.exitCode = wasi.start(instance)`
	status, out, errout := captureRun(t, "run", "-exec", "node", "-exec-arg", "--no-warnings", "-exec-arg", "-e", "-exec-arg", host, "-exec-arg", "value $1", source)
	if status != 0 || strings.TrimSpace(out) != "value $1 42" || errout != "" {
		t.Fatalf("custom host: status=%d out=%q err=%q", status, out, errout)
	}
}

func TestBuildWASIReactor(t *testing.T) {
	if version.Compare(runtime.Version(), "go1.24") < 0 {
		t.Skip("WASI reactors require Go 1.24")
	}
	source := wasmProject(t, "wasip1", "1.24", `let total: int32 = 1
//go:wasmexport add
function addValue(x: int32): int32 { total += x; return total }
function main(): void { total = 100 }
`)
	output := filepath.Join(filepath.Dir(source), "lib.wasm")
	if status, out, errout := captureRun(t, "build", "-buildmode=c-shared", "-o", output, source); status != 0 {
		t.Fatalf("build: %s%s", out, errout)
	}
	indexData, err := os.ReadFile(filepath.Join(output+"-licenses", "INDEX.json"))
	if err != nil {
		t.Fatal(err)
	}
	var index attribution.Index
	if err := json.Unmarshal(indexData, &index); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if index.ExecutableSHA256 != hex.EncodeToString(sum[:]) || index.GOOS != "wasip1" {
		t.Fatal("reactor attribution mismatch")
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Log("skip reactor execution without Node.js")
		return
	}
	const host = `const {WASI} = require("node:wasi")
const wasi = new WASI({version:"preview1"})
const assert = require("node:assert/strict")
const bytes = require("node:fs").readFileSync(process.argv[1])
const instance = new WebAssembly.Instance(new WebAssembly.Module(bytes), {wasi_snapshot_preview1:wasi.wasiImport})
assert.equal(instance.exports._start, undefined)
wasi.initialize(instance)
assert.equal(instance.exports.add(4), 5)
assert.equal(instance.exports.add(-2), 3)`
	if out, err := exec.Command("node", "-e", host, output).CombinedOutput(); err != nil {
		t.Fatalf("reactor: %v\n%s", err, out)
	}
}

func TestWasmCLIRejectsInvalidOptions(t *testing.T) {
	source := wasmProject(t, "wasip1", "1.23", "function main(): void {}")
	js := wasmProject(t, "js", "1.23", "function main(): void {}")
	native := filepath.Join(t.TempDir(), "main.km")
	if err := os.WriteFile(native, []byte("function main():void{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args   []string
		status int
		want   string
	}{
		{[]string{"build", "-buildmode=c-shared", source}, 1, "go-version 1.24"},
		{[]string{"build", "-buildmode=c-shared", js}, 1, "wasip1/wasm"},
		{[]string{"build", "-buildmode=c-shared", native}, 1, "wasip1/wasm"},
		{[]string{"build", "-buildmode=plugin", source}, 2, "unsupported -buildmode"},
		{[]string{"run", "-exec-arg", "x", source}, 2, "requires -exec"},
		{[]string{"run", "-exec", "node", native}, 2, "requires a locked Wasm target"},
	} {
		status, out, errout := captureRun(t, tc.args...)
		if status != tc.status || out != "" || !strings.Contains(errout, tc.want) {
			t.Errorf("%v: status=%d out=%q err=%q", tc.args, status, out, errout)
		}
	}
}

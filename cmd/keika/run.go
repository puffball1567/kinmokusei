package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/puffball1567/kinmokusei/internal/product"
	"github.com/puffball1567/kinmokusei/internal/project"
)

// go run maps every nonzero program exit to 1. Build a private executable and
// launch it directly so scripts observe the program's own exit status.
func runGeneratedModule(directory string, target project.BuildTarget, hasTarget bool, runner string, runnerArgs []string) int {
	temporary, err := os.MkdirTemp("", product.CommandName+"-run-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(temporary)
	name := "program"
	if target.GOARCH == "wasm" {
		name += ".wasm"
	} else if runtime.GOOS == "windows" {
		name += ".exe"
	}
	executable := filepath.Join(temporary, name)
	environment := project.OfflineEnvironment(os.Environ())
	arguments := []string{"build"}
	if hasTarget {
		arguments = append(arguments, target.GoBuildFlags()...)
		environment = target.Environment(environment)
	}
	arguments = append(arguments, "-mod=readonly", "-buildvcs=false", "-o", executable, ".")
	build := exec.Command("go", arguments...)
	build.Dir, build.Env = directory, environment
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	var command *exec.Cmd
	if target.GOARCH == "wasm" {
		command, err = wasmCommand(build, target.GOOS, executable, runner, runnerArgs)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	if err := build.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Go build failed: %v\n", err)
		return 1
	}
	if command == nil {
		command = exec.Command(executable)
	}
	command.Env = environment
	if target.GOARCH == "wasm" && runner == "" {
		command.Dir = directory
	}
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := command.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() >= 0 {
			return exit.ExitCode()
		}
		// Launch failures and signal termination do not carry a portable
		// program exit code; retain the command failure status and diagnostic.
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// wasm_exec_node.js copies process.env into the guest. Keep the runner's
// environment out of Go's small fixed argument and environment area.
const jsRunner = `
const script = process.argv[1]
process.env = { TMPDIR: require("node:os").tmpdir() }
require(script)
`

// Use Node's WASI Preview 1 command interface without preopening host directories.
const wasiRunner = `
const { WASI } = require("node:wasi")
const wasi = new WASI({ version: "preview1", args: process.argv.slice(1), returnOnExit: true })
const bytes = require("node:fs").readFileSync(process.argv[1])
const moduleWasm = new WebAssembly.Module(bytes)
const instance = new WebAssembly.Instance(moduleWasm, { wasi_snapshot_preview1: wasi.wasiImport })
process.exitCode = wasi.start(instance)
`

func wasmCommand(build *exec.Cmd, goos, module, runner string, args []string) (*exec.Cmd, error) {
	if runner != "" {
		return exec.Command(runner, append(args, module)...), nil
	}
	node, err := exec.LookPath("node")
	if err != nil {
		return nil, fmt.Errorf("keika run for %s/wasm requires Node.js or -exec <runner>: %w", goos, err)
	}
	switch goos {
	case "wasip1":
		return exec.Command(node, "--no-warnings", "-e", wasiRunner, module), nil
	case "js":
		// Query the toolchain selected for the generated module. Keika itself
		// may have been compiled with a different version of Go.
		query := exec.Command(build.Path, "env", "GOROOT")
		query.Env, query.Dir = build.Env, build.Dir
		data, err := query.Output()
		if err != nil {
			return nil, fmt.Errorf("cannot locate Go Wasm runner: %w", err)
		}
		root := strings.TrimSpace(string(data))
		for _, subdir := range []string{"lib", "misc"} {
			script := filepath.Join(root, subdir, "wasm", "wasm_exec_node.js")
			if info, err := os.Stat(script); err == nil && info.Mode().IsRegular() {
				return exec.Command(node, "--stack-size=8192", "-e", jsRunner, script, module), nil
			}
		}
		return nil, fmt.Errorf("wasm_exec_node.js missing from Go toolchain %q; install the matching Go distribution or use -exec <runner>", root)
	default:
		return nil, fmt.Errorf("unsupported Wasm target %s/wasm", goos)
	}
}

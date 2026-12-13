package sema

import (
	"go/types"
	"go/version"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/source"
)

func wasmBasicKind(t Type) types.BasicKind {
	goType, ok := goTypeOf(t)
	if !ok || t.Kind == Nullable {
		return types.Invalid
	}
	if basic, ok := goType.Underlying().(*types.Basic); ok {
		return basic.Kind()
	}
	return types.Invalid
}

func (c *Checker) checkWasmType(wasm *ast.WasmDirective, t Type, span source.Span, parameter bool, policy GoInteropPolicy) {
	switch wasmBasicKind(t) {
	case types.Int32, types.Uint32, types.Int64, types.Uint64, types.Float32, types.Float64:
		return
	case types.String:
		// Hosts can read bytes during an import. A host-supplied pointer and
		// length cannot establish Kinmokusei's text or lifetime guarantees.
		if !wasm.IsImport() || !parameter {
			break
		}
		fallthrough
	case types.Bool:
		// Exports already require 1.24 at the declaration.
		if wasm.IsImport() && version.Compare("go"+policy.GoVersion, "go1.24") < 0 {
			c.report(span, "WebAssembly import type "+t.String()+" requires go-version 1.24 or later")
		}
		return
	}
	direction, position := "export", "result"
	if wasm.IsImport() {
		direction = "import"
	}
	if parameter {
		position = "parameter"
	}
	c.report(span, "unsupported WebAssembly "+direction+" "+position+" type "+t.String())
}

func (c *Checker) checkWasmFunction(decl *ast.FunctionDecl, policy GoInteropPolicy) {
	wasm := decl.Wasm
	direction := "export"
	if wasm.IsImport() {
		direction = "import"
		// The Go runtime uses a special stack-based calling convention for gojs.
		if wasm.Module == "gojs" {
			c.report(wasm.Span, "the gojs import module is reserved for the Go runtime")
		}
	} else if version.Compare("go"+policy.GoVersion, "go1.24") < 0 {
		c.report(wasm.Span, "//go:wasmexport requires go-version 1.24 or later")
	}
	if policy.GOARCH != "wasm" {
		c.report(wasm.Span, "//go:wasm"+direction+" requires a wasm target")
	}
	if decl.Name == "main" || decl.Name == "init" {
		c.report(decl.NameSpan, "main and init cannot be WebAssembly "+direction+"s")
	}
	if len(decl.TypeParameters) != 0 {
		c.report(decl.NameSpan, "WebAssembly "+direction+"s cannot be generic")
	}
	for _, parameter := range decl.Parameters {
		if parameter.Name == "this" || parameter.Variadic || len(parameter.Decorators) != 0 {
			c.report(parameter.Span, "WebAssembly "+direction+"s require plain parameters without receivers, rest parameters or decorators")
		}
	}
	if c.result.Kind != Void {
		c.checkWasmType(wasm, c.result, decl.ReturnType.Span, false, policy)
	}
}

func (c *Checker) checkWasmExportNames(program *ast.Program, goos string) {
	seen := make(map[string]bool)
	for _, d := range program.Declarations {
		fn, ok := d.(*ast.FunctionDecl)
		if !ok || fn.Wasm == nil || fn.Wasm.IsImport() {
			continue
		}
		name := fn.Wasm.Name
		switch {
		case goos == "js" && (name == "run" || name == "resume" || name == "getsp" || name == "mem"),
			goos == "wasip1" && (name == "_start" || name == "_initialize" || name == "memory"):
			c.report(fn.Wasm.Span, "WebAssembly export "+name+" is reserved for the Go runtime")
		case seen[name]:
			c.report(fn.Wasm.Span, "duplicate WebAssembly export "+name)
		}
		seen[name] = true
	}
}

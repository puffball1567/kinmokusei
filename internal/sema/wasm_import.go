package sema

import (
	"go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

// Use the numeric ABI shared by all supported Go versions, including Go 1.23.
func wasmScalar(t Type) bool {
	goType, ok := goTypeOf(t)
	if !ok || t.Kind == Nullable {
		return false
	}
	basic, ok := goType.Underlying().(*types.Basic)
	if !ok {
		return false
	}
	switch basic.Kind() {
	case types.Int32, types.Uint32, types.Int64, types.Uint64, types.Float32, types.Float64:
		return true
	}
	return false
}

func (c *Checker) checkWasmImport(decl *ast.FunctionDecl, goarch string) {
	if goarch != "wasm" {
		c.report(decl.WasmImport.Span, "//go:wasmimport requires a wasm target")
	}
	// The Go runtime uses a special stack-based calling convention for gojs.
	if decl.WasmImport.Module == "gojs" {
		c.report(decl.WasmImport.Span, "the gojs import module is reserved for the Go runtime")
	}
	if decl.Name == "main" || decl.Name == "init" {
		c.report(decl.NameSpan, "main and init cannot be WebAssembly imports")
	}
	if len(decl.TypeParameters) != 0 {
		c.report(decl.NameSpan, "WebAssembly imports cannot be generic")
	}
	for _, parameter := range decl.Parameters {
		if parameter.Name == "this" || parameter.Variadic || len(parameter.Decorators) != 0 {
			c.report(parameter.Span, "WebAssembly imports require plain parameters without receivers, rest parameters or decorators")
		}
	}
	if c.result.Kind != Void && !wasmScalar(c.result) {
		c.report(decl.ReturnType.Span, "unsupported WebAssembly import result type "+c.result.String())
	}
}

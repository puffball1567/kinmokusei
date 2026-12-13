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

func (c *Checker) wasmMemoryPointer(t Type) bool {
	if t.Kind != GoPointer {
		return false
	}
	storage, ok := c.goTypeForNativeStorage(t)
	if !ok {
		return false
	}
	ptr, ok := storage.Underlying().(*types.Pointer)
	return ok && wasmMemoryElement(ptr.Elem(), make(map[types.Type]bool))
}

func (c *Checker) checkWasmType(wasm *ast.WasmDirective, t Type, span source.Span, parameter bool, policy GoInteropPolicy) {
	direction, position := "export", "result"
	if wasm.IsImport() {
		direction = "import"
	}
	if parameter {
		position = "parameter"
	}
	kind := wasmBasicKind(t)
	switch kind {
	case types.Int32, types.Uint32, types.Int64, types.Uint64, types.Float32, types.Float64:
		return
	}
	// Only lend guest storage during a synchronous host call. A pointer from
	// the host cannot establish the identity or lifetime of a Go allocation.
	borrowed := wasm.IsImport() && parameter && (kind == types.String || c.wasmMemoryPointer(t))
	if kind == types.Bool || borrowed {
		// Exports already require 1.24 at the declaration.
		if wasm.IsImport() && version.Compare("go"+policy.GoVersion, "go1.24") < 0 {
			c.report(span, "WebAssembly import "+position+" type "+t.String()+" requires go-version 1.24 or later")
		}
		return
	}
	c.report(span, "unsupported WebAssembly "+direction+" "+position+" type "+t.String())
}

// The Wasm ABI uses 32-bit addresses. Only pointer-free data with a known
// host layout can be shared, including nested arrays of marked structs.
func wasmMemoryElement(t types.Type, checked map[types.Type]bool) bool {
	if allowed, seen := checked[t]; seen {
		return allowed
	}
	checked[t] = false
	switch u := t.Underlying().(type) {
	case *types.Basic:
		switch u.Kind() {
		case types.Bool, types.Int8, types.Uint8, types.Int16, types.Uint16,
			types.Int32, types.Uint32, types.Int64, types.Uint64, types.Float32, types.Float64:
			checked[t] = true
		}
	case *types.Array:
		checked[t] = wasmMemoryElement(u.Elem(), checked)
	case *types.Struct:
		marked := u.NumFields() == 0
		for i := 0; i < u.NumFields(); i++ {
			field := u.Field(i).Type()
			if named, ok := types.Unalias(field).(*types.Named); ok {
				obj := named.Obj()
				if obj.Name() == "HostLayout" && obj.Pkg() != nil && obj.Pkg().Path() == "structs" {
					marked = true
					continue
				}
			}
			if !wasmMemoryElement(field, checked) {
				return false
			}
		}
		checked[t] = marked
	}
	return checked[t]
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

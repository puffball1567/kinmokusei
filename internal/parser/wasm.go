package parser

import (
	"strings"
	"unicode"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/token"
)

func (p *Parser) parseWasmFunction(program *ast.Program, directive token.Token) {
	fields := strings.Fields(directive.Lexeme)
	if directive.Kind == token.WasmExport && len(fields) != 2 {
		p.report(directive, "expected //go:wasmexport <name>")
		return
	}
	if directive.Kind == token.WasmImport && len(fields) != 3 {
		p.report(directive, "expected //go:wasmimport <module> <name>")
		return
	}
	for _, field := range fields[1:] {
		if strings.IndexFunc(field, unicode.IsControl) >= 0 {
			p.report(directive, "WebAssembly names cannot contain control characters")
			return
		}
	}
	if p.peek().Span.Start.Line != directive.Span.End.Line+1 {
		p.report(directive, string(directive.Kind)+" must immediately precede a function declaration")
		return
	}
	export := p.peek()
	exported := p.match(token.Export)
	start, ok := p.expect(token.Function, "expected function declaration after "+string(directive.Kind))
	if !ok {
		return
	}
	name, ok := p.expect(token.Identifier, "expected WebAssembly function name")
	if !ok {
		return
	}
	wasm := &ast.WasmDirective{Name: fields[len(fields)-1], Span: directive.Span}
	var signatureKind string
	if directive.Kind == token.WasmImport {
		wasm.Module = fields[1]
		signatureKind = "WebAssembly import"
	}
	decl := p.parseFunctionTail(start, name, signatureKind)
	if decl == nil {
		return
	}
	decl.Wasm = wasm
	if exported {
		program.Exports = append(program.Exports, p.inlineExport(export, decl))
	}
	program.Declarations = append(program.Declarations, decl)
}

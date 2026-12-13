package parser

import (
	"strings"
	"unicode"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/token"
)

func (p *Parser) parseWasmImport(program *ast.Program, directive token.Token) {
	fields := strings.Fields(directive.Lexeme)
	if len(fields) != 3 {
		p.report(directive, "expected //go:wasmimport <module> <name>")
		return
	}
	for _, field := range fields[1:] {
		if strings.IndexFunc(field, unicode.IsControl) >= 0 {
			p.report(directive, "WebAssembly import names cannot contain control characters")
			return
		}
	}
	if p.peek().Span.Start.Line != directive.Span.End.Line+1 {
		p.report(directive, "//go:wasmimport must immediately precede a function declaration")
		return
	}
	export := p.peek()
	exported := p.match(token.Export)
	start, ok := p.expect(token.Function, "expected function declaration after //go:wasmimport")
	if !ok {
		return
	}
	name, ok := p.expect(token.Identifier, "expected WebAssembly import function name")
	if !ok {
		return
	}
	decl := p.parseFunctionTail(start, name, "WebAssembly import")
	if decl == nil {
		return
	}
	decl.WasmImport = &ast.WasmImport{Module: fields[1], Name: fields[2], Span: directive.Span}
	if exported {
		program.Exports = append(program.Exports, p.inlineExport(export, decl))
	}
	program.Declarations = append(program.Declarations, decl)
}

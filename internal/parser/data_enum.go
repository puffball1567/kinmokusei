package parser

import (
	"strconv"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/token"
)

// Keep one copy of each payload type in Fields so module linking, generic
// substitution, cycle checks and storage validation follow the struct path.
func (p *Parser) dataEnum(decl *ast.EnumDecl, params []ast.TypeParameter, variants []ast.EnumVariant) ast.Declaration {
	if len(variants) == 0 {
		p.report(token.Token{Span: decl.NameSpan}, "data enum must declare at least one variant")
		return nil
	}
	data := &ast.StructDecl{Name: decl.Name, NameSpan: decl.NameSpan, Span: decl.Span, TypeParameters: params, Variants: variants}
	data.Fields = []ast.FieldDecl{{Name: "#tag", NameSpan: decl.NameSpan, Span: decl.NameSpan, Type: ast.TypeRef{Name: "uint32", Span: decl.NameSpan, NameSpan: decl.NameSpan}}}
	seen := map[string]bool{}
	for i := range variants {
		v := &variants[i]
		at := token.Token{Span: v.NameSpan}
		if seen[v.Name] || v.Name == "_" {
			p.report(at, "duplicate or blank enum variant name")
		}
		seen[v.Name] = true
		if decl.Members[i].Value != nil {
			p.report(at, "data enum variants cannot have constant initializers")
		}
		v.FirstField = len(data.Fields)
		labels := map[string]bool{}
		for j := range v.Parameters {
			arg := &v.Parameters[j]
			if arg.Variadic || len(arg.Decorators) > 0 || arg.Name == "_" || labels[arg.Name] {
				p.report(token.Token{Span: arg.Span}, "enum payloads require unique named fields without decorators or rest parameters")
			}
			labels[arg.Name] = true
			field := ast.FieldDecl{Name: "#" + strconv.Itoa(len(data.Fields)), NameSpan: arg.Span, Span: arg.Span, Type: arg.Type}
			data.Fields = append(data.Fields, field)
			arg.Type = ast.TypeRef{}
		}
	}
	return data
}

package sema

import (
	"fmt"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func (c *Checker) enumVariant(owner, name string) (*structSymbol, int) {
	s := c.structs[owner]
	if s != nil {
		if index, found := s.variantIndices[name]; found {
			return s, index
		}
	}
	return nil, -1
}

func (c *Checker) variantConstructor(id *ast.IdentifierExpr, expr *ast.MemberExpr, s *structSymbol, index int) Type {
	decl := s.declaration
	v := decl.Variants[index]
	id.ResolvedDeclaration = decl.NameSpan
	expr.ResolvedDeclaration = v.NameSpan
	expr.ResolvedName = enumMemberGoName(decl.Name, v.Name)
	expr.Static = true
	expr.UnitVariant = !v.Callable
	c.checkGeneratedNameShadowing(generatedIdentifier(expr.ResolvedName), "enum constructor", expr.Span)
	result := s.typeInfo
	if !v.Callable {
		return result
	}
	result.TypeArguments = s.typeParameters
	result.TypeParameters = nil
	result.Generic = false
	params := make([]Type, len(v.Parameters))
	for i := range params {
		params[i] = s.fields[decl.Fields[v.FirstField+i].Name].typeInfo
	}
	return callableTypeForFunction(functionSymbol{result: result, parameters: params, typeParameters: s.typeParameters})
}

// Treat a bare unit variant and a payload pattern as tests of the same
// discriminant. A scalar enum literal continues down the constant path.
func (c *Checker) checkVariantPattern(p *ast.MatchPattern, value Type) bool {
	m, ok := p.Literal.(*ast.MemberExpr)
	if !ok {
		return false
	}
	id, ok := m.Object.(*ast.IdentifierExpr)
	if !ok {
		return false
	}
	s, index := c.enumVariant(id.Name, m.Name)
	if s == nil {
		if p.Kind == ast.MatchVariant {
			c.report(m.Span, "expected a data enum variant")
			return true
		}
		return false
	}
	if _, shadowed := c.lookupValue(id.Name, id.Span); shadowed || !c.isTopLevelAllowed(id.Span, id.Name) {
		c.report(id.Span, "enum variant is not visible in this scope")
		return true
	}
	decl := s.declaration
	v := decl.Variants[index]
	id.ResolvedDeclaration = decl.NameSpan
	m.ResolvedDeclaration = v.NameSpan
	if value.Kind != Struct || value.Name != decl.Name {
		c.report(p.Span, fmt.Sprintf("variant %s.%s cannot match %s", id.Name, m.Name, value.String()))
		return true
	}
	if len(p.Elements) != len(v.Parameters) {
		c.report(p.Span, fmt.Sprintf("variant %s.%s expects %d payload patterns, got %d", id.Name, m.Name, len(v.Parameters), len(p.Elements)))
		return true
	}
	p.Kind = ast.MatchVariant
	p.VariantIndex = index
	p.VariantTag = decl.VariantTag(index)
	p.TagField = decl.Fields[0].GoName
	p.PayloadFields = make([]string, len(v.Parameters))
	for i := range p.Elements {
		field := decl.Fields[v.FirstField+i]
		p.PayloadFields[i] = field.GoName
		resolved, _ := c.matchRecordField(value, field.Name)
		c.checkMatchPattern(&p.Elements[i], resolved.typeInfo, true)
	}
	return true
}

func (c *Checker) collectVariantTests(p *ast.MatchPattern, value Type, path string, row *[]matchProductTest, enums matchEnumAlternatives) bool {
	s := c.structs[value.Name]
	if value.Kind != Struct || s == nil || s.declaration == nil || p.TagField == "" || p.VariantIndex >= len(s.declaration.Variants) {
		return false
	}
	decl := s.declaration
	v := decl.Variants[p.VariantIndex]
	*row = append(*row, matchProductTest{path: path, alternative: p.VariantIndex, alternatives: len(decl.Variants), enum: true})
	for i := range p.Elements {
		field := decl.Fields[v.FirstField+i]
		resolved, _ := c.matchRecordField(value, field.Name)
		if !c.collectMatchProductTests(&p.Elements[i], resolved.typeInfo, path+"."+field.Name, row, enums) {
			return false
		}
	}
	return true
}

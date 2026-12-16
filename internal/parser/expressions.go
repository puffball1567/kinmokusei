package parser

import (
	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/token"
)

func (p *Parser) parseExpression() ast.Expression {
	if !p.enterNesting() {
		return nil
	}
	defer p.leaveNesting()
	return p.parseBinary(1)
}

func (p *Parser) parseExpressionBeforeBlock() ast.Expression {
	previous := p.disallowUnqualifiedComposite
	previousAll := p.disallowCompositeBeforeBlock
	p.disallowUnqualifiedComposite = true
	p.disallowCompositeBeforeBlock = true
	defer func() {
		p.disallowUnqualifiedComposite = previous
		p.disallowCompositeBeforeBlock = previousAll
	}()
	return p.parseExpression()
}

func (p *Parser) parseBinary(minPrecedence int) ast.Expression {
	left := p.parseUnary()
	if left == nil {
		return nil
	}
	for {
		op := p.peek()
		precedence := binaryPrecedence(op.Kind)
		if precedence < minPrecedence {
			break
		}
		p.advance()
		right := p.parseBinary(precedence + 1)
		if right == nil {
			p.report(p.peek(), "expected expression after operator")
			return left
		}
		if op.Kind == token.Coalesce && (ungroupedLogical(left) || ungroupedLogical(right)) {
			p.report(op, "parenthesize expressions when mixing ?? with && or ||")
		}
		left = &ast.BinaryExpr{Left: left, Operator: op.Lexeme, Right: right, Span: left.GetSpan().Merge(right.GetSpan())}
	}
	return left
}

func (p *Parser) parseUnary() ast.Expression {
	return p.parseTypeAssertion()
}

func (p *Parser) parseTypeAssertion() ast.Expression {
	expr := p.parsePrefix()
	if expr == nil {
		return nil
	}
	for {
		if p.match(token.As) {
			checked := false
			switch {
			case p.match(token.Bang):
			case p.match(token.Question):
				checked = true
			default:
				p.report(p.peek(), "expected '!' or '?' after 'as'")
				return expr
			}
			assertedType, ok := p.parseType()
			if !ok {
				return expr
			}
			expr = &ast.GoTypeAssertionExpr{Value: expr, Type: assertedType, Checked: checked, Span: expr.GetSpan().Merge(assertedType.Span)}
			continue
		}
		if p.match(token.Question) {
			question := p.previous()
			expr = &ast.PropagateExpr{Value: expr, Span: expr.GetSpan().Merge(question.Span)}
			continue
		}
		break
	}
	return expr
}

func (p *Parser) parsePrefix() ast.Expression {
	if !p.enterNesting() {
		return nil
	}
	defer p.leaveNesting()
	if p.match(token.Go) {
		start := p.previous()
		value := p.parsePrefix()
		call, ok := value.(*ast.CallExpr)
		if !ok {
			p.report(start, "go expression requires a function or method call")
			return nil
		}
		return &ast.TaskStartExpr{Call: call, Span: start.Span.Merge(call.Span)}
	}
	if p.match(token.Await) {
		start := p.previous()
		value := p.parsePrefix()
		if value == nil {
			p.report(p.peek(), "expected task expression after 'await'")
			return nil
		}
		return &ast.AwaitExpr{Value: value, Span: start.Span.Merge(value.GetSpan())}
	}
	if p.match(token.Bang, token.Minus, token.Plus, token.Caret, token.Star, token.Ampersand, token.LeftArrow) {
		op := p.previous()
		operand := p.parsePrefix()
		if operand == nil {
			return nil
		}
		return &ast.UnaryExpr{Operator: op.Lexeme, Operand: operand, Span: op.Span.Merge(operand.GetSpan())}
	}
	return p.parseCall()
}

func (p *Parser) parseCall() ast.Expression {
	expr := p.parsePrimary()
	if expr == nil {
		return nil
	}
	return p.parseCallSuffix(expr, false)
}

func (p *Parser) parseCallSuffix(expr ast.Expression, optional bool) ast.Expression {
	if !p.enterNesting() {
		return expr
	}
	defer p.leaveNesting()
	for {
		switch {
		case optional && p.at(token.Bang):
			return expr
		case p.at(token.OptionalDot):
			expr = p.parseOptionalChain(expr)
		case p.at(token.Bang) && !p.lineBreakBeforeNext():
			operator := p.advance()
			expr = &ast.UnaryExpr{Operator: ast.NonNullOperator, Operand: expr, AssertionSpan: operator.Span, Span: expr.GetSpan().Merge(operator.Span)}
		case p.match(token.LeftParen):
			args, expanded, end, ok := p.parseArguments()
			if !ok {
				return expr
			}
			expr = &ast.CallExpr{Callee: expr, Arguments: args, Expanded: expanded, Span: expr.GetSpan().Merge(end.Span)}
		case p.match(token.Dot):
			name := p.peek()
			if !token.IsIdentifierName(name.Kind) {
				p.expect(token.Identifier, "expected member name after '.'")
				return expr
			}
			p.advance()
			expr = &ast.MemberExpr{Object: expr, Name: name.Lexeme, NameSpan: name.Span, Span: expr.GetSpan().Merge(name.Span)}
		case p.at(token.LeftBracket) && isExplicitTypeArgumentCallee(expr):
			checkpoint := p.checkpoint()
			typeArguments, ok := p.tryParseBracketTypeArguments()
			if ok && p.match(token.LeftParen) {
				args, expanded, end, valid := p.parseArguments()
				if !valid {
					return expr
				}
				expr = &ast.CallExpr{Callee: expr, TypeArguments: typeArguments, Arguments: args, Expanded: expanded, Span: expr.GetSpan().Merge(end.Span)}
				continue
			}
			if ok {
				end := p.previous().Span
				p.restore(checkpoint)
				p.advance()
				indexed := p.parseSubscript(expr)
				if index, valid := indexed.(*ast.IndexExpr); valid && index.Span.End == end.End && len(p.diagnostics) == checkpoint.diagnostics {
					index.TypeArguments = typeArguments
					expr = index
				} else {
					p.restore(checkpoint)
					typeArguments, _ = p.tryParseBracketTypeArguments()
					expr = &ast.IndexExpr{Object: expr, TypeArguments: typeArguments, Span: expr.GetSpan().Merge(end)}
				}
				continue
			}
			p.restore(checkpoint)
			p.advance()
			expr = p.parseSubscript(expr)
		case p.at(token.Less) && isExplicitTypeArgumentCallee(expr):
			checkpoint := p.checkpoint()
			typeArguments, ok := p.tryParseAngleTypeArguments()
			if ok && p.match(token.LeftParen) {
				args, expanded, end, valid := p.parseArguments()
				if !valid {
					return expr
				}
				expr = &ast.CallExpr{Callee: expr, TypeArguments: typeArguments, Arguments: args, Expanded: expanded, Span: expr.GetSpan().Merge(end.Span)}
				continue
			}
			if ok && p.at(token.LeftBrace) {
				if p.disallowCompositeBeforeBlock {
					p.restore(checkpoint)
					return expr
				}
				if _, unqualified := expr.(*ast.IdentifierExpr); unqualified && p.disallowUnqualifiedComposite {
					p.restore(checkpoint)
					return expr
				}
				typeRef, valid := qualifiedTypeExpression(expr)
				if !valid {
					p.restore(checkpoint)
					return expr
				}
				typeRef.GenericArguments = typeArguments
				typeRef.Span = typeRef.Span.Merge(p.previous().Span)
				expr = p.parseGoCompositeLiteral(typeRef)
				if expr == nil {
					return nil
				}
				continue
			}
			if ok && (typeApplicationBoundary(p.peek().Kind) || p.lineBreakBeforeNext()) {
				expr = &ast.IndexExpr{Object: expr, TypeArguments: typeArguments, Span: expr.GetSpan().Merge(p.previous().Span)}
				continue
			}
			p.restore(checkpoint)
			return expr
		case p.match(token.LeftBracket):
			expr = p.parseSubscript(expr)
		case p.at(token.LeftBrace):
			if p.disallowCompositeBeforeBlock {
				return expr
			}
			if _, unqualified := expr.(*ast.IdentifierExpr); unqualified && p.disallowUnqualifiedComposite {
				return expr
			}
			typeRef, ok := qualifiedTypeExpression(expr)
			if !ok {
				return expr
			}
			expr = p.parseGoCompositeLiteral(typeRef)
			if expr == nil {
				return nil
			}
		default:
			return expr
		}
	}
}

func (p *Parser) parseSubscript(object ast.Expression) ast.Expression {
	var low ast.Expression
	if !p.at(token.Colon) {
		low = p.parseExpression()
		if low == nil {
			return object
		}
	}
	if !p.match(token.Colon) {
		end, ok := p.expect(token.RightBracket, "expected ']' after index")
		if !ok || low == nil {
			return object
		}
		return &ast.IndexExpr{Object: object, Index: low, Span: object.GetSpan().Merge(end.Span)}
	}

	var high ast.Expression
	if !p.at(token.Colon) && !p.at(token.RightBracket) {
		high = p.parseExpression()
		if high == nil {
			return object
		}
	}
	full := p.match(token.Colon)
	var max ast.Expression
	if full {
		if high == nil {
			p.report(p.previous(), "3-index slice requires a high bound")
		}
		if p.at(token.RightBracket) {
			p.report(p.peek(), "3-index slice requires a max bound")
		} else {
			max = p.parseExpression()
			if max == nil {
				return object
			}
		}
	}
	end, ok := p.expect(token.RightBracket, "expected ']' after slice expression")
	if !ok {
		return object
	}
	return &ast.SliceExpr{Object: object, Low: low, High: high, Max: max, Full: full, Span: object.GetSpan().Merge(end.Span)}
}

func isExplicitTypeArgumentCallee(expr ast.Expression) bool {
	switch expr.(type) {
	case *ast.IdentifierExpr, *ast.MemberExpr:
		return true
	default:
		return false
	}
}

// tryParseBracketTypeArguments recognizes the type argument list without
// consuming a call opener. The caller restores state for ordinary indexing.
func (p *Parser) tryParseBracketTypeArguments() ([]ast.TypeRef, bool) {
	if !p.match(token.LeftBracket) {
		return nil, false
	}
	var arguments []ast.TypeRef
	for {
		argument, ok := p.parseType()
		if !ok {
			return nil, false
		}
		arguments = append(arguments, argument)
		if !p.match(token.Comma) {
			break
		}
	}
	if _, ok := p.expect(token.RightBracket, "expected ']' after explicit Go type arguments"); !ok {
		return nil, false
	}
	return arguments, true
}

func typeApplicationBoundary(kind token.Kind) bool {
	switch kind {
	case token.EOF, token.Semicolon, token.Comma, token.RightParen, token.RightBracket, token.RightBrace, token.Dot, token.LeftBracket, token.As, token.Equal, token.StrictEqual, token.NotEqual, token.StrictUnequal, token.And, token.Or, token.Coalesce:
		return true
	default:
		return false
	}
}

// tryParseAngleTypeArguments recognizes the type-argument portion of the
// TypeScript-shaped function<T, U>(...) spelling and qualified Go composite
// types. The caller decides whether '(' or '{' is valid in that context.
func (p *Parser) tryParseAngleTypeArguments() ([]ast.TypeRef, bool) {
	if !p.match(token.Less) {
		return nil, false
	}
	var arguments []ast.TypeRef
	for {
		argument, ok := p.parseType()
		if !ok {
			return nil, false
		}
		arguments = append(arguments, argument)
		if !p.match(token.Comma) {
			break
		}
	}
	if _, ok := p.expectTypeGreater("expected '>' after explicit type arguments"); !ok {
		return nil, false
	}
	return arguments, true
}

func (p *Parser) parseArguments() ([]ast.Expression, bool, token.Token, bool) {
	var args []ast.Expression
	expanded := false
	if !p.at(token.RightParen) {
		for {
			arg := p.parseExpression()
			if arg == nil {
				return nil, false, p.peek(), false
			}
			args = append(args, arg)
			if p.match(token.Ellipsis) {
				if expanded {
					p.report(p.previous(), "a call can contain only one spread argument")
				}
				expanded = true
				if !p.at(token.RightParen) && !p.at(token.Comma) {
					p.report(p.peek(), "expected ',' or ')' after spread argument")
				}
			}
			if !p.match(token.Comma) {
				break
			}
			if p.at(token.RightParen) {
				break
			}
			if expanded {
				p.report(p.peek(), "spread argument must be the final argument")
			}
		}
	}
	end, ok := p.expect(token.RightParen, "expected ')' after arguments")
	return args, expanded, end, ok
}

func (p *Parser) parsePrimary() ast.Expression {
	tok := p.peek()
	switch tok.Kind {
	case token.Identifier, token.This, token.Super:
		if tok.Kind == token.Identifier && tok.Lexeme == "match" && p.looksLikeMatch() {
			return p.parseMatch()
		}
		p.advance()
		return &ast.IdentifierExpr{Name: tok.Lexeme, Span: tok.Span}
	case token.Integer:
		p.advance()
		return &ast.LiteralExpr{Kind: ast.IntegerLiteral, Text: tok.Lexeme, Span: tok.Span}
	case token.Float:
		p.advance()
		return &ast.LiteralExpr{Kind: ast.FloatLiteral, Text: tok.Lexeme, Span: tok.Span}
	case token.Imaginary:
		p.advance()
		return &ast.LiteralExpr{Kind: ast.ImaginaryLiteral, Text: tok.Lexeme, Span: tok.Span}
	case token.String:
		p.advance()
		return &ast.LiteralExpr{Kind: ast.StringLiteral, Text: tok.Lexeme, Span: tok.Span}
	case token.ByteString:
		p.advance()
		return &ast.LiteralExpr{Kind: ast.ByteStringLiteral, Text: tok.Lexeme[1:], Span: tok.Span}
	case token.Regex:
		p.advance()
		return regexExpression(tok)
	case token.True, token.False:
		p.advance()
		return &ast.LiteralExpr{Kind: ast.BooleanLiteral, Text: tok.Lexeme, Span: tok.Span}
	case token.Nil:
		p.advance()
		return &ast.LiteralExpr{Kind: ast.NilLiteral, Text: tok.Lexeme, Span: tok.Span}
	case token.Null:
		p.advance()
		return &ast.LiteralExpr{Kind: ast.NullLiteral, Text: tok.Lexeme, Span: tok.Span}
	case token.LeftParen:
		if p.looksLikeArrow() {
			return p.parseArrow()
		}
		start := p.advance()
		previous := p.disallowUnqualifiedComposite
		previousAll := p.disallowCompositeBeforeBlock
		p.disallowUnqualifiedComposite = false
		p.disallowCompositeBeforeBlock = false
		expr := p.parseExpression()
		p.disallowUnqualifiedComposite = previous
		p.disallowCompositeBeforeBlock = previousAll
		end, ok := p.expect(token.RightParen, "expected ')' after expression")
		if !ok || expr == nil {
			return expr
		}
		// Parentheses do not need a dedicated AST node, but preserve their full span
		// when the expression is later used as the callee of a call.
		_ = start.Span.Merge(end.Span)
		if binary, ok := expr.(*ast.BinaryExpr); ok {
			binary.Parenthesized = true
		}
		return expr
	case token.LeftBracket:
		return p.parseArrayLiteral()
	case token.LeftBrace:
		return p.parseObjectLiteral()
	case token.New:
		return p.parseNew()
	default:
		p.report(tok, "expected expression")
		return nil
	}
}

func (p *Parser) parseArrayLiteral() ast.Expression {
	start := p.advance()
	var elements []ast.Expression
	if !p.at(token.RightBracket) {
		for {
			element := p.parseExpression()
			if element == nil {
				return nil
			}
			elements = append(elements, element)
			if !p.match(token.Comma) {
				break
			}
			if p.at(token.RightBracket) {
				break
			}
		}
	}
	end, ok := p.expect(token.RightBracket, "expected ']' after array literal")
	if !ok {
		return nil
	}
	return &ast.ArrayLiteralExpr{Elements: elements, Span: start.Span.Merge(end.Span)}
}

// A brace literal can be an object, struct or map. A bare name is a
// string key in a map. Brackets opt into evaluating a key expression.
func (p *Parser) parseLiteralFields(kind string) ([]ast.ObjectField, bool) {
	var fields []ast.ObjectField
	for !p.at(token.RightBrace) && !p.at(token.EOF) {
		start := p.peek()
		field := ast.ObjectField{Name: start.Lexeme, NameSpan: start.Span}
		switch start.Kind {
		case token.Identifier:
			p.advance()
		case token.LeftBracket:
			p.advance()
			field.Key = p.parseExpression()
			if field.Key == nil {
				return nil, false
			}
			end, ok := p.expect(token.RightBracket, "expected ']' after computed map key")
			if !ok {
				return nil, false
			}
			field.NameSpan = start.Span.Merge(end.Span)
		case token.String, token.ByteString, token.Integer, token.Float, token.Imaginary, token.True, token.False:
			field.Key = p.parsePrimary()
		case token.Minus, token.Plus:
			p.advance()
			if !p.at(token.Integer) && !p.at(token.Float) && !p.at(token.Imaginary) {
				p.report(p.peek(), "expected number after sign in map key")
				return nil, false
			}
			number := p.parsePrimary()
			field.NameSpan = start.Span.Merge(number.GetSpan())
			field.Key = &ast.UnaryExpr{Operator: start.Lexeme, Operand: number, Span: field.NameSpan}
		default:
			p.report(start, "expected "+kind+" field name or literal map key")
			return nil, false
		}
		if _, ok := p.expect(token.Colon, "expected ':' after "+kind+" field name"); !ok {
			return nil, false
		}
		field.Value = p.parseExpression()
		if field.Value == nil {
			return nil, false
		}
		field.Span = start.Span.Merge(field.Value.GetSpan())
		fields = append(fields, field)
		if !p.match(token.Comma) {
			break
		}
	}
	return fields, true
}

func (p *Parser) parseObjectLiteral() ast.Expression {
	start := p.advance()
	fields, ok := p.parseLiteralFields("object")
	if !ok {
		return nil
	}
	end, ok := p.expect(token.RightBrace, "expected '}' after object literal")
	if !ok {
		return nil
	}
	return &ast.ObjectLiteralExpr{Fields: fields, Span: start.Span.Merge(end.Span)}
}

func qualifiedTypeExpression(expression ast.Expression) (ast.TypeRef, bool) {
	if identifier, ok := expression.(*ast.IdentifierExpr); ok {
		return ast.TypeRef{Name: identifier.Name, NameSpan: identifier.Span, Span: identifier.Span}, true
	}
	member, ok := expression.(*ast.MemberExpr)
	if !ok {
		return ast.TypeRef{}, false
	}
	qualifier, ok := member.Object.(*ast.IdentifierExpr)
	if !ok {
		return ast.TypeRef{}, false
	}
	return ast.TypeRef{
		Name: member.Name, NameSpan: member.NameSpan, Qualifier: qualifier.Name, QualifierSpan: qualifier.Span,
		Go: true, Span: member.Span,
	}, true
}

func (p *Parser) parseGoCompositeLiteral(typeRef ast.TypeRef) ast.Expression {
	start, ok := p.expect(token.LeftBrace, "expected '{' after Go struct type")
	if !ok {
		return nil
	}
	fields, ok := p.parseLiteralFields("Go struct")
	if !ok {
		p.synchronizeStatement()
		return nil
	}
	end, ok := p.expect(token.RightBrace, "expected '}' after Go struct literal")
	if !ok {
		return nil
	}
	return &ast.GoCompositeLiteralExpr{Type: typeRef, Fields: fields, Span: typeRef.Span.Merge(start.Span).Merge(end.Span)}
}

func (p *Parser) parseNew() ast.Expression {
	start := p.advance()
	if p.at(token.Less) || p.at(token.LeftBracket) || p.at(token.LeftParen) {
		var typeArguments []ast.TypeRef
		ok := true
		switch {
		case p.at(token.Less):
			typeArguments, ok = p.tryParseAngleTypeArguments()
		case p.at(token.LeftBracket):
			typeArguments, ok = p.tryParseBracketTypeArguments()
		}
		if !ok {
			return nil
		}
		if _, ok := p.expect(token.LeftParen, "expected '(' for allocation"); !ok {
			return nil
		}
		arguments, expanded, end, ok := p.parseArguments()
		if !ok {
			return nil
		}
		return &ast.CallExpr{
			Callee:        &ast.IdentifierExpr{Name: start.Lexeme, Span: start.Span},
			TypeArguments: typeArguments, Arguments: arguments, Expanded: expanded, Span: start.Span.Merge(end.Span),
		}
	}
	name, ok := p.expect(token.Identifier, "expected class name after 'new'")
	if !ok {
		return nil
	}
	var typeArguments []ast.TypeRef
	if p.at(token.Less) {
		var valid bool
		typeArguments, valid = p.tryParseAngleTypeArguments()
		if !valid {
			return nil
		}
	}
	if _, ok = p.expect(token.LeftParen, "expected '(' after class name"); !ok {
		return nil
	}
	arguments, expanded, end, ok := p.parseArguments()
	if !ok {
		return nil
	}
	return &ast.NewExpr{ClassName: name.Lexeme, ClassNameSpan: name.Span, TypeArguments: typeArguments, Arguments: arguments, Expanded: expanded, Span: start.Span.Merge(end.Span)}
}

func binaryPrecedence(kind token.Kind) int {
	switch kind {
	case token.Coalesce:
		return 1
	case token.Or:
		return 2
	case token.And:
		return 3
	case token.Equal, token.StrictEqual, token.NotEqual, token.StrictUnequal:
		return 4
	case token.Less, token.LessEqual, token.Greater, token.GreaterEqual:
		return 5
	case token.Plus, token.Minus, token.Pipe, token.Caret:
		return 6
	case token.Star, token.Slash, token.Percent, token.ShiftLeft, token.ShiftRight, token.Ampersand, token.AndNot:
		return 7
	default:
		return 0
	}
}

func ungroupedLogical(expression ast.Expression) bool {
	binary, ok := expression.(*ast.BinaryExpr)
	return ok && !binary.Parenthesized && (binary.Operator == "&&" || binary.Operator == "||")
}

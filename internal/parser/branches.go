package parser

import (
	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/diagnostic"
	"github.com/puffball1567/kinmokusei/internal/token"
)

func (p *Parser) parseSelect(start token.Token) ast.Statement {
	if _, ok := p.expect(token.LeftBrace, "expected '{' after 'select'"); !ok {
		return nil
	}
	stmt := &ast.SelectStmt{}
	for !p.at(token.RightBrace) && !p.at(token.EOF) {
		before := p.current
		if p.match(token.Case) {
			if clause := p.parseSelectCase(p.previous()); clause != nil {
				stmt.Cases = append(stmt.Cases, *clause)
			}
		} else if p.match(token.Default) {
			clauseStart := p.previous()
			body := p.parseBlock()
			if body != nil {
				stmt.Cases = append(stmt.Cases, ast.SelectCase{Kind: ast.SelectDefault, Body: body, Span: clauseStart.Span.Merge(body.Span)})
			}
		} else {
			p.report(p.peek(), "expected 'case' or 'default' in select")
			p.advance()
		}
		if before == p.current {
			p.advance()
		}
	}
	end, ok := p.expect(token.RightBrace, "expected '}' after select")
	if !ok {
		end = p.previous()
	}
	stmt.Span = start.Span.Merge(end.Span)
	return stmt
}

func (p *Parser) parseSelectCase(start token.Token) *ast.SelectCase {
	if p.match(token.Const) || p.match(token.Let) {
		constant := p.previous().Kind == token.Const
		bindings, ok := p.parseSelectBindings()
		if !ok {
			return nil
		}
		if _, ok = p.expect(token.Assign, "expected '=' before select receive"); !ok {
			return nil
		}
		if _, ok = p.expect(token.LeftArrow, "select binding requires a channel receive"); !ok {
			return nil
		}
		channel := p.parseExpressionBeforeBlock()
		if channel == nil {
			return nil
		}
		body := p.parseBlock()
		if body == nil {
			return nil
		}
		return &ast.SelectCase{Kind: ast.SelectReceive, Constant: constant, Declare: true, Bindings: bindings, Channel: channel, Body: body, Span: start.Span.Merge(body.Span)}
	}

	communication := p.parseExpressionBeforeBlock()
	if communication == nil {
		return nil
	}
	clause := &ast.SelectCase{Span: start.Span}
	if p.match(token.LeftArrow) {
		value := p.parseExpressionBeforeBlock()
		if value == nil {
			return nil
		}
		clause.Kind, clause.Channel, clause.Value = ast.SelectSend, communication, value
	} else if p.match(token.Assign) {
		targets, ok := p.selectAssignmentTargets(communication)
		if !ok {
			return nil
		}
		if _, ok = p.expect(token.LeftArrow, "select assignment requires a channel receive"); !ok {
			return nil
		}
		channel := p.parseExpressionBeforeBlock()
		if channel == nil {
			return nil
		}
		clause.Kind, clause.Targets, clause.Channel = ast.SelectReceive, targets, channel
	} else if receive, ok := communication.(*ast.UnaryExpr); ok && receive.Operator == "<-" {
		clause.Kind, clause.Channel = ast.SelectReceive, receive.Operand
	} else {
		p.report(p.peek(), "select case requires a channel send or receive")
		return nil
	}
	body := p.parseBlock()
	if body == nil {
		return nil
	}
	clause.Body = body
	clause.Span = start.Span.Merge(body.Span)
	return clause
}

type parsedSwitchClause struct {
	typeCase  *ast.TypeSwitchCase
	valueCase *ast.ValueSwitchCase
}

func (p *Parser) parseSwitch(start token.Token) ast.Statement {
	initializer, value, ok := p.parseBranchHeader(start)
	if !ok {
		return nil
	}
	tagless := value == nil
	if tagless {
		// A switch without a subject compares each case against true.
		value = &ast.LiteralExpr{Kind: ast.BooleanLiteral, Text: "true", Span: start.Span}
	}
	if _, ok := p.expect(token.LeftBrace, "expected '{' after switch value"); !ok {
		return nil
	}
	var clauses []parsedSwitchClause
	hasTypeCase := false
	for !p.at(token.RightBrace) && !p.at(token.EOF) {
		before := p.current
		if p.match(token.Case, token.Default) {
			caseStart := p.previous()
			if p.at(token.Const) || p.at(token.Let) {
				if clause := p.parseTypeSwitchBindingCase(caseStart); clause != nil {
					clauses = append(clauses, parsedSwitchClause{typeCase: clause})
					hasTypeCase = true
				}
			} else if clause := p.parseValueSwitchCase(caseStart, caseStart.Kind == token.Default); clause != nil {
				clauses = append(clauses, parsedSwitchClause{valueCase: clause})
			}
		} else {
			p.report(p.peek(), "expected 'case' or 'default' in switch")
			p.advance()
		}
		if before == p.current {
			p.advance()
		}
	}
	end, ok := p.expect(token.RightBrace, "expected '}' after switch")
	if !ok {
		end = p.previous()
	}
	span := start.Span.Merge(end.Span)
	if !hasTypeCase {
		stmt := &ast.ValueSwitchStmt{Value: value, Span: span}
		for _, clause := range clauses {
			if clause.valueCase != nil {
				if len(stmt.Cases) != 0 && clause.valueCase.ColonBody != stmt.Cases[0].ColonBody {
					p.diagnostics = append(p.diagnostics, diagnostic.Diagnostic{
						Message: "value switch cannot mix ':' clauses and braced clauses", Span: clause.valueCase.Span,
					})
				}
				stmt.Cases = append(stmt.Cases, *clause.valueCase)
			}
		}
		return scopeBranchInitializer(initializer, stmt)
	}
	if tagless {
		p.report(start, "type switch requires an explicit subject")
	}
	stmt := &ast.TypeSwitchStmt{Value: value, Span: span}
	for _, clause := range clauses {
		if clause.typeCase != nil {
			stmt.Cases = append(stmt.Cases, *clause.typeCase)
			continue
		}
		valueClause := clause.valueCase
		if valueClause == nil {
			continue
		}
		if valueClause.ColonBody {
			p.diagnostics = append(p.diagnostics, diagnostic.Diagnostic{
				Message: "':' clauses are only supported in value switches", Span: valueClause.Span,
			})
		}
		if valueClause.Default {
			stmt.Cases = append(stmt.Cases, ast.TypeSwitchCase{Default: true, Body: valueClause.Body, Span: valueClause.Span})
			continue
		}
		var labels []ast.TypeSwitchLabel
		for _, value := range valueClause.Values {
			literal, ok := value.(*ast.LiteralExpr)
			if !ok || literal.Kind != ast.NilLiteral && literal.Kind != ast.NullLiteral {
				break
			}
			labels = append(labels, ast.TypeSwitchLabel{Nil: true, Span: literal.Span})
		}
		if len(labels) > 0 && len(labels) == len(valueClause.Values) {
			stmt.Cases = append(stmt.Cases, ast.TypeSwitchCase{Labels: labels, Body: valueClause.Body, Span: valueClause.Span})
			continue
		}
		p.diagnostics = append(p.diagnostics, diagnostic.Diagnostic{Message: "type switch cannot mix type cases with value cases", Span: valueClause.Span})
	}
	return scopeBranchInitializer(initializer, stmt)
}

func (p *Parser) parseBranchHeader(keyword token.Token) (ast.Statement, ast.Expression, bool) {
	allowOmitted := keyword.Kind == token.Switch
	opening := "expected '(' after '" + keyword.Lexeme + "'"
	if allowOmitted {
		if p.at(token.LeftBrace) {
			return nil, nil, true
		}
		opening = "expected '(' or '{' after 'switch'"
	}
	if _, ok := p.expect(token.LeftParen, opening); !ok {
		return nil, nil, false
	}
	var initializer ast.Statement
	var value ast.Expression
	if p.match(token.Const, token.Let) {
		initializer = p.parseVariableStatement(p.previous())
		if initializer == nil {
			return nil, nil, false
		}
		if p.previous().Kind != token.Semicolon {
			p.report(p.peek(), "expected explicit ';' after "+keyword.Lexeme+" initializer")
			return nil, nil, false
		}
	} else {
		first := p.parseSimpleStatement(false)
		if first == nil {
			return nil, nil, false
		}
		if p.match(token.Semicolon) {
			initializer = first
		} else if expression, ok := first.(*ast.ExpressionStmt); ok {
			value = expression.Value
		} else {
			p.report(p.peek(), "expected ';' after "+keyword.Lexeme+" initializer")
			return nil, nil, false
		}
	}
	if initializer != nil && !p.at(token.RightParen) {
		value = p.parseExpression()
		if value == nil {
			return nil, nil, false
		}
	}
	if value == nil && !allowOmitted {
		p.report(p.peek(), "expected condition after if initializer")
		return nil, nil, false
	}
	_, ok := p.expect(token.RightParen, "expected ')' after "+keyword.Lexeme+" header")
	return initializer, value, ok
}

func scopeBranchInitializer(initializer, statement ast.Statement) ast.Statement {
	if initializer == nil {
		return statement
	}
	block := &ast.BlockStmt{
		Statements: []ast.Statement{initializer, statement},
		Span:       statement.GetSpan(),
	}
	switch statement.(type) {
	case *ast.ValueSwitchStmt, *ast.TypeSwitchStmt:
		block.SwitchScope = true
	}
	return block
}

func (p *Parser) parseTypeSwitchBindingCase(start token.Token) *ast.TypeSwitchCase {
	constant := p.match(token.Const)
	if !constant && !p.match(token.Let) {
		p.report(p.peek(), "type switch case requires 'const' or 'let'")
		return nil
	}
	name, ok := p.expect(token.Identifier, "expected type switch binding name")
	if !ok {
		return nil
	}
	// A default binding keeps the interface type, so it has no "as" list.
	clause := &ast.TypeSwitchCase{Constant: constant, Name: name.Lexeme, NameSpan: name.Span, Default: start.Kind == token.Default}
	if !clause.Default {
		if _, ok = p.expect(token.As, "expected 'as' before type switch case type"); !ok {
			return nil
		}
		clause.Labels = p.parseTypeSwitchLabels()
		if len(clause.Labels) == 0 {
			return nil
		}
	}
	clause.Body = p.parseBlock()
	if clause.Body == nil {
		return nil
	}
	clause.Span = start.Span.Merge(clause.Body.Span)
	return clause
}

func (p *Parser) parseTypeSwitchLabels() []ast.TypeSwitchLabel {
	var labels []ast.TypeSwitchLabel
	for {
		if p.match(token.Nil, token.Null) {
			labels = append(labels, ast.TypeSwitchLabel{Nil: true, Span: p.previous().Span})
		} else {
			caseType, ok := p.parseType()
			if !ok {
				return nil
			}
			labels = append(labels, ast.TypeSwitchLabel{Type: caseType, Span: caseType.Span})
		}
		if !p.match(token.Comma) {
			break
		}
	}
	return labels
}

func (p *Parser) parseValueSwitchCase(start token.Token, defaultCase bool) *ast.ValueSwitchCase {
	clause := &ast.ValueSwitchCase{Default: defaultCase}
	for !defaultCase {
		value := p.parseExpressionBeforeBlock()
		if value == nil {
			return nil
		}
		clause.Values = append(clause.Values, value)
		if !p.match(token.Comma) {
			break
		}
		if p.at(token.LeftBrace) || p.at(token.Colon) {
			p.report(p.peek(), "expected switch case value after ','")
			return nil
		}
	}
	clause.ColonBody = p.match(token.Colon)
	if clause.ColonBody {
		clause.Body = p.parseColonSwitchBody(p.previous())
	} else {
		clause.Body = p.parseBlock()
	}
	if clause.Body == nil {
		return nil
	}
	clause.Span = start.Span.Merge(clause.Body.Span)
	return clause
}

func (p *Parser) parseColonSwitchBody(start token.Token) *ast.BlockStmt {
	body := &ast.BlockStmt{}
	for !p.at(token.Case) && !p.at(token.Default) && !p.at(token.RightBrace) && !p.at(token.EOF) {
		before := p.current
		if statement := p.parseStatement(); statement != nil {
			body.Statements = append(body.Statements, statement)
		}
		if p.current == before {
			p.advance()
		}
	}
	body.Span = start.Span.Merge(p.previous().Span)
	return body
}

func (p *Parser) parseSelectBindings() ([]ast.Binding, bool) {
	if !p.match(token.LeftBracket) {
		name, ok := p.expect(token.Identifier, "expected select receive binding")
		if !ok {
			return nil, false
		}
		return []ast.Binding{{Name: name.Lexeme, Span: name.Span}}, true
	}
	var bindings []ast.Binding
	for !p.at(token.RightBracket) && !p.at(token.EOF) {
		name, ok := p.expect(token.Identifier, "expected select receive binding")
		if !ok {
			return nil, false
		}
		bindings = append(bindings, ast.Binding{Name: name.Lexeme, Span: name.Span})
		if !p.match(token.Comma) {
			break
		}
	}
	if _, ok := p.expect(token.RightBracket, "expected ']' after select receive bindings"); !ok {
		return nil, false
	}
	if len(bindings) < 2 {
		p.report(p.previous(), "checked select receive requires two bindings")
	}
	return bindings, true
}

func (p *Parser) selectAssignmentTargets(value ast.Expression) ([]ast.Expression, bool) {
	if array, ok := value.(*ast.ArrayLiteralExpr); ok {
		if len(array.Elements) < 2 {
			p.report(p.peek(), "checked select receive requires two targets")
		}
		for _, target := range array.Elements {
			switch target := target.(type) {
			case *ast.IdentifierExpr, *ast.MemberExpr, *ast.IndexExpr:
				continue
			case *ast.UnaryExpr:
				if target.Operator == "*" {
					continue
				}
			}
			p.report(p.peek(), "invalid select receive assignment target")
			return nil, false
		}
		return array.Elements, true
	}
	switch target := value.(type) {
	case *ast.IdentifierExpr, *ast.MemberExpr, *ast.IndexExpr:
		return []ast.Expression{value}, true
	case *ast.UnaryExpr:
		if target.Operator == "*" {
			return []ast.Expression{value}, true
		}
	}
	p.report(p.peek(), "invalid select receive assignment target")
	return nil, false
}

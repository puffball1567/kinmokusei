package lsp

import (
	"strings"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/lexer"
	"github.com/puffball1567/kinmokusei/internal/source"
	"github.com/puffball1567/kinmokusei/internal/token"
)

type completionReceiver struct {
	typeRef ast.TypeRef
	owner   string
	static  bool
}

func sourceMemberCompletions(program *ast.Program, receiver completionReceiver, prefix string) []completionItem {
	candidates := map[string]completionItem{}
	add := func(item completionItem) {
		if strings.HasPrefix(item.Label, prefix) {
			candidates[item.Label] = item
		}
	}
	collectTypeMemberCompletions(program, receiver.typeRef, receiver.owner, receiver.static, map[string]bool{}, add)
	items := make([]completionItem, 0, len(candidates))
	for _, item := range candidates {
		items = append(items, item)
	}
	sortCompletionItems(items)
	return items
}

func assertedCompletionReceiverAt(program *ast.Program, path, text string, dot int) (completionReceiver, bool) {
	if dot < 0 || dot > len(text) {
		return completionReceiver{}, false
	}
	// Recovery blanks the selector, leaving the checked receiver in the AST.
	// Use token identity rather than proximity so a distant assertion cannot
	// supply a type for an unrelated receiver. Whitespace/comments are allowed.
	tokens, _ := lexer.Lex(path, text[:dot])
	if len(tokens) >= 4 && tokens[len(tokens)-2].Kind == token.RightParen {
		return coalescedCompletionReceiverAt(program, path, dot, tokens[:len(tokens)-1])
	}
	if len(tokens) < 2 || tokens[len(tokens)-2].Kind != token.Bang {
		return completionReceiver{}, false
	}
	end := tokens[len(tokens)-2].Span.End.Offset
	var asserted ast.TypeRef
	visitProgramExpressions(program, func(expression ast.Expression) {
		unary, ok := expression.(*ast.UnaryExpr)
		if ok && unary.Operator == ast.NonNullOperator && samePath(unary.Span.Path, path) && unary.Span.End.Offset == end {
			asserted = unary.AssertionType
		}
	})
	return completionReceiver{typeRef: asserted, owner: enclosingMemberOwner(program, path, dot)}, asserted.IsSpecified()
}

// Match a parenthesized receiver's tokens exactly. An earlier ?? elsewhere in
// the function must not supply completion for an unrelated expression.
func coalescedCompletionReceiverAt(program *ast.Program, path string, dot int, tokens []token.Token) (completionReceiver, bool) {
	depth, start := 0, -1
	for i := len(tokens) - 1; i >= 0; i-- {
		switch tokens[i].Kind {
		case token.RightParen:
			depth++
		case token.LeftParen:
			depth--
			if depth == 0 {
				start = i
			}
		}
		if start >= 0 {
			break
		}
	}
	if start < 0 {
		return completionReceiver{}, false
	}
	if start > 0 {
		switch tokens[start-1].Kind {
		case token.Identifier, token.RightParen, token.RightBracket, token.Bang, token.Greater:
			return completionReceiver{}, false // Call arguments are not the receiver.
		}
	}
	first, last := start+1, len(tokens)-2
	var ref ast.TypeRef
	visitProgramExpressions(program, func(expression ast.Expression) {
		binary, ok := expression.(*ast.BinaryExpr)
		if !ok || binary.Operator != "??" || binary.CoalesceType == nil || !samePath(binary.Span.Path, path) {
			return
		}
		// Grouping parentheses are not retained in the expression's span.
		for i := first; i <= last && tokens[i].Span.Start.Offset < binary.Span.Start.Offset; i++ {
			if tokens[i].Kind != token.LeftParen {
				return
			}
		}
		for i := last; i >= first && tokens[i].Span.End.Offset > binary.Span.End.Offset; i-- {
			if tokens[i].Kind != token.RightParen {
				return
			}
		}
		if first <= last && binary.Span.Start.Offset >= tokens[first].Span.Start.Offset && binary.Span.End.Offset <= tokens[last].Span.End.Offset {
			ref = *binary.CoalesceType
		}
	})
	return completionReceiver{typeRef: ref, owner: enclosingMemberOwner(program, path, dot)}, ref.IsSpecified()
}

func completionReceiverAt(program *ast.Program, path string, offset int, qualifier string) (completionReceiver, bool) {
	owner := enclosingMemberOwner(program, path, offset)
	if qualifier == "this" {
		if ref, ok := enclosingThisType(program, path, offset); ok {
			return completionReceiver{typeRef: ref, owner: owner}, true
		}
		return completionReceiver{}, false
	}
	if ref, ok := visibleValueType(program, path, offset, qualifier); ok {
		return completionReceiver{typeRef: ref, owner: owner}, true
	}
	if qualifier == "Exception" {
		return completionReceiver{typeRef: ast.TypeRef{Name: qualifier}, owner: owner, static: true}, true
	}
	if declaration := sourceVisibleNamedType(program, path, qualifier); declaration != nil {
		return completionReceiver{typeRef: typeRefForDeclaration(declaration), owner: owner, static: true}, true
	}
	return completionReceiver{}, false
}

func enclosingThisType(program *ast.Program, path string, offset int) (ast.TypeRef, bool) {
	for _, declaration := range program.Declarations {
		if !spanContains(declaration.GetSpan(), path, offset) {
			continue
		}
		switch declaration := declaration.(type) {
		case *ast.ClassDecl:
			if declaration.Constructor != nil && spanContains(declaration.Constructor.Span, path, offset) {
				return ast.TypeRef{Name: declaration.Name, ResolvedDeclaration: declaration.NameSpan}, true
			}
			for _, method := range declaration.Methods {
				if spanContains(method.Span, path, offset) && !method.Static {
					return ast.TypeRef{Name: declaration.Name, ResolvedDeclaration: declaration.NameSpan}, true
				}
			}
		case *ast.StructDecl:
			for _, method := range declaration.Methods {
				if spanContains(method.Span, path, offset) {
					return ast.TypeRef{Name: declaration.Name, ResolvedDeclaration: declaration.NameSpan}, true
				}
			}
		case *ast.MethodDecl:
			if spanContains(declaration.Span, path, offset) && declaration.ReceiverName == "this" {
				return declaration.ReceiverType, true
			}
		}
	}
	return ast.TypeRef{}, false
}

func enclosingMemberOwner(program *ast.Program, path string, offset int) string {
	for _, declaration := range program.Declarations {
		if !spanContains(declaration.GetSpan(), path, offset) {
			continue
		}
		switch declaration := declaration.(type) {
		case *ast.ClassDecl:
			if declaration.Constructor != nil && spanContains(declaration.Constructor.Span, path, offset) {
				return declaration.Name
			}
			for _, method := range declaration.Methods {
				if spanContains(method.Span, path, offset) {
					return declaration.Name
				}
			}
		case *ast.StructDecl:
			for _, method := range declaration.Methods {
				if spanContains(method.Span, path, offset) {
					return declaration.Name
				}
			}
		case *ast.MethodDecl:
			if spanContains(declaration.Span, path, offset) {
				ref := declaration.ReceiverType
				if ref.IsPointer() && ref.Pointee != nil {
					ref = *ref.Pointee
				}
				return ref.Name
			}
		}
	}
	return ""
}

func visibleValueType(program *ast.Program, path string, offset int, name string) (ast.TypeRef, bool) {
	var expressionType ast.TypeRef
	expressionFound := false
	visitProgramExpressions(program, func(expression ast.Expression) {
		if match, ok := expression.(*ast.MatchExpr); ok {
			visitMatchBindingsAt(match, path, offset, func(binding ast.Binding) {
				if binding.Name == name {
					expressionType, expressionFound = binding.ResolvedType, binding.ResolvedType.IsSpecified()
				}
			})
			return
		}
		arrow, ok := expression.(*ast.ArrowExpr)
		if !ok || !spanContains(arrow.Span, path, offset) {
			return
		}
		if ref, found := visibleValueTypeInBlock(program, arrow.BlockBody, path, offset, name); found {
			expressionType, expressionFound = ref, true
			return
		}
		if ref, found := callableBindingType(arrow.Parameters, arrow.ResolvedReturnType, name); found {
			expressionType, expressionFound = ref, true
		}
	})
	if expressionFound {
		return expressionType, true
	}
	for _, declaration := range program.Declarations {
		if !spanContains(declaration.GetSpan(), path, offset) {
			continue
		}
		switch declaration := declaration.(type) {
		case *ast.FunctionDecl:
			if ref, ok := visibleValueTypeInBlock(program, declaration.Body, path, offset, name); ok {
				return ref, true
			}
			if ref, ok := callableBindingType(declaration.Parameters, declaration.ReturnType, name); ok {
				return ref, true
			}
			break
		case *ast.MethodDecl:
			if ref, ok := visibleValueTypeInBlock(program, declaration.Body, path, offset, name); ok {
				return ref, true
			}
			if ref, ok := callableBindingType(declaration.Parameters, declaration.ReturnType, name); ok {
				return ref, true
			}
			if declaration.ReceiverName == name {
				return declaration.ReceiverType, true
			}
			break
		case *ast.ClassDecl:
			if declaration.Constructor != nil && spanContains(declaration.Constructor.Span, path, offset) {
				if ref, ok := visibleValueTypeInBlock(program, declaration.Constructor.Body, path, offset, name); ok {
					return ref, true
				}
				if ref, ok := parameterType(declaration.Constructor.Parameters, name); ok {
					return ref, true
				}
				break
			}
			for _, method := range declaration.Methods {
				if !spanContains(method.Span, path, offset) {
					continue
				}
				if ref, ok := visibleValueTypeInBlock(program, method.Body, path, offset, name); ok {
					return ref, true
				}
				if ref, ok := callableBindingType(method.Parameters, method.ReturnType, name); ok {
					return ref, true
				}
				break
			}
		case *ast.StructDecl:
			for _, method := range declaration.Methods {
				if !spanContains(method.Span, path, offset) {
					continue
				}
				if ref, ok := visibleValueTypeInBlock(program, method.Body, path, offset, name); ok {
					return ref, true
				}
				if ref, ok := callableBindingType(method.Parameters, method.ReturnType, name); ok {
					return ref, true
				}
				break
			}
		}
	}
	for _, declaration := range program.Declarations {
		variable, ok := declaration.(*ast.VariableDecl)
		if ok && variable.Name == name && samePath(variable.Span.Path, path) {
			return variableType(program, variable)
		}
	}
	return ast.TypeRef{}, false
}

func parameterType(parameters []ast.Parameter, name string) (ast.TypeRef, bool) {
	for _, parameter := range parameters {
		if parameter.Name == name {
			return parameter.Type, true
		}
	}
	return ast.TypeRef{}, false
}

func variableType(program *ast.Program, variable *ast.VariableDecl) (ast.TypeRef, bool) {
	if variable.Type.IsSpecified() {
		return variable.Type, true
	}
	if variable.ResolvedType.IsSpecified() {
		return variable.ResolvedType, true
	}
	return expressionCompletionType(program, variable.Value)
}

func expressionCompletionType(program *ast.Program, expression ast.Expression) (ast.TypeRef, bool) {
	switch expression := expression.(type) {
	case *ast.RegexExpr:
		return ast.TypeRef{Name: ast.RegexTypeName, BuiltinRegex: true, Span: expression.Span}, true
	case *ast.MatchExpr:
		return expression.ResultType, expression.ResultType.IsSpecified()
	case *ast.OptionalReceiverExpr:
		return expression.Type, expression.Type.IsSpecified()
	case *ast.OptionalChainExpr:
		ref := expression.ResultType
		ref.Nullable = !expression.Checked && ref.Name != "void"
		return ref, !expression.Checked && ref.IsSpecified()
	case *ast.BinaryExpr:
		if expression.CoalesceType != nil {
			return *expression.CoalesceType, true
		}
	case *ast.UnaryExpr:
		if expression.Operator == ast.NonNullOperator {
			return expression.AssertionType, expression.AssertionType.IsSpecified()
		}
	case *ast.NewExpr:
		return ast.TypeRef{Name: expression.ClassName, GenericArguments: append([]ast.TypeRef(nil), expression.TypeArguments...), ResolvedDeclaration: expression.ResolvedDeclaration}, true
	case *ast.GoCompositeLiteralExpr:
		return expression.Type, true
	case *ast.ClassUpcastExpr:
		if expression.NullableInterface {
			return expression.TargetType, expression.TargetType.IsSpecified()
		}
		return ast.TypeRef{Name: expression.TargetClass, Span: expression.Span}, true
	case *ast.PropagateExpr:
		return expression.ValueType, expression.ValueType.IsSpecified()
	case *ast.AwaitExpr:
		return expression.ValueType, expression.ValueType.IsSpecified()
	case *ast.CallExpr:
		if member, ok := expression.Callee.(*ast.MemberExpr); ok && member.Property && expression.Signature != nil {
			return simpleSignatureType(expression.Signature.Result)
		}
		if ref, ok := callableDeclarationReturn(program, expression.Callee); ok {
			return ref, true
		}
		if expression.Signature != nil {
			return simpleSignatureType(expression.Signature.Result)
		}
	}
	return ast.TypeRef{}, false
}

func callableDeclarationReturn(program *ast.Program, callee ast.Expression) (ast.TypeRef, bool) {
	var declarationSpan source.Span
	var fallbackName string
	memberCall := false
	switch callee := callee.(type) {
	case *ast.IdentifierExpr:
		declarationSpan = callee.ResolvedDeclaration
		fallbackName = callee.Name
	case *ast.MemberExpr:
		declarationSpan = callee.ResolvedDeclaration
		fallbackName = callee.Name
		memberCall = true
	default:
		return ast.TypeRef{}, false
	}
	var fallback ast.TypeRef
	fallbackCount := 0
	for _, declaration := range program.Declarations {
		if function, ok := declaration.(*ast.FunctionDecl); ok {
			if declarationSpan.Path != "" && sameSourceSpan(declarationSpan, function.NameSpan) {
				return function.ReturnType, true
			}
			if declarationSpan.Path == "" && !memberCall && function.Name == fallbackName {
				return function.ReturnType, true
			}
		}
		var methods []*ast.MethodDecl
		switch declaration := declaration.(type) {
		case *ast.ClassDecl:
			methods = declaration.Methods
		case *ast.StructDecl:
			methods = declaration.Methods
		case *ast.MethodDecl:
			methods = []*ast.MethodDecl{declaration}
		case *ast.InterfaceDecl:
			for _, method := range declaration.Methods {
				if declarationSpan.Path != "" && sameSourceSpan(declarationSpan, method.NameSpan) {
					return method.ReturnType, true
				}
				if memberCall && declarationSpan.Path == "" && method.Name == fallbackName {
					fallback, fallbackCount = method.ReturnType, fallbackCount+1
				}
			}
		}
		for _, method := range methods {
			if declarationSpan.Path != "" && sameSourceSpan(declarationSpan, method.NameSpan) {
				return method.ReturnType, true
			}
			if memberCall && declarationSpan.Path == "" && method.Name == fallbackName {
				fallback, fallbackCount = method.ReturnType, fallbackCount+1
			}
		}
	}
	if fallbackCount == 1 {
		return fallback, true
	}
	return ast.TypeRef{}, false
}

func simpleSignatureType(value string) (ast.TypeRef, bool) {
	if value == "" || value == "void" || value == "<invalid>" || strings.ContainsAny(value, "(),{}") {
		return ast.TypeRef{}, false
	}
	nullable := false
	if strings.HasSuffix(value, " | null") {
		nullable = true
		value = strings.TrimSuffix(value, " | null")
	}
	if strings.HasPrefix(value, "*") {
		pointee, ok := simpleSignatureType(strings.TrimPrefix(value, "*"))
		if !ok {
			return ast.TypeRef{}, false
		}
		return ast.TypeRef{Pointee: &pointee, Nullable: nullable}, true
	}
	if strings.ContainsAny(value, "[]<>") {
		return ast.TypeRef{}, false
	}
	return ast.TypeRef{Name: value, Nullable: nullable}, true
}

func visibleValueTypeInBlock(program *ast.Program, block *ast.BlockStmt, path string, offset int, name string) (ast.TypeRef, bool) {
	if block == nil || !spanContains(block.Span, path, offset) {
		return ast.TypeRef{}, false
	}
	var visible ast.TypeRef
	found := false
	for _, statement := range block.Statements {
		if statement.GetSpan().Start.Offset >= offset {
			break
		}
		if variable, ok := statement.(*ast.VariableDecl); ok && variable.Name == name {
			if ref, valid := variableType(program, variable); valid {
				visible, found = ref, true
			} else {
				visible, found = ast.TypeRef{}, true
			}
		}
		if multiple, ok := statement.(*ast.MultiVariableDecl); ok {
			for _, binding := range multiple.Bindings {
				if binding.Name == name {
					visible, found = binding.ResolvedType, true
				}
			}
		}
		if statement.GetSpan().End.Offset < offset {
			continue
		}
		if ref, ok := nestedVisibleValueType(program, statement, path, offset, name); ok {
			return ref, true
		}
	}
	return visible, found
}

func nestedVisibleValueType(program *ast.Program, statement ast.Statement, path string, offset int, name string) (ast.TypeRef, bool) {
	switch statement := statement.(type) {
	case *ast.LabeledStmt:
		return nestedVisibleValueType(program, statement.Statement, path, offset, name)
	case *ast.BlockStmt:
		return visibleValueTypeInBlock(program, statement, path, offset, name)
	case *ast.IfStmt:
		if spanContains(statement.Then.Span, path, offset) {
			return visibleValueTypeInBlock(program, statement.Then, path, offset, name)
		}
		if branch, ok := statement.Else.(*ast.BlockStmt); ok && spanContains(branch.Span, path, offset) {
			return visibleValueTypeInBlock(program, branch, path, offset, name)
		}
	case *ast.TryStmt:
		if spanContains(statement.Body.Span, path, offset) {
			return visibleValueTypeInBlock(program, statement.Body, path, offset, name)
		}
		for _, clause := range statement.Catches {
			if !spanContains(clause.Body.Span, path, offset) {
				continue
			}
			if clause.Name == name {
				return clause.Type, true
			}
			return visibleValueTypeInBlock(program, clause.Body, path, offset, name)
		}
		if statement.FinallyBody != nil && spanContains(statement.FinallyBody.Span, path, offset) {
			return visibleValueTypeInBlock(program, statement.FinallyBody, path, offset, name)
		}
	case *ast.WhileStmt:
		return visibleValueTypeInBlock(program, statement.Body, path, offset, name)
	case *ast.ForStmt:
		if variable, ok := statement.Initializer.(*ast.VariableDecl); ok && variable.Name == name {
			if ref, valid := variableType(program, variable); valid {
				return ref, true
			}
		}
		return visibleValueTypeInBlock(program, statement.Body, path, offset, name)
	case *ast.ForRangeStmt:
		if spanContains(statement.Body.Span, path, offset) {
			for _, binding := range statement.Bindings {
				if binding.Name == name {
					if binding.Type.IsSpecified() {
						return binding.Type, true
					}
					return binding.ResolvedType, true
				}
			}
			return visibleValueTypeInBlock(program, statement.Body, path, offset, name)
		}
	case *ast.SelectStmt:
		for index := range statement.Cases {
			clause := &statement.Cases[index]
			if spanContains(clause.Body.Span, path, offset) {
				if clause.Declare {
					for _, binding := range clause.Bindings {
						if binding.Name == name {
							return binding.ResolvedType, true
						}
					}
				}
				return visibleValueTypeInBlock(program, clause.Body, path, offset, name)
			}
		}
	case *ast.ValueSwitchStmt:
		for index := range statement.Cases {
			if spanContains(statement.Cases[index].Body.Span, path, offset) {
				return visibleValueTypeInBlock(program, statement.Cases[index].Body, path, offset, name)
			}
		}
	case *ast.TypeSwitchStmt:
		for index := range statement.Cases {
			clause := &statement.Cases[index]
			if !spanContains(clause.Body.Span, path, offset) {
				continue
			}
			if ref := clause.BindingType(); clause.Name == name && ref.IsSpecified() {
				return ref, true
			}
			return visibleValueTypeInBlock(program, clause.Body, path, offset, name)
		}
	}
	return ast.TypeRef{}, false
}

func collectTypeMemberCompletions(program *ast.Program, ref ast.TypeRef, owner string, static bool, seen map[string]bool, add func(completionItem)) {
	if ref.BuiltinRegex {
		if !static {
			for _, method := range ast.RegexMethods() {
				add(completionItem{Label: method.Name, Kind: 2, Detail: regexMethodDetail(method), SortText: "0_" + method.Name})
			}
		}
		return
	}
	if ref.TypeParameter {
		if !static {
			for _, method := range program.TypeParameterMethods[ref.ResolvedDeclaration] {
				kind := 2
				if !method.Type.IsFunction() {
					kind = 10
				}
				add(completionItem{Label: method.Name, Kind: kind, Detail: method.Name + ": " + formatTypeRef(method.Type), SortText: "0_" + method.Name})
			}
		}
		return
	}
	if ref.GoInterface {
		if !static {
			methods := ref.ResolvedInterfaceMethods
			if methods == nil {
				methods = ref.ObjectFields
			}
			for _, method := range methods {
				if method.GoEmbedded {
					continue
				}
				if accessor, name, property := strings.Cut(method.Name, " "); property {
					var value *ast.TypeRef
					switch accessor {
					case "get":
						value = method.Type.Return
					case "set":
						if len(method.Type.Parameters) == 1 {
							value = &method.Type.Parameters[0]
						}
					}
					if value != nil {
						add(completionItem{Label: name, Kind: 10, Detail: name + ": " + formatTypeRef(*value), SortText: "0_" + name})
						continue
					}
				}
				add(completionItem{Label: method.Name, Kind: 2, Detail: method.Name + ": " + formatTypeRef(method.Type), SortText: "0_" + method.Name})
			}
		}
		return
	}
	if ref.Nullable {
		ref.Nullable = false
	}
	if ref.IsPointer() && ref.Pointee != nil {
		ref = *ref.Pointee
	}
	if ref.IsObject() {
		if static {
			return
		}
		for _, field := range ref.ObjectFields {
			add(completionItem{Label: field.Name, Kind: 5, Detail: field.Name + ": " + formatTypeRef(field.Type), SortText: "0_" + field.Name})
		}
		return
	}
	if ref.Name == "Exception" {
		if !static {
			add(completionItem{Label: "message", Kind: 5, Detail: "public message: bstring", SortText: "0_message"})
			add(completionItem{Label: "error", Kind: 2, Detail: "public function error(): bstring", SortText: "0_error"})
		}
		return
	}
	if ast.IsDecoratorContextTypeName(ref.Name) {
		if !static {
			for _, field := range ast.DecoratorContextFields() {
				add(completionItem{Label: field.Name, Kind: 5, Detail: field.Name + ": " + formatTypeRef(field.Type), SortText: "0_" + field.Name})
			}
		}
		return
	}
	if ref.Name == ast.DecoratorValueTypeName {
		if !static {
			for _, field := range ast.DecoratorValueFields() {
				add(completionItem{Label: field.Name, Kind: 5, Detail: field.Name + ": " + formatTypeRef(field.Type), SortText: "0_" + field.Name})
			}
		}
		return
	}
	if ref.Name == "error" {
		if !static {
			add(completionItem{Label: "Error", Kind: 2, Detail: "function Error(): bstring", SortText: "0_Error"})
		}
		return
	}
	if ref.Name == "" || seen[ref.Name] {
		return
	}
	seen[ref.Name] = true
	declaration := sourceTypeDeclaration(program, ref)
	switch declaration := declaration.(type) {
	case *ast.ClassDecl:
		bindings := genericClassTypeRefBindings(declaration, ref)
		if declaration.Base != nil {
			base := substituteTypeRefParameters(*declaration.Base, bindings)
			collectTypeMemberCompletions(program, base, owner, static, seen, add)
		}
		for _, field := range declaration.Fields {
			if field.Static == static && memberVisible(program, owner, declaration.Name, field.Visibility) {
				fieldType := substituteTypeRefParameters(field.Type, bindings)
				if field.Static {
					fieldType = field.Type
				}
				prefix := visibilityName(field.Visibility) + " "
				if field.Static {
					prefix += "static "
				}
				kind := 5
				if field.Constant {
					prefix += "const "
					kind = 21
				}
				add(completionItem{Label: field.Name, Kind: kind, Detail: prefix + field.Name + ": " + formatTypeRef(fieldType), SortText: "0_" + field.Name})
			}
		}
		if declaration.Constructor != nil {
			for _, parameter := range declaration.Constructor.Parameters {
				if parameter.IsField && !static && memberVisible(program, owner, declaration.Name, parameter.Visibility) {
					parameterType := substituteTypeRefParameters(parameter.Type, bindings)
					add(completionItem{Label: parameter.Name, Kind: 5, Detail: visibilityName(parameter.Visibility) + " " + parameter.Name + ": " + formatTypeRef(parameterType), SortText: "0_" + parameter.Name})
				}
			}
		}
		for _, method := range declaration.Methods {
			if method.Static != static || !memberVisible(program, owner, declaration.Name, method.Visibility) {
				continue
			}
			methodBindings := bindings
			if method.Static && method.Accessor != "" {
				methodBindings = nil
			}
			parameters := append([]ast.Parameter(nil), method.Parameters...)
			for index := range parameters {
				parameters[index].Type = substituteTypeRefParameters(parameters[index].Type, methodBindings)
			}
			result := substituteTypeRefParameters(method.ReturnType, methodBindings)
			if method.Accessor != "" {
				if method.Accessor == "set" && len(parameters) == 1 {
					result = parameters[0].Type
				}
				prefix := visibilityName(method.Visibility) + " "
				if method.Static {
					prefix += "static "
				}
				add(completionItem{Label: method.Name, Kind: 10, Detail: prefix + method.Accessor + " " + method.Name + ": " + formatTypeRef(result), SortText: "0_" + method.Name})
				continue
			}
			add(completionItem{Label: method.Name, Kind: 2, Detail: visibilityName(method.Visibility) + " " + methodDetail(method, parameters, result), SortText: "0_" + method.Name})
		}
	case *ast.StructDecl:
		if static {
			return
		}
		bindings := genericStructTypeRefBindings(declaration, ref)
		for _, member := range declaration.PromotedMembers {
			if member.Visibility != ast.Public && !samePath(ref.Span.Path, member.Declaration.Path) {
				continue
			}
			kind := 5
			if member.Method {
				kind = 2
			}
			memberType := substituteTypeRefParameters(member.Type, bindings)
			add(completionItem{Label: member.Name, Kind: kind, Detail: member.Name + ": " + formatTypeRef(memberType), SortText: "0_" + member.Name})
		}
		for _, field := range declaration.Fields {
			if memberVisible(program, owner, declaration.Name, field.Visibility) {
				fieldType := substituteTypeRefParameters(field.Type, bindings)
				add(completionItem{Label: field.Name, Kind: 5, Detail: visibilityName(field.Visibility) + " " + field.Name + ": " + formatTypeRef(fieldType), SortText: "0_" + field.Name})
			}
		}
		for _, method := range declaration.Methods {
			if memberVisible(program, owner, declaration.Name, method.Visibility) {
				parameters := append([]ast.Parameter(nil), method.Parameters...)
				for index := range parameters {
					parameters[index].Type = substituteTypeRefParameters(parameters[index].Type, bindings)
				}
				result := substituteTypeRefParameters(method.ReturnType, bindings)
				add(completionItem{Label: method.Name, Kind: 2, Detail: visibilityName(method.Visibility) + " " + methodDetail(method, parameters, result), SortText: "0_" + method.Name})
			}
		}
		for _, candidate := range program.Declarations {
			method, ok := candidate.(*ast.MethodDecl)
			if !ok || !method.External {
				continue
			}
			receiver := method.ReceiverType
			if receiver.IsPointer() && receiver.Pointee != nil {
				receiver = *receiver.Pointee
			}
			if receiver.Name == declaration.Name && memberVisible(program, owner, declaration.Name, method.Visibility) {
				methodBindings := externalReceiverTypeRefBindings(receiver, ref)
				parameters := append([]ast.Parameter(nil), method.Parameters...)
				for index := range parameters {
					parameters[index].Type = substituteTypeRefParameters(parameters[index].Type, methodBindings)
				}
				result := substituteTypeRefParameters(method.ReturnType, methodBindings)
				add(completionItem{Label: method.Name, Kind: 2, Detail: visibilityName(method.Visibility) + " " + functionDetail(method.Name, parameters, result), SortText: "0_" + method.Name})
			}
		}
	case *ast.TypeDecl:
		if declaration.Alias {
			bindings := genericAliasTypeRefBindings(declaration, ref)
			underlying := substituteTypeRefParameters(declaration.Underlying, bindings)
			collectTypeMemberCompletions(program, underlying, owner, static, seen, add)
			return
		}
		if static {
			return
		}
		collectDefinedStructFieldCompletions(program, declaration, ref, owner, add)
		for _, candidate := range program.Declarations {
			method, ok := candidate.(*ast.MethodDecl)
			if !ok || !method.External {
				continue
			}
			receiver := method.ReceiverType
			if receiver.IsPointer() && receiver.Pointee != nil {
				receiver = *receiver.Pointee
			}
			if receiver.Name == declaration.Name && memberVisible(program, owner, declaration.Name, method.Visibility) {
				methodBindings := externalReceiverTypeRefBindings(receiver, ref)
				parameters := append([]ast.Parameter(nil), method.Parameters...)
				for index := range parameters {
					parameters[index].Type = substituteTypeRefParameters(parameters[index].Type, methodBindings)
				}
				result := substituteTypeRefParameters(method.ReturnType, methodBindings)
				add(completionItem{Label: method.Name, Kind: 2, Detail: visibilityName(method.Visibility) + " " + functionDetail(method.Name, parameters, result), SortText: "0_" + method.Name})
			}
		}
	case *ast.EnumDecl:
		if static {
			for _, member := range declaration.Members {
				add(completionItem{Label: member.Name, Kind: 20, Detail: declaration.Name + "." + member.Name, SortText: "0_" + member.Name})
			}
			return
		}
		for _, candidate := range program.Declarations {
			method, ok := candidate.(*ast.MethodDecl)
			if !ok || !method.External {
				continue
			}
			receiver := method.ReceiverType
			if receiver.IsPointer() && receiver.Pointee != nil {
				receiver = *receiver.Pointee
			}
			if receiver.Name == declaration.Name && memberVisible(program, owner, declaration.Name, method.Visibility) {
				parameters := append([]ast.Parameter(nil), method.Parameters...)
				add(completionItem{Label: method.Name, Kind: 2, Detail: visibilityName(method.Visibility) + " " + functionDetail(method.Name, parameters, method.ReturnType), SortText: "0_" + method.Name})
			}
		}
	case *ast.InterfaceDecl:
		if static {
			return
		}
		bindings := genericInterfaceTypeRefBindings(declaration, ref)
		methods := append(append([]ast.InterfaceMethod(nil), declaration.Methods...), declaration.InheritedGoMethods...)
		for _, method := range methods {
			parameters := append([]ast.Parameter(nil), method.Parameters...)
			for index := range parameters {
				parameters[index].Type = substituteTypeRefParameters(parameters[index].Type, bindings)
			}
			result := substituteTypeRefParameters(method.ReturnType, bindings)
			if method.Accessor != "" {
				if method.Accessor == "set" && len(parameters) == 1 {
					result = parameters[0].Type
				}
				add(completionItem{Label: method.Name, Kind: 10, Detail: method.Accessor + " " + method.Name + ": " + formatTypeRef(result), SortText: "0_" + method.Name})
				continue
			}
			add(completionItem{Label: method.Name, Kind: 2, Detail: functionDetail(method.Name, parameters, result), SortText: "0_" + method.Name})
		}
		for _, base := range declaration.Bases {
			collectTypeMemberCompletions(program, substituteTypeRefParameters(base, bindings), owner, false, seen, add)
		}
	}
}

func collectDefinedStructFieldCompletions(program *ast.Program, declaration *ast.TypeDecl, instantiated ast.TypeRef, owner string, add func(completionItem)) {
	seen := map[*ast.TypeDecl]bool{}
	currentDeclaration := declaration
	currentType := instantiated
	for currentDeclaration != nil && !seen[currentDeclaration] {
		seen[currentDeclaration] = true
		bindings := genericAliasTypeRefBindings(currentDeclaration, currentType)
		underlying := substituteTypeRefParameters(currentDeclaration.Underlying, bindings)
		switch next := sourceTypeDeclaration(program, underlying).(type) {
		case *ast.TypeDecl:
			if next.Alias {
				return
			}
			currentDeclaration = next
			currentType = underlying
		case *ast.StructDecl:
			structBindings := genericStructTypeRefBindings(next, underlying)
			for _, field := range next.Fields {
				if !memberVisible(program, owner, next.Name, field.Visibility) {
					continue
				}
				fieldType := substituteTypeRefParameters(field.Type, structBindings)
				add(completionItem{Label: field.Name, Kind: 5, Detail: visibilityName(field.Visibility) + " " + field.Name + ": " + formatTypeRef(fieldType), SortText: "0_" + field.Name})
			}
			return
		default:
			return
		}
	}
}

func externalReceiverTypeRefBindings(receiver ast.TypeRef, selected ast.TypeRef) map[string]ast.TypeRef {
	bindings := map[string]ast.TypeRef{}
	for index, argument := range receiver.GenericArguments {
		if index >= len(selected.GenericArguments) || argument.Name == "" || argument.Qualifier != "" {
			continue
		}
		bindings[argument.Name] = selected.GenericArguments[index]
	}
	return bindings
}

func genericStructTypeRefBindings(declaration *ast.StructDecl, instantiated ast.TypeRef) map[string]ast.TypeRef {
	if len(declaration.TypeParameters) == 0 || len(declaration.TypeParameters) != len(instantiated.GenericArguments) {
		return nil
	}
	bindings := make(map[string]ast.TypeRef, len(declaration.TypeParameters))
	for index, parameter := range declaration.TypeParameters {
		bindings[parameter.Name] = instantiated.GenericArguments[index]
	}
	return bindings
}

func genericClassTypeRefBindings(declaration *ast.ClassDecl, instantiated ast.TypeRef) map[string]ast.TypeRef {
	if len(declaration.TypeParameters) == 0 || len(declaration.TypeParameters) != len(instantiated.GenericArguments) {
		return nil
	}
	bindings := make(map[string]ast.TypeRef, len(declaration.TypeParameters))
	for index, parameter := range declaration.TypeParameters {
		bindings[parameter.Name] = instantiated.GenericArguments[index]
	}
	return bindings
}

func genericInterfaceTypeRefBindings(declaration *ast.InterfaceDecl, instantiated ast.TypeRef) map[string]ast.TypeRef {
	if len(declaration.TypeParameters) == 0 || len(declaration.TypeParameters) != len(instantiated.GenericArguments) {
		return nil
	}
	bindings := make(map[string]ast.TypeRef, len(declaration.TypeParameters))
	for index, parameter := range declaration.TypeParameters {
		bindings[parameter.Name] = instantiated.GenericArguments[index]
	}
	return bindings
}

func genericAliasTypeRefBindings(declaration *ast.TypeDecl, instantiated ast.TypeRef) map[string]ast.TypeRef {
	if len(declaration.TypeParameters) == 0 || len(declaration.TypeParameters) != len(instantiated.GenericArguments) {
		return nil
	}
	bindings := make(map[string]ast.TypeRef, len(declaration.TypeParameters))
	for index, parameter := range declaration.TypeParameters {
		bindings[parameter.Name] = instantiated.GenericArguments[index]
	}
	return bindings
}

func substituteTypeRefParameters(ref ast.TypeRef, bindings map[string]ast.TypeRef) ast.TypeRef {
	if ref.Qualifier == "" && !ref.IsArray() && !ref.IsPointer() && !ref.IsFunction() && !ref.IsObject() && len(ref.GenericArguments) == 0 {
		if replacement, ok := bindings[ref.Name]; ok {
			return replacement
		}
	}
	result := ref
	if ref.LoweredType != nil {
		lowered := substituteTypeRefParameters(*ref.LoweredType, bindings)
		result.LoweredType = &lowered
	}
	result.GenericArguments = append([]ast.TypeRef(nil), ref.GenericArguments...)
	for index := range result.GenericArguments {
		result.GenericArguments[index] = substituteTypeRefParameters(result.GenericArguments[index], bindings)
	}
	if ref.Element != nil {
		element := substituteTypeRefParameters(*ref.Element, bindings)
		result.Element = &element
	}
	if ref.Pointee != nil {
		pointee := substituteTypeRefParameters(*ref.Pointee, bindings)
		result.Pointee = &pointee
	}
	result.Parameters = append([]ast.TypeRef(nil), ref.Parameters...)
	for index := range result.Parameters {
		result.Parameters[index] = substituteTypeRefParameters(result.Parameters[index], bindings)
	}
	if ref.Return != nil {
		returnType := substituteTypeRefParameters(*ref.Return, bindings)
		result.Return = &returnType
	}
	result.ObjectFields = append([]ast.ObjectTypeField(nil), ref.ObjectFields...)
	result.GoResults = append([]ast.TypeRef(nil), ref.GoResults...)
	for i := range result.GoResults {
		result.GoResults[i] = substituteTypeRefParameters(result.GoResults[i], bindings)
	}
	for index := range result.ObjectFields {
		result.ObjectFields[index].Type = substituteTypeRefParameters(result.ObjectFields[index].Type, bindings)
	}
	result.ResolvedInterfaceMethods = append([]ast.ObjectTypeField(nil), ref.ResolvedInterfaceMethods...)
	for index := range result.ResolvedInterfaceMethods {
		result.ResolvedInterfaceMethods[index].Type = substituteTypeRefParameters(result.ResolvedInterfaceMethods[index].Type, bindings)
	}
	return result
}

func sourceNamedType(program *ast.Program, name string) ast.Declaration {
	for _, declaration := range program.Declarations {
		switch declaration := declaration.(type) {
		case *ast.ClassDecl:
			if declaration.Name == name {
				return declaration
			}
		case *ast.StructDecl:
			if declaration.Name == name {
				return declaration
			}
		case *ast.InterfaceDecl:
			if declaration.Name == name {
				return declaration
			}
		case *ast.TypeDecl:
			if declaration.Name == name {
				return declaration
			}
		case *ast.EnumDecl:
			if declaration.Name == name {
				return declaration
			}
		}
	}
	return nil
}

func sourceTypeDeclaration(program *ast.Program, ref ast.TypeRef) ast.Declaration {
	if ref.ResolvedDeclaration.Path != "" {
		for _, declaration := range program.Declarations {
			matched := false
			switch declaration := declaration.(type) {
			case *ast.ClassDecl:
				matched = sameSourceSpan(ref.ResolvedDeclaration, declaration.NameSpan)
			case *ast.StructDecl:
				matched = sameSourceSpan(ref.ResolvedDeclaration, declaration.NameSpan)
			case *ast.InterfaceDecl:
				matched = sameSourceSpan(ref.ResolvedDeclaration, declaration.NameSpan)
			case *ast.TypeDecl:
				matched = sameSourceSpan(ref.ResolvedDeclaration, declaration.NameSpan)
			case *ast.EnumDecl:
				matched = sameSourceSpan(ref.ResolvedDeclaration, declaration.NameSpan)
			default:
				continue
			}
			if matched {
				return declaration
			}
		}
	}
	if ref.Span.Path != "" {
		return sourceVisibleNamedType(program, ref.Span.Path, ref.Name)
	}
	return sourceNamedType(program, ref.Name)
}

func typeRefForDeclaration(declaration ast.Declaration) ast.TypeRef {
	switch declaration := declaration.(type) {
	case *ast.ClassDecl:
		return ast.TypeRef{Name: declaration.Name, ResolvedDeclaration: declaration.NameSpan, Span: declaration.NameSpan}
	case *ast.StructDecl:
		return ast.TypeRef{Name: declaration.Name, ResolvedDeclaration: declaration.NameSpan, Span: declaration.NameSpan}
	case *ast.InterfaceDecl:
		return ast.TypeRef{Name: declaration.Name, ResolvedDeclaration: declaration.NameSpan, Span: declaration.NameSpan}
	case *ast.TypeDecl:
		return ast.TypeRef{Name: declaration.Name, ResolvedDeclaration: declaration.NameSpan, Span: declaration.NameSpan, NativeNamed: !declaration.Alias}
	case *ast.EnumDecl:
		return ast.TypeRef{Name: declaration.Name, ResolvedDeclaration: declaration.NameSpan, Span: declaration.NameSpan, NativeNamed: true}
	default:
		return ast.TypeRef{}
	}
}

func sourceVisibleNamedType(program *ast.Program, path, name string) ast.Declaration {
	for _, declaration := range program.Declarations {
		if samePath(declaration.GetSpan().Path, path) {
			switch declaration := declaration.(type) {
			case *ast.ClassDecl:
				if declaration.Name == name {
					return declaration
				}
			case *ast.StructDecl:
				if declaration.Name == name {
					return declaration
				}
			case *ast.InterfaceDecl:
				if declaration.Name == name {
					return declaration
				}
			case *ast.TypeDecl:
				if declaration.Name == name {
					return declaration
				}
			case *ast.EnumDecl:
				if declaration.Name == name {
					return declaration
				}
			}
		}
	}
	for _, imported := range program.Imports {
		if imported.Go || !samePath(imported.Span.Path, path) {
			continue
		}
		for index, importedName := range imported.Names {
			if imported.BindingName(index) != name {
				continue
			}
			name = importedName
			explicit := false
			for _, exported := range program.Exports {
				if !samePath(exported.Span.Path, imported.ResolvedPath) {
					continue
				}
				explicit = true
				for _, selected := range exported.Names {
					if selected.PublicName() == name && selected.ResolvedDeclaration.Path != "" {
						return sourceTypeDeclaration(program, ast.TypeRef{ResolvedDeclaration: selected.ResolvedDeclaration})
					}
				}
			}
			if explicit {
				return nil
			}
			for _, declaration := range program.Declarations {
				if samePath(declaration.GetSpan().Path, imported.ResolvedPath) {
					switch declaration := declaration.(type) {
					case *ast.ClassDecl:
						if declaration.Name == name {
							return declaration
						}
					case *ast.StructDecl:
						if declaration.Name == name {
							return declaration
						}
					case *ast.InterfaceDecl:
						if declaration.Name == name {
							return declaration
						}
					case *ast.TypeDecl:
						if declaration.Name == name {
							return declaration
						}
					case *ast.EnumDecl:
						if declaration.Name == name {
							return declaration
						}
					}
				}
			}
		}
	}
	return nil
}

func memberVisible(program *ast.Program, current, declaring string, visibility ast.Visibility) bool {
	switch visibility {
	case ast.Public:
		return true
	case ast.Private:
		return current == declaring
	case ast.Protected:
		return current == declaring || sourceClassExtends(program, current, declaring, map[string]bool{})
	default:
		return false
	}
}

func sourceClassExtends(program *ast.Program, className, baseName string, seen map[string]bool) bool {
	if className == "" || className == baseName || seen[className] {
		return className == baseName
	}
	seen[className] = true
	declaration, ok := sourceNamedType(program, className).(*ast.ClassDecl)
	if !ok || declaration.Base == nil {
		return false
	}
	return declaration.Base.Name == baseName || sourceClassExtends(program, declaration.Base.Name, baseName, seen)
}

func visibilityName(visibility ast.Visibility) string {
	switch visibility {
	case ast.Public:
		return "public"
	case ast.Protected:
		return "protected"
	default:
		return "private"
	}
}

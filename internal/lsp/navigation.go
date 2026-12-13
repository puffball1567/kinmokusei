package lsp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/lexer"
	"github.com/puffball1567/kinmokusei/internal/source"
	"github.com/puffball1567/kinmokusei/internal/token"
)

type textDocumentPositionParams struct {
	TextDocument struct {
		URI string `json:"uri"`
	} `json:"textDocument"`
	Position position `json:"position"`
}

type declarationInfo struct {
	Name      string
	Detail    string
	Kind      int
	Span      source.Span
	Selection source.Span
	Children  []declarationInfo
}

type documentSymbol struct {
	Name           string           `json:"name"`
	Detail         string           `json:"detail,omitempty"`
	Kind           int              `json:"kind"`
	Range          protocolRange    `json:"range"`
	SelectionRange protocolRange    `json:"selectionRange"`
	Children       []documentSymbol `json:"children,omitempty"`
}

func (s *Server) hover(id json.RawMessage, raw json.RawMessage) error {
	doc, offset, ok := s.navigationParams(raw)
	if !ok {
		return s.writeResponse(response{JSONRPC: "2.0", ID: id, Result: json.RawMessage("null")})
	}
	analysis := s.analyzeNavigation(doc)
	program := analysis.Program
	if reference, found := goReferenceAt(program, doc, offset); found {
		symbol := analysis.GoSymbol(reference)
		value := "```go\n" + symbol.Detail + "\n```"
		if symbol.Documentation != "" {
			value += "\n\n" + symbol.Documentation
		}
		result := map[string]any{
			"contents": map[string]any{"kind": "markdown", "value": value},
			"range":    s.protocolRangeFor(doc.Path, identifierSpanAt(doc, offset, identifierAt(doc, offset))),
		}
		return s.writeResponse(response{JSONRPC: "2.0", ID: id, Result: result})
	}
	if detail, builtin := builtinHover(program, doc, offset); builtin {
		result := map[string]any{
			"contents": map[string]any{"kind": "markdown", "value": "```kinmokusei\n" + detail + "\n```"},
			"range":    s.protocolRangeFor(doc.Path, identifierSpanAt(doc, offset, identifierAt(doc, offset))),
		}
		return s.writeResponse(response{JSONRPC: "2.0", ID: id, Result: result})
	}
	declaration, found := s.declarationAtProgram(doc, offset, program)
	if !found {
		return s.writeResponse(response{JSONRPC: "2.0", ID: id, Result: json.RawMessage("null")})
	}
	result := map[string]any{
		"contents": map[string]any{"kind": "markdown", "value": "```kinmokusei\n" + declaration.Detail + "\n```"},
		"range":    s.protocolRangeFor(doc.Path, identifierSpanAt(doc, offset, identifierAt(doc, offset))),
	}
	return s.writeResponse(response{JSONRPC: "2.0", ID: id, Result: result})
}

func builtinHover(program *ast.Program, doc document, offset int) (string, bool) {
	name := identifierAt(doc, offset)
	if name == "Exception" {
		return "class Exception {\n  public message: bstring;\n  public function error(): bstring;\n}", true
	}
	if ast.IsDecoratorContextTypeName(name) {
		lines := []string{"type " + name + " = {"}
		for _, field := range ast.DecoratorContextFields() {
			lines = append(lines, "  "+field.Name+": "+formatTypeRef(field.Type)+";")
		}
		return strings.Join(append(lines, "}"), "\n"), true
	}
	if name == ast.DecoratorValueTypeName {
		lines := []string{"type " + name + " = {"}
		for _, field := range ast.DecoratorValueFields() {
			lines = append(lines, "  "+field.Name+": "+formatTypeRef(field.Type)+";")
		}
		return strings.Join(append(lines, "}"), "\n"), true
	}
	var detail string
	visitProgramExpressions(program, func(expression ast.Expression) {
		if detail != "" {
			return
		}
		member, ok := expression.(*ast.MemberExpr)
		if !ok || !samePath(member.NameSpan.Path, doc.Path) || offset < member.NameSpan.Start.Offset || offset > member.NameSpan.End.Offset {
			return
		}
		// Built-in members deliberately have no source declaration. User-defined
		// members with the same generated Go name always carry a declaration span.
		if member.ResolvedDeclaration.Path != "" {
			return
		}
		ref, found := expressionCompletionType(program, member.Object)
		if receiver, ok := member.Object.(*ast.IdentifierExpr); ok {
			ref, found = visibleValueType(program, doc.Path, member.NameSpan.Start.Offset, receiver.Name)
		}
		if found && ref.BuiltinRegex {
			for _, method := range ast.RegexMethods() {
				if member.Name == method.Name {
					detail = regexMethodDetail(method)
					return
				}
			}
		}
		if receiver, ok := member.Object.(*ast.IdentifierExpr); ok {
			if ref, found := visibleValueType(program, doc.Path, member.NameSpan.Start.Offset, receiver.Name); found && ast.IsDecoratorBuiltinObjectTypeName(ref.Name) {
				fields := ast.DecoratorContextFields()
				if ref.Name == ast.DecoratorValueTypeName {
					fields = ast.DecoratorValueFields()
				}
				for _, field := range fields {
					if member.Name == field.Name {
						detail = field.Name + ": " + formatTypeRef(field.Type)
						return
					}
				}
			}
		}
		switch member.ResolvedName {
		case "Message":
			detail = "public message: bstring"
		case "Error":
			detail = "public function error(): bstring"
		}
	})
	return detail, detail != ""
}

func regexMethodDetail(method ast.RegexMethod) string {
	signature := method.Signature
	parameters := make([]string, len(signature.ParameterTypes))
	for i, parameter := range signature.ParameterTypes {
		parameters[i] = signature.ParameterNames[i] + ": " + parameter
	}
	return method.Name + "(" + strings.Join(parameters, ", ") + "): " + signature.Result
}

func (s *Server) definition(id json.RawMessage, raw json.RawMessage) error {
	doc, offset, ok := s.navigationParams(raw)
	if !ok {
		return s.writeResponse(response{JSONRPC: "2.0", ID: id, Result: json.RawMessage("null")})
	}
	analysis := s.analyzeNavigation(doc)
	program := analysis.Program
	if reference, found := goReferenceAt(program, doc, offset); found {
		span := analysis.GoSymbol(reference).Declaration
		if span.Path == "" {
			return s.writeResponse(response{JSONRPC: "2.0", ID: id, Result: json.RawMessage("null")})
		}
		absolute, err := filepath.Abs(span.Path)
		if err != nil {
			return s.writeResponse(response{JSONRPC: "2.0", ID: id, Result: json.RawMessage("null")})
		}
		result := map[string]any{"uri": pathURI(absolute), "range": s.protocolRangeFor(span.Path, span)}
		return s.writeResponse(response{JSONRPC: "2.0", ID: id, Result: result})
	}
	if _, builtin := builtinHover(program, doc, offset); builtin {
		// Compiler-provided declarations have no source file to navigate to.
		return s.writeResponse(response{JSONRPC: "2.0", ID: id, Result: json.RawMessage("null")})
	}
	declaration, found := s.declarationAtProgram(doc, offset, program)
	if !found {
		return s.writeResponse(response{JSONRPC: "2.0", ID: id, Result: json.RawMessage("null")})
	}
	absolute, err := filepath.Abs(declaration.Selection.Path)
	if err != nil {
		return s.writeResponse(response{JSONRPC: "2.0", ID: id, Result: json.RawMessage("null")})
	}
	result := map[string]any{"uri": pathURI(filepath.Clean(absolute)), "range": s.protocolRangeFor(declaration.Selection.Path, declaration.Selection)}
	return s.writeResponse(response{JSONRPC: "2.0", ID: id, Result: result})
}

func (s *Server) documentSymbols(id json.RawMessage, raw json.RawMessage) error {
	var params struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
	}
	if err := json.Unmarshal(raw, &params); err != nil {
		return s.writeResponse(response{JSONRPC: "2.0", ID: id, Result: []documentSymbol{}})
	}
	doc, ok := s.documents[params.TextDocument.URI]
	if !ok {
		return s.writeResponse(response{JSONRPC: "2.0", ID: id, Result: []documentSymbol{}})
	}
	declarations := collectDeclarations(s.analyze(doc))
	result := make([]documentSymbol, 0, len(declarations))
	for _, declaration := range declarations {
		if samePath(declaration.Span.Path, doc.Path) {
			result = append(result, s.toDocumentSymbol(declaration))
		}
	}
	return s.writeResponse(response{JSONRPC: "2.0", ID: id, Result: result})
}

func (s *Server) toDocumentSymbol(declaration declarationInfo) documentSymbol {
	result := documentSymbol{
		Name: declaration.Name, Detail: declaration.Detail, Kind: declaration.Kind,
		Range:          s.protocolRangeFor(declaration.Span.Path, declaration.Span),
		SelectionRange: s.protocolRangeFor(declaration.Selection.Path, declaration.Selection),
	}
	for _, child := range declaration.Children {
		result.Children = append(result.Children, s.toDocumentSymbol(child))
	}
	return result
}

func (s *Server) navigationParams(raw json.RawMessage) (document, int, bool) {
	var params textDocumentPositionParams
	if err := json.Unmarshal(raw, &params); err != nil {
		return document{}, 0, false
	}
	doc, ok := s.documents[params.TextDocument.URI]
	if !ok {
		return document{}, 0, false
	}
	offset, err := byteOffsetAtPosition(doc.Text, params.Position)
	if err != nil {
		return document{}, 0, false
	}
	return doc, offset, true
}

func (s *Server) declarationAt(doc document, offset int) (declarationInfo, bool) {
	return s.declarationAtProgram(doc, offset, s.analyze(doc))
}

func (s *Server) declarationAtProgram(doc document, offset int, program *ast.Program) (declarationInfo, bool) {
	name := identifierAt(doc, offset)
	if name == "" {
		return declarationInfo{}, false
	}
	if occurrence, ok := occurrenceAt(s.symbolOccurrences(program), doc.Path, offset); ok {
		if alias, found := s.importAliasInfo(program, occurrence.Declaration); found {
			return alias, true
		}
		if alias, found := s.exportAliasInfo(program, occurrence.Declaration); found {
			return alias, true
		}
		for _, declaration := range flattenDeclarations(collectDeclarations(program)) {
			if sameSourceSpan(declaration.Selection, occurrence.Declaration) {
				if displayName := s.sourceText(declaration.Selection); displayName != "" && displayName != declaration.Name {
					declaration.Detail = strings.Replace(declaration.Detail, declaration.Name, displayName, 1)
					declaration.Name = displayName
				}
				return declaration, true
			}
		}
		// Anonymous bound methods are declared inside a type expression, not
		// among the named declarations collected above. Checked metadata carries
		// their declaration identity and source-aware callable contract.
		for _, methods := range program.TypeParameterMethods {
			for _, method := range methods {
				if sameSourceSpan(method.Span, occurrence.Declaration) {
					return declarationInfo{Name: method.Name, Detail: method.Name + ": " + formatTypeRef(method.Type), Kind: 6, Span: method.Span, Selection: method.Span}, true
				}
			}
		}
		for _, imported := range program.Imports {
			if imported.Go {
				for i, span := range imported.NameSpans {
					if i < len(imported.Names) && sameSourceSpan(span, occurrence.Declaration) {
						return declarationInfo{Name: imported.Names[i], Detail: fmt.Sprintf("import go { %s } from %q", imported.Names[i], imported.Path), Kind: 13, Span: imported.Span, Selection: span}, true
					}
				}
			}
			if imported.Go && sameSourceSpan(imported.AliasSpan, occurrence.Declaration) {
				return declarationInfo{
					Name: imported.Alias, Detail: fmt.Sprintf("import go %s from %q", imported.Alias, imported.Path), Kind: 2,
					Span: imported.Span, Selection: imported.AliasSpan,
				}, true
			}
		}
	}
	var candidates []declarationInfo
	for _, declaration := range flattenDeclarations(collectDeclarations(program)) {
		if declaration.Name == name {
			candidates = append(candidates, declaration)
		}
	}
	if len(candidates) == 0 {
		for _, imported := range program.Imports {
			if imported.Go && imported.Alias == name {
				return declarationInfo{Name: name, Detail: fmt.Sprintf("import go %s from %q", name, imported.Path), Kind: 2, Span: imported.Span, Selection: imported.AliasSpan}, true
			}
		}
		return declarationInfo{}, false
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		leftSame := samePath(candidates[i].Selection.Path, doc.Path)
		rightSame := samePath(candidates[j].Selection.Path, doc.Path)
		if leftSame != rightSame {
			return leftSame
		}
		leftBefore := candidates[i].Selection.Start.Offset <= offset
		rightBefore := candidates[j].Selection.Start.Offset <= offset
		if leftBefore != rightBefore {
			return leftBefore
		}
		return candidates[i].Selection.Start.Offset > candidates[j].Selection.Start.Offset
	})
	return candidates[0], true
}

func (s *Server) analyze(doc document) *ast.Program {
	overlay := make(map[string]string, len(s.documents))
	for _, open := range s.documents {
		overlay[open.Path] = open.Text
	}
	result, err := s.checkDocument(doc, overlay)
	if err != nil || result.Program == nil {
		return &ast.Program{}
	}
	return result.Program
}

func collectDeclarations(program *ast.Program) []declarationInfo {
	var result []declarationInfo
	for _, declaration := range program.Declarations {
		switch declaration := declaration.(type) {
		case *ast.FunctionDecl:
			info := declarationInfo{Name: declaration.Name, Detail: functionDeclarationDetail(declaration), Kind: 12, Span: declaration.Span, Selection: declaration.NameSpan}
			for _, parameter := range declaration.TypeParameters {
				info.Children = append(info.Children, declarationInfo{Name: parameter.Name, Detail: "type parameter " + parameter.Name, Kind: 26, Span: parameter.Span, Selection: parameter.NameSpan})
			}
			for _, parameter := range declaration.Parameters {
				info.Children = append(info.Children, declarationInfo{Name: parameter.Name, Detail: parameter.Name + ": " + formatTypeRef(parameter.Type), Kind: 13, Span: parameter.Span, Selection: nameSpan(parameter.Span, parameter.Name)})
			}
			addNamedResultDeclarations(declaration.ReturnType, &info.Children)
			collectBlockDeclarations(declaration.Body, &info.Children)
			result = append(result, info)
		case *ast.MethodDecl:
			info := declarationInfo{Name: declaration.Name, Detail: methodDetail(declaration, declaration.Parameters, declaration.ReturnType), Kind: 6, Span: declaration.Span, Selection: declaration.NameSpan}
			for _, parameter := range declaration.TypeParameters {
				info.Children = append(info.Children, declarationInfo{Name: parameter.Name, Detail: "type parameter " + parameter.Name, Kind: 26, Span: parameter.Span, Selection: parameter.NameSpan})
			}
			info.Children = append(info.Children, declarationInfo{Name: declaration.ReceiverName, Detail: declaration.ReceiverName + ": " + formatTypeRef(declaration.ReceiverType), Kind: 13, Span: declaration.ReceiverNameSpan, Selection: declaration.ReceiverNameSpan})
			for _, parameter := range declaration.Parameters {
				info.Children = append(info.Children, declarationInfo{Name: parameter.Name, Detail: parameter.Name + ": " + formatTypeRef(parameter.Type), Kind: 13, Span: parameter.Span, Selection: nameSpan(parameter.Span, parameter.Name)})
			}
			addNamedResultDeclarations(declaration.ReturnType, &info.Children)
			collectBlockDeclarations(declaration.Body, &info.Children)
			result = append(result, info)
		case *ast.ClassDecl:
			detail := "class " + declaration.Name
			if declaration.Abstract {
				detail = "abstract " + detail
			}
			if len(declaration.TypeParameters) != 0 {
				detail += formatTypeParameters(declaration.TypeParameters)
			}
			info := declarationInfo{Name: declaration.Name, Detail: detail, Kind: 5, Span: declaration.Span, Selection: declaration.NameSpan}
			for _, parameter := range declaration.TypeParameters {
				info.Children = append(info.Children, declarationInfo{Name: parameter.Name, Detail: "type parameter " + parameter.Name, Kind: 26, Span: parameter.Span, Selection: parameter.NameSpan})
			}
			for _, field := range declaration.Fields {
				detail := field.Name + ": " + formatTypeRef(field.Type)
				kind := 8
				if field.Constant {
					detail = "const " + detail
					kind = 14
				}
				if field.Static {
					detail = "static " + detail
				}
				info.Children = append(info.Children, declarationInfo{Name: field.Name, Detail: detail, Kind: kind, Span: field.Span, Selection: field.NameSpan})
			}
			if declaration.Constructor != nil {
				for _, parameter := range declaration.Constructor.Parameters {
					if parameter.IsField {
						info.Children = append(info.Children, declarationInfo{Name: parameter.Name, Detail: parameter.Name + ": " + formatTypeRef(parameter.Type), Kind: 8, Span: parameter.Span, Selection: parameterNameSpan(parameter)})
					}
				}
			}
			for _, method := range declaration.Methods {
				child := declarationInfo{Name: method.Name, Detail: methodDetail(method, method.Parameters, method.ReturnType), Kind: 6, Span: method.Span, Selection: method.NameSpan}
				if method.Accessor != "" {
					child.Kind = 7
				}
				for _, parameter := range method.TypeParameters {
					child.Children = append(child.Children, declarationInfo{Name: parameter.Name, Detail: "type parameter " + parameter.Name, Kind: 26, Span: parameter.Span, Selection: parameter.NameSpan})
				}
				addNamedResultDeclarations(method.ReturnType, &child.Children)
				collectBlockDeclarations(method.Body, &child.Children)
				info.Children = append(info.Children, child)
			}
			result = append(result, info)
		case *ast.StructDecl:
			detail := "struct " + declaration.Name
			if len(declaration.TypeParameters) != 0 {
				detail += formatTypeParameters(declaration.TypeParameters)
			}
			info := declarationInfo{Name: declaration.Name, Detail: detail, Kind: 23, Span: declaration.Span, Selection: declaration.NameSpan}
			for _, parameter := range declaration.TypeParameters {
				info.Children = append(info.Children, declarationInfo{Name: parameter.Name, Detail: "type parameter " + parameter.Name, Kind: 26, Span: parameter.Span, Selection: parameter.NameSpan})
			}
			if len(declaration.Variants) > 0 {
				info.Kind, info.Detail = 10, dataEnumDetail(declaration)
				for _, v := range declaration.Variants {
					info.Children = append(info.Children, declarationInfo{Name: v.Name, Detail: variantDetail(declaration, v), Kind: 22, Span: v.Span, Selection: v.NameSpan})
				}
			} else {
				for _, field := range declaration.Fields {
					info.Children = append(info.Children, declarationInfo{Name: field.Name, Detail: field.Name + ": " + formatTypeRef(field.Type), Kind: 8, Span: field.Span, Selection: field.NameSpan})
				}
			}
			for _, method := range declaration.Methods {
				child := declarationInfo{Name: method.Name, Detail: methodDetail(method, method.Parameters, method.ReturnType), Kind: 6, Span: method.Span, Selection: method.NameSpan}
				for _, parameter := range method.TypeParameters {
					child.Children = append(child.Children, declarationInfo{Name: parameter.Name, Detail: "type parameter " + parameter.Name, Kind: 26, Span: parameter.Span, Selection: parameter.NameSpan})
				}
				addNamedResultDeclarations(method.ReturnType, &child.Children)
				collectBlockDeclarations(method.Body, &child.Children)
				info.Children = append(info.Children, child)
			}
			result = append(result, info)
		case *ast.TypeDecl:
			name := declaration.Name
			if len(declaration.TypeParameters) != 0 {
				name += formatTypeParameters(declaration.TypeParameters)
			}
			prefix := "type " + name + " = distinct "
			if declaration.Alias {
				prefix = "alias " + name + " = "
			}
			info := declarationInfo{
				Name: declaration.Name, Detail: prefix + formatTypeRef(declaration.Underlying),
				Kind: 5, Span: declaration.Span, Selection: declaration.NameSpan,
			}
			for _, parameter := range declaration.TypeParameters {
				info.Children = append(info.Children, declarationInfo{Name: parameter.Name, Detail: "type parameter " + parameter.Name, Kind: 26, Span: parameter.Span, Selection: parameter.NameSpan})
			}
			result = append(result, info)
		case *ast.EnumDecl:
			info := declarationInfo{Name: declaration.Name, Detail: "enum " + declaration.Name + ": " + formatTypeRef(declaration.Underlying), Kind: 10, Span: declaration.Span, Selection: declaration.NameSpan}
			for _, member := range declaration.Members {
				detail := declaration.Name + "." + member.Name
				if member.ResolvedValue != "" {
					detail += " = " + member.ResolvedValue
				}
				info.Children = append(info.Children, declarationInfo{Name: member.Name, Detail: detail, Kind: 22, Span: member.Span, Selection: member.NameSpan})
			}
			result = append(result, info)
		case *ast.InterfaceDecl:
			detail := formatInterfaceOrConstraint(declaration)
			kind := 11
			if declaration.Constraint {
				kind = 5
			}
			info := declarationInfo{Name: declaration.Name, Detail: detail, Kind: kind, Span: declaration.Span, Selection: declaration.NameSpan}
			for _, parameter := range declaration.TypeParameters {
				info.Children = append(info.Children, declarationInfo{Name: parameter.Name, Detail: "type parameter " + parameter.Name, Kind: 26, Span: parameter.Span, Selection: parameter.NameSpan})
			}
			for _, method := range declaration.Methods {
				detail := functionDetail(method.Name, method.Parameters, method.ReturnType)
				kind := 6
				if method.Accessor != "" {
					detail = method.Accessor + " " + strings.TrimPrefix(detail, "function ")
					kind = 7
				}
				info.Children = append(info.Children, declarationInfo{Name: method.Name, Detail: detail, Kind: kind, Span: method.Span, Selection: method.NameSpan})
			}
			result = append(result, info)
		case *ast.VariableDecl:
			kind, prefix := 13, "let "
			if declaration.Constant {
				kind, prefix = 14, "const "
			}
			detail := prefix + declaration.Name
			if declaration.Type.IsSpecified() {
				detail += ": " + formatTypeRef(declaration.Type)
			} else if declaration.FunctionBinding && declaration.ResolvedType.IsSpecified() {
				detail += ": " + formatTypeRef(declaration.ResolvedType)
			}
			result = append(result, declarationInfo{Name: declaration.Name, Detail: detail, Kind: kind, Span: declaration.Span, Selection: declaration.NameSpan})
		}
	}
	addExpressionDeclarations(program, result)
	return result
}

func collectBlockDeclarations(block *ast.BlockStmt, result *[]declarationInfo) {
	if block == nil {
		return
	}
	for _, statement := range block.Statements {
		switch statement := statement.(type) {
		case *ast.LabeledStmt:
			*result = append(*result, declarationInfo{Name: statement.Label, Detail: "label " + statement.Label, Kind: 20, Span: statement.Span, Selection: statement.LabelSpan})
			collectBlockDeclarations(&ast.BlockStmt{Statements: []ast.Statement{statement.Statement}, Span: statement.Span}, result)
		case *ast.VariableDecl:
			if statement.Name == "_" {
				continue
			}
			kind, prefix := 13, "let "
			if statement.Constant {
				kind, prefix = 14, "const "
			}
			detail := prefix + statement.Name
			if statement.Type.IsSpecified() {
				detail += ": " + formatTypeRef(statement.Type)
			} else if statement.ResolvedType.IsSpecified() && statement.ResolvedType.Name != "<invalid>" {
				detail += ": " + formatTypeRef(statement.ResolvedType)
			}
			*result = append(*result, declarationInfo{Name: statement.Name, Detail: detail, Kind: kind, Span: statement.Span, Selection: statement.NameSpan})
		case *ast.MultiVariableDecl:
			for _, binding := range statement.Bindings {
				if binding.Name != "_" {
					kind, prefix := 13, "let "
					if statement.Constant {
						kind, prefix = 14, "const "
					}
					detail := prefix + binding.Name
					if binding.ResolvedType.IsSpecified() && binding.ResolvedType.Name != "<invalid>" {
						detail += ": " + formatTypeRef(binding.ResolvedType)
					}
					*result = append(*result, declarationInfo{Name: binding.Name, Detail: detail, Kind: kind, Span: binding.Span, Selection: binding.Span})
				}
			}
		case *ast.BlockStmt:
			collectBlockDeclarations(statement, result)
		case *ast.IfStmt:
			collectBlockDeclarations(statement.Then, result)
			if statement.Else != nil {
				collectBlockDeclarations(&ast.BlockStmt{Statements: []ast.Statement{statement.Else}}, result)
			}
		case *ast.TryStmt:
			collectBlockDeclarations(statement.Body, result)
			for _, clause := range statement.Catches {
				if clause.Name != "_" {
					*result = append(*result, declarationInfo{Name: clause.Name, Detail: "catch " + clause.Name + ": " + formatTypeRef(clause.Type), Kind: 13, Span: clause.Body.Span, Selection: clause.NameSpan})
				}
				collectBlockDeclarations(clause.Body, result)
			}
			collectBlockDeclarations(statement.FinallyBody, result)
		case *ast.WhileStmt:
			collectBlockDeclarations(statement.Body, result)
		case *ast.ForStmt:
			if variable, ok := statement.Initializer.(*ast.VariableDecl); ok {
				collectBlockDeclarations(&ast.BlockStmt{Statements: []ast.Statement{variable}}, result)
			}
			collectBlockDeclarations(statement.Body, result)
		case *ast.ForRangeStmt:
			for _, binding := range statement.Bindings {
				if binding.Name == "_" {
					continue
				}
				detail := "const " + binding.Name
				if !statement.Constant {
					detail = "let " + binding.Name
				}
				if binding.Type.IsSpecified() {
					detail += ": " + formatTypeRef(binding.Type)
				} else if binding.ResolvedType.IsSpecified() {
					detail += ": " + formatTypeRef(binding.ResolvedType)
				}
				*result = append(*result, declarationInfo{Name: binding.Name, Detail: detail, Kind: 13, Span: statement.Span, Selection: binding.NameSpan})
			}
			collectBlockDeclarations(statement.Body, result)
		case *ast.SelectStmt:
			for i := range statement.Cases {
				clause := &statement.Cases[i]
				if clause.Declare {
					for _, binding := range clause.Bindings {
						if binding.Name == "_" {
							continue
						}
						detail := "const " + binding.Name
						if !clause.Constant {
							detail = "let " + binding.Name
						}
						if binding.ResolvedType.IsSpecified() {
							detail += ": " + formatTypeRef(binding.ResolvedType)
						}
						*result = append(*result, declarationInfo{Name: binding.Name, Detail: detail, Kind: 13, Span: clause.Span, Selection: binding.Span})
					}
				}
				collectBlockDeclarations(clause.Body, result)
			}
		case *ast.ValueSwitchStmt:
			for i := range statement.Cases {
				collectBlockDeclarations(statement.Cases[i].Body, result)
			}
		case *ast.TypeSwitchStmt:
			for i := range statement.Cases {
				clause := &statement.Cases[i]
				if clause.HasBinding() {
					prefix := "const "
					if !clause.Constant {
						prefix = "let "
					}
					detail := prefix + clause.Name + " as " + formatTypeRef(clause.BindingType())
					*result = append(*result, declarationInfo{Name: clause.Name, Detail: detail, Kind: 13, Span: clause.Span, Selection: clause.NameSpan})
				}
				collectBlockDeclarations(clause.Body, result)
			}
		case *ast.CallControlStmt:
			// Calls do not introduce declarations into the surrounding scope.
		case *ast.DetachStmt:
			// Detaching a task does not introduce declarations.
		case *ast.ChannelSendStmt:
			// Channel sends do not introduce declarations.
		}
	}
}

func flattenDeclarations(declarations []declarationInfo) []declarationInfo {
	var result []declarationInfo
	var visit func([]declarationInfo)
	visit = func(items []declarationInfo) {
		for _, item := range items {
			result = append(result, item)
			visit(item.Children)
		}
	}
	visit(declarations)
	return result
}

func dataEnumDetail(d *ast.StructDecl) string {
	name := "enum " + d.Name
	if len(d.TypeParameters) > 0 {
		name += formatTypeParameters(d.TypeParameters)
	}
	return name
}

func variantDetail(d *ast.StructDecl, v ast.EnumVariant) string {
	name := d.Name + "." + v.Name
	if !v.Callable {
		return name
	}
	if len(d.TypeParameters) > 0 {
		name += formatTypeParameters(d.TypeParameters)
	}
	return name + formatParameterList(d.VariantParameters(v))
}

func functionDetail(name string, parameters []ast.Parameter, result ast.TypeRef) string {
	return "function " + name + formatParameterList(parameters) + ": " + formatTypeRef(result)
}

func formatParameterList(parameters []ast.Parameter) string {
	items := make([]string, len(parameters))
	for i, parameter := range parameters {
		prefix := ""
		if parameter.Variadic {
			prefix = "..."
		}
		items[i] = prefix + parameter.Name + ": " + formatTypeRef(parameter.Type)
	}
	return "(" + strings.Join(items, ", ") + ")"
}

func functionDeclarationDetail(function *ast.FunctionDecl) string {
	name := function.Name
	if len(function.TypeParameters) != 0 {
		name += formatTypeParameters(function.TypeParameters)
	}
	return functionDetail(name, function.Parameters, function.ReturnType)
}

func methodDetail(method *ast.MethodDecl, parameters []ast.Parameter, result ast.TypeRef) string {
	if method.Accessor != "" {
		detail := method.Accessor + " " + strings.TrimPrefix(functionDetail(method.Name, parameters, result), "function ")
		if method.Abstract {
			detail = "abstract " + detail
		}
		if method.Static {
			detail = "static " + detail
		}
		return detail
	}
	name := method.Name
	if !method.External && len(method.TypeParameters) != 0 {
		name += formatTypeParameters(method.TypeParameters)
	}
	detail := functionDetail(name, parameters, result)
	if method.Abstract {
		detail = "abstract " + detail
	}
	return detail
}

func formatTypeParameters(parameters []ast.TypeParameter) string {
	items := make([]string, len(parameters))
	for index, parameter := range parameters {
		items[index] = parameter.Name
		if parameter.Constraint != nil {
			items[index] += " extends " + formatTypeRef(*parameter.Constraint)
		}
	}
	return "<" + strings.Join(items, ", ") + ">"
}

func formatInterfaceOrConstraint(declaration *ast.InterfaceDecl) string {
	if !declaration.Constraint {
		detail := "interface " + declaration.Name
		if len(declaration.TypeParameters) != 0 {
			detail += formatTypeParameters(declaration.TypeParameters)
		}
		if len(declaration.Bases) != 0 {
			bases := make([]string, len(declaration.Bases))
			for index, base := range declaration.Bases {
				bases[index] = formatTypeRef(base)
			}
			detail += " extends " + strings.Join(bases, ", ")
		}
		return detail
	}
	terms := make([]string, len(declaration.Terms))
	for index, term := range declaration.Terms {
		prefix := ""
		if term.Underlying {
			prefix = "~"
		}
		terms[index] = prefix + formatTypeRef(term.Type)
	}
	name := declaration.Name
	if len(declaration.TypeParameters) != 0 {
		name += formatTypeParameters(declaration.TypeParameters)
	}
	separator := " | "
	if declaration.Intersection {
		separator = " & "
	}
	return "constraint " + name + " = " + strings.Join(terms, separator)
}

func formatTypeRef(ref ast.TypeRef) string {
	if len(ref.NamedResults) != 0 {
		results := make([]string, len(ref.NamedResults))
		for i, binding := range ref.NamedResults {
			results[i] = binding.Name + ": " + formatTypeRef(ref.NamedResultType(i))
		}
		return "(" + strings.Join(results, ", ") + ")"
	}
	if ref.GoInterface {
		methods := make([]string, len(ref.ObjectFields))
		for i, method := range ref.ObjectFields {
			methods[i] = formatTypeRef(method.Type)
			if !method.GoEmbedded {
				methods[i] = method.Name + ": " + methods[i]
			}
		}
		return "interface { " + strings.Join(methods, "; ") + " }"
	}
	if len(ref.GoResults) != 0 {
		results := make([]string, len(ref.GoResults))
		for i, result := range ref.GoResults {
			results[i] = formatTypeRef(result)
		}
		return "(" + strings.Join(results, ", ") + ")"
	}
	if ref.Nullable {
		ref.Nullable = false
		return formatTypeRef(ref) + " | null"
	}
	if ref.IsPointer() {
		return "*" + formatTypeRef(*ref.Pointee)
	}
	if ref.IsArray() {
		if ref.IsFixedArray() {
			return fmt.Sprintf("[%d]%s", *ref.FixedLength, formatTypeRef(*ref.Element))
		}
		return formatTypeRef(*ref.Element) + "[]"
	}
	if ref.IsFunction() {
		parameters := make([]string, len(ref.Parameters))
		for i := range ref.Parameters {
			prefix := ""
			if ref.Variadic && i == len(ref.Parameters)-1 {
				prefix = "..."
			}
			parameters[i] = prefix + formatTypeRef(ref.Parameters[i])
		}
		return "(" + strings.Join(parameters, ", ") + ") => " + formatTypeRef(*ref.Return)
	}
	if ref.IsObject() {
		fields := make([]string, len(ref.ObjectFields))
		for index, field := range ref.ObjectFields {
			name := field.Name
			if field.JSONName != "" {
				name = field.JSONName
			}
			fields[index] = name + ": " + formatTypeRef(field.Type)
		}
		return "{ " + strings.Join(fields, ", ") + " }"
	}
	name := ref.Name
	if ref.Qualifier != "" {
		name = ref.Qualifier + "." + name
	}
	if len(ref.GenericArguments) != 0 {
		arguments := make([]string, len(ref.GenericArguments))
		for i := range ref.GenericArguments {
			arguments[i] = formatTypeRef(ref.GenericArguments[i])
		}
		name += "<" + strings.Join(arguments, ", ") + ">"
	}
	if name == "" {
		return "<inferred>"
	}
	return name
}

func identifierAt(doc document, offset int) string {
	tokens, _ := lexer.Lex(doc.Path, doc.Text)
	for _, item := range tokens {
		if item.Kind != token.Identifier && item.Kind != token.This {
			continue
		}
		if item.Span.Start.Offset <= offset && offset <= item.Span.End.Offset {
			return item.Lexeme
		}
	}
	return ""
}

func identifierSpanAt(doc document, offset int, name string) source.Span {
	tokens, _ := lexer.Lex(doc.Path, doc.Text)
	for _, item := range tokens {
		if item.Lexeme == name && item.Span.Start.Offset <= offset && offset <= item.Span.End.Offset {
			return item.Span
		}
	}
	return source.Span{Path: doc.Path}
}

func nameSpan(span source.Span, name string) source.Span {
	span.End.Offset = span.Start.Offset + len(name)
	span.End.Line = span.Start.Line
	span.End.Column = span.Start.Column + utf8.RuneCountInString(name)
	return span
}

func byteOffsetAtPosition(text string, target position) (int, error) {
	if target.Line < 0 || target.Character < 0 {
		return 0, fmt.Errorf("negative position")
	}
	line, character, offset := 0, 0, 0
	for offset < len(text) {
		if line == target.Line && character == target.Character {
			return offset, nil
		}
		r, size := utf8.DecodeRuneInString(text[offset:])
		if r == '\r' {
			if line == target.Line {
				return 0, fmt.Errorf("character is outside line")
			}
			offset += size
			if offset < len(text) && text[offset] == '\n' {
				offset++
			}
			line, character = line+1, 0
			continue
		}
		if r == '\n' {
			if line == target.Line {
				return 0, fmt.Errorf("character is outside line")
			}
			line, character, offset = line+1, 0, offset+size
			continue
		}
		units := len(utf16.Encode([]rune{r}))
		if line == target.Line && character+units > target.Character {
			return 0, fmt.Errorf("character splits a UTF-16 surrogate pair")
		}
		character += units
		offset += size
	}
	if line == target.Line && character == target.Character {
		return offset, nil
	}
	return 0, fmt.Errorf("position is outside document")
}

func utf16Length(text string) int {
	length := 0
	for _, r := range text {
		if r > 0xffff {
			length += 2
		} else {
			length++
		}
	}
	return length
}

func (s *Server) protocolRangeFor(path string, span source.Span) protocolRange {
	text := s.textForPath(path)
	return protocolRange{Start: protocolPosition(text, span.Start), End: protocolPosition(text, span.End)}
}

func (s *Server) textForPath(path string) string {
	absolute, err := filepath.Abs(path)
	if err == nil {
		if doc, ok := s.documentByPath(filepath.Clean(absolute)); ok {
			return doc.Text
		}
	}
	contents, _ := os.ReadFile(path)
	return string(contents)
}

func samePath(left, right string) bool {
	leftAbsolute, leftErr := filepath.Abs(left)
	rightAbsolute, rightErr := filepath.Abs(right)
	return leftErr == nil && rightErr == nil && filepath.Clean(leftAbsolute) == filepath.Clean(rightAbsolute)
}

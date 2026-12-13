package codegen

import (
	"fmt"
	goast "go/ast"
	"go/token"

	kinmokuseiAST "github.com/puffball1567/kinmokusei/internal/ast"
)

func generateDeclaration(decl kinmokuseiAST.Declaration) ([]goast.Decl, error) {
	switch decl := decl.(type) {
	case *kinmokuseiAST.FunctionDecl:
		params := make([]*goast.Field, 0, len(decl.Parameters))
		for _, param := range decl.Parameters {
			params = append(params, goParameterField(param))
		}
		fnType := &goast.FuncType{Params: &goast.FieldList{List: params}}
		if len(decl.TypeParameters) != 0 {
			typeParameters := make([]*goast.Field, 0, len(decl.TypeParameters))
			for _, parameter := range decl.TypeParameters {
				typeParameters = append(typeParameters, goTypeParameterField(parameter, false))
			}
			fnType.TypeParams = &goast.FieldList{List: typeParameters}
		}
		fnType.Results = functionResults(decl.ReturnType)
		fn := &goast.FuncDecl{Name: goast.NewIdent(goName(decl.Name)), Type: fnType}
		if wasm := decl.Wasm; wasm != nil {
			text := "//go:wasmexport " + wasm.Name
			if wasm.IsImport() {
				text = "//go:wasmimport " + wasm.Module + " " + wasm.Name
			}
			fn.Doc = &goast.CommentGroup{List: []*goast.Comment{{Text: text}}}
			if wasm.IsImport() {
				return []goast.Decl{fn}, nil
			}
		}
		body, err := generateCallableBlock(decl.Body, decl.Parameters, decl.ReturnType)
		if err != nil {
			return nil, err
		}
		fn.Body = body
		return nativeGenericDeclarations(fn, decl.TypeParameters, decl.InferredCallbacks...), nil
	case *kinmokuseiAST.MethodDecl:
		generated, err := generateNativeStructMethod(decl, decl.ReceiverName, goType(decl.ReceiverType))
		if err != nil {
			return nil, err
		}
		receiver := decl.ReceiverType
		if receiver.Pointee != nil {
			receiver = *receiver.Pointee
		}
		return nativeReceiverDeclarations(generated, receiver.Name, decl.ReceiverTypeParameters, decl.ReceiverContractParameters), nil
	case *kinmokuseiAST.VariableDecl:
		value, err := generateExpression(decl.Value)
		if err != nil {
			return nil, err
		}
		if decl.FunctionBinding {
			function, ok := value.(*goast.FuncLit)
			if !ok {
				return nil, fmt.Errorf("function binding %q does not contain an arrow", decl.Name)
			}
			return []goast.Decl{&goast.FuncDecl{Name: goast.NewIdent(goName(decl.Name)), Type: function.Type, Body: function.Body}}, nil
		}
		tok := token.VAR
		if decl.Constant && isGoConstant(decl.Value) {
			tok = token.CONST
		}
		spec := &goast.ValueSpec{Names: []*goast.Ident{goast.NewIdent(goName(decl.Name))}, Values: []goast.Expr{value}}
		if decl.Type.Name != "" || decl.Type.IsFunction() || decl.Type.IsPointer() || decl.Type.IsArray() || decl.Type.GoInterface {
			spec.Type = goType(decl.Type)
		}
		return []goast.Decl{&goast.GenDecl{Tok: tok, Specs: []goast.Spec{spec}}}, nil
	case *kinmokuseiAST.CABIExportDecl:
		return nil, nil
	case *kinmokuseiAST.ClassDecl:
		return generateClass(decl)
	case *kinmokuseiAST.StructDecl:
		fields := make([]*goast.Field, 0, len(decl.Fields))
		for _, field := range decl.Fields {
			if field.Embedded {
				fields = append(fields, &goast.Field{Type: goType(field.Type)})
				continue
			}
			name := field.GoName
			if name == "" {
				name = memberName(field.Name, field.Visibility)
			}
			fields = append(fields, goStoredField(name, field.Name, field.Visibility, field.Type))
		}
		typeSpec := &goast.TypeSpec{Name: goast.NewIdent(decl.Name), Type: &goast.StructType{Fields: &goast.FieldList{List: fields}}}
		if len(decl.TypeParameters) != 0 {
			typeFields := make([]*goast.Field, 0, len(decl.TypeParameters))
			for _, parameter := range decl.TypeParameters {
				typeFields = append(typeFields, goTypeParameterField(parameter, false))
			}
			typeSpec.TypeParams = &goast.FieldList{List: typeFields}
		}
		declarations := []goast.Decl{&goast.GenDecl{Tok: token.TYPE, Specs: []goast.Spec{typeSpec}}}
		for index := range decl.Variants {
			declarations = append(declarations, generateVariantConstructor(decl, index)...)
		}
		receiverArguments := make([]goast.Expr, len(decl.TypeParameters))
		for index, parameter := range decl.TypeParameters {
			receiverArguments[index] = goast.NewIdent(parameter.Name)
		}
		for _, method := range decl.Methods {
			receiver := goast.Expr(goast.NewIdent(decl.Name))
			if len(receiverArguments) == 1 {
				receiver = &goast.IndexExpr{X: receiver, Index: receiverArguments[0]}
			} else if len(receiverArguments) > 1 {
				receiver = &goast.IndexListExpr{X: receiver, Indices: receiverArguments}
			}
			if method.PointerReceiver {
				receiver = &goast.StarExpr{X: receiver}
			}
			if len(method.TypeParameters) != 0 {
				generated, err := generateGenericMethodHelper(decl.Name, decl.TypeParameters, method, "this", receiver)
				if err != nil {
					return nil, err
				}
				proofs := append(append([]kinmokuseiAST.TypeParameter(nil), method.TypeParameters...), method.ReceiverContractParameters...)
				declarations = append(declarations, lowerNativeGenericDeclarations(generated, proofs, true)...)
				continue
			}
			generated, err := generateNativeStructMethod(method, "this", receiver)
			if err != nil {
				return nil, err
			}
			declarations = append(declarations, nativeReceiverDeclarations(generated, decl.Name, decl.TypeParameters, method.ReceiverContractParameters)...)
		}
		return declarations, nil
	case *kinmokuseiAST.TypeDecl:
		if decl.Alias && len(decl.TypeParameters) != 0 {
			return nil, nil
		}
		spec := &goast.TypeSpec{Name: goast.NewIdent(decl.Name), Type: goType(decl.Underlying)}
		if decl.Alias {
			spec.Assign = token.Pos(1)
		}
		if len(decl.TypeParameters) != 0 {
			typeFields := make([]*goast.Field, 0, len(decl.TypeParameters))
			comparable := comparableTypeParameters(decl.Underlying)
			for _, parameter := range decl.TypeParameters {
				typeFields = append(typeFields, goTypeParameterField(parameter, comparable[parameter.Name]))
			}
			spec.TypeParams = &goast.FieldList{List: typeFields}
		}
		return []goast.Decl{&goast.GenDecl{Tok: token.TYPE, Specs: []goast.Spec{spec}}}, nil
	case *kinmokuseiAST.EnumDecl:
		typeDeclaration := &goast.GenDecl{Tok: token.TYPE, Specs: []goast.Spec{&goast.TypeSpec{
			Name: goast.NewIdent(decl.Name), Type: goType(decl.Underlying),
		}}}
		constants := make([]goast.Spec, 0, len(decl.Members))
		for _, member := range decl.Members {
			var value goast.Expr
			if member.IsString() {
				value = &goast.BasicLit{Kind: token.STRING, Value: member.ResolvedValue}
			} else {
				value = goIntegerConstant(member.ResolvedValue)
			}
			constants = append(constants, &goast.ValueSpec{
				Names:  []*goast.Ident{goast.NewIdent(enumMemberGoName(decl.Name, member.Name))},
				Type:   goast.NewIdent(decl.Name),
				Values: []goast.Expr{value},
			})
		}
		return []goast.Decl{typeDeclaration, &goast.GenDecl{Tok: token.CONST, Specs: constants}}, nil
	case *kinmokuseiAST.InterfaceDecl:
		if decl.Constraint {
			var union goast.Expr
			methods := []*goast.Field{}
			for _, term := range decl.Terms {
				termType := goConstraintType(term.Type)
				if term.Underlying {
					termType = &goast.UnaryExpr{Op: token.TILDE, X: termType}
				}
				if decl.Intersection {
					methods = append(methods, &goast.Field{Type: termType})
					continue
				}
				if union == nil {
					union = termType
				} else {
					union = &goast.BinaryExpr{X: union, Op: token.OR, Y: termType}
				}
			}
			if union != nil {
				methods = append(methods, &goast.Field{Type: union})
			}
			typeSpec := &goast.TypeSpec{Name: goast.NewIdent(decl.Name), Type: &goast.InterfaceType{Methods: &goast.FieldList{List: methods}}}
			if len(decl.TypeParameters) != 0 {
				typeSpec.TypeParams = &goast.FieldList{}
				for _, parameter := range decl.TypeParameters {
					typeSpec.TypeParams.List = append(typeSpec.TypeParams.List, goTypeParameterField(parameter, false))
				}
			}
			return []goast.Decl{&goast.GenDecl{Tok: token.TYPE, Specs: []goast.Spec{typeSpec}}}, nil
		}
		methods := make([]*goast.Field, 0, len(decl.Methods))
		for _, base := range decl.Bases {
			methods = append(methods, &goast.Field{Type: goType(base)})
		}
		for _, method := range decl.Methods {
			parameters := make([]*goast.Field, 0, len(method.Parameters))
			for _, parameter := range method.Parameters {
				parameters = append(parameters, goParameterField(parameter))
			}
			methodType := &goast.FuncType{Params: &goast.FieldList{List: parameters}}
			methodType.Results = functionResults(method.ReturnType)
			name := method.GoName
			if name == "" {
				name = memberName(method.Name, kinmokuseiAST.Public)
			}
			methods = append(methods, &goast.Field{Names: []*goast.Ident{goast.NewIdent(name)}, Type: methodType})
		}
		typeSpec := &goast.TypeSpec{Name: goast.NewIdent(decl.Name), Type: &goast.InterfaceType{Methods: &goast.FieldList{List: methods}}}
		if len(decl.TypeParameters) != 0 {
			typeFields := make([]*goast.Field, 0, len(decl.TypeParameters))
			for _, parameter := range decl.TypeParameters {
				typeFields = append(typeFields, goTypeParameterField(parameter, false))
			}
			typeSpec.TypeParams = &goast.FieldList{List: typeFields}
		}
		return []goast.Decl{&goast.GenDecl{Tok: token.TYPE, Specs: []goast.Spec{typeSpec}}}, nil
	default:
		return nil, fmt.Errorf("unsupported declaration %T", decl)
	}
}

func generateNativeStructMethod(method *kinmokuseiAST.MethodDecl, receiverName string, receiver goast.Expr) (*goast.FuncDecl, error) {
	parameters := make([]*goast.Field, 0, len(method.Parameters))
	for _, parameter := range method.Parameters {
		parameters = append(parameters, goParameterField(parameter))
	}
	methodType := &goast.FuncType{Params: &goast.FieldList{List: parameters}, Results: functionResults(method.ReturnType)}
	body, err := generateCallableBlock(method.Body, method.Parameters, method.ReturnType)
	if err != nil {
		return nil, err
	}
	name := method.GoName
	if name == "" {
		name = memberName(method.Name, method.Visibility)
	}
	return &goast.FuncDecl{
		Recv: &goast.FieldList{List: []*goast.Field{{Names: []*goast.Ident{goast.NewIdent(goName(receiverName))}, Type: receiver}}},
		Name: goast.NewIdent(goName(name)), Type: methodType, Body: body,
	}, nil
}

func generateGenericMethodHelper(owner string, ownerTypeParameters []kinmokuseiAST.TypeParameter, method *kinmokuseiAST.MethodDecl, receiverName string, receiver goast.Expr) (*goast.FuncDecl, error) {
	parameters := []*goast.Field{{Names: []*goast.Ident{goast.NewIdent(goName(receiverName))}, Type: receiver}}
	for _, parameter := range method.Parameters {
		parameters = append(parameters, goParameterField(parameter))
	}
	functionType := &goast.FuncType{Params: &goast.FieldList{List: parameters}, Results: functionResults(method.ReturnType), TypeParams: &goast.FieldList{}}
	for _, parameter := range method.TypeParameters {
		functionType.TypeParams.List = append(functionType.TypeParams.List, goTypeParameterField(parameter, false))
	}
	for _, parameter := range ownerTypeParameters {
		functionType.TypeParams.List = append(functionType.TypeParams.List, goTypeParameterField(parameter, false))
	}
	body, err := generateCallableBlock(method.Body, method.Parameters, method.ReturnType)
	if err != nil {
		return nil, err
	}
	name := method.GoName
	if name == "" {
		name = memberName(method.Name, method.Visibility)
	}
	return &goast.FuncDecl{
		Name: goast.NewIdent(staticMethodName(owner, name, method.Visibility)),
		Type: functionType,
		Body: body,
	}, nil
}

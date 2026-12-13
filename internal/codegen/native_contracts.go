package codegen

import (
	"encoding/json"
	goast "go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func nativeContractName(parameter string) string  { return "__kinmokuseiContract" + parameter }
func nativeImplementationName(name string) string { return "__kinmokuseiNative" + name }
func nativeBindingName(name string) string        { return "__kinmokuseiBind" + name }
func nativeCallbackName(name string, index int) string {
	return "__kinmokuseiCallback" + name + "_" + strconv.Itoa(index)
}
func classContractField(owner string) string  { return "__kinmokuseiContracts" + owner }
func classContractMethod(owner string) string { return "__kinmokuseiSource" + owner }

func nativeContractLiteral(value ast.NativeContract) (string, bool) {
	if value.Parameter != "" {
		return "", false
	}
	if value.Tag == "" {
		return "", true
	}
	quoted, _ := json.Marshal(value.Tag)
	key := "[" + string(quoted)
	for _, part := range value.Parts {
		keyPart, literal := nativeContractLiteral(part)
		if !literal {
			return "", false
		}
		if keyPart == "" {
			return "", true
		}
		key += "," + keyPart
	}
	return key + "]", true
}

func nativeContractExpression(value ast.NativeContract) goast.Expr {
	if value.Parameter != "" {
		return goast.NewIdent(nativeContractName(value.Parameter))
	}
	if key, literal := nativeContractLiteral(value); literal {
		return stringLiteral(key)
	}
	args := []goast.Expr{stringLiteral(strconv.Quote(value.Tag))}
	for _, part := range value.Parts {
		args = append(args, nativeContractExpression(part))
	}
	return &goast.CallExpr{Fun: goast.NewIdent("__kinmokuseiSourceContract"), Args: args}
}

func nativeContractExpressions(values []ast.NativeContract) []goast.Expr {
	result := make([]goast.Expr, len(values))
	for i, value := range values {
		result[i] = nativeContractExpression(value)
	}
	return result
}

func contractArrayType(count int) *goast.ArrayType {
	return &goast.ArrayType{Len: &goast.BasicLit{Kind: token.INT, Value: strconv.Itoa(count)}, Elt: goast.NewIdent("string")}
}

func contractArray(values []ast.NativeContract) goast.Expr {
	return &goast.CompositeLit{Type: contractArrayType(len(values)), Elts: nativeContractExpressions(values)}
}

func contractParameters(parameters []ast.TypeParameter) []*goast.Field {
	result := make([]*goast.Field, len(parameters))
	for i, parameter := range parameters {
		result[i] = &goast.Field{Names: []*goast.Ident{goast.NewIdent(nativeContractName(parameter.Name))}, Type: goast.NewIdent("string")}
	}
	return result
}

// Keep the public Go signature. Native source calls use an implementation with
// explicit proof arguments. Go callers do not silently acquire a source proof.
func nativeGenericDeclarations(function *goast.FuncDecl, parameters []ast.TypeParameter, callbacks ...[]ast.NativeContract) []goast.Decl {
	return lowerNativeGenericDeclarations(function, parameters, false, callbacks...)
}

func lowerNativeGenericDeclarations(function *goast.FuncDecl, parameters []ast.TypeParameter, bindReceiver bool, callbacks ...[]ast.NativeContract) []goast.Decl {
	if len(parameters) == 0 {
		return []goast.Decl{function}
	}
	name := function.Name.Name
	originalType := function.Type
	// A wrapper forwards every parameter, including source blank parameters.
	// Give only those blanks private names; leave the implementation untouched.
	forwardType := *originalType
	forwardType.Params = &goast.FieldList{}
	used := map[string]bool{}
	goast.Inspect(originalType, func(node goast.Node) bool {
		if name, ok := node.(*goast.Ident); ok {
			used[name.Name] = true
		}
		return true
	})
	for i, field := range originalType.Params.List {
		copyField := *field
		copyField.Names = append([]*goast.Ident(nil), field.Names...)
		for j, name := range copyField.Names {
			if name.Name == "_" {
				fresh := "__kinmokuseiArgument" + strconv.Itoa(i) + "_" + strconv.Itoa(j)
				for used[fresh] {
					fresh += "_"
				}
				used[fresh] = true
				copyField.Names[j] = goast.NewIdent(fresh)
			}
		}
		forwardType.Params.List = append(forwardType.Params.List, &copyField)
	}
	implementationType := *originalType
	implementationType.Params = &goast.FieldList{List: append(contractParameters(parameters), originalType.Params.List...)}
	function.Name = goast.NewIdent(nativeImplementationName(name))
	function.Type = &implementationType
	unknown := make([]goast.Expr, len(parameters))
	for i := range parameters {
		unknown[i] = stringLiteral("")
	}
	delegate := func(proofs []goast.Expr) *goast.BlockStmt {
		return nativeForwardBody(&forwardType, nativeForwardCall(name, &forwardType, proofs))
	}
	wrapper := &goast.FuncDecl{Name: goast.NewIdent(name), Type: &forwardType, Body: delegate(unknown)}
	receiver := ast.CallbackNoReceiver
	if bindReceiver {
		receiver = ast.CallbackBoundReceiver
	}
	binder := nativeBinder(name, &forwardType, contractParameters(parameters), receiver)
	declarations := []goast.Decl{function, wrapper, binder}
	for index, contracts := range callbacks {
		// Keep the generic signature so the receiving Go call can infer the
		// types. The source contracts are independent of their Go spelling.
		declarations = append(declarations, &goast.FuncDecl{
			Name: goast.NewIdent(nativeCallbackName(name, index+1)), Type: &forwardType,
			Body: delegate(nativeContractExpressions(contracts)),
		})
	}
	return declarations
}

func nativeForwardCall(name string, signature *goast.FuncType, proofs []goast.Expr) *goast.CallExpr {
	var typeArguments []ast.TypeRef
	for _, field := range signature.TypeParams.List {
		for _, parameter := range field.Names {
			typeArguments = append(typeArguments, ast.TypeRef{Name: parameter.Name, TypeParameter: true})
		}
	}
	call := &goast.CallExpr{Fun: indexedGoType(goast.NewIdent(nativeImplementationName(name)), typeArguments), Args: proofs}
	for _, field := range signature.Params.List {
		for _, parameter := range field.Names {
			call.Args = append(call.Args, goast.NewIdent(parameter.Name))
		}
		if _, variadic := field.Type.(*goast.Ellipsis); variadic {
			call.Ellipsis = token.Pos(1)
		}
	}
	return call
}

func nativeForwardBody(signature *goast.FuncType, call *goast.CallExpr) *goast.BlockStmt {
	if signature.Results == nil || len(signature.Results.List) == 0 {
		return &goast.BlockStmt{List: []goast.Stmt{&goast.ExprStmt{X: call}, &goast.ReturnStmt{}}}
	}
	return &goast.BlockStmt{List: []goast.Stmt{&goast.ReturnStmt{Results: []goast.Expr{call}}}}
}

// Both bound and explicit-receiver callbacks forward to the same implementation.
// A bound receiver is captured alongside the proofs. A method expression leaves
// it as the first parameter of the returned function.
func nativeBinder(name string, signature *goast.FuncType, contracts []*goast.Field, receiver ast.CallbackReceiver) *goast.FuncDecl {
	proofs := make([]goast.Expr, len(contracts))
	for i, field := range contracts {
		proofs[i] = goast.NewIdent(field.Names[0].Name)
	}
	typeParams := signature.TypeParams
	boundType := *signature
	boundType.TypeParams = nil
	call := nativeForwardCall(name, signature, proofs)
	switch receiver {
	case ast.CallbackBoundReceiver:
		contracts = append(contracts, signature.Params.List[0])
		boundType.Params = &goast.FieldList{List: signature.Params.List[1:]}
	case ast.CallbackIndirectReceiver, ast.CallbackProjectedReceiver:
		// Adapt only the callback's first parameter, leaving the implementation
		// signature and the ordinary bound-method binder intact.
		first := *signature.Params.List[0]
		arg := call.Args[len(proofs)]
		if receiver == ast.CallbackIndirectReceiver {
			first.Type = &goast.StarExpr{X: first.Type}
			call.Args[len(proofs)] = &goast.StarExpr{X: arg}
		} else {
			// The same method can be promoted through different embedding paths.
			// Infer the outer type and take the projection from the call site.
			outer := goast.NewIdent("__kinmokuseiOuter")
			param := &goast.Field{Names: []*goast.Ident{outer}, Type: goast.NewIdent("any")}
			typeParams = &goast.FieldList{List: append(slices.Clone(typeParams.List), param)}
			project := goast.NewIdent("__kinmokuseiProject")
			projection := &goast.Field{Names: []*goast.Ident{project}, Type: &goast.FuncType{
				Params:  &goast.FieldList{List: []*goast.Field{{Type: outer}}},
				Results: &goast.FieldList{List: []*goast.Field{{Type: first.Type}}},
			}}
			contracts = append(slices.Clone(contracts), projection)
			first.Type = outer
			call.Args[len(proofs)] = &goast.CallExpr{Fun: project, Args: []goast.Expr{arg}}
		}
		boundType.Params = &goast.FieldList{List: append([]*goast.Field{&first}, signature.Params.List[1:]...)}
	}
	value := &goast.FuncLit{Type: &boundType, Body: nativeForwardBody(signature, call)}
	return &goast.FuncDecl{Name: goast.NewIdent(nativeBindingName(name)), Type: &goast.FuncType{
		TypeParams: typeParams, Params: &goast.FieldList{List: contracts}, Results: &goast.FieldList{List: []*goast.Field{{Type: &boundType}}},
	}, Body: &goast.BlockStmt{List: []goast.Stmt{&goast.ReturnStmt{Results: []goast.Expr{value}}}}}
}

// Struct/defined-type layouts stay unchanged. Native direct calls carry the
// receiver's source arguments to a free implementation; the Go method retains
// its signature and forwards unknown proofs, rather than inventing qualifiers.
func nativeReceiverDeclarations(method *goast.FuncDecl, owner string, goParameters, proofParameters []ast.TypeParameter) []goast.Decl {
	if len(proofParameters) == 0 {
		return []goast.Decl{method}
	}
	helperType := *method.Type
	helperType.TypeParams = &goast.FieldList{}
	for _, parameter := range goParameters {
		helperType.TypeParams.List = append(helperType.TypeParams.List, goTypeParameterField(parameter, false))
	}
	helperType.Params = &goast.FieldList{List: append(append([]*goast.Field(nil), method.Recv.List...), method.Type.Params.List...)}
	helper := &goast.FuncDecl{Name: goast.NewIdent("__kinmokuseiReceiver" + owner + method.Name.Name), Type: &helperType, Body: method.Body}
	declarations := nativeGenericDeclarations(helper, proofParameters)
	wrapper := declarations[1].(*goast.FuncDecl)
	methodType := *wrapper.Type
	methodType.TypeParams = nil
	methodType.Params = &goast.FieldList{List: wrapper.Type.Params.List[1:]}
	method.Type, method.Body = &methodType, wrapper.Body
	return append(declarations, method)
}

func generateReceiverContractValue(member *ast.MemberExpr) (goast.Expr, error) {
	bound := &goast.CallExpr{Fun: indexedGoType(goast.NewIdent(nativeBindingName(member.ReceiverContractHelper)), member.ReceiverContractTypes), Args: nativeContractExpressions(member.ReceiverContractArguments)}
	if member.MethodExpressionReceiver != nil && !member.ReceiverContractDereference && len(member.EmbeddedPath) == 0 {
		return bound, nil
	}
	functionType := goType(*member.ReceiverContractType).(*goast.FuncType)
	var arguments []goast.Expr
	for i, field := range functionType.Params.List {
		name := goast.NewIdent("__kinmokuseiArgument" + strconv.Itoa(i))
		field.Names = []*goast.Ident{name}
		arguments = append(arguments, name)
	}
	if member.MethodExpressionReceiver != nil {
		arguments[0] = embeddedReceiver(arguments[0], member.EmbeddedPath)
		if member.GenericReceiverAddress {
			arguments[0] = &goast.UnaryExpr{Op: token.AND, X: arguments[0]}
		}
		if member.ReceiverContractDereference {
			arguments[0] = &goast.StarExpr{X: arguments[0]}
		}
		call := &goast.CallExpr{Fun: bound, Args: arguments}
		if len(functionType.Params.List) > 0 {
			if _, variadic := functionType.Params.List[len(functionType.Params.List)-1].Type.(*goast.Ellipsis); variadic {
				call.Ellipsis = token.Pos(1)
			}
		}
		var invoke goast.Stmt = &goast.ExprStmt{X: call}
		if functionType.Results != nil && len(functionType.Results.List) > 0 {
			invoke = &goast.ReturnStmt{Results: []goast.Expr{call}}
		}
		return &goast.FuncLit{Type: functionType, Body: &goast.BlockStmt{List: []goast.Stmt{invoke}}}, nil
	}
	receiver, err := generateExpression(member.Object)
	if err != nil {
		return nil, err
	}
	receiver = embeddedReceiver(receiver, member.EmbeddedPath)
	if member.GenericReceiverAddress {
		receiver = &goast.UnaryExpr{Op: token.AND, X: receiver}
	}
	if member.ReceiverContractDereference {
		receiver = &goast.StarExpr{X: receiver}
	}
	call := &goast.CallExpr{Fun: bound, Args: append([]goast.Expr{goast.NewIdent("__kinmokuseiReceiver")}, arguments...)}
	if len(functionType.Params.List) > 0 {
		if _, variadic := functionType.Params.List[len(functionType.Params.List)-1].Type.(*goast.Ellipsis); variadic {
			call.Ellipsis = token.Pos(1)
		}
	}
	var invoke goast.Stmt = &goast.ExprStmt{X: call}
	if functionType.Results != nil && len(functionType.Results.List) > 0 {
		invoke = &goast.ReturnStmt{Results: []goast.Expr{call}}
	}
	factory := &goast.FuncLit{Type: &goast.FuncType{Params: &goast.FieldList{List: []*goast.Field{{Names: []*goast.Ident{goast.NewIdent("__kinmokuseiReceiver")}, Type: goType(*member.ReceiverContractReceiver)}}}, Results: &goast.FieldList{List: []*goast.Field{{Type: functionType}}}}, Body: &goast.BlockStmt{List: []goast.Stmt{&goast.ReturnStmt{Results: []goast.Expr{&goast.FuncLit{Type: functionType, Body: &goast.BlockStmt{List: []goast.Stmt{invoke}}}}}}}}
	return &goast.CallExpr{Fun: factory, Args: []goast.Expr{receiver}}, nil
}

func embeddedReceiver(receiver goast.Expr, path []string) goast.Expr {
	for _, field := range path {
		receiver = &goast.SelectorExpr{X: receiver, Sel: goast.NewIdent(goName(field))}
	}
	return receiver
}

func classContractLocals(owner string, parameters []ast.TypeParameter, receiver string) []goast.Stmt {
	var result []goast.Stmt
	for i, parameter := range parameters {
		value := &goast.IndexExpr{X: &goast.SelectorExpr{X: goast.NewIdent(goName(receiver)), Sel: goast.NewIdent(classContractField(owner))}, Index: &goast.BasicLit{Kind: token.INT, Value: strconv.Itoa(i)}}
		variable := goast.NewIdent(nativeContractName(parameter.Name))
		result = append(result,
			&goast.DeclStmt{Decl: &goast.GenDecl{Tok: token.VAR, Specs: []goast.Spec{&goast.ValueSpec{Names: []*goast.Ident{variable}, Type: goast.NewIdent("string")}}}},
			&goast.IfStmt{Cond: &goast.BinaryExpr{X: goast.NewIdent(goName(receiver)), Op: token.NEQ, Y: goast.NewIdent("nil")}, Body: &goast.BlockStmt{List: []goast.Stmt{&goast.AssignStmt{Lhs: []goast.Expr{variable}, Tok: token.ASSIGN, Rhs: []goast.Expr{value}}}}},
			&goast.AssignStmt{Lhs: []goast.Expr{goast.NewIdent("_")}, Tok: token.ASSIGN, Rhs: []goast.Expr{variable}})
	}
	return result
}

func nativeContractRuntimeDeclarations() []goast.Decl {
	file, err := parser.ParseFile(token.NewFileSet(), "native-contract-runtime.go", `package runtime
func __kinmokuseiSourceContract(tag string, parts ...string) string {
 key := "["+tag
 for _, part := range parts { if part == "" { return "" }; key += ","+part }
 return key+"]"
}

func __kinmokuseiKnownContracts(values []string) bool { for _, value := range values { if value == "" { return false } }; return true }
`, 0)
	if err != nil {
		panic(err)
	}
	return file.Decls
}

func classContractGuard(owner string) goast.Stmt {
	known := &goast.CallExpr{Fun: goast.NewIdent("__kinmokuseiKnownContracts"), Args: []goast.Expr{&goast.SliceExpr{X: goast.NewIdent("contracts")}}}
	actual := &goast.CallExpr{Fun: &goast.SelectorExpr{X: goast.NewIdent("projected"), Sel: goast.NewIdent(classContractMethod(owner))}}
	mismatch := &goast.BinaryExpr{X: actual, Op: token.NEQ, Y: &goast.StarExpr{X: goast.NewIdent("contracts")}}
	reject := &goast.IfStmt{Cond: &goast.BinaryExpr{X: &goast.UnaryExpr{Op: token.NOT, X: known}, Op: token.LOR, Y: mismatch}, Body: &goast.BlockStmt{List: []goast.Stmt{&goast.ReturnStmt{Results: []goast.Expr{goast.NewIdent("nil"), goast.NewIdent("false")}}}}}
	return &goast.IfStmt{Cond: &goast.BinaryExpr{X: goast.NewIdent("contracts"), Op: token.NEQ, Y: goast.NewIdent("nil")}, Body: &goast.BlockStmt{List: []goast.Stmt{reject}}}
}

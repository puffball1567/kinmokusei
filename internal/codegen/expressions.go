package codegen

import (
	"fmt"
	goast "go/ast"
	"go/token"
	"sort"
	"strconv"

	kinmokuseiAST "github.com/puffball1567/kinmokusei/internal/ast"
)

func generateMapLiteral(target kinmokuseiAST.MapLiteralType, fields []kinmokuseiAST.ObjectField) (goast.Expr, error) {
	elements := make([]goast.Expr, len(fields))
	for i, field := range fields {
		key, err := generateExpression(field.MapKey())
		if err != nil {
			return nil, err
		}
		value, err := generateExpression(field.Value)
		if err != nil {
			return nil, err
		}
		elements[i] = &goast.KeyValueExpr{Key: key, Value: value}
	}
	orderFieldValues(fields, elements)
	if target.InferFromFirst {
		return inferredGoMapLiteral(target, elements), nil
	}
	literal := &goast.CompositeLit{Type: goType(target.Type), Elts: elements}
	// Named literals in Go control-flow headers need parentheses.
	return &goast.ParenExpr{X: literal}, nil
}

func generateExpression(expr kinmokuseiAST.Expression) (goast.Expr, error) {
	return generateExpressionWithStorePath(expr, false)
}

// A native Go assignment evaluates a storage path in two phases. In that
// path, a value snapshot can move an index read or a nil check ahead of a
// later target operand or the producer.
func generateExpressionWithStorePath(expr kinmokuseiAST.Expression, storePath bool) (goast.Expr, error) {
	value, err := generateUncheckedExpression(expr, storePath)
	if err != nil {
		return nil, err
	}
	if slot := kinmokuseiAST.ReferenceReadSlot(expr); slot != nil && *slot != nil {
		return generateReferenceRead(value, **slot), nil
	}
	return value, nil
}

func generateUncheckedExpression(expr kinmokuseiAST.Expression, storePath bool) (goast.Expr, error) {
	switch expr := expr.(type) {
	case *kinmokuseiAST.RegexExpr:
		return goast.NewIdent(regexLiteralName(expr.Index)), nil
	case *kinmokuseiAST.MatchExpr:
		return generateMatch(expr)
	case *kinmokuseiAST.OptionalChainExpr:
		return generateOptionalChain(expr)
	case *kinmokuseiAST.OptionalReceiverExpr:
		return goast.NewIdent(expr.Marker), nil
	case *kinmokuseiAST.IdentifierExpr:
		if expr.GoMember != nil {
			return generateExpression(expr.GoMember)
		}
		return goast.NewIdent(goName(expr.Name)), nil
	case *kinmokuseiAST.LiteralExpr:
		if expr.Kind == kinmokuseiAST.NilLiteral || expr.Kind == kinmokuseiAST.NullLiteral {
			return goast.NewIdent("nil"), nil
		}
		if expr.Kind == kinmokuseiAST.BooleanLiteral {
			return goast.NewIdent(expr.Text), nil
		}
		kind := token.INT
		switch expr.Kind {
		case kinmokuseiAST.FloatLiteral:
			kind = token.FLOAT
		case kinmokuseiAST.ImaginaryLiteral:
			kind = token.IMAG
		case kinmokuseiAST.StringLiteral, kinmokuseiAST.ByteStringLiteral:
			kind = token.STRING
		}
		return &goast.BasicLit{Kind: kind, Value: expr.Text}, nil
	case *kinmokuseiAST.UnaryExpr:
		if expr.Operator == kinmokuseiAST.NonNullOperator {
			return generateNonNullAssertion(expr)
		}
		value, err := generateExpressionWithStorePath(expr.Operand, storePath && expr.Operator == "*")
		if err != nil {
			return nil, err
		}
		if expr.Operator == "*" {
			// StarExpr represents both dereferences and pointer types. In a
			// selector the printer must retain (*pkg.Type).Method parentheses.
			return &goast.StarExpr{X: value}, nil
		}
		return &goast.UnaryExpr{Op: goToken(expr.Operator), X: value}, nil
	case *kinmokuseiAST.BinaryExpr:
		if expr.Operator == "??" {
			return generateCoalesce(expr)
		}
		left, err := generateExpression(expr.Left)
		if err != nil {
			return nil, err
		}
		right, err := generateExpression(expr.Right)
		if err != nil {
			return nil, err
		}
		if evaluationMayHaveEffects(expr.Right) {
			left = snapshotOrderedValue(expr.Left, left)
		}
		return &goast.BinaryExpr{X: left, Op: goToken(expr.Operator), Y: right}, nil
	case *kinmokuseiAST.GoTypeAssertionExpr:
		value, err := generateExpression(expr.Value)
		if err != nil {
			return nil, err
		}
		return generateTypeAssertion(expr, value), nil
	case *kinmokuseiAST.TaskStartExpr:
		return generateTaskStart(expr)
	case *kinmokuseiAST.AwaitExpr:
		return generateAwait(expr)
	case *kinmokuseiAST.PropagateExpr:
		return nil, fmt.Errorf("result propagation was not lowered from its statement context")
	case *kinmokuseiAST.CallExpr:
		if value, handled, err := generateObservationCall(expr); handled {
			return value, err
		}
		if expr.Builtin == kinmokuseiAST.DecodeUTF8Call {
			if expr.ConversionType == nil || len(expr.Arguments) != 1 {
				return nil, fmt.Errorf("UTF-8 conversion has invalid checked shape")
			}
			value, err := generateExpression(expr.Arguments[0])
			if err != nil {
				return nil, err
			}
			return &goast.CallExpr{
				Fun:  &goast.IndexExpr{X: goast.NewIdent("__kinmokuseiDecodeUTF8"), Index: goType(*expr.ConversionType)},
				Args: []goast.Expr{&goast.CallExpr{Fun: goast.NewIdent("string"), Args: []goast.Expr{value}}},
			}, nil
		}
		if expr.SuperConstructor {
			args := []goast.Expr{&goast.UnaryExpr{Op: token.AND, X: &goast.SelectorExpr{X: goast.NewIdent("this"), Sel: goast.NewIdent(expr.SuperBase)}}}
			args = append(args, nativeContractExpressions(expr.NativeContractArguments)...)
			for _, argument := range expr.Arguments {
				generated, err := generateExpression(argument)
				if err != nil {
					return nil, err
				}
				args = append(args, generated)
			}
			call := &goast.CallExpr{Fun: goast.NewIdent(initializerName(expr.SuperBase)), Args: args}
			orderExpressionList(expr.Arguments, args[len(args)-len(expr.Arguments):])
			if expr.Expanded {
				call.Ellipsis = token.Pos(1)
			}
			return call, nil
		}
		if expr.Builtin == kinmokuseiAST.ResultOKCall || expr.Builtin == kinmokuseiAST.ResultFailCall {
			return nil, fmt.Errorf("Result constructor was not lowered from a return statement")
		}
		if expr.Builtin == kinmokuseiAST.DecoratorValueCall {
			if len(expr.ResolvedTypeArguments) != 1 || len(expr.Arguments) != 1 {
				return nil, fmt.Errorf("decoratorValue lowering received an invalid call shape")
			}
			value, err := generateExpression(expr.Arguments[0])
			if err != nil {
				return nil, err
			}
			return decoratorBox(value, expr.ResolvedTypeArguments[0], expr.DecoratorValueIdentity, expr.DecoratorValueContract), nil
		}
		if expr.Builtin == kinmokuseiAST.DecoratorValueAsCall {
			if len(expr.ResolvedTypeArguments) != 1 || len(expr.Arguments) != 1 {
				return nil, fmt.Errorf("decoratorValueAs lowering received an invalid call shape")
			}
			value, err := generateExpression(expr.Arguments[0])
			if err != nil {
				return nil, err
			}
			target := expr.ResolvedTypeArguments[0]
			decoded := goast.NewIdent("decoded")
			ok := goast.NewIdent("ok")
			body := &goast.BlockStmt{List: []goast.Stmt{
				&goast.AssignStmt{Lhs: []goast.Expr{decoded, ok}, Tok: token.DEFINE, Rhs: []goast.Expr{decoratorDecode(value, target, expr.DecoratorValueContract)}},
				&goast.IfStmt{Cond: &goast.UnaryExpr{Op: token.NOT, X: ok}, Body: &goast.BlockStmt{List: []goast.Stmt{&goast.ReturnStmt{Results: []goast.Expr{
					zeroValue(target), &goast.CallExpr{Fun: goast.NewIdent("__kinmokuseiDecoratorAdapterError"), Args: []goast.Expr{stringLiteral("decorator value does not contain " + expr.DecoratorValueIdentity)}},
				}}}}},
				&goast.ReturnStmt{Results: []goast.Expr{decoded, goast.NewIdent("nil")}},
			}}
			return &goast.CallExpr{Fun: &goast.FuncLit{Type: &goast.FuncType{
				Params: &goast.FieldList{}, Results: &goast.FieldList{List: []*goast.Field{{Type: goType(target)}, {Type: goast.NewIdent("error")}}},
			}, Body: body}}, nil
		}
		if expr.Builtin == kinmokuseiAST.CopyArrayCall || expr.Builtin == kinmokuseiAST.ViewArrayCall {
			if expr.ConversionType == nil || len(expr.Arguments) != 1 {
				return nil, fmt.Errorf("slice-to-array lowering received an invalid call shape")
			}
			target := goType(*expr.ConversionType)
			if _, pointer := target.(*goast.StarExpr); pointer {
				target = &goast.ParenExpr{X: target}
			}
			argument, err := generateExpression(expr.Arguments[0])
			if err != nil {
				return nil, err
			}
			return &goast.CallExpr{Fun: target, Args: []goast.Expr{argument}}, nil
		}
		if expr.Builtin == kinmokuseiAST.NewValueCall {
			if len(expr.Arguments) == 1 && len(expr.TypeArguments) <= 1 {
				value, err := generateExpression(expr.Arguments[0])
				if err != nil {
					return nil, err
				}
				callee := indexedGoType(goast.NewIdent(initializedPointerName), expr.TypeArguments)
				return &goast.CallExpr{Fun: callee, Args: []goast.Expr{value}}, nil
			}
			if len(expr.TypeArguments) != 1 || len(expr.Arguments) != 0 {
				return nil, fmt.Errorf("value allocation lowering received an invalid call shape")
			}
			return &goast.CallExpr{Fun: goast.NewIdent("new"), Args: []goast.Expr{goType(expr.TypeArguments[0])}}, nil
		}
		if expr.Builtin == kinmokuseiAST.MakeSliceCall || expr.Builtin == kinmokuseiAST.MakeMapCall || expr.Builtin == kinmokuseiAST.MakeCall {
			if (expr.Builtin != kinmokuseiAST.MakeMapCall && len(expr.TypeArguments) != 1) || (expr.Builtin == kinmokuseiAST.MakeMapCall && len(expr.TypeArguments) != 2) {
				return nil, fmt.Errorf("collection make lowering received invalid type arguments")
			}
			var collectionType goast.Expr
			if expr.Builtin == kinmokuseiAST.MakeCall {
				collectionType = goType(expr.TypeArguments[0])
			} else if expr.Builtin == kinmokuseiAST.MakeSliceCall {
				collectionType = &goast.ArrayType{Elt: goType(expr.TypeArguments[0])}
			} else {
				collectionType = &goast.MapType{Key: goType(expr.TypeArguments[0]), Value: goType(expr.TypeArguments[1])}
			}
			arguments := make([]goast.Expr, len(expr.Arguments))
			for index, argument := range expr.Arguments {
				generated, err := generateExpression(argument)
				if err != nil {
					return nil, err
				}
				arguments[index] = generated
			}
			if expr.MultipleArgumentCount == 2 {
				// Bind the producer's results together so it runs exactly once.
				return orderedSliceMake(collectionType, arguments), nil
			}
			if expr.Builtin != kinmokuseiAST.MakeMapCall && len(arguments) == 2 {
				// Evaluate size expressions in source order before invoking Go's make
				// intrinsic so behavior does not vary between Go toolchains.
				for index := range arguments {
					if index < len(expr.IntegerSizeArguments) && expr.IntegerSizeArguments[index] {
						arguments[index] = &goast.CallExpr{Fun: goast.NewIdent("int"), Args: []goast.Expr{arguments[index]}}
					}
				}
				return orderedSliceMake(collectionType, arguments), nil
			}
			args := append([]goast.Expr{collectionType}, arguments...)
			return &goast.CallExpr{Fun: goast.NewIdent("make"), Args: args}, nil
		}
		if expr.Builtin == kinmokuseiAST.MakeGoChannelCall {
			if len(expr.TypeArguments) != 1 {
				return nil, fmt.Errorf("goChannel lowering requires exactly one type argument")
			}
			args := []goast.Expr{&goast.ChanType{Dir: goast.SEND | goast.RECV, Value: goType(expr.TypeArguments[0])}}
			for _, argument := range expr.Arguments {
				generated, err := generateExpression(argument)
				if err != nil {
					return nil, err
				}
				args = append(args, generated)
			}
			return &goast.CallExpr{Fun: goast.NewIdent("make"), Args: args}, nil
		}
		if expr.Builtin == kinmokuseiAST.CloseGoChannelCall {
			args := make([]goast.Expr, len(expr.Arguments))
			for i, argument := range expr.Arguments {
				generated, err := generateExpression(argument)
				if err != nil {
					return nil, err
				}
				args[i] = generated
			}
			return &goast.CallExpr{Fun: goast.NewIdent("close"), Args: args}, nil
		}
		if expr.PrivateCopyLiteral {
			return generatePrivateCopyLiteral(expr)
		}
		if expr.Builtin >= kinmokuseiAST.LenCall && expr.Builtin <= kinmokuseiAST.ImagCall {
			name := map[kinmokuseiAST.BuiltinCallKind]string{
				kinmokuseiAST.LenCall: "len", kinmokuseiAST.CapCall: "cap", kinmokuseiAST.AppendCall: "append", kinmokuseiAST.CopyCall: "copy", kinmokuseiAST.DeleteCall: "delete",
				kinmokuseiAST.ClearCall: "clear", kinmokuseiAST.MinCall: "min", kinmokuseiAST.MaxCall: "max",
				kinmokuseiAST.ComplexCall: "complex", kinmokuseiAST.RealCall: "real", kinmokuseiAST.ImagCall: "imag",
			}[expr.Builtin]
			arguments := expr.Arguments
			if expr.InlineAppendElements {
				literal := arguments[1].(*kinmokuseiAST.ArrayLiteralExpr)
				arguments = append([]kinmokuseiAST.Expression{arguments[0]}, literal.Elements...)
			}
			args := make([]goast.Expr, len(arguments))
			for i, argument := range arguments {
				generated, err := generateExpression(argument)
				if err != nil {
					return nil, err
				}
				args[i] = generated
			}
			call := &goast.CallExpr{Fun: goast.NewIdent(name), Args: args}
			orderExpressionList(arguments, args)
			if expr.MultipleArgumentCount > 0 && expr.MultipleArgumentResult != nil {
				return generateCapturedMultipleCall(expr, call), nil
			}
			if expr.InlineAppendElements && len(args) == 1 {
				// An empty source preserves the destination's length, capacity and nil state.
				call.Args = append(args, goast.NewIdent("nil"))
				call.Ellipsis = token.Pos(1)
			} else if expr.Expanded && !expr.InlineAppendElements {
				call.Ellipsis = token.Pos(1)
			}
			return call, nil
		}
		var callee goast.Expr
		var genericReceiver goast.Expr
		var loweredMethodExpression bool
		if expr.ConversionType != nil {
			callee = goType(*expr.ConversionType)
		} else if member, ok := expr.Callee.(*kinmokuseiAST.MemberExpr); ok && member.GenericMethod {
			var err error
			if member.MethodExpressionReceiver != nil {
				if member.MethodExpressionSignature == nil {
					return nil, fmt.Errorf("generic method expression has no resolved signature")
				}
				signature := *member.MethodExpressionSignature
				value := genericMethodExpression(member, signature, expr.ResolvedTypeArguments, nativeContractExpressions(expr.NativeContractArguments))
				callee, err = generateFunctionValueBoundary(signature, member.MethodExpressionBoundary, expr.Span, value)
				loweredMethodExpression = true
			} else {
				callee = goast.NewIdent(goName(member.ResolvedName))
				genericReceiver, err = generateGenericMethodReceiver(member)
			}
			if err != nil {
				return nil, err
			}
		} else {
			var err error
			callee, err = generateExpression(expr.Callee)
			if err != nil {
				return nil, err
			}
			if name, ok := callee.(*goast.Ident); ok {
				name.Name = goTypeName(name.Name)
			}
		}
		if len(expr.NativeContractArguments) != 0 {
			if name, ok := callee.(*goast.Ident); ok {
				name.Name = nativeImplementationName(name.Name)
			}
		}
		if expr.ConversionType == nil && !loweredMethodExpression {
			typeArguments := expr.TypeArguments
			if len(expr.ResolvedTypeArguments) != 0 {
				typeArguments = expr.ResolvedTypeArguments
			}
			callee = indexedGoType(callee, typeArguments)
		}
		var args []goast.Expr
		if !loweredMethodExpression {
			args = nativeContractExpressions(expr.NativeContractArguments)
		}
		if genericReceiver != nil {
			if member, ok := expr.Callee.(*kinmokuseiAST.MemberExpr); ok {
				args = append(args, nativeContractExpressions(member.ReceiverContractArguments)...)
			}
			args = append(args, genericReceiver)
		}
		staticWitness := callee
		remaining := expr.Arguments
		for i, arg := range expr.Arguments {
			var generated goast.Expr
			var err error
			if shape, ok := expr.GoEmptyCollections[i]; ok {
				generated = emptyGoCollectionArgument(staticWitness, i, shape)
			} else if index, ok := arg.(*kinmokuseiAST.IndexExpr); ok && index.CallbackBinding != nil {
				if index.CallbackBinding.Consumed > 0 {
					// The next binder takes the saved callee, earlier arguments
					// and this callback's captures, in source order.
					for j := range args {
						args[j] = snapshotOrderedValue(remaining[j], args[j])
					}
					callee, err = generateInstantiatedValue(index, evaluatedValue(callee), args...)
					if err != nil {
						return nil, err
					}
					args, remaining = nil, expr.Arguments[i+1:]
					continue
				}
				witness := callee
				if !expr.StaticCallee {
					witness = goast.NewIdent(callbackCalleeName)
				}
				generated, err = generateInstantiatedValue(index, witness)
			} else {
				generated, err = generateExpression(arg)
			}
			if err != nil {
				return nil, err
			}
			args = append(args, generated)
		}
		orderExpressionList(remaining, args[len(args)-len(remaining):])
		if expressionListMayHaveEffects(remaining) {
			for i := 0; i < len(args)-len(remaining); i++ {
				args[i] = evaluatedValue(args[i])
			}
			if !expr.StaticCallee && !expr.GenericCall && !expr.Conversion && expr.Builtin == kinmokuseiAST.NotBuiltinCall && !expr.CapturesCallbackCallee() {
				callee = evaluatedValue(callee)
			}
		}
		call := &goast.CallExpr{Fun: callee, Args: args}
		if expr.NonNullConversion {
			if expr.ConversionType == nil || len(args) != 1 {
				return nil, fmt.Errorf("non-null conversion has no checked target type")
			}
			return generateNonNullReference(call, *expr.ConversionType, expr.Span, "non-null conversion"), nil
		}
		if expr.MultipleArgumentCount > 0 && expr.MultipleArgumentResult != nil {
			return generateCapturedMultipleCall(expr, call), nil
		}
		if expr.Expanded {
			call.Ellipsis = token.Pos(1)
		}
		if spread := expr.GoSpread; spread != nil {
			if err := expandGoVariadicLiteral(call); err != nil {
				return nil, err
			}
			bindGoCall(call, goast.NewIdent(goSpreadBinderName(*spread)), spread.BoundArguments)
		}
		if expr.CallbackResult != nil {
			return scopedCallbackCall(call, *expr.CallbackResult), nil
		}
		return call, nil
	case *kinmokuseiAST.ArrowExpr:
		parameters := make([]*goast.Field, 0, len(expr.Parameters))
		for _, parameter := range expr.Parameters {
			parameters = append(parameters, goParameterField(parameter))
		}
		fnType := &goast.FuncType{Params: &goast.FieldList{List: parameters}}
		fnType.Results = functionResults(expr.ResolvedReturnType)
		var body *goast.BlockStmt
		switch {
		case expr.BlockBody != nil:
			generatedBody, err := generateBlock(expr.BlockBody)
			if err != nil {
				return nil, err
			}
			body = generatedBody
		case expr.ResultReturn != nil:
			returned, err := generateResultReturn(expr.ResultReturn)
			if err != nil {
				return nil, err
			}
			body = &goast.BlockStmt{List: []goast.Stmt{returned}}
		default:
			value, err := generateExpression(expr.ExpressionBody)
			if err != nil {
				return nil, err
			}
			if expr.ResolvedReturnType.Name == "void" {
				body = &goast.BlockStmt{List: []goast.Stmt{&goast.ExprStmt{X: value}}}
			} else {
				body = &goast.BlockStmt{List: []goast.Stmt{&goast.ReturnStmt{Results: []goast.Expr{value}}}}
			}
		}
		if expr.SourceMapping && expr.ExpressionBody != nil {
			body.List = markSourceStatements(body.List, 0, expr.ExpressionBody.GetSpan())
		}
		prependParameterChecks(body, expr.Parameters)
		prependNamedResultSlots(body, expr.ResolvedReturnType)
		body.List = append([]goast.Stmt{sourceCallableMarker()}, body.List...)
		return &goast.FuncLit{Type: fnType, Body: body}, nil
	case *kinmokuseiAST.ArrayLiteralExpr:
		elements := make([]goast.Expr, 0, len(expr.Elements))
		for _, element := range expr.Elements {
			generated, err := generateExpression(element)
			if err != nil {
				return nil, err
			}
			elements = append(elements, generated)
		}
		orderExpressionList(expr.Elements, elements)
		if expr.InferredGoElement {
			if expr.ResolvedType.IsFixedArray() {
				return inferredGoFixedArrayLiteral(elements), nil
			}
			return inferredGoSliceLiteral(elements), nil
		}
		literal := &goast.CompositeLit{Type: goType(expr.ResolvedType), Elts: elements}
		if !expr.ResolvedType.IsArray() {
			// Go can parse the opening brace of a named literal in an if,
			// for or switch header as the start of the statement body.
			return &goast.ParenExpr{X: literal}, nil
		}
		return literal, nil
	case *kinmokuseiAST.ObjectLiteralExpr:
		if expr.ResolvedMapType != nil {
			return generateMapLiteral(*expr.ResolvedMapType, expr.Fields)
		}
		fields := make([]*goast.Field, 0, len(expr.Fields))
		values := make([]goast.Expr, 0, len(expr.Fields))
		indices := make([]int, len(expr.Fields))
		for i := range indices {
			indices[i] = i
		}
		sort.Slice(indices, func(i, j int) bool { return expr.Fields[indices[i]].Name < expr.Fields[indices[j]].Name })
		for _, i := range indices {
			field := expr.Fields[i]
			resolvedName := expr.ResolvedFieldNames[i]
			if resolvedName == "" {
				resolvedName = field.Name
			}
			fields = append(fields, &goast.Field{
				Names: []*goast.Ident{goast.NewIdent(goName(resolvedName))}, Type: goType(expr.ResolvedFieldTypes[i]),
				Tag: &goast.BasicLit{Kind: token.STRING, Value: "`json:\"" + field.Name + "\"`"},
			})
		}
		// Only the type's field list is canonicalized. Keyed initializers must
		// retain source order so calls and receives are not reordered by name.
		for i, field := range expr.Fields {
			resolvedName := expr.ResolvedFieldNames[i]
			if resolvedName == "" {
				resolvedName = field.Name
			}
			value, err := generateExpression(field.Value)
			if err != nil {
				return nil, err
			}
			values = append(values, &goast.KeyValueExpr{Key: goast.NewIdent(goName(resolvedName)), Value: value})
		}
		orderFieldValues(expr.Fields, values)
		return &goast.CompositeLit{Type: &goast.StructType{Fields: &goast.FieldList{List: fields}}, Elts: values}, nil
	case *kinmokuseiAST.GoCompositeLiteralExpr:
		if expr.ResolvedMapType != nil {
			return generateMapLiteral(*expr.ResolvedMapType, expr.Fields)
		}
		fields := make([]goast.Expr, 0, len(expr.Fields))
		for index, field := range expr.Fields {
			value, err := generateExpression(field.Value)
			if err != nil {
				return nil, err
			}
			name := field.Name
			if index < len(expr.ResolvedFieldNames) && expr.ResolvedFieldNames[index] != "" {
				name = expr.ResolvedFieldNames[index]
			}
			fields = append(fields, &goast.KeyValueExpr{Key: goast.NewIdent(goName(name)), Value: value})
		}
		orderFieldValues(expr.Fields, fields)
		return &goast.CompositeLit{Type: goType(expr.Type), Elts: fields}, nil
	case *kinmokuseiAST.MemberExpr:
		if expr.ReceiverContractHelper != "" && !expr.GenericMethod {
			return generateReceiverContractValue(expr)
		}
		if expr.MethodExpressionReceiver != nil {
			value := &goast.SelectorExpr{X: goType(*expr.MethodExpressionReceiver), Sel: goast.NewIdent(goName(expr.ResolvedName))}
			if expr.MethodExpressionSignature != nil {
				return generateFunctionValueBoundary(*expr.MethodExpressionSignature, expr.MethodExpressionBoundary, expr.Span, value)
			}
			return value, nil
		}
		if expr.Property {
			object, err := generatePropertyReceiver(expr)
			if err != nil {
				return nil, err
			}
			return propertyCall(object, propertyAccessorName(expr, false)), nil
		}
		if expr.Static {
			if expr.UnitVariant {
				return &goast.CallExpr{Fun: goast.NewIdent(goName(expr.ResolvedName))}, nil
			}
			return goast.NewIdent(goName(expr.ResolvedName)), nil
		}
		object, err := generateExpressionWithStorePath(expr.Object, storePath)
		if err != nil {
			return nil, err
		}
		name := expr.ResolvedName
		if name == "" {
			name = expr.Name
		}
		if expr.Super {
			if expr.VirtualOwner != "" {
				name = virtualSlotName(expr.VirtualOwner, name)
			}
			return &goast.SelectorExpr{X: &goast.SelectorExpr{X: goast.NewIdent("this"), Sel: goast.NewIdent(expr.SuperBase)}, Sel: goast.NewIdent(goName(name))}, nil
		}
		if expr.VirtualDispatch {
			object = &goast.SelectorExpr{X: object, Sel: goast.NewIdent(virtualSelfName(expr.VirtualOwner))}
			name = virtualSlotName(expr.VirtualOwner, name)
		}
		return &goast.SelectorExpr{X: object, Sel: goast.NewIdent(goName(name))}, nil
	case *kinmokuseiAST.IndexExpr:
		if expr.Instantiated {
			return generateInstantiatedValue(expr, nil)
		}
		object, err := generateExpressionWithStorePath(expr.Object, storePath)
		if err != nil {
			return nil, err
		}
		index, err := generateExpression(expr.Index)
		if err != nil {
			return nil, err
		}
		if !storePath && evaluationMayHaveEffects(expr.Index) {
			if expr.FixedArrayStorage {
				object = &goast.StarExpr{X: evaluatedValue(&goast.UnaryExpr{Op: token.AND, X: object})}
			} else {
				object = snapshotOrderedValue(expr.Object, object)
			}
		}
		return &goast.IndexExpr{X: object, Index: index}, nil
	case *kinmokuseiAST.SliceExpr:
		object, err := generateExpression(expr.Object)
		if err != nil {
			return nil, err
		}
		generateBound := func(bound kinmokuseiAST.Expression) (goast.Expr, error) {
			if bound == nil {
				return nil, nil
			}
			return generateExpression(bound)
		}
		low, err := generateBound(expr.Low)
		if err != nil {
			return nil, err
		}
		high, err := generateBound(expr.High)
		if err != nil {
			return nil, err
		}
		max, err := generateBound(expr.Max)
		if err != nil {
			return nil, err
		}
		bounds := []goast.Expr{low, high, max}
		orderExpressionList([]kinmokuseiAST.Expression{expr.Low, expr.High, expr.Max}, bounds)
		low, high, max = bounds[0], bounds[1], bounds[2]
		if expressionListMayHaveEffects([]kinmokuseiAST.Expression{expr.Low, expr.High, expr.Max}) {
			if expr.FixedArrayStorage {
				object = &goast.StarExpr{X: evaluatedValue(&goast.UnaryExpr{Op: token.AND, X: object})}
			} else {
				object = snapshotOrderedValue(expr.Object, object)
			}
		}
		if expr.UTF8 {
			unsigned := func(bound goast.Expr) goast.Expr {
				if bound == nil {
					return &goast.BasicLit{Kind: token.INT, Value: "0"}
				}
				return &goast.CallExpr{Fun: goast.NewIdent("uint64"), Args: []goast.Expr{bound}}
			}
			return &goast.CallExpr{Fun: goast.NewIdent("__kinmokuseiSliceUTF8"), Args: []goast.Expr{object, unsigned(low), unsigned(high), goast.NewIdent(strconv.FormatBool(expr.High != nil))}}, nil
		}
		if expr.InitializedOnly {
			return generateInitializedSlice(expr, object, low, high, max), nil
		}
		return &goast.SliceExpr{X: object, Low: low, High: high, Max: max, Slice3: expr.Full}, nil
	case *kinmokuseiAST.NewExpr:
		args := nativeContractExpressions(expr.NativeContractArguments)
		for _, argument := range expr.Arguments {
			generated, err := generateExpression(argument)
			if err != nil {
				return nil, err
			}
			args = append(args, generated)
		}
		name := "New" + expr.ClassName
		if len(expr.NativeContractArguments) != 0 {
			name = nativeImplementationName(name)
		}
		call := &goast.CallExpr{Fun: indexedGoType(goast.NewIdent(name), expr.TypeArguments), Args: args}
		orderExpressionList(expr.Arguments, args[len(args)-len(expr.Arguments):])
		if expr.Expanded {
			call.Ellipsis = token.Pos(1)
		}
		return call, nil
	case *kinmokuseiAST.ClassUpcastExpr:
		value, err := generateExpression(expr.Value)
		if err != nil {
			return nil, err
		}
		return generateClassUpcast(expr, value), nil
	default:
		return nil, fmt.Errorf("unsupported expression %T", expr)
	}
}

func generateClassUpcast(expr *kinmokuseiAST.ClassUpcastExpr, value goast.Expr) goast.Expr {
	if expr.NullableInterface {
		return generateNullableInterfaceUpcast(expr, value)
	}
	return &goast.CallExpr{Fun: indexedGoType(goast.NewIdent(upcastName(expr.SourceClass, expr.TargetClass)), expr.SourceType.GenericArguments), Args: []goast.Expr{value}}
}

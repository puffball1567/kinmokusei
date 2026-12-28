package sema

import (
	"fmt"
	"go/importer"
	gotypes "go/types"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/diagnostic"
	"github.com/puffball1567/kinmokusei/internal/source"
)

type Checker struct {
	callableControlState
	diagnostics                []diagnostic.Diagnostic
	functions                  map[string]functionSymbol
	globals                    map[string]valueSymbol
	scopes                     []map[string]valueSymbol
	classes                    map[string]*classSymbol
	structs                    map[string]*structSymbol
	interfaces                 map[string]*interfaceSymbol
	nativeTypes                map[string]*nativeTypeSymbol
	enums                      map[string]*enumSymbol
	currentClass               string
	allowed                    map[string]map[string]bool
	unimportedReferences       map[source.Span]bool
	goPackages                 map[string]map[string]*goPackageSymbol
	goNamedImports             map[string]map[string]goNamedImport
	goImporter                 gotypes.Importer
	allowUnsafeGo              bool
	goSizes                    gotypes.Sizes
	goFieldReceivers           map[*ast.MemberExpr]gotypes.Type
	callArgumentBorrows        map[ast.Expression]callArgumentBorrow
	goReferences               map[source.Span]ast.GoReference
	goTypeExpressions          map[source.Span]ast.TypeRef
	goTypeExpressionMethods    map[source.Span]map[string]ast.CallableSignature
	callbackBindings           map[ast.CallbackBinding]bool
	inferredTasks              map[ast.TaskCallShape]bool
	goSpreadCalls              map[ast.GoSpreadCallShape]bool
	nativeTypeMethodSets       map[source.Span]ast.NativeTypeMethodSet
	inConstructor              bool
	inFieldInitializer         bool
	fieldInitializerAvailable  map[string]bool
	fieldInitializerStatic     bool
	fieldInitializerArrowDepth int
	callableScopeBases         []int
	capturedWrites             []map[source.Span]source.Span
	loopFlowContexts           []loopFlowContext
	loopCheckMemos             map[ast.Statement]loopCheckMemo
	breakFlowContexts          []breakFlowContext
	suppressFlowEffects        int
	unevaluatedDepth           int // Layout intrinsics inspect types without reading values.
	memberFlow                 map[memberFlowKey]memberFlowState
	memberTypes                map[memberFlowKey]Type
	usesTasks                  bool
	usesExceptions             bool
	usesDecoratorContext       bool
	usesUTF8                   bool
	usesObservation            bool
	usesJSONSnapshot           bool
	usesNonNullKinds           bool
	usesReferenceReads         bool
	nativeTypeIndirectionDepth int
	resolvingNativeAlias       bool
	taskOperandDepth           int
	taskLaunch                 *ast.TaskStartExpr
	callControl                *ast.CallControlStmt
	directCallCallee           ast.Expression
	optionalReceiver           Type
	typeParameterScopes        []map[string]Type
	deferredParameterBounds    map[*gotypes.TypeParam]bool
	pendingBoundInstances      *[]boundInstance
	nativeConstraintsReady     bool
	parameterRangeShapes       map[*gotypes.TypeParam]Type
	parameterDeleteKeys        map[*gotypes.TypeParam]Type
	parameterCollectionTerms   map[*gotypes.TypeParam][]Type
	deferredIntersectionTerms  map[*gotypes.TypeParam][][]deferredIntersectionTerm
	functionTypeParameters     map[*ast.FunctionDecl]map[string]Type
	receiverTypeParameters     map[*ast.MethodDecl]map[string]Type
	methodTypeParameters       map[*ast.MethodDecl]map[string]Type
	validFallthrough           map[*ast.BranchStmt]bool
	resolvedBranchTargets      map[*ast.BranchStmt]ast.Statement
	gotoTargetBlocks           map[*ast.BranchStmt]*ast.BlockStmt
	capturedMemberWrites       []source.Span
	capturedMemberRoots        []map[source.Span]bool
	structGoTypesFinalized     bool
	constantValues             map[ast.Expression]gotypes.TypeAndValue
	arrayLengthChecks          map[ast.Expression]bool
	inFoldedExpression         bool
	globalDependencyOwner      string
	globalDependencies         map[string]map[string]bool
	globalBindingChecks        map[*ast.VariableDecl]globalBindingCheckState
	classConstantChecks        map[*ast.FieldDecl]globalBindingCheckState
	classConstantValues        map[*ast.FieldDecl]gotypes.TypeAndValue
	enumChecks                 map[*ast.EnumDecl]globalBindingCheckState
	checkingLocalArrow         *localArrowInference
	resultErrorUses            map[*bool]resultErrorUse

	nativeInterfaceDeclarations     map[string]*ast.InterfaceDecl
	anonymousInterfaceMembers       map[source.Span][]ast.ObjectTypeField
	nativeInterfaceAliases          map[string]ast.TypeRef
	nativeInterfaceBounds           map[*gotypes.TypeParam]Type
	nativeRawConstraintArguments    map[*gotypes.TypeParam][]Type
	nativeInterfacesReady           bool
	nativeInterfaceArgumentsReady   bool
	pendingNativeInterfaceArguments []nativeInterfaceApplication
	pendingMapKeys                  []pendingMapKey
	pendingNativeGoInstances        []boundInstance
}

type GoInteropPolicy struct {
	AllowUnsafe bool
	GOARCH      string
	GOOS        string
	GoVersion   string // Locked project minimum, e.g. "1.24".
	// Sizes describes the selected Go target, not necessarily the compiler host.
	// A nil value uses the host architecture.
	Sizes gotypes.Sizes
}

func Check(program *ast.Program) []diagnostic.Diagnostic {
	return CheckScoped(program, nil)
}

func CheckScoped(program *ast.Program, allowed map[string]map[string]bool) []diagnostic.Diagnostic {
	return CheckScopedWithGoImporter(program, allowed, importer.Default())
}

func CheckScopedWithGoImporter(program *ast.Program, allowed map[string]map[string]bool, goImporter gotypes.Importer) []diagnostic.Diagnostic {
	return CheckScopedWithGoImporterAndPolicy(program, allowed, goImporter, GoInteropPolicy{})
}

func CheckScopedWithGoImporterAndPolicy(program *ast.Program, allowed map[string]map[string]bool, goImporter gotypes.Importer, policy GoInteropPolicy) []diagnostic.Diagnostic {
	if goImporter == nil {
		goImporter = importer.Default()
	}
	if policy.Sizes == nil {
		policy.Sizes = gotypes.SizesFor("gc", runtime.GOARCH)
	}
	c := &Checker{
		functions: map[string]functionSymbol{}, globals: map[string]valueSymbol{},
		classes: map[string]*classSymbol{}, structs: map[string]*structSymbol{}, interfaces: map[string]*interfaceSymbol{}, nativeTypes: map[string]*nativeTypeSymbol{}, enums: map[string]*enumSymbol{}, allowed: allowed, unimportedReferences: program.UnimportedReferences,
		goPackages: map[string]map[string]*goPackageSymbol{}, goImporter: goImporter, allowUnsafeGo: policy.AllowUnsafe, goSizes: policy.Sizes,
		goNamedImports:            map[string]map[string]goNamedImport{},
		goFieldReceivers:          map[*ast.MemberExpr]gotypes.Type{},
		goReferences:              map[source.Span]ast.GoReference{},
		goTypeExpressions:         map[source.Span]ast.TypeRef{},
		goTypeExpressionMethods:   map[source.Span]map[string]ast.CallableSignature{},
		callbackBindings:          map[ast.CallbackBinding]bool{},
		inferredTasks:             map[ast.TaskCallShape]bool{},
		goSpreadCalls:             map[ast.GoSpreadCallShape]bool{},
		deferredIntersectionTerms: map[*gotypes.TypeParam][][]deferredIntersectionTerm{},
		nativeTypeMethodSets:      map[source.Span]ast.NativeTypeMethodSet{},

		nativeInterfaceDeclarations:  map[string]*ast.InterfaceDecl{},
		anonymousInterfaceMembers:    map[source.Span][]ast.ObjectTypeField{},
		nativeInterfaceAliases:       map[string]ast.TypeRef{},
		nativeInterfaceBounds:        map[*gotypes.TypeParam]Type{},
		nativeRawConstraintArguments: map[*gotypes.TypeParam][]Type{},

		memberFlow: map[memberFlowKey]memberFlowState{}, memberTypes: map[memberFlowKey]Type{},
		functionTypeParameters: map[*ast.FunctionDecl]map[string]Type{},
		receiverTypeParameters: map[*ast.MethodDecl]map[string]Type{},
		methodTypeParameters:   map[*ast.MethodDecl]map[string]Type{},
		validFallthrough:       map[*ast.BranchStmt]bool{},
		globalBindingChecks:    map[*ast.VariableDecl]globalBindingCheckState{},
		classConstantChecks:    map[*ast.FieldDecl]globalBindingCheckState{},
		classConstantValues:    map[*ast.FieldDecl]gotypes.TypeAndValue{},
		enumChecks:             map[*ast.EnumDecl]globalBindingCheckState{},
		globalDependencies:     map[string]map[string]bool{},
		constantValues:         map[ast.Expression]gotypes.TypeAndValue{},
		arrayLengthChecks:      map[ast.Expression]bool{},
		resultErrorUses:        map[*bool]resultErrorUse{},
	}
	c.installExceptionBuiltin()
	c.declareGoPackages(program)
	c.predeclareArrayLengthBindings(program)
	c.predeclareInterfaceNames(program)
	c.predeclareNamedTypes(program)
	c.predeclareStaticFields(program)
	c.declareNativeConstraints(program)
	c.finalizeDeferredTypeParameterConstraints(program)
	c.declareNativeTypes(program)
	c.declareStructs(program)
	c.finalizeNativeStructGoTypes(program)
	c.structGoTypesFinalized = true
	c.declareNativeTypes(program)
	c.declareNativeConstraints(program)
	c.finalizeDeferredTypeParameterConstraints(program)
	c.declareInterfaces(program)
	c.nativeInterfacesReady = true
	c.declareNativeConstraints(program)
	c.finalizeDeferredTypeParameterConstraints(program)
	c.declareClasses(program)
	c.declareTopLevel(program)
	c.declareReceiverMethods(program)
	c.nativeInterfaceArgumentsReady = true
	c.validatePendingMapKeys()
	c.validatePendingNativeInterfaceArguments()
	c.validatePendingNativeGoInstances()
	c.validateStructValueCycles(program)
	for _, decl := range c.globalCheckOrder(program) {
		c.ensureGlobalBindingChecked(decl)
	}
	for _, decl := range program.Declarations {
		if decl, ok := decl.(*ast.EnumDecl); ok {
			c.ensureEnumChecked(decl)
		}
	}
	for _, decl := range program.Declarations {
		if decl, ok := decl.(*ast.ClassDecl); ok {
			c.checkClass(decl)
		}
	}
	for _, decl := range program.Declarations {
		if decl, ok := decl.(*ast.StructDecl); ok {
			c.checkStruct(decl)
		}
	}
	for _, decl := range program.Declarations {
		if decl, ok := decl.(*ast.MethodDecl); ok {
			c.pushTypeParameterScope(c.receiverTypeParameters[decl])
			receiver := decl.ReceiverType
			if receiver.IsPointer() && receiver.Pointee != nil {
				receiver = *receiver.Pointee
			}
			if _, exists := c.nativeTypes[receiver.Name]; exists {
				c.checkNativeTypeMethod(decl, decl.ReceiverName, receiver.Name)
			} else {
				c.checkStructMethod(decl, decl.ReceiverName, receiver.Name)
			}
			c.popTypeParameterScope()
		}
	}
	for _, decl := range program.Declarations {
		if decl, ok := decl.(*ast.FunctionDecl); ok {
			c.checkFunction(decl, policy)
		}
	}
	c.checkWasmExportNames(program, policy.GOOS)
	c.checkGlobalInitializationCycles(program)
	c.checkDecorators(program)
	c.checkSourceExports(program)
	c.checkCABIExports(program)
	c.markResolvedTypeRefs(program)
	c.checkGeneratedNames(program)
	if len(c.diagnostics) == 0 {
		c.checkGoExportBoundOrder(program)
	}
	c.recordTypeParameterMethods(program)
	c.recordPromotedStructMembers(program)
	program.GoReferences = c.goReferences
	program.GoTypeExpressions = c.goTypeExpressions
	program.GoTypeExpressionMethods = c.goTypeExpressionMethods
	program.CallbackBindings = c.callbackBindings
	program.InferredTasks = c.inferredTasks
	program.GoSpreadCalls = c.goSpreadCalls
	program.NativeTypeMethodSets = c.nativeTypeMethodSets
	c.reportUnusedResultErrors()
	program.UsesTasks = c.usesTasks
	program.UsesExceptions = c.usesExceptions
	program.UsesDecoratorContext = c.usesDecoratorContext
	program.UsesUTF8 = c.usesUTF8
	program.UsesObservation = c.usesObservation
	program.UsesJSONSnapshot = c.usesJSONSnapshot
	program.UsesNonNullKinds = c.usesNonNullKinds
	program.UsesReferenceReads = c.usesReferenceReads
	return c.diagnostics
}

func (c *Checker) checkBlock(block *ast.BlockStmt, nested bool) {
	if nested {
		c.pushScope()
		defer c.popScope()
	}
	if c.blockScopeCounts == nil {
		c.blockScopeCounts = map[*ast.BlockStmt]int{}
	}
	c.blockScopeCounts[block] = len(c.scopes)
	defer delete(c.blockScopeCounts, block)
	terminated := false
	var reachableFlow *nullableFlowSnapshot
	groupEnd := 0
	for index, stmt := range block.Statements {
		if index >= groupEnd {
			group := ast.LocalArrowGroup(block.Statements[index:])
			groupEnd = index + len(group)
			if len(group) > 1 {
				c.predeclareLocalArrowGroup(group)
			}
		}
		labelFallsThrough := !terminated
		if terminated && hasNamedLabel(stmt) {
			if reachableFlow != nil {
				c.suppressFlowEffects--
				c.restoreNullableFlow(*reachableFlow)
				reachableFlow = nil
			}
			terminated = false
		}
		if !terminated {
			if label, ok := stmt.(*ast.LabeledStmt); ok {
				c.checkLabeledStatement(label, labelFallsThrough)
			} else {
				c.checkStatement(stmt)
			}
			terminated = statementDefinitelyStopsBlock(stmt)
			continue
		}
		if reachableFlow == nil {
			snapshot := c.snapshotNullableFlow()
			reachableFlow = &snapshot
			c.suppressFlowEffects++
		}
		c.checkStatement(stmt)
	}
	if reachableFlow != nil {
		c.suppressFlowEffects--
		c.restoreNullableFlow(*reachableFlow)
	}
}

func (c *Checker) checkStatement(stmt ast.Statement) {
	if len(c.exceptionFlows) != 0 {
		defer func() {
			if !statementDefinitelyStopsBlock(stmt) {
				c.recordExceptionFlow()
			}
		}()
	}
	switch stmt := stmt.(type) {
	case *ast.LabeledStmt:
		c.checkLabeledStatement(stmt, true)
	case *ast.VariableDecl:
		c.checkLocalBinding(stmt)
	case *ast.MultiVariableDecl:
		c.checkMultiVariableDeclaration(stmt)
	case *ast.ReturnStmt:
		if c.exceptionDepth != 0 {
			stmt.CrossesTry = true
			if c.namedResultType != nil {
				stmt.NamedResultCount = len(c.namedResultType.NamedResults)
			}
			if c.result.Kind == MultiValue {
				stmt.ResultType = typeRefFromType(c.result, stmt.Span)
			}
		}
		if c.inConstructor {
			c.report(stmt.Span, "constructors cannot return early; use conditional initialization and let the constructor complete")
		}
		if c.arrowReturns != nil {
			c.collectArrowReturn(stmt)
			c.reportOrDeferTasksBeforeReturn()
			return
		}
		if len(stmt.AdditionalValues) != 0 {
			c.checkMultipleReturn(stmt)
			c.reportOrDeferTasksBeforeReturn()
			return
		}
		if c.result.Kind == Result {
			c.checkResultReturn(stmt)
			c.reportOrDeferTasksBeforeReturn()
			return
		}
		if stmt.Value == nil {
			if c.namedResultType != nil {
				c.checkBareNamedReturn(stmt.Span)
			} else if c.result.Kind != Void {
				c.report(stmt.Span, fmt.Sprintf("expected return value of type %s", c.result.Name))
			}
			c.reportOrDeferTasksBeforeReturn()
			return
		}
		value := c.checkStorageExpressionExpectedSlot(&stmt.Value, c.result)
		if c.result.Kind == Void {
			c.report(stmt.Value.GetSpan(), "void function cannot return a value")
		} else {
			c.requireAssignable(c.result, value, stmt.Value.GetSpan())
		}
		c.reportOrDeferTasksBeforeReturn()
	case *ast.ThrowStmt:
		c.usesExceptions = true
		if stmt.Bare {
			if len(c.catchTargets) == 0 {
				c.report(stmt.Span, "bare throw may only be used inside a catch block")
			} else {
				stmt.RethrowOffset = c.catchTargets[len(c.catchTargets)-1]
			}
			c.reportPendingTasksBeforeExit()
			return
		}
		value := c.singleValue(c.checkExpression(stmt.Value), stmt.Value.GetSpan())
		c.requireAssignable(builtins["error"], value, stmt.Value.GetSpan())
		c.reportPendingTasksBeforeExit()
	case *ast.TryStmt:
		c.checkTryStatement(stmt)
	case *ast.IfStmt:
		condition, trueFlow, falseFlow := c.checkCondition(stmt.Condition)
		if condition.Kind != Invalid && !condition.IsBoolean() {
			c.report(stmt.Condition.GetSpan(), fmt.Sprintf("if condition must be boolean, got %s", condition.Name))
		}
		entryFlow := c.snapshotNullableFlow()

		c.restoreNullableFlow(trueFlow)
		c.checkBlock(stmt.Then, true)
		thenFlow := c.snapshotNullableFlow()

		c.restoreNullableFlow(falseFlow)
		if stmt.Else != nil {
			c.checkStatementBranch(stmt.Else)
		}
		elseFlow := c.snapshotNullableFlow()

		continuing := make([]nullableFlowSnapshot, 0, 2)
		if !statementDefinitelyStopsBlock(stmt.Then) {
			continuing = append(continuing, thenFlow)
		}
		if stmt.Else == nil || !statementDefinitelyStopsBlock(stmt.Else) {
			continuing = append(continuing, elseFlow)
		}
		c.restoreNullableFlow(c.mergeNullableFlow(entryFlow, continuing...))
	case *ast.BlockStmt:
		c.checkBlock(stmt, true)
	case *ast.ExpressionStmt:
		if receive, ok := stmt.Value.(*ast.UnaryExpr); ok && receive.Operator == "<-" {
			c.checkChannelReceiveAccess(receive, false, true)
			return
		}
		if propagated, ok := stmt.Value.(*ast.PropagateExpr); ok {
			value := c.checkPropagateExpression(propagated)
			if value.Kind != Invalid && value.Kind != Void {
				c.report(stmt.Span, fmt.Sprintf("propagated result of type %s must be bound to a variable", value.String()))
			}
			return
		}
		diagnosticCount := len(c.diagnostics)
		value := c.checkExpression(stmt.Value)
		if call, ok := stmt.Value.(*ast.CallExpr); ok && value.Kind != Invalid && len(c.diagnostics) == diagnosticCount {
			if call.Conversion {
				c.report(stmt.Span, "conversion result must be used; bind it or explicitly discard with _")
			} else if name := unusedBuiltinResult(call); name != "" {
				c.report(stmt.Span, name+" result must be used; bind it or explicitly discard with _")
			}
		}
		if value.Kind == Result {
			c.report(stmt.Span, resultUsageMessage)
		}
		if !isAllowedExpressionStatement(stmt.Value) {
			c.report(stmt.Span, "only function calls and Go channel receives may be used as expression statements")
		}
	case *ast.AssignmentStmt:
		if target, ok := stmt.Target.(*ast.IdentifierExpr); ok && target.Name == "_" && (stmt.Operator == "" || stmt.Operator == "=") {
			stmt.DiscardArity = c.checkDiscard(&stmt.Value, ast.TypeRef{}, false)
			return
		}
		target := c.checkAssignmentTarget(stmt.Target)
		if target.Kind == Task {
			c.report(stmt.Target.GetSpan(), "Task bindings cannot be reassigned")
		}
		if stmt.Operator == "" || stmt.Operator == "=" {
			c.prepareFieldStoreReceivers(stmt.Target)
			value := c.checkStorageExpressionExpectedSlot(&stmt.Value, target)
			c.requireAssignable(target, value, stmt.Value.GetSpan())
			c.updateAssignmentFlow(stmt.Target, value, stmt.Value)
		} else {
			c.markAssignmentTargetRead(stmt.Target)
			value := c.singleValue(c.checkExpression(stmt.Value), stmt.Value.GetSpan())
			operator := strings.TrimSuffix(stmt.Operator, "=")
			result := c.checkBinaryOperands(&ast.BinaryExpr{Left: stmt.Target, Operator: operator, Right: stmt.Value, Span: stmt.Span}, target, value)
			c.requireAssignable(target, result, stmt.Value.GetSpan())
			c.invalidateMemberWriteTarget(stmt.Target, stmt.Span)
		}
	case *ast.IncDecStmt:
		target := c.checkAssignmentTarget(stmt.Target)
		c.markAssignmentTargetRead(stmt.Target)
		if target.Kind != Invalid && !target.IsNumeric() {
			c.report(stmt.Span, fmt.Sprintf("operator %s requires a numeric assignable operand", stmt.Operator))
		}
		c.invalidateMemberWriteTarget(stmt.Target, stmt.Span)
	case *ast.MultiAssignmentStmt:
		c.checkMultiAssignment(stmt)
	case *ast.WhileStmt:
		entryFlow := c.snapshotNullableFlow()
		c.checkLoopFixedPoint(stmt, entryFlow, func() (nullableFlowSnapshot, bool) {
			c.checkLoopCondition(stmt.Condition)
			stmt.GuaranteedEntry = c.expressionAlwaysTrue(stmt.Condition)
			c.loopDepth++
			c.checkBlock(stmt.Body, true)
			c.loopDepth--
			return c.snapshotNullableFlow(), !statementDefinitelyStopsBlock(stmt.Body)
		})
	case *ast.ForStmt:
		c.pushScope()
		if stmt.Initializer != nil {
			if variable, ok := stmt.Initializer.(*ast.VariableDecl); ok {
				if _, propagated := variable.Value.(*ast.PropagateExpr); propagated {
					c.report(variable.Value.GetSpan(), "result propagation cannot be used in a for-loop initializer")
				}
			}
			c.checkStatement(stmt.Initializer)
			if variable, ok := stmt.Initializer.(*ast.VariableDecl); ok {
				// Go for initializers always introduce iteration storage, even for const.
				variable.GoConstant = false
			}
		}
		entryFlow := c.snapshotNullableFlow()
		c.checkLoopFixedPoint(stmt, entryFlow, func() (nullableFlowSnapshot, bool) {
			if stmt.Condition != nil {
				c.checkLoopCondition(stmt.Condition)
				stmt.GuaranteedEntry = c.expressionAlwaysTrue(stmt.Condition)
			}
			bodyEntry := c.snapshotNullableFlow()
			c.loopDepth++
			c.checkBlock(stmt.Body, true)
			backedge, continues := c.checkForPostFlow(stmt, bodyEntry)
			c.loopDepth--
			return backedge, continues
		})
		c.popScope()
	case *ast.ForRangeStmt:
		types := c.prepareForRange(stmt)
		iterator := stmt.Kind == ast.IteratorRange || stmt.Kind == ast.IteratorPairRange || stmt.Kind == ast.IteratorZeroRange
		if iterator {
			c.recordMemberWrite(stmt.Span)
			c.invalidateAllMemberFacts(stmt.Span, "an iterator call with unknown mutation effects")
		}
		entryFlow := c.snapshotNullableFlow()
		c.checkLoopFixedPoint(stmt, entryFlow, func() (nullableFlowSnapshot, bool) {
			if iterator {
				c.invalidateAllMemberFacts(stmt.Span, "an iterator advancing between yields")
			}
			c.checkForRangeBody(stmt, types)
			return c.snapshotNullableFlow(), !statementDefinitelyStopsBlock(stmt.Body)
		})
		if iterator {
			c.invalidateAllMemberFacts(stmt.Span, "an iterator completing after its last yield")
		}
	case *ast.SelectStmt:
		c.checkSelect(stmt)
	case *ast.ValueSwitchStmt:
		c.checkValueSwitch(stmt)
	case *ast.TypeSwitchStmt:
		c.checkTypeSwitch(stmt)
	case *ast.BranchStmt:
		if stmt.Kind == ast.FallthroughBranch {
			if !c.validFallthrough[stmt] {
				c.report(stmt.Span, "fallthrough may only be used as the final statement of a non-final value switch case")
			}
			return
		}
		if stmt.Kind == ast.BreakBranch && c.loopDepth == 0 && c.breakableDepth == 0 {
			c.report(stmt.Span, "break may only be used inside a loop, switch, or select")
		}
		if stmt.Kind == ast.ContinueBranch && c.loopDepth == 0 {
			c.report(stmt.Span, "continue may only be used inside a loop")
		}
		if stmt.Kind == ast.GotoBranch {
			c.checkGotoTasks(stmt)
			c.invalidateControlTransferFlow(stmt.Span)
			return
		}
		c.recordBranchFlow(stmt)
	case *ast.CallControlStmt:
		call, ok := stmt.Value.(*ast.CallExpr)
		if !ok {
			c.checkExpression(stmt.Value)
			return
		}
		diagnosticCount := len(c.diagnostics)
		previousControl := c.callControl
		c.callControl = stmt
		value := c.checkExpression(call)
		c.callControl = previousControl
		if name := unusedBuiltinResult(call); name != "" && value.Kind != Invalid && len(c.diagnostics) == diagnosticCount {
			keyword := "defer"
			if stmt.Kind == ast.GoCall {
				keyword = "go"
			}
			c.report(call.Span, keyword+" cannot discard the result of "+name+"; use a function that explicitly handles the result")
		}
		if value.Kind == Result {
			keyword := "defer"
			if stmt.Kind == ast.GoCall {
				keyword = "go"
			}
			c.report(call.Span, fmt.Sprintf("%s cannot discard a Result; consume it with ? in a Result function", keyword))
		}
		if call.Conversion {
			keyword := "defer"
			if stmt.Kind == ast.GoCall {
				keyword = "go"
			}
			c.report(call.Span, keyword+" requires a function or method call; type conversions are not calls")
		}
	case *ast.DetachStmt:
		c.usesTasks = true
		c.taskOperandDepth++
		task := c.singleValue(c.checkExpression(stmt.Value), stmt.Value.GetSpan())
		c.taskOperandDepth--
		if task.Kind != Task || task.Element == nil {
			if task.Kind != Invalid {
				c.report(stmt.Value.GetSpan(), fmt.Sprintf("detach requires Task<T>, got %s", task.String()))
			}
			return
		}
		c.consumeTask(stmt.Value)
		result := *task.Element
		stmt.ResultTask = result.Kind == Result
		stmt.Void = result.Kind == Void || stmt.ResultTask && result.Element != nil && result.Element.Kind == Void
		value := result
		if stmt.ResultTask && result.Element != nil {
			value = *result.Element
		}
		stmt.ValueType = c.taskConsumptionType(value, stmt.ResultTask, stmt.Span)
	case *ast.ChannelSendStmt:
		c.checkChannelSend(stmt)
	}
}

func (c *Checker) checkExpression(expr ast.Expression) (result Type) {
	if len(c.exceptionFlows) != 0 {
		defer c.recordExceptionFlow()
	}
	if expr == nil {
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	if slot := ast.ReferenceReadSlot(expr); slot != nil {
		*slot = nil
		defer func() { c.checkReferenceRead(expr, result) }()
	}
	switch expr := expr.(type) {
	case *ast.RegexExpr:
		return c.checkRegexLiteral(expr)
	case *ast.MatchExpr:
		return c.checkMatch(expr, nil, false)
	case *ast.OptionalChainExpr:
		return c.checkOptionalChain(expr, nil)
	case *ast.OptionalReceiverExpr:
		return c.optionalReceiver
	case *ast.LiteralExpr:
		switch expr.Kind {
		case ast.IntegerLiteral:
			return Type{Kind: UntypedInt, Name: "integer literal"}
		case ast.FloatLiteral, ast.ImaginaryLiteral:
			return c.finishNumeric(expr, gotypes.NewPackage("kinmokusei.synthetic/literal", "literal"), scalarLiteralTree(expr))
		case ast.StringLiteral:
			if value, err := strconv.Unquote(expr.Text); err == nil && !utf8.ValidString(value) {
				c.report(expr.Span, "string literal is not valid UTF-8; use a bstring literal (b\"...\") for raw bytes")
			}
			return preserveUntypedScalar(builtins["string"], gotypes.Typ[gotypes.UntypedString])
		case ast.ByteStringLiteral:
			return preserveUntypedScalar(builtins["bstring"], gotypes.Typ[gotypes.UntypedString])
		case ast.BooleanLiteral:
			return untypedBoolean()
		case ast.NilLiteral:
			return Type{Kind: Nil, Name: "nil"}
		case ast.NullLiteral:
			return Type{Kind: Null, Name: "null"}
		}
	case *ast.IdentifierExpr:
		if c.inFieldInitializer && (expr.Name == "this" || expr.Name == "super") {
			c.report(expr.Span, "class field initializers cannot reference this or super; use the constructor")
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		if symbol, ok := c.lookupSymbol(expr.Name, expr.Span); ok {
			expr.ResolvedDeclaration = symbol.declarationSpan
			expr.GoConstant = symbol.declaration != nil && symbol.declaration.GoConstant
			if symbol.typeInfo.Kind == Task && c.taskOperandDepth == 0 {
				c.report(expr.Span, "Task values may only be consumed by await or detach and cannot be copied or passed")
			}
			if expr.GoConstant && isScalarConstantType(symbol.typeInfo) {
				if info, known := c.checkedNumericConstant(expr, symbol.typeInfo); known {
					if c.constantValues == nil {
						c.constantValues = map[ast.Expression]gotypes.TypeAndValue{}
					}
					c.constantValues[expr] = info
					if basic, ok := info.Type.(*gotypes.Basic); ok && basic.Info()&gotypes.IsUntyped != 0 {
						if basic.Kind() == gotypes.UntypedString || basic.Kind() == gotypes.UntypedBool {
							return preserveUntypedScalar(symbol.typeInfo, basic)
						}
						if basic.Kind() == gotypes.UntypedInt {
							return Type{Kind: UntypedInt, Name: "integer constant"}
						}
						return Type{Kind: GoBasic, Name: basic.Name(), GoType: basic}
					}
				}
			}
			return symbol.typeInfo
		}
		if imported := c.lookupGoPackage(expr.Span.Path, expr.Name); imported != nil {
			expr.ResolvedDeclaration = imported.declaration.AliasSpan
			if imported.declaration.ResolvedAlias != "" {
				expr.Name = imported.declaration.ResolvedAlias
			}
			return Type{Kind: GoPackage, Name: expr.Name, GoPackage: imported}
		}
		if imported, ok := c.lookupNamedGoImport(expr.Name, expr.Span); ok {
			callable := c.checkNamedGoIdentifier(expr, imported)
			if callable.Generic {
				c.report(expr.Span, "generic Go functions must be called before they can be used as values")
			}
			return callable
		}
		if function, ok := c.functions[expr.Name]; ok && c.isTopLevelAllowed(expr.Span, expr.Name) {
			c.recordGlobalDependency(expr.Name)
			expr.ResolvedDeclaration = function.declarationSpan
			callable := callableTypeForFunction(function)
			if callable.Generic {
				c.report(expr.Span, fmt.Sprintf("generic function %q must be called before it can be used as a value", expr.Name))
			}
			return callable
		}
		if named, ok := c.nativeTypes[expr.Name]; ok && c.isTopLevelAllowed(expr.Span, expr.Name) {
			expr.ResolvedDeclaration = named.declaration.NameSpan
			c.nativeMethodExpressionReceiver(expr)
			c.report(expr.Span, fmt.Sprintf("type %q cannot be used as a value; call it with one argument to convert", expr.Name))
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		if _, _, found := c.nativeMethodExpressionReceiver(expr); found {
			c.report(expr.Span, fmt.Sprintf("type %q cannot be used as a value", expr.Name))
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		c.report(expr.Span, fmt.Sprintf("undefined name %q", expr.Name))
		return Type{Kind: Invalid, Name: "<invalid>"}
	case *ast.UnaryExpr:
		if expr.Operator == "!" {
			result, _, _ := c.checkCondition(expr)
			return result
		}
		return c.checkConstantOperation(expr, c.checkUnary(expr))
	case *ast.BinaryExpr:
		if expr.Operator == "??" {
			return c.checkCoalesce(expr, nil)
		}
		if expr.Operator == "&&" || expr.Operator == "||" {
			result, _, _ := c.checkCondition(expr)
			return result
		}
		return c.checkConstantOperation(expr, c.checkBinary(expr))
	case *ast.GoTypeAssertionExpr:
		return c.checkGoTypeAssertion(expr)
	case *ast.TaskStartExpr:
		return c.checkTaskStart(expr)
	case *ast.AwaitExpr:
		return c.checkAwait(expr)
	case *ast.PropagateExpr:
		c.report(expr.Span, "result propagation may only be used as a variable initializer or as a void expression statement")
		return c.checkPropagateExpression(expr)
	case *ast.CallExpr:
		diagnosticStart := len(c.diagnostics)
		result := c.checkCall(expr)
		if len(c.diagnostics) != diagnosticStart {
			return result
		}
		return c.checkConstantOperation(expr, result)
	case *ast.ArrowExpr:
		return c.checkArrow(expr)
	case *ast.ArrayLiteralExpr:
		return c.checkArrayLiteral(expr)
	case *ast.ObjectLiteralExpr:
		return c.checkObjectLiteral(expr)
	case *ast.GoCompositeLiteralExpr:
		return c.checkGoCompositeLiteral(expr)
	case *ast.MemberExpr:
		member := c.checkMember(expr)
		if expr.Go && member.Generic && c.directCallCallee != expr {
			c.report(expr.Span, "generic Go functions must be called before they can be used as values")
		}
		return member
	case *ast.IndexExpr:
		return c.checkIndex(expr, false)
	case *ast.SliceExpr:
		return c.checkSlice(expr)
	case *ast.NewExpr:
		return c.checkNew(expr)
	case *ast.ClassUpcastExpr:
		return c.resolveType(expr.TargetType)
	}
	return Type{Kind: Invalid, Name: "<invalid>"}
}

func (c *Checker) report(span source.Span, message string) {
	for _, existing := range c.diagnostics {
		if existing.Message == message && existing.Span.Path == span.Path && existing.Span.Start == span.Start && existing.Span.End == span.End {
			return
		}
	}
	c.diagnostics = append(c.diagnostics, diagnostic.Diagnostic{Message: message, Span: span})
}

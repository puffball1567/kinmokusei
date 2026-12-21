package sema

import (
	"fmt"
	"sort"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/source"
)

func (c *Checker) isTaskLaunch(call *ast.CallExpr) bool {
	return c.taskLaunch != nil && c.taskLaunch.Call == call
}

func (c *Checker) needsPrivateTaskShiftContext(call *ast.CallExpr, callable Type) bool {
	for i, argument := range call.Arguments {
		// An inferred local defaults an untyped shift to int or float64.
		if c.hasDeferredShift(argument) && !typeNameableForEmission(genericArgumentParameter(callable, call, i)) {
			return true
		}
	}
	return false
}

func privateTaskVariadicLiteral(call *ast.CallExpr, callable Type) ast.TaskVariadicLiteral {
	last := len(call.Arguments) - 1
	if !call.Expanded || !callable.Variadic || last < 0 || len(call.Arguments) != len(callable.Parameters) {
		return ast.NoTaskVariadicLiteral
	}
	literal, ok := call.Arguments[last].(*ast.ArrayLiteralExpr)
	if !ok || !literal.ResolvedType.IsArray() {
		return ast.NoTaskVariadicLiteral
	}
	element := callable.Parameters[last]
	native, ok := goTypeOf(element)
	if !ok || underlyingGoInterface(native) == nil || typeNameableForEmission(element) {
		return ast.NoTaskVariadicLiteral
	}
	if len(literal.Elements) == 0 {
		return ast.TaskEmptyVariadicSlice
	}
	return ast.TaskVariadicElements
}

func taskCallShape(call *ast.CallExpr, parameters int, variadic, void bool) ast.TaskCallShape {
	for _, argument := range call.Arguments {
		if index, ok := argument.(*ast.IndexExpr); ok && index.CallbackBinding != nil {
			parameters -= index.CallbackBinding.Consumed
		}
	}
	if variadic {
		parameters = max(1, parameters)
	}
	return ast.TaskCallShape{Parameters: parameters, Variadic: variadic, Void: void}
}

func (c *Checker) checkTaskStart(expr *ast.TaskStartExpr) Type {
	c.usesTasks = true
	expr.Inferred = nil
	expr.InputTypes = nil
	previous := c.taskLaunch
	c.taskLaunch = expr
	result := c.checkExpression(expr.Call)
	c.taskLaunch = previous
	if expr.Call.Conversion {
		c.report(expr.Call.Span, "go expression requires a function or method call; type conversions are not calls")
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	if expr.Call.Builtin != ast.NotBuiltinCall {
		c.report(expr.Call.Span, "go expression does not support compiler built-ins; wrap the operation in a function")
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	if result.Kind == Invalid {
		return result
	}
	if result.Kind == MultiValue {
		c.report(expr.Call.Span, "go expression cannot start a raw multiple-result Go call; wrap it in a Result-returning Kinmokusei function")
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	expr.ResultTask = result.Kind == Result
	expr.Void = result.Kind == Void || expr.ResultTask && result.Element != nil && result.Element.Kind == Void
	value := result
	if result.Kind == Result && result.Element != nil {
		value = *result.Element
	}
	if expr.Inferred != nil {
		c.inferredTasks[*expr.Inferred] = true
	} else if !expr.ResultTask && !expr.Void && !typeNameableForEmission(value) {
		call := expr.Call
		if call.Signature == nil || call.GenericCall {
			c.report(call.Span, "cannot infer Task storage for this private result; use a wrapper with a public result type")
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		shape := taskCallShape(call, len(call.Signature.ParameterTypes), call.Signature.Variadic, false)
		expr.Inferred = &shape
		c.inferredTasks[shape] = true
	} else {
		c.prepareGoTypeForEmission(&value, expr.Span)
		expr.ValueType = typeRefFromType(value, expr.Span)
	}
	return Type{Kind: Task, Name: "Task", Element: &result}
}

func (c *Checker) checkAwait(expr *ast.AwaitExpr) Type {
	c.usesTasks = true
	c.taskOperandDepth++
	task := c.singleValue(c.checkExpression(expr.Value), expr.Value.GetSpan())
	c.taskOperandDepth--
	if task.Kind != Task || task.Element == nil {
		if task.Kind != Invalid {
			c.report(expr.Value.GetSpan(), fmt.Sprintf("await requires Task<T>, got %s", task.String()))
		}
		return Type{Kind: Invalid, Name: "<invalid>"}
	}
	c.consumeTask(expr.Value)
	result := *task.Element
	expr.ResultTask = result.Kind == Result
	expr.Void = result.Kind == Void || expr.ResultTask && result.Element != nil && result.Element.Kind == Void
	value := result
	if expr.ResultTask && result.Element != nil {
		value = *result.Element
	}
	expr.ValueType = c.taskConsumptionType(value, expr.ResultTask, expr.Span)
	return result
}

// An unspecified value type tells await/detach to infer it from the Task.
func (c *Checker) taskConsumptionType(value Type, resultTask bool, span source.Span) ast.TypeRef {
	if !resultTask && !typeNameableForEmission(value) {
		return ast.TypeRef{}
	}
	c.prepareGoTypeForEmission(&value, span)
	return typeRefFromType(value, span)
}

func (c *Checker) rejectTaskAPIType(value Type, span source.Span, context string) {
	if containsTaskType(value) {
		c.report(span, fmt.Sprintf("%s cannot contain Task; Task is a non-escaping local capability", context))
	}
}

func containsTaskType(value Type) bool {
	return containsTaskTypeSeen(value, map[string]bool{})
}

func containsTaskTypeSeen(value Type, visiting map[string]bool) bool {
	if value.Kind == Task {
		return true
	}
	if value.Kind == Struct {
		if visiting[value.Name] {
			return false
		}
		visiting[value.Name] = true
		defer delete(visiting, value.Name)
	}
	if value.Element != nil && containsTaskTypeSeen(*value.Element, visiting) {
		return true
	}
	if value.Key != nil && containsTaskTypeSeen(*value.Key, visiting) {
		return true
	}
	if value.Result != nil && containsTaskTypeSeen(*value.Result, visiting) {
		return true
	}
	for _, parameter := range value.Parameters {
		if containsTaskTypeSeen(parameter, visiting) {
			return true
		}
	}
	if value.Kind == Object || value.Kind == Struct {
		for _, field := range value.Fields {
			if containsTaskTypeSeen(field, visiting) {
				return true
			}
		}
	}
	return false
}

func (c *Checker) consumeTask(expression ast.Expression) {
	if _, direct := expression.(*ast.TaskStartExpr); direct {
		return
	}
	identifier, ok := expression.(*ast.IdentifierExpr)
	if !ok {
		c.report(expression.GetSpan(), "await and detach require a Task variable or a direct go expression")
		return
	}
	for index := len(c.scopes) - 1; index >= 0; index-- {
		symbol, exists := c.scopes[index][identifier.Name]
		if !exists {
			continue
		}
		for _, callableBase := range c.callableScopeBases {
			if index < callableBase {
				c.report(identifier.Span, fmt.Sprintf("Task %q cannot be captured by a closure", identifier.Name))
				return
			}
		}
		switch symbol.taskState {
		case taskPending:
			symbol.taskState = taskConsumed
		case taskConsumed:
			c.report(identifier.Span, fmt.Sprintf("Task %q has already been consumed", identifier.Name))
		case taskMaybeConsumed:
			c.report(identifier.Span, fmt.Sprintf("Task %q may already have been consumed on another control-flow path", identifier.Name))
		default:
			c.report(identifier.Span, fmt.Sprintf("value %q is not a consumable Task binding", identifier.Name))
		}
		c.scopes[index][identifier.Name] = symbol
		return
	}
}

func (c *Checker) reportUnconsumedTasks(scope map[string]valueSymbol) {
	names := make([]string, 0, len(scope))
	for name := range scope {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		symbol := scope[name]
		switch symbol.taskState {
		case taskPending:
			c.report(symbol.declarationSpan, fmt.Sprintf("Task %q must be consumed with await or detach before leaving its scope", name))
		case taskMaybeConsumed:
			c.report(symbol.declarationSpan, fmt.Sprintf("Task %q is not consumed on every control-flow path", name))
		}
	}
}

func (c *Checker) reportPendingTasksBeforeExit() {
	// Returning or propagating from a callback does not exit its enclosing
	// callable. Task capture is checked separately by consumeTask.
	base := 0
	if len(c.callableScopeBases) != 0 {
		base = c.callableScopeBases[len(c.callableScopeBases)-1]
	}
	for _, scope := range c.scopes[base:] {
		c.reportUnconsumedTasks(scope)
	}
}

// A return (including the error edge of ?) crosses every enclosing finally.
// Keep its Task state until those handlers have had a chance to consume it.
func (c *Checker) reportOrDeferTasksBeforeReturn() {
	if c.suppressFlowEffects != 0 {
		return
	}
	c.reportOrDeferTasksInFlow(c.snapshotNullableFlow())
}

func (c *Checker) reportOrDeferTasksInFlow(flow nullableFlowSnapshot) {
	if len(flow.scopes) > len(c.scopes) {
		flow.scopes = flow.scopes[:len(c.scopes)]
	}
	for index := len(c.exceptionFlows) - 1; index >= 0; index-- {
		context := c.exceptionFlows[index]
		if !context.finally {
			continue
		}
		// Locals introduced inside the try/catch cannot be reached by its
		// finally. Their own scope exit checks still run, but a return also
		// needs to diagnose them on the terminating edge.
		for _, scope := range flow.scopes[len(context.entry.scopes):] {
			c.reportUnconsumedTasks(scope)
		}
		context.returns = append(context.returns, flow)
		return
	}
	c.reportPendingTasksInFlow(flow)
}

func (c *Checker) reportPendingTasksInFlow(flow nullableFlowSnapshot) {
	base := 0
	if len(c.callableScopeBases) != 0 {
		base = c.callableScopeBases[len(c.callableScopeBases)-1]
	}
	for _, scope := range flow.scopes[base:] {
		c.reportUnconsumedTasks(scope)
	}
}

// Apply the Task effect of a checked finally to a saved early-return edge.
// Nullable narrowing is intentionally not copied: only Task ownership is
// relevant to the return obligation.
func applyFinallyTaskEffect(flow *nullableFlowSnapshot, before, after nullableFlowSnapshot) {
	for index, scope := range flow.scopes {
		if index >= len(before.scopes) || index >= len(after.scopes) {
			break
		}
		for name, symbol := range scope {
			prior, exists := before.scopes[index][name]
			if !exists || symbol.declarationSpan != prior.declarationSpan || prior.taskState == taskNotTracked {
				continue
			}
			next, exists := after.scopes[index][name]
			if exists && next.declarationSpan == prior.declarationSpan && next.taskState != prior.taskState {
				symbol.taskState = next.taskState
				scope[name] = symbol
			}
		}
	}
}

func (c *Checker) restoreTaskStates(flow nullableFlowSnapshot) {
	for index, scope := range c.scopes {
		if index >= len(flow.scopes) {
			break
		}
		for name, symbol := range scope {
			original, exists := flow.scopes[index][name]
			if exists && original.declarationSpan == symbol.declarationSpan && symbol.taskState != taskNotTracked {
				symbol.taskState = original.taskState
				scope[name] = symbol
			}
		}
	}
}

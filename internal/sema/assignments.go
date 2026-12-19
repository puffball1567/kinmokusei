package sema

import (
	"fmt"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/source"
)

func isAllowedExpressionStatement(expression ast.Expression) bool {
	if chain, ok := expression.(*ast.OptionalChainExpr); ok {
		return isAllowedExpressionStatement(chain.Value)
	}
	if _, ok := expression.(*ast.CallExpr); ok {
		return true
	}
	if await, ok := expression.(*ast.AwaitExpr); ok {
		return await.Void
	}
	unary, ok := expression.(*ast.UnaryExpr)
	return ok && (unary.Operator == "<-" || unary.Operator == ast.NonNullOperator)
}

func (c *Checker) checkMultiVariableDeclaration(stmt *ast.MultiVariableDecl) {
	value := c.checkMultipleValueExpression(stmt.Value)
	results := c.multipleResults(value, len(stmt.Bindings), stmt.Value.GetSpan())
	stmt.NonNullCondition = ast.NonNullAlways
	if value.Kind == Result {
		stmt.NonNullCondition = ast.NonNullIfNoError
	} else if checkedPresenceProducer(stmt.Value) {
		stmt.NonNullCondition = ast.NonNullIfPresent
	}
	for i := range stmt.Bindings {
		binding := &stmt.Bindings[i]
		binding.NonNull = false
		result := Type{Kind: Invalid, Name: "<invalid>"}
		if i < len(results) {
			result = defaultLiteralType(results[i])
		}
		binding.ResolvedType = typeRefFromType(result, binding.Span)
		if binding.Name == "_" {
			continue
		}
		binding.NonNull = c.needsStorageBoundary(result, result, nil)
		if binding.NonNull {
			binding.ResolvedType = c.boundaryTypeRef(result, binding.Span)
		}
		c.declareMultiLocal(binding.Name, result, stmt.Constant, stmt, i, binding.Span)
		c.updateIdentifierFlow(binding.Name, binding.Span, result, nil)
		if value.Kind == Result && i == len(results)-1 {
			c.trackResultError(binding.Name, binding.Span)
		}
	}
	c.bindPresencePair(stmt.Value, value, stmt.Bindings)
}

func (c *Checker) checkMultiAssignment(stmt *ast.MultiAssignmentStmt) {
	value := c.checkMultipleValueExpression(stmt.Value)
	results := c.multipleResults(value, len(stmt.Bindings), stmt.Value.GetSpan())
	stmt.Upcasts = make([]*ast.ClassUpcastExpr, len(stmt.Bindings))
	stmt.NonNullResults = make([]*ast.TypeRef, len(stmt.Bindings))
	stmt.NonNullCondition = ast.NonNullAlways
	if value.Kind == Result {
		stmt.NonNullCondition = ast.NonNullIfNoError
	} else if checkedPresenceProducer(stmt.Value) {
		stmt.NonNullCondition = ast.NonNullIfPresent
	}
	for i := range stmt.Bindings {
		binding := &stmt.Bindings[i]
		if binding.Name == "_" {
			continue
		}
		if imported, exists := c.lookupNamedGoImport(binding.Name, binding.Span); exists {
			identifier := &ast.IdentifierExpr{Name: binding.Name, Span: binding.Span}
			c.checkNamedGoIdentifier(identifier, imported)
			target := c.checkAssignmentTarget(identifier.GoMember)
			binding.GoMember = identifier.GoMember
			binding.ResolvedDeclaration = imported.span
			if i < len(results) {
				c.requireAssignable(target, results[i], binding.Span)
			}
			continue
		}
		symbol, exists := c.lookupAssignmentSymbol(binding.Name, binding.Span)
		if !exists {
			c.report(binding.Span, fmt.Sprintf("undefined name %q", binding.Name))
			continue
		}
		if symbol.constant {
			c.report(binding.Span, fmt.Sprintf("cannot assign to const %q", binding.Name))
		}
		binding.ResolvedDeclaration = symbol.declarationSpan
		if i < len(results) {
			declared := symbol.declaredType
			if declared.Kind == Invalid {
				declared = symbol.typeInfo
			}
			c.requireAssignable(declared, results[i], binding.Span)
			var slot ast.Expression = &ast.IdentifierExpr{Name: "_", Span: binding.Span}
			c.applyClassUpcast(&slot, declared, results[i])
			stmt.Upcasts[i], _ = slot.(*ast.ClassUpcastExpr)
			if c.needsStorageBoundary(declared, results[i], nil) {
				ref := c.boundaryTypeRef(declared, binding.Span)
				stmt.NonNullResults[i] = &ref
			}
			c.updateIdentifierFlow(binding.Name, binding.Span, results[i], nil)
			if value.Kind == Result && i == len(results)-1 {
				c.trackResultError(binding.Name, binding.Span)
			}
		}
	}
	c.bindPresencePair(stmt.Value, value, stmt.Bindings)
}

func (c *Checker) checkMultipleValueExpression(expression ast.Expression) Type {
	if assertion, ok := expression.(*ast.GoTypeAssertionExpr); ok {
		assertion.CheckedResultHandled = true
	}
	if receive, ok := expression.(*ast.UnaryExpr); ok && receive.Operator == "<-" {
		return c.checkChannelReceive(receive, true)
	}
	if index, ok := expression.(*ast.IndexExpr); ok {
		return c.checkIndex(index, true)
	}
	return c.checkExpression(expression)
}

func (c *Checker) multipleResults(value Type, bindings int, span source.Span) []Type {
	if value.Kind == Invalid {
		return nil
	}
	if value.Kind == Result && value.Element != nil {
		results := []Type{builtins["error"]}
		if value.Element.Kind != Void {
			results = []Type{*value.Element, builtins["error"]}
		}
		if len(results) != bindings {
			c.report(span, fmt.Sprintf("Result binding count mismatch: got %d bindings for %d results", bindings, len(results)))
		}
		return results
	}
	if value.Kind != MultiValue {
		c.report(span, fmt.Sprintf("multiple binding requires a multiple-return value, got %s", value.String()))
		return nil
	}
	if len(value.Results) != bindings {
		c.report(span, fmt.Sprintf("multiple binding count mismatch: got %d bindings for %d results", bindings, len(value.Results)))
	}
	return value.Results
}

func (c *Checker) checkAssignmentTarget(expr ast.Expression) Type {
	if identifier, ok := expr.(*ast.IdentifierExpr); ok {
		if imported, exists := c.lookupNamedGoImport(identifier.Name, identifier.Span); exists {
			c.checkNamedGoIdentifier(identifier, imported)
			return c.checkAssignmentTarget(identifier.GoMember)
		}
		symbol, exists := c.lookupAssignmentSymbol(identifier.Name, identifier.Span)
		if !exists {
			c.report(identifier.Span, fmt.Sprintf("undefined name %q", identifier.Name))
			return Type{Kind: Invalid, Name: "<invalid>"}
		}
		if symbol.constant {
			c.report(identifier.Span, fmt.Sprintf("cannot assign to const %q", identifier.Name))
		}
		identifier.ResolvedDeclaration = symbol.declarationSpan
		if symbol.declaredType.Kind != Invalid {
			return symbol.declaredType
		}
		return symbol.typeInfo
	}
	var target Type
	if member, ok := expr.(*ast.MemberExpr); ok {
		target = c.checkMemberAccess(member, true)
		if member.Property {
			return target
		}
	} else if index, ok := expr.(*ast.IndexExpr); ok {
		target = c.checkIndexAccess(index, false, true)
	} else {
		target = c.checkExpression(expr)
		if unary, ok := expr.(*ast.UnaryExpr); ok && unary.Operator == "*" {
			// A store can initialize a reference slot whose previous value is nil.
			clearReferenceRead(expr)
		}
	}
	if member, ok := expr.(*ast.MemberExpr); ok {
		if member.Constant {
			kind := "Go constant"
			if id, ok := member.Object.(*ast.IdentifierExpr); ok && member.Static && c.classes[id.Name] != nil {
				kind = "class constant"
			}
			c.report(member.Span, fmt.Sprintf("cannot assign to %s %q", kind, member.Name))
		} else if !member.Addressable {
			c.report(member.Span, fmt.Sprintf("member %q is not assignable", member.Name))
		}
		if key, stable := c.stableMemberFlowKey(member); stable {
			if declared, exists := c.memberTypes[key]; exists {
				return declared
			}
		}
	} else if index, ok := expr.(*ast.IndexExpr); ok && !index.Assignable {
		c.report(index.Span, "index expression is not assignable")
	}
	return target
}

func (c *Checker) markAssignmentTargetRead(expr ast.Expression) {
	if member, ok := expr.(*ast.MemberExpr); ok && member.Property {
		c.checkAbstractPropertyAccess(member, member.PropertyGetterAbstract, "getter")
		if identifier, named := member.Object.(*ast.IdentifierExpr); member.Static && named {
			if class := c.classes[identifier.Name]; class != nil {
				if getter, exists := class.methods["get "+member.Name]; exists && getter.static {
					c.recordGlobalDependency(staticMemberDependency(getter.declaringClass, getter.goName))
					c.checkStaticMemberShadowing(staticMethodGoName(getter.declaringClass, getter.goName, getter.visibility), member.Span)
				}
			}
		}
	}
	if member, ok := expr.(*ast.MemberExpr); ok && member.Property && member.PropertyGetter == "" {
		c.report(member.Span, fmt.Sprintf("property %q requires an accessible getter for an update", member.Name))
	}
	if identifier, ok := expr.(*ast.IdentifierExpr); ok {
		if symbol, exists := c.lookupSymbol(identifier.Name, identifier.Span); exists {
			identifier.ResolvedDeclaration = symbol.declarationSpan
		}
	}
}

// A plain store can follow fields of the original receiver after evaluating
// the RHS. Keep addressable value receivers attached to their storage.
func (c *Checker) prepareFieldStoreReceivers(expr ast.Expression) {
	switch target := expr.(type) {
	case *ast.MemberExpr:
		target.StoreReceiver = ast.NoFieldStoreReceiver
		receiver := c.goFieldReceivers[target]
		if receiver == nil || target.Property || target.Static {
			return
		}
		target.StoreReceiver = ast.FieldStoreReceiverValue
		if !goTypeIsPointer(receiver) && c.isAddressableExpression(target.Object) {
			target.StoreReceiver = ast.FieldStoreReceiverAddress
		}
		c.prepareFieldStoreReceivers(target.Object)
	case *ast.IndexExpr:
		c.prepareFieldStoreReceivers(target.Object)
	}
}

func (c *Checker) checkLoopCondition(expr ast.Expression) {
	condition, trueFlow, falseFlow := c.checkCondition(expr)
	if condition.Kind != Invalid && !condition.IsBoolean() {
		c.report(expr.GetSpan(), fmt.Sprintf("loop condition must be boolean, got %s", condition.String()))
	}
	if len(c.loopFlowContexts) != 0 {
		c.loopFlowContexts[len(c.loopFlowContexts)-1].conditionExit = &falseFlow
	}
	c.restoreNullableFlow(trueFlow)
}

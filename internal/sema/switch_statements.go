package sema

import (
	"fmt"
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func (c *Checker) checkSelect(stmt *ast.SelectStmt) {
	defaultSeen := false
	received := c.checkSelectOperands(stmt)
	entryFlow := c.snapshotNullableFlow()
	continuing := make([]nullableFlowSnapshot, 0, len(stmt.Cases))
	c.pushBranchFlowTarget(stmt, false)
	defer c.popBranchFlowTarget()
	c.breakFlowContexts = append(c.breakFlowContexts, breakFlowContext{})
	for index := range stmt.Cases {
		clause := &stmt.Cases[index]
		c.restoreNullableFlow(entryFlow)
		c.pushScope()
		switch clause.Kind {
		case ast.SelectDefault:
			if defaultSeen {
				c.report(clause.Span, "select may contain at most one default case")
			}
			defaultSeen = true
		case ast.SelectReceive:
			c.checkSelectReceive(clause, received[index])
		}
		c.breakableDepth++
		c.checkBlock(clause.Body, false)
		c.breakableDepth--
		c.popScope()
		if !blockTerminates(clause.Body) {
			continuing = append(continuing, c.snapshotNullableFlow())
		}
	}
	flow := c.breakFlowContexts[len(c.breakFlowContexts)-1]
	c.breakFlowContexts = c.breakFlowContexts[:len(c.breakFlowContexts)-1]
	continuing = append(continuing, flow.breaks...)
	c.restoreNullableFlow(c.mergeNullableFlow(entryFlow, continuing...))
}

func (c *Checker) checkSelectReceive(clause *ast.SelectCase, value Type) {
	clause.Upcasts = nil
	clause.NonNullResults = nil
	clause.FieldPointerPaths = nil
	clause.ContextualStatus = false
	clause.NonNullCondition = ast.NonNullAlways
	count := selectReceiveTargetCount(clause)
	if count == 0 {
		return
	}
	if count != 1 && count != 2 {
		c.report(clause.Span, fmt.Sprintf("select receive expects zero, one, or two targets, got %d", count))
		return
	}
	var results []Type
	if count == 2 {
		results = c.multipleResults(value, count, clause.Channel.GetSpan())
	} else {
		results = []Type{c.singleValue(value, clause.Channel.GetSpan())}
	}
	if clause.Declare {
		if count == 2 {
			clause.NonNullCondition = ast.NonNullIfPresent
		}
		for i := range clause.Bindings {
			binding := &clause.Bindings[i]
			binding.NonNull = false
			result := Type{Kind: Invalid, Name: "<invalid>"}
			if i < len(results) {
				result = defaultLiteralType(results[i])
			}
			binding.ResolvedType = typeRefFromType(result, binding.Span)
			if binding.Name == "_" {
				continue
			}
			binding.NonNull = count == 2 && c.needsStorageBoundary(result, result, nil)
			if binding.NonNull {
				binding.ResolvedType = c.boundaryTypeRef(result, binding.Span)
			}
			c.declareSelectLocal(binding.Name, result, clause.Constant, clause, i, binding.Span)
		}
		c.bindPresencePair(&ast.UnaryExpr{Operator: "<-"}, value, clause.Bindings)
		return
	}
	clause.Upcasts = make([]*ast.ClassUpcastExpr, len(clause.Targets))
	clause.NonNullResults = make([]*ast.TypeRef, len(clause.Targets))
	if count == 2 {
		clause.NonNullCondition = ast.NonNullIfPresent
		clause.FieldPointerPaths = make([][]string, count)
	}
	bindings := make([]ast.Binding, len(clause.Targets))
	for i, target := range clause.Targets {
		bindings[i].Span = target.GetSpan()
		if identifier, ok := target.(*ast.IdentifierExpr); ok {
			bindings[i].Name = identifier.Name
		}
		if identifier, ok := target.(*ast.IdentifierExpr); ok && identifier.Name == "_" {
			continue
		}
		targetType := c.checkAssignmentTarget(target)
		c.prepareFieldStoreReceivers(target)
		if member, ok := target.(*ast.MemberExpr); ok && count == 2 {
			clause.FieldPointerPaths[i] = selectFieldPointerPath(c.goFieldReceivers[member], member.ResolvedName)
		}
		if i < len(results) {
			c.requireAssignable(targetType, results[i], target.GetSpan())
			if count == 2 && i == 1 {
				clause.ContextualStatus = c.needsCheckedStatusContext(targetType, results[i])
			}
			var slot ast.Expression = &ast.IdentifierExpr{Name: "__kinmokuseiSelectValue", Span: target.GetSpan()}
			c.applyClassUpcast(&slot, targetType, results[i])
			clause.Upcasts[i], _ = slot.(*ast.ClassUpcastExpr)
			if c.needsStorageBoundary(targetType, results[i], nil) {
				ref := c.boundaryTypeRef(targetType, target.GetSpan())
				clause.NonNullResults[i] = &ref
			}
		}
	}
	// Every selected LHS is evaluated against the old storage before any of
	// the receive results is assigned, just as in a Go parallel assignment.
	for i, target := range clause.Targets {
		if i < len(results) {
			c.updateAssignmentFlow(target, results[i], nil)
		}
	}
	c.bindPresencePair(&ast.UnaryExpr{Operator: "<-"}, value, bindings)
}

func (c *Checker) checkTypeSwitch(stmt *ast.TypeSwitchStmt) {
	value := c.singleValue(c.checkExpression(stmt.Value), stmt.Value.GetSpan())
	var contract *gotypes.Interface
	if value.Kind != TypeParameter {
		contract = underlyingGoInterface(value.GoType)
	}
	if value.Kind != Invalid && contract == nil {
		c.report(stmt.Value.GetSpan(), fmt.Sprintf("type switch requires a Go interface value, got %s", value.String()))
	}
	defaultSeen := false
	nilSeen := false
	var caseTypes []gotypes.Type
	entryFlow := c.snapshotNullableFlow()
	continuing := make([]nullableFlowSnapshot, 0, len(stmt.Cases)+1)
	c.pushBranchFlowTarget(stmt, false)
	defer c.popBranchFlowTarget()
	c.breakFlowContexts = append(c.breakFlowContexts, breakFlowContext{})
	for index := range stmt.Cases {
		clause := &stmt.Cases[index]
		c.restoreNullableFlow(entryFlow)
		c.pushScope()
		if clause.Default {
			if defaultSeen {
				c.report(clause.Span, "type switch may contain at most one default case")
			}
			defaultSeen = true
		}
		bindingType := value
		for _, label := range clause.Labels {
			if label.Nil {
				if nilSeen {
					c.report(label.Span, "type switch may contain at most one nil case")
				}
				nilSeen = true
				continue
			}
			caseType := c.checkTypeSwitchLabel(label, value, contract, &caseTypes)
			if len(clause.Labels) == 1 {
				bindingType = caseType
			}
		}
		if clause.HasBinding() {
			if len(clause.Labels) != 1 || clause.Labels[0].Nil {
				clause.SubjectType = typeRefFromType(bindingType, clause.NameSpan)
			}
			c.declareTypeSwitchLocal(clause.Name, bindingType, clause.Constant, clause, clause.NameSpan)
		}
		c.breakableDepth++
		c.checkBlock(clause.Body, false)
		c.breakableDepth--
		c.popScope()
		if !blockTerminates(clause.Body) {
			continuing = append(continuing, c.snapshotNullableFlow())
		}
	}
	if !defaultSeen {
		continuing = append(continuing, entryFlow)
	}
	flow := c.breakFlowContexts[len(c.breakFlowContexts)-1]
	c.breakFlowContexts = c.breakFlowContexts[:len(c.breakFlowContexts)-1]
	continuing = append(continuing, flow.breaks...)
	c.restoreNullableFlow(c.mergeNullableFlow(entryFlow, continuing...))
}

func (c *Checker) checkTypeSwitchLabel(label ast.TypeSwitchLabel, value Type, contract *gotypes.Interface, seen *[]gotypes.Type) Type {
	caseType := c.resolveType(label.Type)
	if caseType.Kind == Invalid {
		return caseType
	}
	if c.containsVerifiedText(caseType, nil) {
		c.report(label.Span, "Go type switch cannot establish a UTF-8 string contract; match bstring/raw storage and validate it explicitly")
	}
	goCaseType, ok := goTypeOf(caseType)
	if !ok {
		c.report(label.Span, fmt.Sprintf("type switch case type %s cannot be represented as a Go type", caseType.String()))
		return caseType
	}
	for _, previous := range *seen {
		if gotypes.Identical(previous, goCaseType) {
			c.report(label.Span, fmt.Sprintf("duplicate type switch case %s", caseType.String()))
			return caseType
		}
	}
	*seen = append(*seen, goCaseType)
	if contract != nil && !gotypes.AssertableTo(contract, goCaseType) && !c.nativeStructSatisfiesGoInterface(value, caseType) {
		c.report(label.Span, fmt.Sprintf("Go interface %s cannot contain type switch case %s", value.String(), caseType.String()))
	}
	return caseType
}

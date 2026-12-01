package sema

import (
	"fmt"
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

// Go compares the case and tag by equality, so assignment may work in either
// direction. Require the source contracts and an actual Go assignment without
// adapters such as class upcasts, since emission uses an ordinary Go switch.
func (c *Checker) goSwitchTagAssignableToCase(tag, label Type) bool {
	if label.Kind == GoTypeName || label.Kind == GoPackage || !c.isAssignable(label, tag) {
		return false
	}
	labelGo, labelOK := c.goTypeForNativeStorage(label)
	tagGo, tagOK := c.goTypeForNativeStorage(tag)
	return labelOK && tagOK && gotypes.AssignableTo(tagGo, labelGo)
}

func (c *Checker) checkValueSwitch(stmt *ast.ValueSwitchStmt) {
	value := c.singleValue(c.checkExpression(stmt.Value), stmt.Value.GetSpan())
	value = c.checkSwitchTag(stmt.Value, value)
	colonBody := len(stmt.Cases) > 0 && stmt.Cases[0].ColonBody
	nilOnly := false
	if value.Kind == Nil || value.Kind == Null {
		c.report(stmt.Value.GetSpan(), "value switch cannot infer a concrete type from nil or null")
	} else if value.Kind != Invalid && !value.IsComparable() {
		// Go allows a noncomparable tag when it can be compared with nil.
		nilOnly = !colonBody && isNilable(value)
		if !nilOnly {
			c.report(stmt.Value.GetSpan(), fmt.Sprintf("value switch expression type %s is not comparable", value.String()))
		}
	}
	defaultSeen := false
	entryFlow := c.snapshotNullableFlow()
	caseEntries, unmatched := c.checkValueSwitchCases(stmt, value, entryFlow, nilOnly)
	continuing := make([]nullableFlowSnapshot, 0, len(stmt.Cases)+1)
	var fallthroughFlow *nullableFlowSnapshot
	c.pushBranchFlowTarget(stmt, false)
	defer c.popBranchFlowTarget()
	c.breakFlowContexts = append(c.breakFlowContexts, breakFlowContext{})
	for index := range stmt.Cases {
		clause := &stmt.Cases[index]
		clause.FallsThrough = false
		hasNext := index+1 < len(stmt.Cases)
		if branch := clause.ExplicitFallthrough(); branch != nil && hasNext {
			clause.FallsThrough = true
			c.validFallthrough[branch] = true
		}
		caseEntry := caseEntries[index]
		if fallthroughFlow != nil {
			caseEntry = c.mergeNullableFlow(entryFlow, caseEntry, *fallthroughFlow)
		}
		c.restoreNullableFlow(caseEntry)
		if clause.Default {
			if defaultSeen {
				c.report(clause.Span, "value switch may contain at most one default case")
			}
			defaultSeen = true
		}
		c.breakableDepth++
		c.checkBlock(clause.Body, true)
		c.breakableDepth--
		reachesEnd := !statementDefinitelyStopsBlock(clause.Body)
		if clause.ColonBody && hasNext && reachesEnd {
			clause.FallsThrough = true
		}
		caseFlow := c.snapshotNullableFlow()
		if valueSwitchCaseFallthroughReachable(clause) {
			fallthroughFlow = &caseFlow
		} else {
			fallthroughFlow = nil
		}
		if !clause.FallsThrough && !definitelyReturns(clause.Body) {
			continuing = append(continuing, caseFlow)
		}
	}
	if !defaultSeen {
		continuing = append(continuing, unmatched)
	}
	flow := c.breakFlowContexts[len(c.breakFlowContexts)-1]
	c.breakFlowContexts = c.breakFlowContexts[:len(c.breakFlowContexts)-1]
	continuing = append(continuing, flow.breaks...)
	c.restoreNullableFlow(c.mergeNullableFlow(entryFlow, continuing...))
}

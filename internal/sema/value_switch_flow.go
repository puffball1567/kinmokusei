package sema

import (
	"fmt"
	"go/constant"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

// Case tests run in source order until the first match. Keep every possible
// match in a grouped case, but carry the final failed-test state to later tests.
// Bodies are checked separately: they cannot affect tests on another path, and
// fallthrough enters a body without evaluating that clause's expressions.
func (c *Checker) checkValueSwitchCases(stmt *ast.ValueSwitchStmt, value Type, entry nullableFlowSnapshot, nilOnly bool) ([]nullableFlowSnapshot, nullableFlowSnapshot) {
	entries := make([]nullableFlowSnapshot, len(stmt.Cases))
	constants := switchConstantCases{}
	for index := range stmt.Cases {
		clause := &stmt.Cases[index]
		if clause.Default {
			continue
		}
		matches := make([]nullableFlowSnapshot, 0, len(clause.Values))
		for _, expression := range clause.Values {
			caseType, matched, failed := c.checkValueSwitchTest(stmt.Value, expression, value)
			caseType = c.singleValue(caseType, expression.GetSpan())
			if clause.ColonBody || nilOnly || !c.goSwitchTagAssignableToCase(value, caseType) {
				c.requireAssignable(value, caseType, expression.GetSpan())
			}
			if caseType.Kind != Invalid && caseType.Kind != Nil && caseType.Kind != Null {
				if nilOnly {
					c.report(expression.GetSpan(), fmt.Sprintf("value switch expression type %s can only be compared with nil", value.String()))
				} else if !caseType.IsComparable() {
					c.report(expression.GetSpan(), fmt.Sprintf("value switch case type %s is not comparable", caseType.String()))
				}
			}
			c.checkSwitchCaseConstant(expression, caseType, value, constants, clause.ColonBody)
			matches = append(matches, matched)
			c.restoreNullableFlow(failed)
		}
		entries[index] = c.mergeNullableFlow(entry, matches...)
	}
	unmatched := c.snapshotNullableFlow()
	for index := range stmt.Cases {
		if stmt.Cases[index].Default {
			// Default is selected only after all tests fail, regardless of its
			// textual position among the case bodies.
			entries[index] = unmatched
		}
	}
	return entries, unmatched
}

func (c *Checker) checkValueSwitchTest(tag, expression ast.Expression, value Type) (Type, nullableFlowSnapshot, nullableFlowSnapshot) {
	if value.IsBoolean() {
		if info, known := c.scalarConstant(tag); known && info.Value.Kind() == constant.Bool {
			caseType, whenTrue, whenFalse := c.checkConditionExpected(expression, &value)
			if constant.BoolVal(info.Value) {
				return caseType, whenTrue, whenFalse
			}
			return caseType, whenFalse, whenTrue
		}
	}
	caseType := c.checkExpressionExpected(expression, value)
	entry := c.snapshotNullableFlow()
	var guard ast.Expression
	guardOnMatch := true
	if value.IsBoolean() {
		if info, known := c.scalarConstant(expression); known && info.Value.Kind() == constant.Bool {
			guard = tag
			guardOnMatch = constant.BoolVal(info.Value)
		}
	} else if isAbsenceLiteral(expression) {
		guard = &ast.BinaryExpr{Operator: "==", Left: tag, Right: expression}
	}
	if guard != nil {
		if positive, applied := c.applyPresenceCondition(guard); applied {
			if positive == guardOnMatch {
				return caseType, c.snapshotNullableFlow(), entry
			}
			return caseType, entry, c.snapshotNullableFlow()
		}
	}
	return caseType, entry, entry
}

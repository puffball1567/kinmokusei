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
			caseType := c.singleValue(c.checkExpressionExpected(expression, value), expression.GetSpan())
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
			caseEntry := c.snapshotNullableFlow()
			matched, failed := caseEntry, caseEntry
			// A boolean match can establish presence on either the matching or
			// failed path. Do not reevaluate the tag or the checked case operand.
			if value.IsBoolean() {
				guard := stmt.Value
				info, known := c.scalarConstant(expression)
				if !known || info.Value.Kind() != constant.Bool {
					info, known = c.scalarConstant(stmt.Value)
					guard = expression
				}
				if known && info.Value.Kind() == constant.Bool {
					if positive, applied := c.applyPresenceCondition(guard); applied {
						if positive == constant.BoolVal(info.Value) {
							matched = c.snapshotNullableFlow()
						} else {
							failed = c.snapshotNullableFlow()
						}
					}
				}
			} else if isAbsenceLiteral(expression) {
				comparison := &ast.BinaryExpr{Operator: "==", Left: stmt.Value, Right: expression}
				if positive, applied := c.applyPresenceCondition(comparison); applied {
					if positive {
						matched = c.snapshotNullableFlow()
					} else {
						failed = c.snapshotNullableFlow()
					}
				}
			}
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

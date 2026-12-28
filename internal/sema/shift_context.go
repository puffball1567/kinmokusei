package sema

import (
	goast "go/ast"
	gotypes "go/types"
	"slices"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

// A deferred shift must get its integer width at registration. An earlier
// argument can supply the exact type of its temporary. If only a later
// argument has that type, capture in the underlying integer type first and
// restore the named type after the later argument has been evaluated.
func (c *Checker) prepareDeferredShiftCaptures(call *ast.CallExpr, probe goGenericCallProbe, instance gotypes.Instance) bool {
	signature := instance.Type.(*gotypes.Signature)
	var targets []Type
	var witnesses []int
	for i, argument := range call.Arguments {
		actual, _ := goTypeOf(probe.actuals[i])
		if !isUntypedCaptureInput(actual) || isUntypedBoolean(probe.actuals[i]) || !c.hasDeferredShift(argument) {
			continue
		}
		formal := goGenericCallParameter(signature, i, probe.expanded)
		if _, parameter := gotypes.Unalias(formal).(*gotypes.TypeParam); !parameter && underlyingGoInterface(formal) != nil {
			// Go boxes an untyped shift using its default concrete type.
			// Keep that value in the temporary even when the interface is private.
			formal = gotypes.Default(actual)
		}
		target, err := kinmokuseiTypeFromGo(formal)
		if err != nil || !target.IsInteger() {
			return false
		}
		if targets == nil {
			targets = make([]Type, len(call.Arguments))
			witnesses = make([]int, len(call.Arguments))
			probe.actuals = slices.Clone(probe.actuals)
			probe.numeric = slices.Clone(probe.numeric)
		}
		storage := target
		if !typeNameableForEmission(target) {
			witnesses[i] = deferredShiftTypeWitness(probe.actuals, witnesses, i, formal)
			if witnesses[i] == 0 {
				return false
			}
			if witnesses[i] > i+1 {
				storage, err = kinmokuseiTypeFromGo(formal.Underlying())
				if err != nil || !storage.IsInteger() {
					return false
				}
			}
		}
		targets[i] = storage
		probe.actuals[i] = target
		probe.numeric[i] = gotypes.TypeAndValue{}
	}
	if !probe.matches(instance, false) {
		return false
	}
	if targets != nil {
		call.DeferArgumentWitnesses = witnesses
		call.CaptureArgumentTypes = make([]ast.TypeRef, len(targets))
		for i, target := range targets {
			if target.Kind != Invalid && (witnesses[i] == 0 || witnesses[i] > i+1) {
				span := call.Arguments[i].GetSpan()
				c.prepareGoTypeForEmission(&target, span)
				call.CaptureArgumentTypes[i] = typeRefFromType(target, span)
			}
		}
	}
	return true
}

func deferredShiftTypeWitness(arguments []Type, witnesses []int, shift int, target gotypes.Type) int {
	for i, argument := range arguments {
		// A shift waiting for a later argument still holds its underlying type.
		if i == shift || witnesses[i] > i+1 {
			continue
		}
		if typ, ok := goTypeOf(argument); ok && gotypes.Identical(typ, target) {
			return i + 1
		}
	}
	return 0
}

// A runtime shift of an untyped constant acquires its type from its context.
// Preserve that expression until a destination or typed peer is available:
// modeling 300<<n as a byte variable would hide the overflowing left operand.
func (c *Checker) hasDeferredShift(expression ast.Expression) bool {
	if _, constant := c.scalarConstant(expression); constant {
		return false
	}
	switch expr := expression.(type) {
	case *ast.UnaryExpr:
		return c.hasDeferredShift(expr.Operand)
	case *ast.BinaryExpr:
		if expr.Operator == "??" {
			return false
		}
		if expr.Operator == "<<" || expr.Operator == ">>" {
			if value, known := c.scalarConstant(expr.Left); known {
				basic, ok := value.Type.(*gotypes.Basic)
				return ok && basic.Info()&gotypes.IsUntyped != 0
			}
		}
		return c.hasDeferredShift(expr.Left) || c.hasDeferredShift(expr.Right)
	}
	return false
}

// Counts were already checked by the ordinary expression checker. Rebuilding
// only constants and operators never evaluates or rechecks user expressions.
func (c *Checker) checkShiftAssignment(expr ast.Expression, target gotypes.Type) error {
	pkg := gotypes.NewPackage("kinmokusei.synthetic/shift", "shift")
	tree := c.contextualNumericExpression(pkg, "value", expr)
	if tree == nil {
		return nil // A typed runtime peer has already fixed the expression's type.
	}
	signature := gotypes.NewSignatureType(nil, nil, nil, gotypes.NewTuple(gotypes.NewVar(0, pkg, "", target)), nil, false)
	pkg.Scope().Insert(gotypes.NewFunc(0, pkg, "accept", signature))
	pkg.MarkComplete()
	_, err := c.evalNumericGo(pkg, &goast.CallExpr{Fun: goast.NewIdent("accept"), Args: []goast.Expr{tree}})
	return err
}

func (c *Checker) contextualNumericExpression(pkg *gotypes.Package, name string, expression ast.Expression) goast.Expr {
	if value, known := c.scalarConstant(expression); known {
		pkg.Scope().Insert(gotypes.NewConst(0, pkg, name, value.Type, value.Value))
		return goast.NewIdent(name)
	}
	switch expr := expression.(type) {
	case *ast.UnaryExpr:
		if operand := c.contextualNumericExpression(pkg, name+"_value", expr.Operand); operand != nil {
			return &goast.UnaryExpr{Op: numericOperator(expr.Operator), X: operand}
		}
	case *ast.BinaryExpr:
		left := c.contextualNumericExpression(pkg, name+"_left", expr.Left)
		if left == nil {
			return nil
		}
		var right goast.Expr
		if expr.Operator == "<<" || expr.Operator == ">>" {
			if value, known := c.scalarConstant(expr.Right); known {
				pkg.Scope().Insert(gotypes.NewConst(0, pkg, name+"_count", value.Type, value.Value))
			} else {
				pkg.Scope().Insert(gotypes.NewVar(0, pkg, name+"_count", gotypes.Typ[gotypes.Uint]))
			}
			right = goast.NewIdent(name + "_count")
		} else {
			right = c.contextualNumericExpression(pkg, name+"_right", expr.Right)
		}
		if right != nil {
			return &goast.BinaryExpr{X: left, Op: numericOperator(expr.Operator), Y: right}
		}
	}
	return nil
}

package sema

import "github.com/puffball1567/kinmokusei/internal/ast"

// Type declarations precede ordinary initializer checking. Lengths need both
// scalar constants and annotated array types, without moving runtime evaluation.
func (c *Checker) predeclareArrayLengthBindings(program *ast.Program) {
	for _, declaration := range program.Declarations {
		decl, ok := declaration.(*ast.VariableDecl)
		if !ok || decl.FunctionBinding {
			continue
		}
		if _, exists := c.globals[decl.Name]; !exists {
			c.globals[decl.Name] = valueSymbol{typeInfo: Type{Kind: Invalid, Name: "<inferred>"}, constant: decl.Constant, declarationSpan: decl.NameSpan, declaration: decl}
		}
	}
}

func (c *Checker) markGoImportUsed(declaration *ast.ImportDecl) {
	if c.inFoldedExpression {
		declaration.UsedByFoldedExpression = true
	} else {
		declaration.Used = true
	}
}

func (c *Checker) resolveArrayLength(ref ast.TypeRef) bool {
	expr := ref.FixedLengthExpression
	if expr == nil {
		return true
	}
	if c.arrayLengthChecks[expr] {
		c.report(expr.GetSpan(), "array length has a declaration cycle")
		return false
	}
	c.arrayLengthChecks[expr] = true
	defer delete(c.arrayLengthChecks, expr)
	// A checked type-level constant is not a runtime initializer dependency.
	previous := c.globalDependencyOwner
	previousFolded := c.inFoldedExpression
	c.globalDependencyOwner = ""
	c.inFoldedExpression = true
	defer func() { c.globalDependencyOwner, c.inFoldedExpression = previous, previousFolded }()
	actual := c.checkExpression(expr)
	if actual.Kind == Invalid {
		return false
	}
	value, ok := c.declarationIntegerConstant(expr)
	if !ok {
		c.report(expr.GetSpan(), "array length must be a compile-time integer constant")
		return false
	}
	if value.Sign() < 0 {
		c.report(expr.GetSpan(), "array length must not be negative")
		return false
	}
	if !value.IsInt64() || !c.integerConstantFitsFixedType(value, builtins["int"]) {
		c.report(expr.GetSpan(), "array length is out of range for int")
		return false
	}
	*ref.FixedLength = value.Int64()
	return true
}

package codegen

import (
	goast "go/ast"
	"go/token"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func captureAssignmentTarget(source ast.Expression, preflight, deferNestedIndexes bool, fieldPath []string, capture func(string, goast.Expr) *goast.Ident) (goast.Expr, error) {
	if index, ok := source.(*ast.IndexExpr); ok && (index.MapIndex || !preflight && !index.MixedArrayStorage) {
		base, err := captureAssignmentIndexBase(index, deferNestedIndexes, capture)
		if err != nil {
			return nil, err
		}
		offset, err := generateExpression(index.Index)
		if err != nil {
			return nil, err
		}
		if index.MapIndex {
			// Keep the map's key context, including for untyped constants.
			offset = capture("Key", &goast.CallExpr{Fun: goast.NewIdent("__kinmokuseiEvalMapKey"), Args: []goast.Expr{base, offset}})
		} else if !isGoConstant(index.Index) {
			if index.IndexNeedsIntContext {
				offset = &goast.CallExpr{Fun: goast.NewIdent("int"), Args: []goast.Expr{offset}}
			}
			offset = capture("Index", offset)
		}
		// Keep the final bounds or nil-map check at the write. Evaluating an
		// element address here would move it ahead of the right-hand side.
		return &goast.IndexExpr{X: base, Index: offset}, nil
	}
	target, err := generateExpression(source)
	if err != nil {
		return nil, err
	}
	if _, ok := source.(*ast.IdentifierExpr); ok {
		return target, nil
	}
	if pointer, ok := target.(*goast.StarExpr); ok && !preflight {
		// Capturing &*p would check p for nil before the store gets to run.
		saved := capture("Pointer", pointer.X)
		return &goast.StarExpr{X: saved}, nil
	}
	if field, ok := target.(*goast.SelectorExpr); ok && !preflight && fieldPath != nil {
		field.X = capture("Receiver", embeddedReceiver(field.X, fieldPath))
		return field, nil
	}
	// Setters and checked source storage retain their target-address preflight.
	// Mixed sequence types can denote array storage or a copied slice/pointer
	// descriptor, so preserve their storage identity by taking the address.
	pointer := capture("Target", &goast.UnaryExpr{Op: token.AND, X: target})
	return &goast.StarExpr{X: pointer}, nil
}

func captureAssignmentIndexBase(index *ast.IndexExpr, deferNestedIndexes bool, capture func(string, goast.Expr) *goast.Ident) (goast.Expr, error) {
	if row := assignmentIndexRow(index, deferNestedIndexes); row != nil {
		// Capture the complete path's operands before a plain store. The
		// inner index remains a selector into the captured outer container.
		return captureAssignmentTarget(row, false, deferNestedIndexes, nil, capture)
	}
	base, err := generateExpression(index.Object)
	if err != nil {
		return nil, err
	}
	if !index.FixedArrayStorage {
		return capture("Base", base), nil
	}
	address := goast.Expr(&goast.UnaryExpr{Op: token.AND, X: base})
	if dereference, ok := base.(*goast.StarExpr); ok {
		address = dereference.X
	}
	return &goast.StarExpr{X: capture("Base", address)}, nil
}

func assignmentIndexRow(target ast.Expression, deferNestedIndexes bool) *ast.IndexExpr {
	index, ok := target.(*ast.IndexExpr)
	if !ok || (!index.FixedArrayStorage && !deferNestedIndexes) {
		return nil
	}
	if row, ok := index.Object.(*ast.IndexExpr); ok && row.NonNullRead == nil && (row.Addressable || deferNestedIndexes) {
		return row
	}
	return nil
}

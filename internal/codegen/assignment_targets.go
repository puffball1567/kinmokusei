package codegen

import (
	goast "go/ast"
	"go/token"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func captureAssignmentTarget(source ast.Expression, preflight, plainStore bool, fieldPath []string, capture func(string, goast.Expr) *goast.Ident) (goast.Expr, error) {
	if index, ok := source.(*ast.IndexExpr); ok && (index.MapIndex || !preflight && !index.MixedArrayStorage) {
		base, err := captureAssignmentIndexBase(index, plainStore, capture)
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
	if member, ok := source.(*ast.MemberExpr); ok && !preflight && member.StoreReceiver != ast.NoFieldStoreReceiver {
		field := target.(*goast.SelectorExpr)
		// Fields of value records stay attached to their enclosing storage.
		// Taking the address of the final field would check that storage
		// before earlier writes in a parallel select receive.
		if (plainStore || member.StoreReceiver == ast.FieldStoreReceiverAddress) && isStorePath(member.Object) {
			base, err := captureAssignmentTarget(member.Object, false, plainStore, nil, capture)
			if err != nil {
				return nil, err
			}
			field.X = base
		} else if member.StoreReceiver == ast.FieldStoreReceiverAddress {
			field.X = capture("Receiver", &goast.UnaryExpr{Op: token.AND, X: field.X})
		} else {
			field.X = capture("Receiver", field.X)
		}
		return field, nil
	}
	// Setters and checked source storage retain their target-address preflight.
	// Mixed sequence types can denote array storage or a copied slice/pointer
	// descriptor, so preserve their storage identity by taking the address.
	pointer := capture("Target", &goast.UnaryExpr{Op: token.AND, X: target})
	return &goast.StarExpr{X: pointer}, nil
}

func captureAssignmentIndexBase(index *ast.IndexExpr, plainStore bool, capture func(string, goast.Expr) *goast.Ident) (goast.Expr, error) {
	if (plainStore || index.FixedArrayStorage) && isStorePath(index.Object) {
		return captureAssignmentTarget(index.Object, false, plainStore, nil, capture)
	}
	if row := assignmentIndexArrayRow(index); row != nil {
		// Keep the inner index attached to addressable array storage.
		return captureAssignmentTarget(row, false, plainStore, nil, capture)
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

func isStorePath(expr ast.Expression) bool {
	// Keep source reference checks at the operand that requires them.
	if slot := ast.ReferenceReadSlot(expr); slot != nil && *slot != nil {
		return false
	}
	switch expr := expr.(type) {
	case *ast.MemberExpr:
		return expr.StoreReceiver != ast.NoFieldStoreReceiver
	case *ast.IndexExpr:
		return !expr.MixedArrayStorage
	case *ast.UnaryExpr:
		return expr.Operator == "*"
	default:
		return false
	}
}

func assignmentIndexArrayRow(target ast.Expression) *ast.IndexExpr {
	index, ok := target.(*ast.IndexExpr)
	if !ok || !index.FixedArrayStorage {
		return nil
	}
	if row, ok := index.Object.(*ast.IndexExpr); ok && row.NonNullRead == nil && row.Addressable {
		return row
	}
	return nil
}

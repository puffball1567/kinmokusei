package codegen

import (
	"fmt"
	goast "go/ast"
	"go/token"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

// Selection receives first, then evaluates every LHS before performing writes.
// Inferred temporaries retain private Go types. Only the selected case runs
// these statements; property setters cannot change a later target's address.
func generateSelectReceiveAssignment(clause *ast.SelectCase, receive goast.Expr) (goast.Stmt, []goast.Stmt, error) {
	// Plain variable targets need no conversion or operand snapshots. Retain
	// Go's native communication assignment for this common case.
	preflight := hasReferenceBoundaries(clause.NonNullResults)
	plainTargets := true
	for i, target := range clause.Targets {
		if member, ok := target.(*ast.MemberExpr); ok && member.Property {
			preflight = true
		}
		if _, ok := target.(*ast.IdentifierExpr); !ok && len(clause.Targets) != 1 {
			plainTargets = false
		}
		if i < len(clause.Upcasts) && clause.Upcasts[i] != nil {
			preflight = true
		}
	}
	if !preflight && plainTargets {
		targets := make([]goast.Expr, len(clause.Targets))
		for i, target := range clause.Targets {
			generated, err := generateExpression(target)
			if err != nil {
				return nil, nil, err
			}
			targets[i] = generated
		}
		return &goast.AssignStmt{Lhs: targets, Tok: token.ASSIGN, Rhs: []goast.Expr{receive}}, nil, nil
	}
	bindings := make([]goast.Expr, len(clause.Targets))
	keepFlag := hasReferenceBoundaries(clause.NonNullResults) && clause.NonNullCondition != ast.NonNullAlways
	for i, source := range clause.Targets {
		if identifier, ok := source.(*ast.IdentifierExpr); ok && identifier.Name == "_" && !(keepFlag && i == len(clause.Targets)-1) {
			bindings[i] = goast.NewIdent("_")
		} else {
			bindings[i] = goast.NewIdent(fmt.Sprintf("__kinmokuseiSelectValue%d", i))
		}
	}
	// Only the chosen case captures target operands. Validate any source
	// storage contracts before publishing the results.
	var prepare, validate, writes []goast.Stmt
	used := false
	for i, source := range clause.Targets {
		if identifier, ok := source.(*ast.IdentifierExpr); ok && identifier.Name == "_" {
			continue
		}
		used = true
		name := bindings[i].(*goast.Ident).Name
		value := goast.Expr(bindings[i])
		if i < len(clause.Upcasts) && clause.Upcasts[i] != nil {
			conversion := *clause.Upcasts[i]
			conversion.Value = &ast.IdentifierExpr{Name: name, Span: source.GetSpan()}
			var err error
			value, err = generateExpression(&conversion)
			if err != nil {
				return nil, nil, err
			}
		}
		if i < len(clause.NonNullResults) && clause.NonNullResults[i] != nil {
			boundary := clause.NonNullResults[i]
			checked := goast.NewIdent(fmt.Sprintf("__kinmokuseiSelectChecked%d", i))
			success := referenceSuccess(clause.NonNullCondition, bindings[len(bindings)-1])
			validation := generateNonNullReferenceWhen(value, *boundary, boundary.Span, "non-null storage boundary", success)
			validate = append(validate, &goast.AssignStmt{
				Lhs: []goast.Expr{checked}, Tok: token.DEFINE, Rhs: []goast.Expr{validation},
			})
			value = checked
		}
		if property, ok := source.(*ast.MemberExpr); ok && property.Property {
			receiver, err := generatePropertyReceiver(property)
			if err != nil {
				return nil, nil, err
			}
			if receiver != nil {
				stored := goast.NewIdent(fmt.Sprintf("__kinmokuseiSelectReceiver%d", i))
				prepare = append(prepare, &goast.AssignStmt{Lhs: []goast.Expr{stored}, Tok: token.DEFINE, Rhs: []goast.Expr{receiver}})
				receiver = stored
			}
			writes = append(writes, &goast.ExprStmt{X: propertyCall(receiver, propertyAccessorName(property, true), value)})
			continue
		}
		var fieldPath []string
		if i < len(clause.FieldPointerPaths) {
			fieldPath = clause.FieldPointerPaths[i]
		}
		target, captures, err := captureSelectReceiveTarget(source, i, preflight, fieldPath)
		if err != nil {
			return nil, nil, err
		}
		prepare = append(prepare, captures...)
		writes = append(writes, &goast.AssignStmt{Lhs: []goast.Expr{target}, Tok: token.ASSIGN, Rhs: []goast.Expr{value}})
	}
	if !used {
		return &goast.ExprStmt{X: receive}, nil, nil
	}
	return &goast.AssignStmt{Lhs: bindings, Tok: token.DEFINE, Rhs: []goast.Expr{receive}}, append(append(prepare, validate...), writes...), nil
}

func captureSelectReceiveTarget(source ast.Expression, slot int, preflight bool, fieldPath []string) (goast.Expr, []goast.Stmt, error) {
	var prepare []goast.Stmt
	capture := func(kind string, expression goast.Expr) *goast.Ident {
		name := goast.NewIdent(fmt.Sprintf("__kinmokuseiSelect%s%d", kind, slot))
		prepare = append(prepare, &goast.AssignStmt{Lhs: []goast.Expr{name}, Tok: token.DEFINE, Rhs: []goast.Expr{expression}})
		return name
	}
	if index, ok := source.(*ast.IndexExpr); ok && (index.MapIndex || !preflight && !index.MixedArrayStorage) {
		base, err := generateExpression(index.Object)
		if err != nil {
			return nil, nil, err
		}
		offset, err := generateExpression(index.Index)
		if err != nil {
			return nil, nil, err
		}
		if index.FixedArrayStorage {
			address := goast.Expr(&goast.UnaryExpr{Op: token.AND, X: base})
			if dereference, ok := base.(*goast.StarExpr); ok {
				address = dereference.X
			}
			base = &goast.StarExpr{X: capture("Base", address)}
		} else {
			base = capture("Base", base)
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
		// The write, rather than taking an element address, performs the final
		// bounds or nil-map check. An earlier Go assignment may already be visible.
		return &goast.IndexExpr{X: base, Index: offset}, prepare, nil
	}
	target, err := generateExpression(source)
	if err != nil {
		return nil, nil, err
	}
	if _, ok := source.(*ast.IdentifierExpr); ok {
		return target, nil, nil
	}
	if pointer, ok := target.(*goast.StarExpr); ok && !preflight {
		saved := capture("Pointer", pointer.X)
		return &goast.StarExpr{X: saved}, prepare, nil
	}
	if field, ok := target.(*goast.SelectorExpr); ok && !preflight && fieldPath != nil {
		field.X = capture("Receiver", embeddedReceiver(field.X, fieldPath))
		return field, prepare, nil
	}
	// Setters and checked source storage retain their target-address preflight.
	// Mixed sequence types can denote array storage or a copied slice/pointer
	// descriptor, so preserve their storage identity by taking the address.
	pointer := capture("Target", &goast.UnaryExpr{Op: token.AND, X: target})
	return &goast.StarExpr{X: pointer}, prepare, nil
}

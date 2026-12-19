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
func generateSelectReceiveAssignment(clause *ast.SelectCase, receive goast.Expr, body *goast.BlockStmt) (goast.Stmt, []goast.Stmt, error) {
	// Plain variable targets need no conversion or operand snapshots. Retain
	// Go's native communication assignment for this common case.
	preflight := hasReferenceBoundaries(clause.NonNullResults)
	plainTargets := true
	for i, target := range clause.Targets {
		if member, ok := target.(*ast.MemberExpr); ok && member.Property {
			preflight = true
		}
		if _, ok := target.(*ast.IdentifierExpr); !ok &&
			(len(clause.Targets) != 1 || selectStoreNeedsOperandCapture(target)) {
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
	plainStore := len(clause.Targets) == 1 && !preflight
	var temporaries []*goast.Ident
	bindings := make([]goast.Expr, len(clause.Targets))
	keepFlag := hasReferenceBoundaries(clause.NonNullResults) && clause.NonNullCondition != ast.NonNullAlways
	for i, source := range clause.Targets {
		if identifier, ok := source.(*ast.IdentifierExpr); ok && identifier.Name == "_" && !(keepFlag && i == len(clause.Targets)-1) {
			bindings[i] = goast.NewIdent("_")
		} else {
			name := goast.NewIdent(fmt.Sprintf("__kinmokuseiSelectValue%d", i))
			bindings[i] = name
			temporaries = append(temporaries, name)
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
			temporaries = append(temporaries, checked)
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
				temporaries = append(temporaries, stored)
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
		capture := func(kind string, expression goast.Expr) *goast.Ident {
			name := goast.NewIdent(fmt.Sprintf("__kinmokuseiSelect%s%d_%d", kind, i, len(prepare)))
			temporaries = append(temporaries, name)
			prepare = append(prepare, &goast.AssignStmt{Lhs: []goast.Expr{name}, Tok: token.DEFINE, Rhs: []goast.Expr{expression}})
			return name
		}
		target, err := captureAssignmentTarget(source, preflight, plainStore, fieldPath, capture)
		if err != nil {
			return nil, nil, err
		}
		writes = append(writes, &goast.AssignStmt{Lhs: []goast.Expr{target}, Tok: token.ASSIGN, Rhs: []goast.Expr{value}})
	}
	if !used {
		return &goast.ExprStmt{X: receive}, nil, nil
	}
	comm := &goast.AssignStmt{Lhs: bindings, Tok: token.DEFINE, Rhs: []goast.Expr{receive}}
	prefix := append(append(prepare, validate...), writes...)
	renameSelectStoreTemporaries(temporaries, comm, &goast.BlockStmt{List: prefix}, body)
	return comm, prefix, nil
}

func selectStoreNeedsOperandCapture(target ast.Expression) bool {
	switch target := target.(type) {
	case *ast.IndexExpr:
		return isStorePath(target.Object) || assignmentIndexArrayRow(target) != nil
	case *ast.MemberExpr:
		return isStorePath(target.Object)
	default:
		return false
	}
}

// Source Go aliases can use the compiler prefix. Rename these generated
// identifiers by node identity so any original references keep their names.
func renameSelectStoreTemporaries(temporaries []*goast.Ident, nodes ...goast.Node) {
	generated := make(map[*goast.Ident]bool, len(temporaries))
	for _, name := range temporaries {
		generated[name] = true
	}
	used := map[string]bool{}
	for _, node := range nodes {
		goast.Inspect(node, func(node goast.Node) bool {
			if name, ok := node.(*goast.Ident); ok && !generated[name] {
				used[name.Name] = true
			}
			return true
		})
	}
	for _, name := range temporaries {
		for used[name.Name] {
			name.Name += "_"
		}
		used[name.Name] = true
	}
}

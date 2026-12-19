package codegen

import (
	"fmt"
	goast "go/ast"
	"go/token"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func generateMultiAssignment(stmt *ast.MultiAssignmentStmt) (goast.Stmt, error) {
	producer, err := generateExpression(stmt.Value)
	if err != nil {
		return nil, err
	}
	targets := make([]goast.Expr, len(stmt.Targets))
	properties := make([]string, len(targets))
	hasProperty := false
	for i, target := range stmt.Targets {
		if member, ok := target.(*ast.MemberExpr); ok && member.Property {
			targets[i], err = generatePropertyReceiver(member)
			properties[i] = propertyAccessorName(member, true)
			hasProperty = true
		} else {
			targets[i], err = generateExpressionWithStorePath(target, true)
		}
		if err != nil {
			return nil, err
		}
	}
	needsPreparation := hasProperty || hasReferenceBoundaries(stmt.NonNullResults)
	if _, helperCall := producer.(*goast.CallExpr); helperCall && stmt.ContextualStatus {
		// A lowered assertion helper returns a typed bool, whereas a native
		// comma-ok expression can use Go's assignment context directly.
		needsPreparation = true
	}
	for _, upcast := range stmt.Upcasts {
		needsPreparation = needsPreparation || upcast != nil
	}
	if !needsPreparation {
		return &goast.AssignStmt{Lhs: targets, Tok: token.ASSIGN, Rhs: []goast.Expr{producer}}, nil
	}

	used := map[string]bool{}
	reserve := func(node goast.Node) bool {
		if name, ok := node.(*goast.Ident); ok {
			used[name.Name] = true
		}
		return true
	}
	goast.Inspect(producer, reserve)
	for i, target := range targets {
		if target != nil {
			goast.Inspect(target, reserve)
		}
		if properties[i] != "" {
			used[goName(properties[i])] = true
		}
	}
	// Reserve the names used by conversion helpers and their type arguments too.
	for _, upcast := range stmt.Upcasts {
		if upcast != nil {
			goast.Inspect(generateClassUpcast(upcast, goast.NewIdent("_")), reserve)
		}
	}
	for _, boundary := range stmt.NonNullResults {
		if boundary != nil {
			goast.Inspect(goType(*boundary), reserve)
		}
	}
	fresh := func(base string) *goast.Ident {
		name := base
		for n := 0; used[name]; n++ {
			name = fmt.Sprintf("%s_%d", base, n)
		}
		used[name] = true
		return goast.NewIdent(name)
	}
	body := &goast.BlockStmt{}
	for i, target := range stmt.Targets {
		capture := func(part string, expr goast.Expr) *goast.Ident {
			id := fresh(fmt.Sprintf("__assignment%s%d", part, i))
			body.List = append(body.List, &goast.AssignStmt{Lhs: []goast.Expr{id}, Tok: token.DEFINE, Rhs: []goast.Expr{expr}})
			return id
		}
		if properties[i] != "" {
			if targets[i] != nil {
				targets[i] = capture("Receiver", targets[i])
			}
		} else if _, named := target.(*ast.IdentifierExpr); !named {
			targets[i], err = captureAssignmentTarget(target, false, true, nil, capture)
			if err != nil {
				return nil, err
			}
		}
	}
	bindings := make([]goast.Expr, len(targets))
	values := make([]goast.Expr, len(targets))
	keepFlag := hasReferenceBoundaries(stmt.NonNullResults) && stmt.NonNullCondition != ast.NonNullAlways
	for i, target := range targets {
		if id, ok := target.(*goast.Ident); ok && id.Name == "_" {
			if !keepFlag || i != len(targets)-1 {
				bindings[i], values[i] = goast.NewIdent("_"), nil
				continue
			}
		}
		binding := fresh(fmt.Sprintf("__assignmentValue%d", i))
		bindings[i] = binding
		values[i] = bindings[i]
		if i < len(stmt.Upcasts) && stmt.Upcasts[i] != nil {
			values[i] = generateClassUpcast(stmt.Upcasts[i], binding)
		}
	}
	// Conditions use the captured producer flag, including when its destination
	// is blank. Evaluate all validation expressions before the parallel writes.
	for i, boundary := range stmt.NonNullResults {
		if boundary != nil {
			success := referenceSuccess(stmt.NonNullCondition, bindings[len(bindings)-1])
			values[i] = generateNonNullReferenceWhen(values[i], *boundary, boundary.Span, "non-null storage boundary", success)
		}
	}
	body.List = append(body.List, &goast.AssignStmt{Lhs: bindings, Tok: token.DEFINE, Rhs: []goast.Expr{producer}})
	var writes []goast.Stmt
	var lhs, rhs []goast.Expr
	for i, value := range values {
		if id, ok := targets[i].(*goast.Ident); ok && id.Name == "_" {
			continue
		}
		if hasProperty {
			saved := fresh(fmt.Sprintf("__assignmentChecked%d", i))
			body.List = append(body.List, &goast.AssignStmt{Lhs: []goast.Expr{saved}, Tok: token.DEFINE, Rhs: []goast.Expr{value}})
			value = saved
		}
		if stmt.ContextualStatus && i == len(values)-1 {
			value = contextualStatusValue(value)
		}
		if hasProperty {
			if properties[i] != "" {
				writes = append(writes, &goast.ExprStmt{X: propertyCall(targets[i], properties[i], value)})
			} else {
				writes = append(writes, &goast.AssignStmt{Lhs: []goast.Expr{targets[i]}, Tok: token.ASSIGN, Rhs: []goast.Expr{value}})
			}
		} else {
			lhs = append(lhs, targets[i])
			rhs = append(rhs, value)
		}
	}
	if hasProperty {
		body.List = append(body.List, writes...)
	} else {
		body.List = append(body.List, &goast.AssignStmt{Lhs: lhs, Tok: token.ASSIGN, Rhs: rhs})
	}
	// A closure also works as a for-post statement, where a block is invalid.
	return &goast.ExprStmt{X: &goast.CallExpr{Fun: &goast.FuncLit{Type: &goast.FuncType{Params: &goast.FieldList{}}, Body: body}}}, nil
}

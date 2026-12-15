package sema

import "github.com/puffball1567/kinmokusei/internal/ast"

// A break that leaves a construct prevents it from proving termination.
// Inspect statement bodies only: a callback has an independent control flow.
func hasBreakExit(target ast.Statement) bool {
	span := target.GetSpan()
	var visit func(ast.Statement, int) bool
	visit = func(statement ast.Statement, depth int) bool {
		switch statement := statement.(type) {
		case *ast.BranchStmt:
			if statement.Kind != ast.BreakBranch {
				return false
			}
			if statement.Label == "" {
				return depth == 0
			}
			// A label declared inside the target belongs to a nested construct.
			position := statement.ResolvedDeclaration.Start.Offset
			return position < span.Start.Offset || position >= span.End.Offset
		case *ast.BlockStmt:
			for _, child := range statement.Statements {
				if visit(child, depth) {
					return true
				}
			}
		case *ast.LabeledStmt:
			return visit(statement.Statement, depth)
		case *ast.IfStmt:
			return visit(statement.Then, depth) || visit(statement.Else, depth)
		case *ast.WhileStmt:
			return visit(statement.Body, depth+1)
		case *ast.ForStmt:
			return visit(statement.Body, depth+1)
		case *ast.ForRangeStmt:
			return visit(statement.Body, depth+1)
		case *ast.ValueSwitchStmt:
			for _, clause := range statement.Cases {
				if visit(clause.Body, depth+1) {
					return true
				}
			}
		case *ast.TypeSwitchStmt:
			for _, clause := range statement.Cases {
				if visit(clause.Body, depth+1) {
					return true
				}
			}
		case *ast.SelectStmt:
			for _, clause := range statement.Cases {
				if visit(clause.Body, depth+1) {
					return true
				}
			}
		case *ast.TryStmt:
			if visit(statement.Body, depth) {
				return true
			}
			for _, clause := range statement.Catches {
				if visit(clause.Body, depth) {
					return true
				}
			}
			if statement.FinallyBody != nil {
				return visit(statement.FinallyBody, depth)
			}
		}
		return false
	}
	return visit(target, -1)
}

func statementDefinitelyStopsBlock(statement ast.Statement) bool {
	switch statement := statement.(type) {
	case *ast.ReturnStmt, *ast.ThrowStmt, *ast.BranchStmt:
		return true
	case *ast.LabeledStmt:
		return statementDefinitelyStopsBlock(statement.Statement)
	case *ast.BlockStmt:
		return statementsDefinitelyStopBlock(statement.Statements)
	case *ast.IfStmt:
		if statement.Else == nil || !statementDefinitelyStopsBlock(statement.Then) {
			return false
		}
		return statementDefinitelyStopsBlock(statement.Else)
	case *ast.TryStmt:
		if statement.FinallyBody != nil && statementDefinitelyStopsBlock(statement.FinallyBody) {
			return true
		}
		if !statementDefinitelyStopsBlock(statement.Body) {
			return false
		}
		for _, clause := range statement.Catches {
			if !statementDefinitelyStopsBlock(clause.Body) {
				return false
			}
		}
		return true
	case *ast.ForStmt, *ast.SelectStmt, *ast.ValueSwitchStmt, *ast.TypeSwitchStmt:
		return statementTerminates(statement)
	}
	return false
}

// Only named labels can be reached after a preceding control transfer.
// A blank label may still prefix a named one.
func hasNamedLabel(stmt ast.Statement) bool {
	for {
		label, ok := stmt.(*ast.LabeledStmt)
		if !ok {
			return false
		}
		if label.Label != "_" {
			return true
		}
		stmt = label.Statement
	}
}

func statementsDefinitelyStopBlock(statements []ast.Statement) bool {
	stopped := false
	for _, statement := range statements {
		if hasNamedLabel(statement) {
			// A goto can reach this label after an earlier control transfer.
			stopped = false
		}
		if !stopped {
			stopped = statementDefinitelyStopsBlock(statement)
		}
	}
	return stopped
}

func valueSwitchCaseFallthroughReachable(clause *ast.ValueSwitchCase) bool {
	if clause == nil || !clause.FallsThrough || clause.Body == nil {
		return false
	}
	if clause.ExplicitFallthrough() == nil {
		return true
	}
	statements := clause.Body.Statements
	// A goto may reach the final label even when the prefix terminates.
	if hasNamedLabel(statements[len(statements)-1]) {
		return true
	}
	return !statementsDefinitelyStopBlock(statements[:len(statements)-1])
}

// A non-void callable cannot reach the end of its body. This is a
// syntactic check on the last statement, separate from reachability:
// even an unreachable trailing assignment requires another return.
func blockTerminates(block *ast.BlockStmt) bool {
	return block != nil && len(block.Statements) != 0 && statementTerminates(block.Statements[len(block.Statements)-1])
}

func statementTerminates(statement ast.Statement) bool {
	switch stmt := statement.(type) {
	case *ast.ReturnStmt, *ast.ThrowStmt:
		return true
	case *ast.BranchStmt:
		// goto transfers control, while break and continue can only
		// establish termination through their enclosing construct.
		return stmt.Kind == ast.GotoBranch
	case *ast.LabeledStmt:
		return statementTerminates(stmt.Statement)
	case *ast.BlockStmt:
		return blockTerminates(stmt)
	case *ast.TryStmt:
		return stmt.Terminal
	case *ast.IfStmt:
		return stmt.Else != nil && blockTerminates(stmt.Then) && statementTerminates(stmt.Else)
	case *ast.ForStmt:
		return stmt.Condition == nil && !hasBreakExit(stmt)
	case *ast.SelectStmt:
		if hasBreakExit(stmt) {
			return false
		}
		for i := range stmt.Cases {
			if !blockTerminates(stmt.Cases[i].Body) {
				return false
			}
		}
		return true // An empty select blocks forever.
	case *ast.ValueSwitchStmt:
		if hasBreakExit(stmt) {
			return false
		}
		hasDefault := false
		for i := range stmt.Cases {
			clause := &stmt.Cases[i]
			hasDefault = hasDefault || clause.Default
			// Every following clause is checked independently. Its body
			// must terminate even if the fallthrough itself is unreachable.
			if clause.FallsThrough && i+1 < len(stmt.Cases) {
				continue
			}
			if !blockTerminates(clause.Body) {
				return false
			}
		}
		return hasDefault
	case *ast.TypeSwitchStmt:
		if hasBreakExit(stmt) {
			return false
		}
		hasDefault := false
		for i := range stmt.Cases {
			hasDefault = hasDefault || stmt.Cases[i].Default
			if !blockTerminates(stmt.Cases[i].Body) {
				return false
			}
		}
		return hasDefault
	}
	return false
}

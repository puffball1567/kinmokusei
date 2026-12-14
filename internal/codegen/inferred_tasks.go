package codegen

import (
	"fmt"
	goast "go/ast"
	"sort"
	"strings"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func inferredTaskName(shape ast.TaskCallShape) string {
	kind := "TaskFor"
	if shape.InferCallee {
		kind = "TaskCall"
	}
	if shape.Void {
		kind = "Void" + kind
	}
	return fmt.Sprintf("__kinmokusei%s_%d_%t", kind, shape.Parameters, shape.Variadic)
}

// Turn fn(args...) into taskFor(fn)(args...). Go infers the inaccessible
// result from fn, and the second call retains the original parameter context
// for untyped constants, nil, generic functions and variadic arguments.
// If fn still needs argument context, sema has verified that taskCall(fn,
// args...) infers the same instantiation as fn(args...).
func generateInferredTask(expr *ast.TaskStartExpr) (goast.Expr, error) {
	value, err := generateExpression(expr.Call)
	if err != nil {
		return nil, err
	}
	call := value.(*goast.CallExpr)
	launcher := goast.NewIdent(inferredTaskName(*expr.Inferred))
	if expr.Inferred.InferCallee {
		call.Args = append([]goast.Expr{call.Fun}, call.Args...)
		call.Fun = launcher
	} else {
		call.Fun = &goast.CallExpr{Fun: launcher, Args: []goast.Expr{call.Fun}}
	}
	return call, nil
}

func inferredTaskAwait(value goast.Expr) *goast.CallExpr {
	return &goast.CallExpr{Fun: goast.NewIdent("__kinmokuseiAwait"), Args: []goast.Expr{value}}
}

func inferredTaskDeclarations(shapes map[ast.TaskCallShape]bool) string {
	const runtime = `
func __kinmokuseiStart[R any](run func() R) *__kinmokuseiTask[R] {
	task := &__kinmokuseiTask[R]{done: make(chan struct{})}
	go func() {
		defer close(task.done)
		defer func() { task.panicValue = recover() }()
		task.value = run()
	}()
	return task
}
func __kinmokuseiAwait[R any](task *__kinmokuseiTask[R]) R {
	<-task.done
	if task.panicValue != nil { panic(task.panicValue) }
	return task.value
}
`
	var helpers []string
	for shape := range shapes {
		var types, params, args []string
		for i := 0; i < shape.Parameters; i++ {
			typ, arg := fmt.Sprintf("P%d", i), fmt.Sprintf("a%d", i)
			types = append(types, typ)
			if shape.Variadic && i == shape.Parameters-1 {
				typ, arg = "..."+typ, arg+"..."
			}
			params = append(params, fmt.Sprintf("a%d %s", i, typ))
			args = append(args, arg)
		}
		parameters := strings.Join(params, ",")
		invoke := "fn(" + strings.Join(args, ",") + ")"
		fn := "func(" + parameters + ") R"
		result := "*__kinmokuseiTask[R]"
		start := "__kinmokuseiStart(func() R { return " + invoke + " })"
		if shape.Void {
			// Share the Task runtime using a zero-sized result.
			fn = "func(" + parameters + ")"
			result = "*__kinmokuseiVoidTask"
			start = "__kinmokuseiStart(func() struct{} { " + invoke + "; return struct{}{} })"
		} else {
			types = append(types, "R")
		}
		head := fmt.Sprintf("func %s[%s any](fn %s", inferredTaskName(shape), strings.Join(types, ","), fn)
		if shape.InferCallee {
			helpers = append(helpers, fmt.Sprintf("%s, %s) %s { return %s }\n", head, parameters, result, start))
		} else {
			closure := "func(" + parameters + ") " + result
			helpers = append(helpers, fmt.Sprintf("%s) %s { return %s { return %s } }\n", head, closure, closure, start))
		}
	}
	sort.Strings(helpers)
	return runtime + strings.Join(helpers, "")
}

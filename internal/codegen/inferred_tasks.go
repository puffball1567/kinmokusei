package codegen

import (
	"fmt"
	goast "go/ast"
	"go/token"
	"sort"
	"strings"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func inferredTaskName(shape ast.TaskCallShape) string {
	kind := "TaskFor"
	if shape.InferCallee {
		kind = "TaskCall"
	}
	if shape.BoundArguments > 0 {
		kind = fmt.Sprintf("TaskBind%d", shape.BoundArguments)
	}
	if shape.Void {
		kind = "Void" + kind
	}
	if arity := len(shape.TupleLayout); arity > 0 {
		kind += fmt.Sprintf("Tuple%d", arity)
	}
	if shape.VariadicLiteral == ast.TaskEmptyVariadicSlice {
		kind += "EmptySpread"
	}
	return fmt.Sprintf("__kinmokusei%s_%d_%t", kind, shape.Parameters, shape.Variadic)
}

// Turn fn(args...) into taskFor(fn)(args...). Go infers the inaccessible
// result from fn, and the second call retains the original parameter context
// for untyped constants, nil, generic functions and variadic arguments.
// If fn still needs argument context, sema has verified that taskCall(fn,
// args...) or taskBind(fn, prefix...)(suffix...) infers the same instantiation.
func generateInferredTask(expr *ast.TaskStartExpr) (goast.Expr, error) {
	value, err := generateExpression(expr.Call)
	if err != nil {
		return nil, err
	}
	call := value.(*goast.CallExpr)
	launcher := goast.NewIdent(inferredTaskName(*expr.Inferred))
	if expr.Inferred.VariadicLiteral != ast.NoTaskVariadicLiteral {
		// Go builds the fresh slice at this variadic call, using the
		// parameter type inferred from the saved callee.
		last := len(call.Args) - 1
		literal, ok := call.Args[last].(*goast.CompositeLit)
		if !ok {
			return nil, fmt.Errorf("Task spread literal did not lower to a slice")
		}
		call.Args = append(call.Args[:last], literal.Elts...)
		call.Ellipsis = token.NoPos
	}
	if layout := expr.Inferred.TupleLayout; layout != "" {
		// The producer is the sole argument to the packer and runs before
		// launch. No producer expression is copied into the worker.
		var explicit []ast.TypeRef
		for _, ref := range expr.InputTypes {
			if ref.IsSpecified() {
				explicit = append(explicit, ref)
			}
		}
		pack := indexedGoType(goast.NewIdent(taskTuplePackerName(layout)), explicit)
		call.Args = []goast.Expr{&goast.CallExpr{Fun: pack, Args: call.Args}}
	} else if len(expr.InputTypes) != 0 {
		if len(expr.InputTypes) != len(call.Args) {
			return nil, fmt.Errorf("generic Task has %d input contexts for %d arguments", len(expr.InputTypes), len(call.Args))
		}
		for i, ref := range expr.InputTypes {
			if ref.IsSpecified() {
				call.Args[i] = &goast.CallExpr{Fun: goType(ref), Args: []goast.Expr{call.Args[i]}}
			}
		}
	}
	if expr.Inferred.InferCallee {
		call.Args = append([]goast.Expr{call.Fun}, call.Args...)
		call.Fun = launcher
	} else {
		n := expr.Inferred.BoundArguments
		call.Fun = &goast.CallExpr{
			Fun:  launcher,
			Args: append([]goast.Expr{call.Fun}, call.Args[:n]...),
		}
		call.Args = call.Args[n:]
	}
	return call, nil
}

func inferredTaskAwait(value goast.Expr) *goast.CallExpr {
	return &goast.CallExpr{Fun: goast.NewIdent("__kinmokuseiAwait"), Args: []goast.Expr{value}}
}

func taskTuplePackerName(layout string) string {
	return "__kinmokuseiPackTask_" + layout
}

// Field names and variadic element positions match sema.goTaskTupleType.
// A value struct transports the typed results without an interface or
// a second closure, even when none of the types are nameable here.
func taskTupleType(arity, parameters int) string {
	fields := make([]string, arity)
	for i := range fields {
		fields[i] = fmt.Sprintf("A%d P%d", i, min(i, parameters-1))
	}
	return "struct{" + strings.Join(fields, ";") + "}"
}

func taskTuplePacker(layout string) string {
	// Go accepts explicit type arguments only as a prefix. Move only the
	// type parameters, keeping producer results and struct fields in order.
	var explicit, inferred, params, values []string
	for i := range layout {
		param := fmt.Sprintf("P%d", i)
		if layout[i] == 'e' {
			explicit = append(explicit, param)
		} else {
			inferred = append(inferred, param)
		}
		params = append(params, fmt.Sprintf("a%d P%d", i, i))
		values = append(values, fmt.Sprintf("a%d", i))
	}
	types := append(explicit, inferred...)
	tuple := taskTupleType(len(layout), len(layout))
	return fmt.Sprintf("func %s[%s any](%s) %s { return %s{%s} }\n", taskTuplePackerName(layout), strings.Join(types, ","), strings.Join(params, ","), tuple, tuple, strings.Join(values, ","))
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
	packed := map[string]bool{}
	launched := map[string]bool{}
	for shape := range shapes {
		if layout := shape.TupleLayout; layout != "" && !packed[layout] {
			helpers = append(helpers, taskTuplePacker(layout))
			packed[layout] = true
		}
		// Different explicit prefixes share the same typed launcher.
		name := inferredTaskName(shape)
		if launched[name] {
			continue
		}
		launched[name] = true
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
		fn := "func(" + parameters + ") R"
		launchParameters := parameters
		if arity := len(shape.TupleLayout); arity > 0 {
			launchParameters = "input " + taskTupleType(arity, shape.Parameters)
			args = make([]string, arity)
			for i := range args {
				args[i] = fmt.Sprintf("input.A%d", i)
			}
		}
		invoke := "fn(" + strings.Join(args, ",") + ")"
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
		head := fmt.Sprintf("func %s[%s any](fn %s", name, strings.Join(types, ","), fn)
		if shape.InferCallee {
			helpers = append(helpers, fmt.Sprintf("%s, %s) %s { return %s }\n", head, launchParameters, result, start))
		} else {
			n := shape.BoundArguments
			if n > 0 {
				head += ", " + strings.Join(params[:n], ",")
			}
			closure := "func(" + strings.Join(params[n:], ",") + ") " + result
			setup := ""
			if shape.VariadicLiteral == ast.TaskEmptyVariadicSlice {
				// Supplying no variadic values normally passes nil. A spread
				// empty literal passes a non-nil slice with zero capacity.
				last := shape.Parameters - 1
				setup = fmt.Sprintf("a%d = []P%d{}; ", last, last)
			}
			helpers = append(helpers, fmt.Sprintf("%s) %s { return %s { %sreturn %s } }\n", head, closure, closure, setup, start))
		}
	}
	sort.Strings(helpers)
	return runtime + strings.Join(helpers, "")
}

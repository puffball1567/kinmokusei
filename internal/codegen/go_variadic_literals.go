package codegen

import (
	"fmt"
	goast "go/ast"
	"go/parser"
	"go/token"
	"sort"
	"strings"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func goSpreadBinderName(shape ast.GoSpreadCallShape) string {
	kind := "SpreadGo"
	if shape.Deferred {
		kind = "SpreadDefer"
	}
	return fmt.Sprintf("__kinmokusei%s_%d_%d_%d_%t", kind, shape.Parameters, shape.Results, shape.BoundArguments, shape.Empty)
}

// The variadic call builds the fresh slice and assigns each element in the
// context supplied by the saved Go function.
func expandGoVariadicLiteral(call *goast.CallExpr) error {
	last := len(call.Args) - 1
	if last < 0 {
		return fmt.Errorf("Go spread literal has no argument")
	}
	literal, ok := call.Args[last].(*goast.CompositeLit)
	if !ok {
		return fmt.Errorf("Go spread literal did not lower to a slice")
	}
	call.Args = append(call.Args[:last], literal.Elts...)
	call.Ellipsis = token.NoPos
	return nil
}

func bindGoCall(call *goast.CallExpr, binder *goast.Ident, prefix int) {
	call.Fun = &goast.CallExpr{
		Fun:  binder,
		Args: append([]goast.Expr{call.Fun}, call.Args[:prefix]...),
	}
	call.Args = call.Args[prefix:]
}

func goCallParameters(count int, variadic bool) (types, params, args []string) {
	for i := 0; i < count; i++ {
		typ, arg := fmt.Sprintf("P%d", i), fmt.Sprintf("a%d", i)
		types = append(types, typ)
		if variadic && i == count-1 {
			typ, arg = "..."+typ, arg+"..."
		}
		params = append(params, fmt.Sprintf("a%d %s", i, typ))
		args = append(args, arg)
	}
	return types, params, args
}

func goCallResults(count int) ([]string, string) {
	types := make([]string, count)
	for i := range types {
		types[i] = fmt.Sprintf("R%d", i)
	}
	switch count {
	case 0:
		return types, ""
	case 1:
		return types, " " + types[0]
	default:
		return types, " (" + strings.Join(types, ",") + ")"
	}
}

func emptyGoVariadicSlice(last int) string {
	// Omitting a variadic argument supplies nil. An empty spread literal
	// instead supplies a non-nil slice with zero length and capacity.
	return fmt.Sprintf("a%d = []P%d{}; ", last, last)
}

func goCallBinder(name string, types, params []string, prefix int, signature, results, body string) string {
	head := fmt.Sprintf("func %s[%s any](fn %s", name, strings.Join(types, ","), signature)
	if prefix > 0 {
		head += ", " + strings.Join(params[:prefix], ",")
	}
	closure := "func(" + strings.Join(params[prefix:], ",") + ")" + results
	return fmt.Sprintf("%s) %s { return %s { %s } }\n", head, closure, closure, body)
}

// A native defer must invoke the saved function itself. Save its fully typed
// inputs so neither registration nor unwinding needs to name the Go types.
func deferSpreadStorage(signature string, params, args []string) (string, string) {
	last := len(params) - 1
	fields := append([]string{"callee " + signature}, params[:last]...)
	fields = append(fields, fmt.Sprintf("a%d []P%d", last, last))
	values := append([]string{"fn"}, args[:last]...)
	values = append(values, fmt.Sprintf("a%d", last))
	storage := "struct{" + strings.Join(fields, ";") + "}"
	return " " + storage, "return " + storage + "{" + strings.Join(values, ",") + "}"
}

func goSpreadDeclarations(shapes map[ast.GoSpreadCallShape]bool) ([]goast.Decl, error) {
	helpers := make([]string, 0, len(shapes))
	for shape := range shapes {
		types, params, args := goCallParameters(shape.Parameters, true)
		results, output := goCallResults(shape.Results)
		types = append(types, results...)
		signature := "func(" + strings.Join(params, ",") + ")" + output
		body := ""
		if shape.Empty {
			body = emptyGoVariadicSlice(shape.Parameters - 1)
		}
		if shape.Deferred {
			var capture string
			output, capture = deferSpreadStorage(signature, params, args)
			body += capture
		} else {
			if shape.Results != 0 {
				body += "return "
			}
			body += "fn(" + strings.Join(args, ",") + ")"
		}
		helpers = append(helpers, goCallBinder(goSpreadBinderName(shape), types, params, shape.BoundArguments, signature, output, body))
	}
	sort.Strings(helpers)
	file, err := parser.ParseFile(token.NewFileSet(), "go_variadic_literals.go", "package p\n"+strings.Join(helpers, ""), parser.AllErrors)
	if err != nil {
		return nil, err
	}
	return file.Decls, nil
}

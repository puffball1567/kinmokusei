package codegen

import (
	goast "go/ast"
	"go/token"
	"strconv"
)

const inferredMapStartName = "__kinmokuseiMapStart"

// Infer the map type once, then evaluate and insert each subsequent entry
// before the next key and value are evaluated.
func inferredGoMapLiteral(elements []goast.Expr) goast.Expr {
	first := elements[0].(*goast.KeyValueExpr)
	var entries goast.Expr = &goast.CallExpr{
		Fun:  goast.NewIdent(inferredMapStartName),
		Args: []goast.Expr{first.Key, first.Value, &goast.BasicLit{Kind: token.INT, Value: strconv.Itoa(len(elements))}},
	}
	for _, element := range elements[1:] {
		entry := element.(*goast.KeyValueExpr)
		entries = &goast.CallExpr{
			Fun:  &goast.SelectorExpr{X: entries, Sel: goast.NewIdent("put")},
			Args: []goast.Expr{entry.Key, entry.Value},
		}
	}
	return &goast.SelectorExpr{X: entries, Sel: goast.NewIdent("values")}
}

const inferredMapLiteralRuntime = `
type __kinmokuseiMapEntries[K comparable, V any] struct {
	values map[K]V
}

func ` + inferredMapStartName + `[K comparable, V any](key K, value V, size int) __kinmokuseiMapEntries[K, V] {
	values := make(map[K]V, size)
	values[key] = value
	return __kinmokuseiMapEntries[K, V]{values: values}
}

func (entries __kinmokuseiMapEntries[K, V]) put(key K, value V) __kinmokuseiMapEntries[K, V] {
	entries.values[key] = value
	return entries
}
`

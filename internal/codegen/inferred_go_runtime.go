package codegen

import (
	goast "go/ast"
	"sort"
	"strings"
)

type inferredGoDeclaration func(name string) string

// Keep the declaration recipe on the transient Go identifier until all
// imports, locals and generated names are available for collision checking.
func inferredGoFunction(name string, declaration inferredGoDeclaration) *goast.Ident {
	return inferredGoReference(name, goast.Fun, declaration)
}

func inferredGoReference(name string, kind goast.ObjKind, declaration inferredGoDeclaration) *goast.Ident {
	return &goast.Ident{
		Name: ":" + name,
		Obj:  &goast.Object{Kind: kind, Name: name, Data: declaration},
	}
}

func inferredGoDeclarations(file *goast.File) ([]goast.Decl, error) {
	calls := map[string][]*goast.Ident{}
	goast.Inspect(file, func(node goast.Node) bool {
		if id, ok := node.(*goast.Ident); ok && id.Obj != nil {
			if _, marked := id.Obj.Data.(inferredGoDeclaration); marked {
				calls[id.Obj.Name] = append(calls[id.Obj.Name], id)
			}
		}
		return true
	})
	if len(calls) == 0 {
		return nil, nil
	}
	used := map[string]bool{}
	goast.Inspect(file, func(node goast.Node) bool {
		if id, ok := node.(*goast.Ident); ok {
			used[id.Name] = true
		}
		return true
	})
	names := make([]string, 0, len(calls))
	for name := range calls {
		names = append(names, name)
	}
	sort.Strings(names)
	var source strings.Builder
	source.WriteString("package p\n")
	for _, name := range names {
		unique := name
		for used[unique] {
			unique += "_"
		}
		used[unique] = true
		references := calls[name]
		source.WriteString(references[0].Obj.Data.(inferredGoDeclaration)(unique))
		for _, reference := range references {
			reference.Name, reference.Obj = unique, nil
		}
	}
	return parseDeferSupport(source.String())
}

package codegen

import (
	goast "go/ast"
	"sort"
	"strconv"
	"strings"
)

type inferredGoDeclaration struct {
	name   string
	source func(name string) string
}

// Keep the declaration recipe on the transient Go identifier until all
// imports, locals and generated names are available for collision checking.
func inferredGoFunction(name string, declaration func(name string) string) *goast.Ident {
	return inferredGoReference(name, name, goast.Fun, declaration)
}

// Distinct type sets can request the same base name while sharing a declaration
// only with references to the same set.
func inferredGoReference(name, key string, kind goast.ObjKind, declaration func(name string) string) *goast.Ident {
	return &goast.Ident{
		Name: ":" + name,
		Obj:  &goast.Object{Kind: kind, Name: key, Data: inferredGoDeclaration{name: name, source: declaration}},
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
	keys := make([]string, 0, len(calls))
	for key := range calls {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	suffixes := map[string]int{}
	var source strings.Builder
	source.WriteString("package p\n")
	for _, key := range keys {
		references := calls[key]
		declaration := references[0].Obj.Data.(inferredGoDeclaration)
		unique := declaration.name
		for used[unique] {
			suffixes[declaration.name]++
			unique = declaration.name + "_" + strconv.Itoa(suffixes[declaration.name])
		}
		used[unique] = true
		source.WriteString(declaration.source(unique))
		for _, reference := range references {
			reference.Name, reference.Obj = unique, nil
		}
	}
	return parseDeferSupport(source.String())
}

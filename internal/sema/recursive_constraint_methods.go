package sema

import (
	"bytes"
	gotoken "go/token"
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/goname"
)

// The generated interface can use its own type parameter in method signatures.
// Keep the original parameter identity and source contracts during checking.
func (c *Checker) reducedConstraintMethods(contract *gotypes.Interface, parameter *gotypes.TypeParam) ([]*gotypes.Func, []string, bool, bool) {
	var methods []*gotypes.Func
	var declarations []string
	var imports []*ast.ImportDecl
	usesSelf := false
	// Use a distinct spelling in the serialized Go signature. The generated
	// interface declares it as a type parameter with the retained type set.
	subject := gotypes.NewNamed(gotypes.NewTypeName(gotoken.NoPos, nil, ast.GoConstraintSubject, nil), gotypes.Typ[gotypes.Int], nil)
	bindings := map[gotypes.Type]gotypes.Type{parameter: subject}
	for i := 0; i < contract.NumExplicitMethods(); i++ {
		method := contract.ExplicitMethod(i)
		if !method.Exported() {
			return nil, nil, false, false
		}
		signature := method.Type().(*gotypes.Signature)
		if constraintTypeHasParameters(signature) {
			signature = substituteConstraintType(signature, bindings).(*gotypes.Signature)
			usesSelf = true
		}
		if constraintTypeHasParameters(signature) || !typeNameableForEmission(Type{GoType: signature}) ||
			!c.allowUnsafeGo && goTypeContainsUnsafePointer(signature, nil) {
			return nil, nil, false, false
		}
		var declaration bytes.Buffer
		declaration.WriteString(method.Name())
		nameable := true
		gotypes.WriteSignature(&declaration, signature, func(pkg *gotypes.Package) string {
			// Source declarations have nil packages. Go declarations use the
			// canonical alias chosen by the linker across the whole program.
			imported := c.lookupGoTypePackage(ast.TypeRef{GoPackagePath: pkg.Path()})
			if imported == nil {
				nameable = false
				return ""
			}
			imports = append(imports, imported.declaration)
			return goname.Identifier(resolvedGoPackageAlias(imported))
		})
		if !nameable {
			return nil, nil, false, false
		}
		methods = append(methods, method)
		declarations = append(declarations, declaration.String())
	}
	for _, imported := range imports {
		c.markGoImportUsed(imported)
	}
	return methods, declarations, usesSelf, true
}

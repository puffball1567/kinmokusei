package sema

import (
	"bytes"
	gotypes "go/types"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/goname"
)

// A reduced bound is declared at package scope. Its methods must keep the
// original Go method identity and have signatures independent of the bound's
// type parameters. The checker retains the separate source method contracts.
func (c *Checker) closedConstraintMethods(contract *gotypes.Interface) ([]*gotypes.Func, []string, bool) {
	var methods []*gotypes.Func
	var declarations []string
	var imports []*ast.ImportDecl
	for i := 0; i < contract.NumExplicitMethods(); i++ {
		method := contract.ExplicitMethod(i)
		signature := method.Type().(*gotypes.Signature)
		if !method.Exported() || constraintTypeHasParameters(signature) || !typeNameableForEmission(Type{GoType: signature}) ||
			!c.allowUnsafeGo && goTypeContainsUnsafePointer(signature, nil) {
			return nil, nil, false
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
			return nil, nil, false
		}
		methods = append(methods, method)
		declarations = append(declarations, declaration.String())
	}
	for _, imported := range imports {
		c.markGoImportUsed(imported)
	}
	return methods, declarations, true
}

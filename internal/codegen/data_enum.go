package codegen

import (
	"fmt"
	goast "go/ast"

	"github.com/puffball1567/kinmokusei/internal/ast"
)

func generateVariantConstructor(decl *ast.StructDecl, index int) []goast.Decl {
	v := decl.Variants[index]
	result := ast.TypeRef{Name: decl.Name, Struct: true}
	signature := &goast.FuncType{Params: &goast.FieldList{}}
	if len(decl.TypeParameters) > 0 {
		signature.TypeParams = &goast.FieldList{}
		for _, param := range decl.TypeParameters {
			signature.TypeParams.List = append(signature.TypeParams.List, goTypeParameterField(param, false))
			result.GenericArguments = append(result.GenericArguments, ast.TypeRef{Name: param.Name, TypeParameter: true})
		}
	}
	signature.Results = &goast.FieldList{List: []*goast.Field{{Type: goType(result)}}}
	literal := &goast.CompositeLit{Type: goType(result)}
	literal.Elts = append(literal.Elts, &goast.KeyValueExpr{Key: goast.NewIdent(decl.Fields[0].GoName), Value: goIntegerConstant(fmt.Sprint(decl.VariantTag(index)))})
	parameters := decl.VariantParameters(v)
	for i := range parameters {
		field := decl.Fields[v.FirstField+i]
		param := &parameters[i]
		param.Name = fmt.Sprintf("__kinmokuseiArg%d", i)
		signature.Params.List = append(signature.Params.List, goParameterField(*param))
		literal.Elts = append(literal.Elts, &goast.KeyValueExpr{Key: goast.NewIdent(field.GoName), Value: goast.NewIdent(param.Name)})
	}
	body := &goast.BlockStmt{List: []goast.Stmt{&goast.ReturnStmt{Results: []goast.Expr{literal}}}}
	prependParameterChecks(body, parameters)
	fn := &goast.FuncDecl{Name: goast.NewIdent(enumMemberGoName(decl.Name, v.Name)), Type: signature, Body: body}
	return nativeGenericDeclarations(fn, decl.TypeParameters)
}

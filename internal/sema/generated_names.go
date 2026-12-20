package sema

import (
	"fmt"
	gotoken "go/token"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/source"
)

func (c *Checker) checkGeneratedNames(program *ast.Program) {
	declared := map[string]source.Span{}
	structMembers := map[string]map[string]source.Span{}
	claim := func(name string, span source.Span) {
		if program.UsesRegex && (name == "__kinmokuseiRegex" || name == "__kinmokuseiEmptyRegex" || strings.HasPrefix(name, "__kinmokuseiRegexLiteral")) {
			c.report(span, fmt.Sprintf("generated Go name %q is reserved by the Regex runtime", name))
			return
		}
		if c.usesReferenceReads && (name == "__kinmokuseiReadPointer" || name == "__kinmokuseiReadInterface") {
			c.report(span, fmt.Sprintf("generated Go name %q is reserved by the non-null runtime", name))
			return
		}
		if c.usesNonNullKinds && (name == "__kinmokuseiIsNonNullKinds" || name == "__kinmokuseiCheckNonNullKinds" || name == "__kinmokuseiValidateNonNullKinds") {
			c.report(span, fmt.Sprintf("generated Go name %q is reserved by the non-null runtime", name))
			return
		}
		if c.usesUTF8 && (name == "__kinmokuseiUTF8" || name == "__kinmokuseiUTF8Error" || name == "__kinmokuseiDecodeUTF8" || name == "__kinmokuseiSliceUTF8") {
			c.report(span, fmt.Sprintf("generated Go name %q is reserved by the UTF-8 runtime", name))
			return
		}
		if c.usesTasks && (name == "__kinmokuseiTask" || name == "__kinmokuseiVoidTask" || name == "__kinmokuseiResultTask" || name == "__kinmokuseiVoidResultTask") {
			c.report(span, fmt.Sprintf("generated Go name %q is reserved by the Task runtime", name))
			return
		}
		if c.usesExceptions && (name == "__kinmokuseiException" || name == "__kinmokuseiThrown" || name == "__kinmokuseiReturn" || name == "__kinmokuseiReturnValue" || name == "__kinmokuseiInitException" || name == "__kinmokuseiExceptionFromError" || name == "NewException" || name == "Exception") {
			c.report(span, fmt.Sprintf("generated Go name %q is reserved by the exception runtime", name))
			return
		}
		if previous, exists := declared[name]; exists {
			c.report(span, fmt.Sprintf("generated Go name %q collides with a declaration at %d:%d", name, previous.Start.Line, previous.Start.Column))
			return
		}
		declared[name] = span
	}
	claimStructMember := func(structName, name string, span source.Span) {
		if structName == "" || name == "" {
			return
		}
		members := structMembers[structName]
		if members == nil {
			members = map[string]source.Span{}
			structMembers[structName] = members
		}
		name = generatedIdentifier(name)
		if previous, exists := members[name]; exists {
			c.report(span, fmt.Sprintf("generated Go struct member name %q collides with a member at %d:%d", name, previous.Start.Line, previous.Start.Column))
			return
		}
		members[name] = span
	}
	for _, declaration := range program.Declarations {
		switch declaration := declaration.(type) {
		case *ast.FunctionDecl:
			claim(generatedIdentifier(declaration.Name), declaration.Span)
		case *ast.VariableDecl:
			claim(generatedIdentifier(declaration.Name), declaration.Span)
		case *ast.InterfaceDecl:
			if gotoken.Lookup(declaration.Name).IsKeyword() {
				c.report(declaration.Span, fmt.Sprintf("interface name %q is a Go keyword and cannot be generated", declaration.Name))
			}
			claim(declaration.Name, declaration.Span)
		case *ast.ClassDecl:
			if gotoken.Lookup(declaration.Name).IsKeyword() {
				c.report(declaration.Span, fmt.Sprintf("class name %q is a Go keyword and cannot be generated", declaration.Name))
			}
			c.checkOwnerTypeParameterNames(declaration.Name, declaration.TypeParameters)
			for _, method := range declaration.Methods {
				c.checkOwnerTypeParameterNames(declaration.Name, method.TypeParameters)
			}
			claim(declaration.Name, declaration.Span)
			if !declaration.Abstract {
				claim("New"+declaration.Name, declaration.Span)
			}
			claim("__kinmokuseiInit"+declaration.Name, declaration.Span)
			for _, field := range declaration.Fields {
				if !field.Static && field.Initializer != nil {
					helper := "__kinmokuseiFields" + declaration.Name
					claim(helper, declaration.Span)
					for _, parameter := range declaration.TypeParameters {
						if generatedIdentifier(parameter.Name) == helper {
							c.report(parameter.Span, "type parameter name conflicts with the generated class field initializer")
						}
					}
					if declaration.Constructor != nil {
						for _, parameter := range declaration.Constructor.Parameters {
							if generatedIdentifier(parameter.Name) == helper {
								c.report(parameter.Span, "constructor parameter name conflicts with the generated class field initializer")
							}
						}
					}
					break
				}
			}
			if declaration.Base != nil {
				claimStructMember(declaration.Name, declaration.Base.Name, declaration.Base.Span)
			}
			if declaration.HierarchyRoot == declaration.Name {
				claimStructMember(declaration.Name, "__kinmokuseiRoot", declaration.Span)
			}
			for _, owner := range declaration.VirtualOwners {
				if owner == declaration.Name {
					claimStructMember(declaration.Name, "__kinmokusei"+owner+"Self", declaration.Span)
				}
			}
			for _, field := range declaration.Fields {
				if field.Static {
					claim(field.GoName, field.Span)
				} else {
					claimStructMember(declaration.Name, field.GoName, field.Span)
				}
			}
			if declaration.Constructor != nil {
				for _, parameter := range declaration.Constructor.Parameters {
					if parameter.IsField {
						claimStructMember(declaration.Name, memberGoName(parameter.Name, parameter.Visibility), parameter.Span)
					}
				}
			}
			for _, ancestor := range declaration.Ancestors {
				claim("__kinmokuseiUpcast"+declaration.Name+"To"+ancestor, declaration.Span)
				claim("__kinmokuseiDowncast"+ancestor+"To"+declaration.Name, declaration.Span)
				claim("__kinmokuseiMustDowncast"+ancestor+"To"+declaration.Name, declaration.Span)
				claim("Upcast"+declaration.Name+"To"+ancestor, declaration.Span)
				claim("Downcast"+ancestor+"To"+declaration.Name, declaration.Span)
				claim("MustDowncast"+ancestor+"To"+declaration.Name, declaration.Span)
			}
			if len(declaration.Ancestors) != 0 {
				claim("__kinmokusei"+declaration.Name+"Projection", declaration.Span)
				claimStructMember(declaration.Name, "__kinmokuseiAs"+declaration.Name, declaration.Span)
			}
			for _, method := range declaration.Methods {
				if method.Virtual && !method.Override && !method.Static {
					claim("__kinmokusei"+declaration.Name+"Virtual", method.Span)
					break
				}
			}
			for _, method := range declaration.Methods {
				if method.Static {
					claim(staticMethodGoName(declaration.Name, method.GoName, method.Visibility), method.Span)
					continue
				}
				if len(method.TypeParameters) != 0 {
					claim(staticMethodGoName(declaration.Name, method.GoName, method.Visibility), method.Span)
					continue
				}
				if method.Virtual || method.Override {
					claimStructMember(declaration.Name, "__kinmokusei"+method.VirtualOwner+method.GoName, method.Span)
				}
				if !method.Override {
					claimStructMember(declaration.Name, method.GoName, method.Span)
				}
			}
		case *ast.StructDecl:
			if gotoken.Lookup(declaration.Name).IsKeyword() {
				c.report(declaration.Span, fmt.Sprintf("struct name %q is a Go keyword and cannot be generated", declaration.Name))
			}
			for _, method := range declaration.Methods {
				if len(method.TypeParameters) != 0 {
					c.checkOwnerTypeParameterNames(declaration.Name, declaration.TypeParameters)
					c.checkOwnerTypeParameterNames(declaration.Name, method.TypeParameters)
				}
			}
			claim(declaration.Name, declaration.Span)
			for _, v := range declaration.Variants {
				claim(enumMemberGoName(declaration.Name, v.Name), v.NameSpan)
			}
			for _, field := range declaration.Fields {
				claimStructMember(declaration.Name, field.GoName, field.Span)
			}
			for _, method := range declaration.Methods {
				if len(method.TypeParameters) != 0 {
					claim(staticMethodGoName(declaration.Name, method.GoName, method.Visibility), method.Span)
				} else {
					claimStructMember(declaration.Name, method.GoName, method.Span)
				}
			}
		case *ast.TypeDecl:
			if gotoken.Lookup(declaration.Name).IsKeyword() {
				c.report(declaration.Span, fmt.Sprintf("type name %q is a Go keyword and cannot be generated", declaration.Name))
			}
			claim(declaration.Name, declaration.Span)
		case *ast.EnumDecl:
			if gotoken.Lookup(declaration.Name).IsKeyword() {
				c.report(declaration.Span, fmt.Sprintf("enum name %q is a Go keyword and cannot be generated", declaration.Name))
			}
			claim(declaration.Name, declaration.Span)
			for _, member := range declaration.Members {
				if member.Name == "_" {
					c.report(member.Span, "enum member name cannot be '_'")
					continue
				}
				claim(enumMemberGoName(declaration.Name, member.Name), member.Span)
			}
		case *ast.MethodDecl:
			receiver := declaration.ReceiverType
			if receiver.IsPointer() && receiver.Pointee != nil {
				receiver = *receiver.Pointee
			}
			claimStructMember(receiver.Name, declaration.GoName, declaration.Span)
		}
	}
	if len(program.CABIExports) != 0 {
		// cgo imports these names in other generated Go files. Reject only
		// package declarations here; imports in separate files can coexist.
		for _, name := range []string{"C", "unsafe", "syscall", "_cgopackage"} {
			if span, exists := declared[name]; exists {
				c.report(span, fmt.Sprintf("generated Go name %q is reserved by the cgo gateway", name))
			}
		}
	}
	for _, export := range program.CABIExports {
		claim(export.Symbol, export.SymbolSpan)
	}
	seenImports := map[string]bool{}
	for _, imported := range program.Imports {
		if imported.Go && imported.Used {
			if seenImports[imported.Path] {
				continue
			}
			seenImports[imported.Path] = true
			alias := imported.Alias
			if imported.ResolvedAlias != "" {
				alias = imported.ResolvedAlias
			}
			claim(generatedIdentifier(alias), imported.Span)
		}
	}
}

func generatedIdentifier(name string) string {
	if gotoken.Lookup(name).IsKeyword() || isGeneratedGoPredeclaredName(name) {
		return name + "_"
	}
	return name
}

func isGeneratedGoPredeclaredName(name string) bool {
	switch name {
	case "append", "cap", "clear", "close", "complex", "copy", "delete", "imag", "len", "make", "max", "min", "new", "panic", "print", "println", "real", "recover":
		return true
	default:
		return false
	}
}

// Structural fields are exported in Go. Detect collisions before constructing
// a go/types.Struct, which panics on duplicate field names.
func (c *Checker) recordObjectFieldName(seen map[string]string, name string, span source.Span) bool {
	exported := memberGoName(name, ast.Public)
	if previous, ok := seen[exported]; ok && previous != name {
		c.report(span, fmt.Sprintf("object fields %q and %q both generate Go field %q", previous, name, exported))
		return false
	}
	seen[exported] = name
	return true
}

func memberGoName(name string, visibility ast.Visibility) string {
	if visibility != ast.Public {
		return name
	}
	r, size := utf8.DecodeRuneInString(name)
	if size == 0 {
		return name
	}
	return string(unicode.ToUpper(r)) + name[size:]
}

func staticMethodGoName(className, methodName string, visibility ast.Visibility) string {
	if visibility == ast.Public {
		return generatedIdentifier(className + methodName)
	}
	return generatedIdentifier("__kinmokuseiStatic" + className + methodName)
}

// A source selector lowers to an unqualified package function. Do not let a
// local binding silently redirect that call to an unrelated value or closure.
func (c *Checker) checkStaticMemberShadowing(name string, span source.Span) {
	c.checkGeneratedNameShadowing(name, "static member", span)
}

func (c *Checker) checkGeneratedNameShadowing(name, kind string, span source.Span) {
	for _, scope := range c.scopes {
		for local := range scope {
			if generatedIdentifier(local) == name {
				c.report(span, fmt.Sprintf("local name %q shadows generated %s %q; rename the local binding", local, kind, name))
				return
			}
		}
	}
	for _, scope := range c.typeParameterScopes {
		for parameter := range scope {
			if generatedIdentifier(parameter) == name {
				c.report(span, fmt.Sprintf("type parameter %q shadows generated %s %q; rename the type parameter", parameter, kind, name))
				return
			}
		}
	}
}

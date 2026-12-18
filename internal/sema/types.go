package sema

import (
	gotypes "go/types"
	"sort"
	"strconv"
	"strings"

	"github.com/puffball1567/kinmokusei/internal/ast"
	"github.com/puffball1567/kinmokusei/internal/source"
)

type TypeKind int

const (
	Invalid TypeKind = iota
	Void
	Boolean
	String
	BString
	Int
	Int8
	Int16
	Int32
	Int64
	Uint
	Uint16
	Uint32
	Uint64
	Float32
	Float64
	Byte
	UntypedInt
	Function
	Array
	FixedArray
	Object
	Map
	GoChannel
	Class
	Struct
	Interface
	GoPackage
	GoNamed
	GoPointer
	GoBasic
	GoStruct
	GoInterface
	GoTypeName
	Nil
	Null
	MultiValue
	Result
	Task
	Nullable
	TypeParameter
	Regex
)

type Type struct {
	Kind           TypeKind
	Name           string
	Parameters     []Type
	ParameterNames []string
	Variadic       bool
	Generic        bool
	TypeParameters []Type
	Result         *Type
	Element        *Type
	Length         int64
	Key            *Type
	Fields         map[string]Type
	FieldNames     map[string]string
	GoPackage      *goPackageSymbol
	GoType         gotypes.Type
	GoQualifier    string
	TypeArguments  []Type
	Results        []Type
	GoFields       []GoStructField
	GoMethods      []GoInterfaceMethod
}

type GoInterfaceMethod struct {
	Name                   string
	GoName                 string
	Type                   Type
	GoDeclaration          *gotypes.Func
	DeclarationSpan        source.Span
	FromAnonymousInterface bool
}

type GoStructField struct {
	Name     string
	Type     Type
	Tag      string
	Embedded bool
}

var builtins = map[string]Type{
	"void":       {Kind: Void, Name: "void"},
	"boolean":    {Kind: Boolean, Name: "boolean"},
	"string":     {Kind: String, Name: "string"},
	"bstring":    {Kind: BString, Name: "bstring"},
	"int":        {Kind: Int, Name: "int"},
	"int8":       {Kind: Int8, Name: "int8"},
	"int16":      {Kind: Int16, Name: "int16"},
	"int32":      {Kind: Int32, Name: "int32"},
	"int64":      {Kind: Int64, Name: "int64"},
	"uint":       {Kind: Uint, Name: "uint"},
	"uint8":      {Kind: Byte, Name: "byte"},
	"uint16":     {Kind: Uint16, Name: "uint16"},
	"uint32":     {Kind: Uint32, Name: "uint32"},
	"uint64":     {Kind: Uint64, Name: "uint64"},
	"float32":    {Kind: Float32, Name: "float32"},
	"float":      {Kind: Float64, Name: "float"},
	"number":     {Kind: Float64, Name: "float"},
	"float64":    {Kind: Float64, Name: "float"},
	"complex64":  {Kind: GoBasic, Name: "complex64", GoType: gotypes.Typ[gotypes.Complex64]},
	"complex128": {Kind: GoBasic, Name: "complex128", GoType: gotypes.Typ[gotypes.Complex128]},
	"byte":       {Kind: Byte, Name: "byte"},
	"error":      {Kind: GoNamed, Name: "error", GoType: gotypes.Universe.Lookup("error").Type()},
	"Exception":  {Kind: Class, Name: "Exception"},
}

func init() {
	builtins[ast.RegexTypeName] = Type{Kind: Regex, Name: ast.RegexTypeName}
	builtins[ast.DecoratorValueTypeName] = decoratorValueType()
	for _, definition := range ast.DecoratorContextDefinitions() {
		builtins[definition.Name] = decoratorContextType(definition.Name)
	}
}

func decoratorValueType() Type {
	return Type{
		Kind: Object, Name: ast.DecoratorValueTypeName,
		Fields:     map[string]Type{"typeIdentity": builtins["string"]},
		FieldNames: map[string]string{"typeIdentity": memberGoName("typeIdentity", ast.Public)},
	}
}

func decoratorContextType(name string) Type {
	fields := map[string]Type{}
	fieldNames := map[string]string{}
	for _, field := range ast.DecoratorContextFields() {
		var fieldType Type
		switch {
		case field.Type.IsArray() && field.Type.Element != nil && field.Type.Element.Name == "string":
			element := Type{Kind: String, Name: "string"}
			fieldType = Type{Kind: Array, Name: "array", Element: &element}
		case field.Type.Name == "string":
			fieldType = Type{Kind: String, Name: "string"}
		case field.Type.Name == "int":
			fieldType = Type{Kind: Int, Name: "int"}
		case field.Type.Name == "boolean":
			fieldType = Type{Kind: Boolean, Name: "boolean"}
		case field.Type.IsFunction():
			value := decoratorValueType()
			arguments := Type{Kind: Array, Name: "array", Element: &value}
			result := Type{Kind: Result, Name: "Result", Element: &value}
			parameters := []Type{arguments}
			if field.Name == "invoke" {
				parameters = []Type{value, arguments}
			}
			fieldType = Type{Kind: Function, Name: "function", Parameters: parameters, Result: &result}
		}
		fields[field.Name] = fieldType
		fieldNames[field.Name] = memberGoName(field.Name, ast.Public)
	}
	return Type{Kind: Object, Name: name, Fields: fields, FieldNames: fieldNames}
}

func LookupType(name string) (Type, bool) {
	t, ok := builtins[name]
	return t, ok
}

func (t Type) IsNumeric() bool {
	if t.GoType != nil {
		basic, ok := gotypes.Unalias(t.GoType).Underlying().(*gotypes.Basic)
		if ok {
			return basic.Info()&gotypes.IsNumeric != 0
		}
		return goTypeSetSupports(t.GoType, gotypes.IsNumeric)
	}
	switch t.Kind {
	case Int, Int8, Int16, Int32, Int64, Uint, Uint16, Uint32, Uint64, Float32, Float64, Byte, UntypedInt:
		return true
	default:
		return false
	}
}

func (t Type) IsAddable() bool {
	if t.GoType != nil {
		basic, ok := gotypes.Unalias(t.GoType).Underlying().(*gotypes.Basic)
		if ok {
			return basic.Info()&(gotypes.IsNumeric|gotypes.IsString) != 0
		}
		return goTypeSetSupports(t.GoType, gotypes.IsNumeric|gotypes.IsString)
	}
	return t.IsNumeric() || t.IsString()
}

func (t Type) IsComparable() bool {
	return t.isComparable(map[string]bool{})
}

func (t Type) isComparable(visiting map[string]bool) bool {
	if t.GoType != nil {
		return comparableStorageReady(t.GoType, map[gotypes.Type]bool{}) && gotypes.Comparable(t.GoType)
	}
	switch t.Kind {
	case Boolean, String, BString, Int, Int8, Int16, Int32, Int64, Uint, Uint16, Uint32, Uint64, Float32, Float64, Byte, UntypedInt, Class, Interface, GoInterface:
		return true
	case Nullable:
		return t.Element != nil && t.Element.IsComparable()
	case FixedArray:
		return t.Element != nil && t.Element.isComparable(visiting)
	case Struct, Object:
		if t.Kind == Struct {
			if visiting[t.Name] {
				return false
			}
			visiting[t.Name] = true
			defer delete(visiting, t.Name)
		}
		for _, field := range t.Fields {
			if !field.isComparable(visiting) {
				return false
			}
		}
		return true
	case GoPointer:
		return true
	default:
		return false
	}
}

func assignable(target, value Type) bool {
	if target.Kind == String && value.Kind == BString {
		return false
	}
	if target.Kind == Invalid || value.Kind == Invalid {
		return true
	}
	if decoratorContextContractMismatch(target, value) {
		return false
	}
	if target.Kind == MultiValue || value.Kind == MultiValue {
		return false
	}
	if target.Kind == Nullable {
		if target.Element == nil {
			return false
		}
		if value.Kind == Nil {
			return false
		}
		if value.Kind == Nullable {
			return value.Element != nil && sameType(*target.Element, *value.Element)
		}
		if value.Kind == Null {
			return true
		}
		return assignable(*target.Element, value)
	}
	if value.Kind == Nullable || target.Kind == Null || value.Kind == Null {
		return target.Kind == Null && value.Kind == Null
	}
	if target.Kind == Result || value.Kind == Result {
		return target.Kind == Result && value.Kind == Result && target.Element != nil && value.Element != nil && sameType(*target.Element, *value.Element)
	}
	if !compatibleResultFunctionTypes(target, value) {
		return false
	}
	if target.Kind == Task || value.Kind == Task {
		return target.Kind == Task && value.Kind == Task && target.Element != nil && value.Element != nil && sameType(*target.Element, *value.Element)
	}
	if value.Kind == Nil {
		return target.Kind == Nil || isNilable(target)
	}
	if target.Kind == Nil {
		return value.Kind == Nil
	}
	if target.Kind == GoPointer && target.Element != nil && target.Element.Kind == Struct || value.Kind == GoPointer && value.Element != nil && value.Element.Kind == Struct {
		return target.Kind == GoPointer && value.Kind == GoPointer && target.Element != nil && value.Element != nil && sameType(*target.Element, *value.Element)
	}
	if target.Kind == GoPointer && target.GoType == nil || value.Kind == GoPointer && value.GoType == nil {
		if target.Kind != GoPointer || value.Kind != GoPointer || target.Element == nil || value.Element == nil {
			return false
		}
		if target.GoType != nil && value.GoType != nil {
			return gotypes.AssignableTo(value.GoType, target.GoType)
		}
		return sameType(*target.Element, *value.Element)
	}
	if target.Kind == Struct || value.Kind == Struct {
		if target.Kind != Struct || value.Kind != Struct || target.Name != value.Name || len(target.TypeArguments) != len(value.TypeArguments) {
			return false
		}
		for index := range target.TypeArguments {
			if !sameType(target.TypeArguments[index], value.TypeArguments[index]) {
				return false
			}
		}
		return true
	}
	if target.Kind == GoInterface && value.Kind == GoInterface {
		// Compare source signatures before Go storage conversion, which may
		// erase nullable class arguments in specialized imported contracts.
		for _, required := range target.GoMethods {
			found := false
			for _, provided := range value.GoMethods {
				if required.Name == provided.Name && identicalMethodSignature(required.Type, provided.Type) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	}
	if targetGo, targetIsGo := goTypeOf(target); targetIsGo {
		valueGo, valueIsGo := goTypeOf(value)
		return valueIsGo && gotypes.AssignableTo(valueGo, targetGo)
	}
	if _, valueIsGo := goTypeOf(value); valueIsGo {
		return false
	}
	if target.Kind == Function || value.Kind == Function {
		if target.Kind != Function || value.Kind != Function || target.Variadic != value.Variadic || target.Generic != value.Generic || len(target.Parameters) != len(value.Parameters) {
			return false
		}
		for i := range target.Parameters {
			if !sameType(target.Parameters[i], value.Parameters[i]) {
				return false
			}
		}
		if target.Result == nil || value.Result == nil {
			return false
		}
		if target.Result.Kind == MultiValue || value.Result.Kind == MultiValue {
			// Generic source classes may not have Go storage types yet. Compare
			// each result contract rather than treating the list as a value:
			// standalone MultiValue assignment is intentionally forbidden.
			return identicalMethodSignature(*target.Result, *value.Result)
		}
		return sameType(*target.Result, *value.Result)
	}
	if target.Kind == Array || value.Kind == Array || target.Kind == FixedArray || value.Kind == FixedArray {
		if target.Kind != value.Kind || target.Element == nil || value.Element == nil {
			return false
		}
		if target.Kind == FixedArray && target.Length != value.Length {
			return false
		}
		return sameType(*target.Element, *value.Element)
	}
	if target.Kind == Map || value.Kind == Map {
		return target.Kind == Map && value.Kind == Map && target.Key != nil && value.Key != nil && target.Element != nil && value.Element != nil && sameType(*target.Key, *value.Key) && sameType(*target.Element, *value.Element)
	}
	if target.Kind == Object || value.Kind == Object {
		if target.Kind != Object || value.Kind != Object || len(target.Fields) != len(value.Fields) {
			return false
		}
		// Decorator target contexts deliberately remain nominal even though
		// their runtime fields currently match. Structural assignment would let
		// a class-only callback be widened to DecoratorContext and then applied
		// to methods or parameters, silently erasing its target restriction.
		if ast.IsDecoratorBuiltinObjectTypeName(target.Name) || ast.IsDecoratorBuiltinObjectTypeName(value.Name) {
			return target.Name == value.Name
		}
		for name, targetField := range target.Fields {
			valueField, ok := value.Fields[name]
			if !ok || !sameType(targetField, valueField) {
				return false
			}
		}
		return true
	}
	if target.Kind == Class || value.Kind == Class {
		if target.Kind != Class || value.Kind != Class || target.Name != value.Name || len(target.TypeArguments) != len(value.TypeArguments) {
			return false
		}
		for index := range target.TypeArguments {
			if !sameType(target.TypeArguments[index], value.TypeArguments[index]) {
				return false
			}
		}
		return true
	}
	if target.Kind == Interface || value.Kind == Interface {
		if target.Kind != Interface || value.Kind != Interface || target.Name != value.Name || len(target.TypeArguments) != len(value.TypeArguments) {
			return false
		}
		for index := range target.TypeArguments {
			if !sameType(target.TypeArguments[index], value.TypeArguments[index]) {
				return false
			}
		}
		return true
	}
	if target.Kind == value.Kind {
		return true
	}
	return value.Kind == UntypedInt && target.IsNumeric()
}

func decoratorContextContractMismatch(left, right Type) bool {
	leftContext := left.Kind == Object && ast.IsDecoratorContextTypeName(left.Name)
	rightContext := right.Kind == Object && ast.IsDecoratorContextTypeName(right.Name)
	if leftContext || rightContext {
		return !leftContext || !rightContext || left.Name != right.Name
	}
	if left.Kind != Function || right.Kind != Function {
		return false
	}
	if len(left.Parameters) != len(right.Parameters) {
		return false
	}
	for index := range left.Parameters {
		if decoratorContextContractMismatch(left.Parameters[index], right.Parameters[index]) {
			return true
		}
	}
	return left.Result != nil && right.Result != nil && decoratorContextContractMismatch(*left.Result, *right.Result)
}

func sameType(left, right Type) bool {
	if textContractMismatch(left, right) {
		return false
	}
	return assignable(left, right) || assignable(right, left)
}

func (t Type) String() string {
	if t.Kind != Function {
		switch t.Kind {
		case MultiValue:
			results := make([]string, len(t.Results))
			for i := range t.Results {
				results[i] = t.Results[i].String()
			}
			return "(" + strings.Join(results, ", ") + ")"
		case Result:
			if t.Element != nil {
				return "Result<" + t.Element.String() + ">"
			}
		case Task:
			if t.Element != nil {
				return "Task<" + t.Element.String() + ">"
			}
		case Nullable:
			if t.Element != nil {
				return t.Element.String() + " | null"
			}
		case Array:
			if t.Element != nil {
				return t.Element.String() + "[]"
			}
		case FixedArray:
			if t.Element != nil {
				return "[" + strconv.FormatInt(t.Length, 10) + "]" + t.Element.String()
			}
		case Map:
			if t.Key != nil && t.Element != nil {
				return "Map<" + t.Key.String() + ", " + t.Element.String() + ">"
			}
		case GoChannel:
			if t.GoType != nil && t.Element != nil {
				channel, ok := gotypes.Unalias(t.GoType).Underlying().(*gotypes.Chan)
				if !ok {
					return t.Name
				}
				switch channel.Dir() {
				case gotypes.SendOnly:
					return "GoSendChannel<" + t.Element.String() + ">"
				case gotypes.RecvOnly:
					return "GoReceiveChannel<" + t.Element.String() + ">"
				default:
					return "GoChannel<" + t.Element.String() + ">"
				}
			}
		case Object:
			if ast.IsDecoratorBuiltinObjectTypeName(t.Name) {
				return t.Name
			}
			names := make([]string, 0, len(t.Fields))
			for name := range t.Fields {
				names = append(names, name)
			}
			sort.Strings(names)
			fields := make([]string, len(names))
			for index, name := range names {
				fields[index] = name + ": " + t.Fields[name].String()
			}
			return "{ " + strings.Join(fields, ", ") + " }"
		case Struct, Interface, Class:
			if len(t.TypeArguments) != 0 {
				arguments := make([]string, len(t.TypeArguments))
				for index := range t.TypeArguments {
					arguments[index] = t.TypeArguments[index].String()
				}
				return t.Name + "<" + strings.Join(arguments, ", ") + ">"
			}
		}
		return t.Name
	}
	parameters := make([]string, len(t.Parameters))
	for i, parameter := range t.Parameters {
		parameters[i] = parameter.String()
		if t.Variadic && i == len(t.Parameters)-1 {
			parameters[i] = "..." + parameters[i]
		}
	}
	result := "<invalid>"
	if t.Result != nil {
		result = t.Result.String()
	}
	return "(" + strings.Join(parameters, ", ") + ") => " + result
}

func goTypeOf(t Type) (gotypes.Type, bool) {
	if t.GoType != nil {
		return t.GoType, true
	}
	switch t.Kind {
	case Regex:
		return regexGoType, true
	case GoInterface:
		methods := make([]*gotypes.Func, len(t.GoMethods))
		for i, method := range t.GoMethods {
			converted, ok := goTypeOf(method.Type)
			if !ok {
				return nil, false
			}
			signature, ok := converted.(*gotypes.Signature)
			if !ok {
				return nil, false
			}
			name := method.Name
			if method.GoName != "" {
				name = method.GoName
			}
			methods[i] = gotypes.NewFunc(0, nil, name, signature)
		}
		return gotypes.NewInterfaceType(methods, nil).Complete(), true
	case Nullable:
		if t.Element != nil {
			return goTypeOf(*t.Element)
		}
	case Boolean:
		return gotypes.Typ[gotypes.Bool], true
	case String, BString:
		return gotypes.Typ[gotypes.String], true
	case Int:
		return gotypes.Typ[gotypes.Int], true
	case Int8:
		return gotypes.Typ[gotypes.Int8], true
	case Int16:
		return gotypes.Typ[gotypes.Int16], true
	case Int32:
		return gotypes.Typ[gotypes.Int32], true
	case Int64:
		return gotypes.Typ[gotypes.Int64], true
	case Uint:
		return gotypes.Typ[gotypes.Uint], true
	case Uint16:
		return gotypes.Typ[gotypes.Uint16], true
	case Uint32:
		return gotypes.Typ[gotypes.Uint32], true
	case Uint64:
		return gotypes.Typ[gotypes.Uint64], true
	case Float32:
		return gotypes.Typ[gotypes.Float32], true
	case Float64:
		return gotypes.Typ[gotypes.Float64], true
	case Byte:
		return gotypes.Typ[gotypes.Uint8], true
	case UntypedInt:
		return gotypes.Typ[gotypes.UntypedInt], true
	case Function:
		parameters := make([]*gotypes.Var, len(t.Parameters))
		for i, parameter := range t.Parameters {
			parameterType, ok := goTypeOf(parameter)
			if !ok {
				return nil, false
			}
			if t.Variadic && i == len(t.Parameters)-1 {
				parameterType = gotypes.NewSlice(parameterType)
			}
			parameters[i] = gotypes.NewVar(0, nil, "", parameterType)
		}
		var results []*gotypes.Var
		if t.Result == nil {
			return nil, false
		}
		switch t.Result.Kind {
		case Void:
		case MultiValue:
			results = make([]*gotypes.Var, len(t.Result.Results))
			for i, result := range t.Result.Results {
				resultType, ok := goTypeOf(result)
				if !ok {
					return nil, false
				}
				results[i] = gotypes.NewVar(0, nil, "", resultType)
			}
		case Result:
			if t.Result.Element == nil {
				return nil, false
			}
			errorType := gotypes.Universe.Lookup("error").Type()
			if t.Result.Element.Kind == Void {
				results = []*gotypes.Var{gotypes.NewVar(0, nil, "", errorType)}
				break
			}
			resultType, ok := goTypeOf(*t.Result.Element)
			if !ok {
				return nil, false
			}
			results = []*gotypes.Var{
				gotypes.NewVar(0, nil, "", resultType),
				gotypes.NewVar(0, nil, "", errorType),
			}
		default:
			resultType, ok := goTypeOf(*t.Result)
			if !ok {
				return nil, false
			}
			results = []*gotypes.Var{gotypes.NewVar(0, nil, "", resultType)}
		}
		return gotypes.NewSignatureType(nil, nil, nil, gotypes.NewTuple(parameters...), gotypes.NewTuple(results...), t.Variadic), true
	case Array:
		if t.Element != nil {
			if element, ok := goTypeOf(*t.Element); ok {
				return gotypes.NewSlice(element), true
			}
		}
	case FixedArray:
		if t.Element != nil {
			if element, ok := goTypeOf(*t.Element); ok {
				return gotypes.NewArray(element, t.Length), true
			}
		}
	case Map:
		if t.Key != nil && t.Element != nil {
			key, keyOK := goTypeOf(*t.Key)
			element, elementOK := goTypeOf(*t.Element)
			if keyOK && elementOK {
				return gotypes.NewMap(key, element), true
			}
		}
	case Object:
		names := make([]string, 0, len(t.Fields))
		for name := range t.Fields {
			names = append(names, name)
		}
		sort.Strings(names)
		fields := make([]*gotypes.Var, len(names))
		tags := make([]string, len(names))
		for index, name := range names {
			fieldType, ok := goTypeOf(t.Fields[name])
			if !ok {
				return nil, false
			}
			goName := t.FieldNames[name]
			if goName == "" {
				goName = name
			}
			fields[index] = gotypes.NewField(0, nil, goName, fieldType, false)
			tags[index] = `json:"` + name + `"`
		}
		return gotypes.NewStruct(fields, tags), true
	case GoChannel:
		if t.GoType != nil {
			return t.GoType, true
		}
	}
	return nil, false
}

func isNilable(t Type) bool {
	if t.Kind == TypeParameter {
		// A parameter's underlying interface describes its constraint, not a
		// nil-capable runtime interface value. Nil must be assignable to every
		// member of the type set, including mixed reference-shaped unions.
		return t.GoType != nil && gotypes.AssignableTo(gotypes.Typ[gotypes.UntypedNil], t.GoType)
	}
	if t.Kind == GoPointer || t.Kind == GoChannel || t.Kind == Array || t.Kind == Map || t.Kind == Function || t.Kind == Class || t.Kind == Interface || t.Kind == GoInterface {
		return true
	}
	goType, ok := goTypeOf(t)
	if !ok {
		return false
	}
	underlying := gotypes.Unalias(goType).Underlying()
	if basic, ok := underlying.(*gotypes.Basic); ok && basic.Kind() == gotypes.UnsafePointer {
		return true
	}
	switch underlying.(type) {
	case *gotypes.Pointer, *gotypes.Slice, *gotypes.Map, *gotypes.Signature, *gotypes.Interface, *gotypes.Chan:
		return true
	default:
		return false
	}
}

func (t Type) IsString() bool {
	if t.Kind == String || t.Kind == BString {
		return true
	}
	if t.GoType == nil {
		return false
	}
	basic, ok := gotypes.Unalias(t.GoType).Underlying().(*gotypes.Basic)
	if ok {
		return basic.Info()&gotypes.IsString != 0
	}
	return goTypeSetSupports(t.GoType, gotypes.IsString)
}

func (t Type) IsBoolean() bool {
	if t.Kind == Boolean {
		return true
	}
	if t.GoType == nil {
		return false
	}
	basic, ok := gotypes.Unalias(t.GoType).Underlying().(*gotypes.Basic)
	if ok {
		return basic.Info()&gotypes.IsBoolean != 0
	}
	return goTypeSetSupports(t.GoType, gotypes.IsBoolean)
}

func (t Type) IsOrdered() bool {
	if t.GoType != nil {
		basic, ok := gotypes.Unalias(t.GoType).Underlying().(*gotypes.Basic)
		if ok {
			return basic.Info()&gotypes.IsOrdered != 0
		}
		return goTypeSetSupports(t.GoType, gotypes.IsOrdered)
	}
	return t.IsNumeric() || t.IsString()
}

func (t Type) IsInteger() bool {
	if t.GoType != nil {
		basic, ok := gotypes.Unalias(t.GoType).Underlying().(*gotypes.Basic)
		if ok {
			return basic.Info()&gotypes.IsInteger != 0
		}
		return goTypeSetSupports(t.GoType, gotypes.IsInteger)
	}
	switch t.Kind {
	case Int, Int8, Int16, Int32, Int64, Uint, Uint16, Uint32, Uint64, Byte, UntypedInt:
		return true
	default:
		return false
	}
}

const goTypeSetOther uint64 = 1 << 63

func goTypeSetSupports(goType gotypes.Type, required gotypes.BasicInfo) bool {
	mask := goTypeSetMask(goType, map[gotypes.Type]bool{})
	if mask == 0 || mask&goTypeSetOther != 0 {
		return false
	}
	for kind := gotypes.Invalid; kind <= gotypes.UntypedNil; kind++ {
		bit := uint64(1) << uint(kind)
		if mask&bit == 0 {
			continue
		}
		basic := gotypes.Typ[kind]
		if basic == nil || basic.Info()&required == 0 {
			return false
		}
	}
	return true
}

func goTypeSetMask(goType gotypes.Type, visiting map[gotypes.Type]bool) uint64 {
	if goType == nil {
		return goTypeSetOther
	}
	goType = gotypes.Unalias(goType)
	if visiting[goType] {
		return ^uint64(0)
	}
	visiting[goType] = true
	defer delete(visiting, goType)
	switch typed := goType.(type) {
	case *gotypes.Basic:
		return uint64(1) << uint(typed.Kind())
	case *gotypes.TypeParam:
		return goTypeSetMask(typed.Constraint(), visiting)
	case *gotypes.Named:
		return goTypeSetMask(typed.Underlying(), visiting)
	case *gotypes.Interface:
		mask := ^uint64(0)
		for index := 0; index < typed.NumEmbeddeds(); index++ {
			mask &= goTypeSetMask(typed.EmbeddedType(index), visiting)
		}
		return mask
	case *gotypes.Union:
		var mask uint64
		for index := 0; index < typed.Len(); index++ {
			mask |= goTypeSetMask(typed.Term(index).Type(), visiting)
		}
		return mask
	default:
		return goTypeSetOther
	}
}

func defaultLiteralType(t Type) Type {
	if t.Kind == String || t.Kind == BString {
		// Go's string storage cannot recover the source UTF-8 contract.
		t.GoType = gotypes.Typ[gotypes.String]
		return t
	}
	if basic, ok := t.GoType.(*gotypes.Basic); ok && basic.Info()&gotypes.IsUntyped != 0 {
		if converted, err := kinmokuseiTypeFromGo(gotypes.Default(basic)); err == nil {
			return converted
		}
	}
	if t.Kind == UntypedInt {
		return builtins["int"]
	}
	return t
}

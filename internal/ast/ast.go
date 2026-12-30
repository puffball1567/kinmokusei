package ast

import (
	"strconv"

	"github.com/puffball1567/kinmokusei/internal/source"
)

type Node interface{ GetSpan() source.Span }

// GoReference retains checked Go symbol identity for editor navigation. Position
// belongs to the compilation's Go importer file set, not the Kinmokusei source.
type GoReference struct {
	Name     string
	Detail   string
	Position int
}

type Program struct {
	GoReferences map[source.Span]GoReference
	// Decorators indexes source applications, including parameter applications.
	// Each entry is also attached to its declaration or parameter.
	Decorators []*Decorator
	// TypeParameterMethods is checked editor metadata keyed by parameter
	// declaration identity. It does not participate in source syntax or emission.
	TypeParameterMethods map[source.Span][]ObjectTypeField
	// GoTypeExpressions records checked type-valued expressions for editor
	// method-expression completion. It never changes runtime emission.
	GoTypeExpressions map[source.Span]TypeRef
	// GoTypeExpressionMethods contains checked, specialized method-expression
	// signatures, including selectors that are incomplete during editing.
	GoTypeExpressionMethods map[source.Span]map[string]CallableSignature
	// NativeTypeMethodSets indexes checked, source-aware callable method
	// sets and enum constants for native type receivers, including incomplete
	// editor selectors.
	NativeTypeMethodSets map[source.Span]NativeTypeMethodSet
	CallbackBindings     map[CallbackBinding]bool
	InferredTasks        map[TaskCallShape]bool
	GoSpreadCalls        map[GoSpreadCallShape]bool
	// UnimportedReferences prevents aliases from exposing their runtime target's
	// original source spelling after modules are flattened.
	UnimportedReferences map[source.Span]bool
	Imports              []ImportDecl
	Exports              []ExportDecl
	Declarations         []Declaration
	CABIExports          []CABIExport
	UsesTasks            bool
	UsesExceptions       bool
	UsesDecoratorContext bool
	UsesUTF8             bool
	UsesObservation      bool
	UsesJSONSnapshot     bool
	UsesNonNullKinds     bool
	UsesReferenceReads   bool
	UsesRegex            bool
	UsesMatchRest        bool
	RegexPatterns        []string
}

// NativeTypeMethodSet keeps callable expressions separate from constants in
// the same source namespace. Pointer receivers have no enum constants.
type NativeTypeMethodSet struct {
	IncludeSourceStatics bool
	Methods              []ObjectTypeField
	Constants            []ObjectTypeField
}

type ImportDecl struct {
	Names          []string
	NameSpans      []source.Span
	NameAliases    []string
	NameAliasSpans []source.Span
	Go             bool
	Alias          string
	AliasSpan      source.Span
	ResolvedAlias  string
	Used           bool
	// UsedByFoldedExpression preserves package initialization when only a
	// folded array length or enum initializer uses the package.
	UsedByFoldedExpression bool
	Path                   string
	ResolvedPath           string
	PathSpan               source.Span
	Span                   source.Span
}

func (d ImportDecl) GetSpan() source.Span { return d.Span }

type Declaration interface {
	Node
	declaration()
}
type Statement interface {
	Node
	statement()
}
type Expression interface {
	Node
	expression()
}

type TypeRef struct {
	// GoPackagePath retains package identity for inferred qualified types when
	// their new storage location belongs to a different source import scope.
	GoPackagePath        string
	Name                 string
	NameSpan             source.Span
	Qualifier            string
	QualifierSpan        source.Span
	ResolvedDeclaration  source.Span
	QualifierDeclaration source.Span
	GenericArguments     []TypeRef
	Element              *TypeRef
	FixedLength          *int64
	// FixedLengthExpression retains source references for linking and tooling.
	// Semantic checking writes the evaluated length through FixedLength.
	FixedLengthExpression Expression
	Pointee               *TypeRef
	Parameters            []TypeRef
	Return                *TypeRef
	ObjectFields          []ObjectTypeField
	Object                bool
	GoStruct              bool
	// GoInterface describes an anonymous interface type. GoResults is also used
	// for source tuple result types; Go marks results reconstructed from Go
	// signatures, while source declarations leave it unset.
	GoInterface   bool
	GoResults     []TypeRef
	Struct        bool
	Interface     bool
	TypeParameter bool
	NativeNamed   bool
	BuiltinRegex  bool
	// LoweredType is populated for generic aliases. The source alias remains
	// available to language tooling while Go code generation uses its expanded
	// underlying type, keeping generated modules compatible with Go 1.23.
	LoweredType  *TypeRef
	Go           bool
	Nullable     bool
	NonNullKinds uint8 // Checked mixed-bound publication; does not change storage.
	// Variadic marks a function type whose final Parameters entry is the
	// source-level slice type of a rest parameter.
	Variadic bool
	// ResolvedInterfaceMethods lists the checked member set for editor completion
	// when the source interface contains embedded elements.
	ResolvedInterfaceMethods []ObjectTypeField
	NamedResults             []ResultBinding
	NamedResultsThroughTry   bool
	Span                     source.Span
}

type ResultBinding struct {
	Name string
	Span source.Span
}

type ObjectTypeField struct {
	Name     string
	NameSpan source.Span
	// GoName and ParameterNames retain checked anonymous-interface method
	// identity and editor labels without changing the source spelling.
	GoName         string
	ParameterNames []string
	JSONName       string
	GoTag          string
	GoEmbedded     bool
	Type           TypeRef
	Span           source.Span
}

func (t TypeRef) GetSpan() source.Span { return t.Span }
func (t TypeRef) IsFunction() bool     { return t.Return != nil }
func (t TypeRef) IsArray() bool        { return t.Element != nil }
func (t TypeRef) IsSlice() bool        { return t.Element != nil && t.FixedLength == nil }
func (t TypeRef) IsFixedArray() bool   { return t.Element != nil && t.FixedLength != nil }
func (t TypeRef) IsPointer() bool      { return t.Pointee != nil }
func (t TypeRef) IsObject() bool       { return t.Object }
func (t TypeRef) IsGoStruct() bool     { return t.GoStruct }
func (t TypeRef) IsSpecified() bool {
	return t.Name != "" || t.Qualifier != "" || t.IsFunction() || t.IsArray() || t.IsPointer() || t.IsObject() || t.IsGoStruct() || t.GoInterface || len(t.GoResults) != 0
}

// NamedResultType returns a slot's value type without its declaration metadata.
func (t TypeRef) NamedResultType(index int) TypeRef {
	if len(t.GoResults) != 0 {
		return t.GoResults[index]
	}
	t.NamedResults = nil
	t.NamedResultsThroughTry = false
	return t
}

type Parameter struct {
	Decorators []*Decorator
	Name       string
	Type       TypeRef
	Variadic   bool
	// NonNull requests an entry check for this reference (each rest element).
	// Semantic analysis sets this from the source contract, not its Go storage.
	NonNull      bool
	NonNullKinds uint8 // Selective checks for mixed reference/value bounds.
	Visibility   Visibility
	IsField      bool
	Span         source.Span
}

type TypeParameter struct {
	// InferredComparable retains receiver constraints on lowered free helpers.
	InferredComparable bool
	Name               string
	NameSpan           source.Span
	// Constraint is currently populated for explicit native constraints such
	// as `T extends comparable`. Keeping the source type here lets later
	// constraints grow without changing every generic declaration node.
	Constraint *TypeRef
	// GoConstraint records a proved reduction of the source bound.
	GoConstraint *GoConstraintReduction
	Span         source.Span
}

type GoConstraintReduction struct {
	Terms []TypeSetTerm
	// Methods are complete Go method declarations in the generated package's scope.
	Methods []string
	// UsesSelf binds GoConstraintSubject to the constrained parameter.
	UsesSelf bool
}

const GoConstraintSubject = "__kinmokuseiBoundSubject"

type Visibility int

const (
	Private Visibility = iota
	Protected
	Public
)

type WasmDirective struct {
	Module string // Required for imports and empty for exports.
	Name   string
	Span   source.Span
}

func (d *WasmDirective) IsImport() bool { return d != nil && d.Module != "" }

type FunctionDecl struct {
	Name           string
	NameSpan       source.Span
	TypeParameters []TypeParameter
	Parameters     []Parameter
	ReturnType     TypeRef
	Body           *BlockStmt
	Wasm           *WasmDirective
	CABIExport     bool
	CABISymbol     string
	CABIExportSpan source.Span
	CABISymbolSpan source.Span
	// BorrowsArguments is assigned by the loader for audited embedded functions.
	BorrowsArguments bool
	// Each entry supplies the source contracts for a context-inferred Go callback.
	InferredCallbacks [][]NativeContract
	Span              source.Span
}

func (*FunctionDecl) declaration()           {}
func (d *FunctionDecl) GetSpan() source.Span { return d.Span }

// CABIExportDecl keeps the source-level positional export list. Semantic
// checking resolves its names into Program.CABIExports after ordinary
// top-level functions and variables have been typed.
type CABIExportDecl struct {
	Symbols              []string
	SymbolSpans          []source.Span
	Names                []string
	NameSpans            []source.Span
	ResolvedDeclarations []source.Span
	Span                 source.Span
}

func (*CABIExportDecl) declaration()           {}
func (d *CABIExportDecl) GetSpan() source.Span { return d.Span }

type CABIExport struct {
	Name       string
	NameSpan   source.Span
	Symbol     string
	SymbolSpan source.Span
	Parameters []Parameter
	ReturnType TypeRef
	Span       source.Span
}

type FieldDecl struct {
	Embedded    bool
	Decorators  []*Decorator
	Static      bool
	Constant    bool
	Name        string
	NameSpan    source.Span
	Type        TypeRef
	Initializer Expression
	Visibility  Visibility
	GoName      string
	Span        source.Span
}

type ConstructorDecl struct {
	Decorators []*Decorator
	Parameters []Parameter
	Body       *BlockStmt
	Span       source.Span
}

type MethodDecl struct {
	Decorators []*Decorator
	// ReceiverContractParameters use semantic binder names (which may differ
	// from the spelling of an external receiver's Go type parameters).
	ReceiverContractParameters []TypeParameter
	ReceiverTypeParameters     []TypeParameter
	// Accessor is "get" or "set" for class properties; Name remains the source name.
	Accessor       string
	Name           string
	NameSpan       source.Span
	TypeParameters []TypeParameter
	Parameters     []Parameter
	ReturnType     TypeRef
	Body           *BlockStmt
	Visibility     Visibility
	Static         bool
	Virtual        bool
	Override       bool
	Final          bool
	Abstract       bool
	// BorrowsArguments is assigned by the loader for audited embedded static methods.
	BorrowsArguments bool
	VirtualOwner     string
	// PointerReceiver is used by native value structs. Class instance methods
	// always retain their existing implicit pointer receiver.
	PointerReceiver bool
	// External receiver methods are top-level declarations such as
	// `function read(this: Point): int`. Nested methods leave these empty.
	External         bool
	ReceiverName     string
	ReceiverNameSpan source.Span
	ReceiverType     TypeRef
	GoName           string
	Span             source.Span
}

func (*MethodDecl) declaration()           {}
func (d *MethodDecl) GetSpan() source.Span { return d.Span }

type ClassDecl struct {
	Decorators []*Decorator
	Abstract   bool
	Name       string
	// SourceName remains the spelling written by the user after source modules
	// are flattened and Name is changed to a collision-free Go binding.
	SourceName     string
	NameSpan       source.Span
	TypeParameters []TypeParameter
	Final          bool
	Base           *TypeRef
	BaseContracts  []NativeContract
	Implements     []TypeRef
	Fields         []FieldDecl
	Constructor    *ConstructorDecl
	Methods        []*MethodDecl
	VirtualOwners  []string
	Ancestors      []string
	AncestorTypes  []TypeRef
	HierarchyRoot  string
	Span           source.Span
}

func (*ClassDecl) declaration()           {}
func (d *ClassDecl) GetSpan() source.Span { return d.Span }

// StructDecl is a nominal Go-style value type. Unlike ClassDecl it has no
// implicit reference identity or constructor allocation.
type StructDecl struct {
	// A data enum uses the same nominal value storage as a struct. Fields
	// hold the tag followed by the payload slots in declaration order.
	Variants        []EnumVariant
	PromotedMembers []PromotedStructMember // Checked member completion metadata.
	Name            string
	NameSpan        source.Span
	TypeParameters  []TypeParameter
	Fields          []FieldDecl
	Methods         []*MethodDecl
	Span            source.Span
}

type PromotedStructMember struct {
	Name        string
	Type        TypeRef
	Method      bool
	Visibility  Visibility
	Declaration source.Span
}

func (*StructDecl) declaration()           {}
func (d *StructDecl) GetSpan() source.Span { return d.Span }

// TypeDecl represents either a transparent alias (`alias Name = T`) or a
// nominal Go defined type (`type Name = distinct T`).
type TypeDecl struct {
	Name           string
	NameSpan       source.Span
	TypeParameters []TypeParameter
	Underlying     TypeRef
	Alias          bool
	Span           source.Span
}

func (*TypeDecl) declaration()           {}
func (d *TypeDecl) GetSpan() source.Span { return d.Span }

// EnumDecl is a nominal integer or string type whose members are referenced through the
// source-level Type.Member namespace and lowered to ordinary typed Go constants.
type EnumDecl struct {
	Name       string
	NameSpan   source.Span
	Underlying TypeRef
	Members    []EnumMember
	Span       source.Span
}

type EnumVariant struct {
	Name       string
	NameSpan   source.Span
	Span       source.Span
	FirstField int
	Parameters []Parameter
	Callable   bool
}

// Reserve zero for an invalid tag when the first variant requires data.
func (d *StructDecl) VariantTag(index int) int {
	if len(d.Variants[0].Parameters) > 0 {
		return index + 1
	}
	return index
}

// VariantParameters restores the linked field types for a constructor signature.
func (d *StructDecl) VariantParameters(v EnumVariant) []Parameter {
	params := append([]Parameter(nil), v.Parameters...)
	for i := range params {
		params[i].Type = d.Fields[v.FirstField+i].Type
	}
	return params
}

func (m EnumMember) IsString() bool {
	return len(m.ResolvedValue) > 0 && m.ResolvedValue[0] == '"'
}

type EnumMember struct {
	Name          string
	NameSpan      source.Span
	Value         Expression
	ResolvedValue string // Canonical decimal integer or quoted string literal.
	Span          source.Span
}

func (*EnumDecl) declaration()           {}
func (d *EnumDecl) GetSpan() source.Span { return d.Span }

type InterfaceMethod struct {
	Accessor   string
	Name       string
	NameSpan   source.Span
	Parameters []Parameter
	ReturnType TypeRef
	GoName     string
	Span       source.Span
}

type InterfaceDecl struct {
	Name           string
	NameSpan       source.Span
	TypeParameters []TypeParameter
	Methods        []InterfaceMethod
	Bases          []TypeRef
	// InheritedGoMethods is checked editor metadata, not source declarations
	// or emitted methods. Go bases are emitted as interface embeddings.
	InheritedGoMethods []InterfaceMethod
	// Constraint distinguishes compile-time-only type-set interfaces from
	// ordinary value interfaces.
	Constraint bool
	// Intersection embeds each term separately instead of forming a union.
	Intersection bool
	Terms        []TypeSetTerm
	Span         source.Span
}

type TypeSetTerm struct {
	Type       TypeRef
	Underlying bool
	Span       source.Span
}

func (*InterfaceDecl) declaration()           {}
func (d *InterfaceDecl) GetSpan() source.Span { return d.Span }

type VariableDecl struct {
	// GoConstant marks scalar bindings that retain Go constant semantics.
	GoConstant bool
	// DiscardArity records the Go result count for a local blank binding.
	DiscardArity int
	// FunctionBinding marks a module-level const arrow with an unnamed function
	// type. It is a callable declaration, not mutable function storage.
	FunctionBinding bool
	// RecursiveBinding marks local arrow storage referenced by its own or an
	// earlier peer's initializer. Backends create that storage before the group.
	RecursiveBinding bool
	Constant         bool
	Name             string
	NameSpan         source.Span
	Type             TypeRef
	ResolvedType     TypeRef
	Value            Expression
	Used             bool
	Assigned         bool
	Span             source.Span
}

func (*VariableDecl) declaration()           {}
func (*VariableDecl) statement()             {}
func (d *VariableDecl) GetSpan() source.Span { return d.Span }

type Binding struct {
	Name         string
	Used         bool
	Assigned     bool
	NonNull      bool // Validate an inferred native reference on publication.
	ResolvedType TypeRef
	Span         source.Span
}

type MultiVariableDecl struct {
	Constant         bool
	NonNullCondition NonNullCondition
	Bindings         []Binding
	Value            Expression
	Span             source.Span
}

func (*MultiVariableDecl) statement()             {}
func (d *MultiVariableDecl) GetSpan() source.Span { return d.Span }

type BlockStmt struct {
	Statements []Statement
	// SwitchScope holds the switch initializer followed by the switch it scopes.
	SwitchScope bool
	// SourceMapping is emission-only metadata, enabled for mapped Go artifacts.
	SourceMapping bool
	Span          source.Span
}

func (*BlockStmt) statement()             {}
func (s *BlockStmt) GetSpan() source.Span { return s.Span }

type ReturnStmt struct {
	Value Expression
	// AdditionalValues contains the expressions after the first comma. Value
	// retains the first expression for single-result and forwarding returns.
	AdditionalValues []Expression
	ResultKind       ResultReturnKind
	ResultType       TypeRef
	NonNullResult    bool // Validate a forwarded Result payload on success.
	CrossesTry       bool
	NamedResultCount int // Result slots assigned before leaving a try frame.
	Span             source.Span
}

type ResultReturnKind int

const (
	NormalReturn ResultReturnKind = iota
	ResultSuccessReturn
	ResultFailureReturn
	ResultForwardReturn
	ResultMatchReturn
)

func (*ReturnStmt) statement()             {}
func (s *ReturnStmt) GetSpan() source.Span { return s.Span }

type ThrowStmt struct {
	Value         Expression
	Bare          bool
	RethrowOffset int
	Span          source.Span
}

func (*ThrowStmt) statement()             {}
func (s *ThrowStmt) GetSpan() source.Span { return s.Span }

type TryStmt struct {
	Body             *BlockStmt
	Catches          []*CatchClause
	FinallyBody      *BlockStmt
	HandlesReturn    bool
	ReturnType       TypeRef
	NamedResultCount int
	Terminal         bool
	Span             source.Span
}

type CatchClause struct {
	Name            string
	NameSpan        source.Span
	Type            TypeRef
	Body            *BlockStmt
	Used            bool
	MatchingClasses []string
}

func (*TryStmt) statement()             {}
func (s *TryStmt) GetSpan() source.Span { return s.Span }

type IfStmt struct {
	Condition Expression
	Then      *BlockStmt
	Else      Statement
	Span      source.Span
}

func (*IfStmt) statement()             {}
func (s *IfStmt) GetSpan() source.Span { return s.Span }

type ExpressionStmt struct {
	Value Expression
	Span  source.Span
}

func (*ExpressionStmt) statement()             {}
func (s *ExpressionStmt) GetSpan() source.Span { return s.Span }

type AssignmentStmt struct {
	DiscardArity int
	Target       Expression
	Operator     string
	Value        Expression
	Span         source.Span
}

func (*AssignmentStmt) statement()             {}
func (s *AssignmentStmt) GetSpan() source.Span { return s.Span }

type IncDecStmt struct {
	Target   Expression
	Operator string
	Span     source.Span
}

func (*IncDecStmt) statement()             {}
func (s *IncDecStmt) GetSpan() source.Span { return s.Span }

type MultiAssignmentStmt struct {
	NonNullCondition NonNullCondition
	NonNullResults   []*TypeRef // Target reference checks before publishing results.
	ContextualStatus bool       // Reapply the final comma-ok result's boolean context after capture.
	Targets          []Expression
	Upcasts          []*ClassUpcastExpr // Per-result source class coercions, when required.
	Value            Expression
	Span             source.Span
}

// Checked producers expose zero payloads on failure. Their reference contract
// applies only on success; an ordinary tuple has no implicit success flag.
type NonNullCondition int

const (
	NonNullAlways NonNullCondition = iota
	NonNullIfPresent
	NonNullIfNoError
)

func (*MultiAssignmentStmt) statement()             {}
func (s *MultiAssignmentStmt) GetSpan() source.Span { return s.Span }

type WhileStmt struct {
	Condition       Expression
	GuaranteedEntry bool
	Body            *BlockStmt
	Span            source.Span
}

func (*WhileStmt) statement()             {}
func (s *WhileStmt) GetSpan() source.Span { return s.Span }

type ForStmt struct {
	Initializer     Statement
	Condition       Expression
	GuaranteedEntry bool
	Post            Statement
	Body            *BlockStmt
	Span            source.Span
}

func (*ForStmt) statement()             {}
func (s *ForStmt) GetSpan() source.Span { return s.Span }

type RangeBinding struct {
	Name         string
	NameSpan     source.Span
	Type         TypeRef
	ResolvedType TypeRef
	Used         bool
	Assigned     bool
}

type ForRangeKind int

const (
	UnknownRange ForRangeKind = iota
	ChannelRange
	CollectionRange
	IntegerRange
	IteratorRange
	IteratorPairRange
	IteratorZeroRange
	ArrayRange // fixed arrays and pointers to fixed arrays
)

func (kind ForRangeKind) IsCollection() bool {
	return kind == CollectionRange || kind == ArrayRange
}

// ForRangeStmt binds a value, or a key/index and value pair, in a fresh loop
// scope. Kind is resolved semantically so lowering preserves Go range rules.
type ForRangeStmt struct {
	Constant           bool
	Bindings           []RangeBinding
	Source             Expression
	Kind               ForRangeKind
	GuaranteedNonEmpty bool
	Body               *BlockStmt
	Span               source.Span
}

func (*ForRangeStmt) statement()             {}
func (s *ForRangeStmt) GetSpan() source.Span { return s.Span }

type SelectCaseKind int

const (
	SelectReceive SelectCaseKind = iota
	SelectSend
	SelectDefault
)

// SelectCase represents exactly one Go select communication. Receive cases
// either discard, declare Bindings, or assign Targets. Each Body is a distinct
// case-local scope and never falls through to another case.
type SelectCase struct {
	NonNullResults   []*TypeRef
	NonNullCondition NonNullCondition
	ContextualStatus bool               // Reapply the receive status's boolean context after capture.
	Upcasts          []*ClassUpcastExpr // Receive-assignment conversions after selection.
	Kind             SelectCaseKind
	Constant         bool
	Declare          bool
	Bindings         []Binding
	Targets          []Expression
	Channel          Expression
	Value            Expression
	Body             *BlockStmt
	Span             source.Span

	// FieldPointerPaths records each selected field's last implicit pointer.
	// An empty non-nil path denotes the receiver itself.
	FieldPointerPaths [][]string
}

func (c *SelectCase) GetSpan() source.Span { return c.Span }

type SelectStmt struct {
	Cases []SelectCase
	Span  source.Span
}

func (*SelectStmt) statement()             {}
func (s *SelectStmt) GetSpan() source.Span { return s.Span }

// ValueSwitchCase contains one or more expressions compared against the
// switch value. Bodies are case-local scopes. FallsThrough is set only after
// semantic placement validation succeeds.
type ValueSwitchCase struct {
	Values       []Expression
	Default      bool
	ColonBody    bool
	FallsThrough bool
	Body         *BlockStmt
	Span         source.Span
}

func (c *ValueSwitchCase) GetSpan() source.Span { return c.Span }

func (c *ValueSwitchCase) ExplicitFallthrough() *BranchStmt {
	if c.Body != nil && len(c.Body.Statements) != 0 {
		last := c.Body.Statements[len(c.Body.Statements)-1]
		// Labels do not introduce a block. A labeled fallthrough still
		// has to be the last direct statement in the clause.
		for {
			label, ok := last.(*LabeledStmt)
			if !ok {
				break
			}
			last = label.Statement
		}
		if branch, ok := last.(*BranchStmt); ok && branch.Kind == FallthroughBranch {
			return branch
		}
	}
	return nil
}

// ValueSwitchStmt maps directly to a Go expression switch. The subject is
// evaluated once and case expressions are considered from left to right.
type ValueSwitchStmt struct {
	Value Expression
	Cases []ValueSwitchCase
	Span  source.Span
}

func (*ValueSwitchStmt) statement()             {}
func (s *ValueSwitchStmt) GetSpan() source.Span { return s.Span }

type TypeSwitchLabel struct {
	Type TypeRef
	Nil  bool
	Span source.Span
}

type TypeSwitchCase struct {
	Constant    bool
	Name        string
	NameSpan    source.Span
	Labels      []TypeSwitchLabel
	SubjectType TypeRef // Binding type when the case does not narrow to one type.
	Default     bool
	Body        *BlockStmt
	Used        bool
	Assigned    bool
	Span        source.Span
}

func (c *TypeSwitchCase) GetSpan() source.Span { return c.Span }

func (c *TypeSwitchCase) HasBinding() bool { return c.Name != "" && c.Name != "_" }

func (c *TypeSwitchCase) BindingType() TypeRef {
	if len(c.Labels) == 1 && !c.Labels[0].Nil {
		return c.Labels[0].Type
	}
	return c.SubjectType
}

// TypeSwitchStmt dispatches a Go interface value without changing Go's
// dynamic-type, typed-nil, ordering, or single-evaluation semantics.
type TypeSwitchStmt struct {
	Value Expression
	Cases []TypeSwitchCase
	Span  source.Span
}

func (*TypeSwitchStmt) statement()             {}
func (s *TypeSwitchStmt) GetSpan() source.Span { return s.Span }

type BranchKind int

const (
	BreakBranch BranchKind = iota
	ContinueBranch
	GotoBranch
	FallthroughBranch
)

type BranchStmt struct {
	Kind                BranchKind
	Label               string
	LabelSpan           source.Span
	ResolvedDeclaration source.Span
	Span                source.Span
}

func (*BranchStmt) statement()             {}
func (s *BranchStmt) GetSpan() source.Span { return s.Span }

type LabeledStmt struct {
	// InnerBranchLabel separates goto entry from break/continue when lowering
	// a labeled loop or switch into a block around the target.
	InnerBranchLabel string
	Label            string
	LabelSpan        source.Span
	Statement        Statement
	Span             source.Span
}

func (*LabeledStmt) statement()             {}
func (s *LabeledStmt) GetSpan() source.Span { return s.Span }

// LabeledBranchTarget returns the statement that break or continue targets.
func LabeledBranchTarget(statement Statement) Statement {
	if block, ok := statement.(*BlockStmt); ok && block != nil && block.SwitchScope {
		return block.Statements[len(block.Statements)-1]
	}
	return statement
}

type CallControlKind int

const (
	DeferCall CallControlKind = iota
	GoCall
)

// CallControlStmt maps directly to Go's defer and go statements. Value must
// resolve to a function or method call; conversions are deliberately rejected.
type CallControlStmt struct {
	Kind  CallControlKind
	Value Expression
	Span  source.Span
}

func (*CallControlStmt) statement()             {}
func (s *CallControlStmt) GetSpan() source.Span { return s.Span }

// DetachStmt explicitly relinquishes a structured task result. Panics remain
// observable and are re-raised by the generated detached waiter.
type DetachStmt struct {
	Value      Expression
	ValueType  TypeRef
	ResultTask bool
	Void       bool
	Span       source.Span
}

func (*DetachStmt) statement()             {}
func (s *DetachStmt) GetSpan() source.Span { return s.Span }

// ChannelSendStmt is the low-level Go channel send operation. Direction and
// element assignability are checked before it is lowered to `channel <- value`.
type ChannelSendStmt struct {
	Channel Expression
	Value   Expression
	Span    source.Span
}

func (*ChannelSendStmt) statement()             {}
func (s *ChannelSendStmt) GetSpan() source.Span { return s.Span }

type IdentifierExpr struct {
	NonNullRead         *TypeRef // Validate a source reference when this value is read.
	GoConstant          bool
	Name                string
	GoMember            *MemberExpr
	ResolvedDeclaration source.Span
	Span                source.Span
}

func (*IdentifierExpr) expression()            {}
func (e *IdentifierExpr) GetSpan() source.Span { return e.Span }

type LiteralKind int

const (
	IntegerLiteral LiteralKind = iota
	FloatLiteral
	ImaginaryLiteral
	StringLiteral
	ByteStringLiteral
	BooleanLiteral
	NilLiteral
	NullLiteral
)

type LiteralExpr struct {
	Kind LiteralKind
	Text string
	Span source.Span
}

func (*LiteralExpr) expression()            {}
func (e *LiteralExpr) GetSpan() source.Span { return e.Span }

// NonNullOperator is distinct from prefix boolean negation. Postfix assertions
// and inserted storage checks are never Go constants or erased type assertions.
const NonNullOperator = "postfix!"

type UnaryExpr struct {
	NonNullRead    *TypeRef // Validate a source reference when this value is read.
	UntypedBoolean bool
	Operator       string
	Operand        Expression
	// AssertionType and AssertionSpan are populated for NonNullOperator only.
	AssertionType TypeRef
	AssertionSpan source.Span
	// ImplicitNonNull marks a source storage-contract check inserted by sema.
	ImplicitNonNull bool
	NonNullResults  []bool // Checked slots when an implicit boundary forwards a result list.
	Span            source.Span
}

func (*UnaryExpr) expression()            {}
func (e *UnaryExpr) GetSpan() source.Span { return e.Span }

type BinaryExpr struct {
	NonNullRead       *TypeRef // Validate a source reference when this value is read.
	Parenthesized     bool     // Preserve explicit grouping for ?? / logical mixing checks.
	UntypedBoolean    bool
	CoalesceType      *TypeRef
	CoalesceLeftValue Expression // Checked non-null branch conversion, using a reserved temporary.
	CoalesceHelper    string     // A static zero-argument fallback can retain private inferred Go types.
	CoalesceNonNull   bool       // The fallback was checked to produce a non-null value.
	CoalesceChecked   bool       // A non-nil-capable map/receive payload uses the success flag.
	Left              Expression
	Operator          string
	Right             Expression
	Span              source.Span
}

func (*BinaryExpr) expression()            {}
func (e *BinaryExpr) GetSpan() source.Span { return e.Span }

// GoTypeAssertionExpr keeps the two failure modes syntactically distinct.
// Checked assertions produce (value, boolean); unchecked assertions panic on
// failure. Source non-null reference targets also reject a nil asserted value.
type GoTypeAssertionExpr struct {
	NonNullRead             *TypeRef // Validate a source reference when this value is read.
	NativeContractArguments []NativeContract
	Value                   Expression
	Type                    TypeRef
	Checked                 bool
	CheckedResultHandled    bool // Split binding or explicit whole-result discard.
	NonNull                 bool // A successful Go assertion must establish a source non-null contract.
	ClassDowncast           bool
	SourceClass             string
	Span                    source.Span
}

func (*GoTypeAssertionExpr) expression()            {}
func (e *GoTypeAssertionExpr) GetSpan() source.Span { return e.Span }

// PropagateExpr explicitly unwraps an Kinmokusei Result or a Go (T, error)
// operation and returns the error from the enclosing Result function.
type PropagateExpr struct {
	NonNull    bool // Validate the destination reference after handling the error.
	Value      Expression
	ValueType  TypeRef
	ResultType TypeRef
	ErrorName  string
	CrossesTry bool
	Span       source.Span
}

func (*PropagateExpr) expression()            {}
func (e *PropagateExpr) GetSpan() source.Span { return e.Span }

// TaskCallShape describes the callable remaining after any callback prefixes
// have been captured. Go infers its parameter types and optional result.
type TaskCallShape struct {
	Parameters      int
	Variadic        bool
	Void            bool
	InferCallee     bool   // Pass the generic Go function and its arguments together.
	BoundArguments  int    // Pass just these leading arguments with the callee.
	TupleLayout     string // One byte per forwarded result: 'e' for explicit type, 'i' for inferred.
	VariadicLiteral VariadicLiteral
}

// VariadicLiteral describes a spread literal whose element type must be
// inferred from the callee.
type VariadicLiteral uint8

const (
	NoVariadicLiteral VariadicLiteral = iota
	VariadicElements
	EmptyVariadicSlice
)

// GoSpreadCallShape describes a callable after any contextual callbacks
// have captured their prefixes.
type GoSpreadCallShape struct {
	Parameters     int
	Results        int
	BoundArguments int
	Empty          bool
	Deferred       bool
}

type TaskStartExpr struct {
	// InputTypes records assignment conversions in a generic launch, indexed by
	// argument or by result for a sole multi-result argument.
	InputTypes []TypeRef
	Inferred   *TaskCallShape
	Call       *CallExpr
	ValueType  TypeRef
	ResultTask bool
	Void       bool
	Span       source.Span
}

func (*TaskStartExpr) expression()            {}
func (e *TaskStartExpr) GetSpan() source.Span { return e.Span }

type AwaitExpr struct {
	NonNullRead *TypeRef // Validate a source reference when this value is read.
	Value       Expression
	ValueType   TypeRef
	ResultTask  bool
	Void        bool
	Span        source.Span
}

func (*AwaitExpr) expression()            {}
func (e *AwaitExpr) GetSpan() source.Span { return e.Span }

type CallExpr struct {
	NonNullRead   *TypeRef // Validate a source reference when this value is read.
	StaticCallee  bool     // A declaration/package function cannot be rebound by an argument.
	Callee        Expression
	TypeArguments []TypeRef
	// ResolvedTypeArguments supplies nominally inferred arguments when Go's
	// structural interface inference cannot recover them from a method set.
	ResolvedTypeArguments   []TypeRef
	NativeContractArguments []NativeContract
	// MultipleArgumentCount records sole-call result expansion for capture lowering.
	MultipleArgumentCount  int
	MultipleArgumentResult *TypeRef
	GoSpread               *GoSpreadCallShape
	GoEmptyCollections     map[int]GoEmptyCollectionArgument
	// CallbackResult is the result signature of a direct call that must save
	// its dynamic callee. Statement and Task captures use their own scope.
	CallbackResult       *TypeRef
	GenericCall          bool      // Generic functions cannot be captured uninstantiated.
	CaptureArgumentTypes []TypeRef // Contextual types for Task captures and deferred runtime shifts.
	// DeferSignature provides call-context types for runtime shifts captured by
	// function-scoped defer lowering. It is metadata, never a source annotation.
	DeferSignature *TypeRef
	// DeferInputTypes records the assignment conversions needed to
	// preserve the Go instantiation during generic defer registration.
	DeferInputTypes []TypeRef
	// DeferContextFromCallee binds an instantiated Go function before supplying
	// the arguments, so its private parameter types can be inferred.
	DeferContextFromCallee bool
	// DeferCaptureArguments snapshots inputs and preserves inference at the
	// deferred invocation of a Go package function.
	DeferCaptureArguments bool
	// DeferArgumentWitnesses gives the one-based index of the argument
	// supplying a private shift type. Zero means no witness. A later witness
	// restores the named type after capture in CaptureArgumentTypes storage.
	DeferArgumentWitnesses []int
	Arguments              []Expression
	// IntegerSizeArguments marks untyped numeric sizes that need an integer
	// context when lowering introduces evaluation-order temporaries.
	IntegerSizeArguments   []bool
	MakeSliceTarget        bool // make[T] has a checked slice target, not a map hint or channel capacity.
	InlineAppendElements   bool // The destination supplies a private Go type to the spread literal.
	PrivateCopyLiteral     bool // Infer the source literal's element type from the destination slice.
	Expanded               bool
	Conversion             bool
	NonNullConversion      bool // Native reference conversion validates the resulting non-null contract.
	GoConstant             bool // Checked calls/conversions that Go evaluates at compile time.
	ConversionType         *TypeRef
	DecoratorValueIdentity string
	DecoratorValueContract string
	Builtin                BuiltinCallKind
	Signature              *CallableSignature
	SuperConstructor       bool
	SuperBase              string
	Span                   source.Span
}

// GoEmptyCollectionArgument uses a Go function's parameter type to allocate
// an empty collection whose type cannot be written in the generated package.
type GoEmptyCollectionArgument struct {
	Parameters int
	Results    int
	Variadic   bool
	Map        bool
}

// CapturesCallbackCallee reports whether the callback binder and the invocation
// must share a snapshot of a computed or mutable function value.
func (e *CallExpr) CapturesCallbackCallee() bool {
	if !e.StaticCallee {
		for _, arg := range e.Arguments {
			if index, ok := arg.(*IndexExpr); ok && index.CallbackBinding != nil {
				return true
			}
		}
	}
	return false
}

type CallableSignature struct {
	ParameterNames []string
	ParameterTypes []string
	Result         string
	Variadic       bool
}

func (*CallExpr) expression()            {}
func (e *CallExpr) GetSpan() source.Span { return e.Span }

type BuiltinCallKind int

const (
	NotBuiltinCall BuiltinCallKind = iota
	MakeGoChannelCall
	CloseGoChannelCall
	LenCall
	CapCall
	AppendCall
	CopyCall
	DeleteCall
	ClearCall
	MinCall
	MaxCall
	ComplexCall
	RealCall
	ImagCall
	MakeSliceCall
	MakeMapCall
	MakeCall
	NewValueCall
	CopyArrayCall
	ViewArrayCall
	UnsafeSizeofCall
	UnsafeAlignofCall
	UnsafeOffsetofCall
	UnsafeAddCall
	UnsafeSliceCall
	UnsafeSliceDataCall
	UnsafeStringCall
	UnsafeStringDataCall
	ResultOKCall
	ResultFailCall
	DecoratorValueCall
	DecoratorValueAsCall
	DecodeUTF8Call
	InspectTypeNameCall
	InspectSameTypeCall
	InspectKindCall
	InspectNilCall
	InspectComparableCall
	InspectEqualCall
	InspectFloatCall
	InspectStringCall
	JSONSnapshotCall
)

type ArrowExpr struct {
	Parameters         []Parameter
	ReturnType         *TypeRef
	ExpressionBody     Expression
	ResultReturn       *ReturnStmt // checked return for a Result expression body
	BlockBody          *BlockStmt
	ResolvedReturnType TypeRef
	SourceMapping      bool // Map an expression body as an executable source origin.
	Span               source.Span
}

func (*ArrowExpr) expression()            {}
func (e *ArrowExpr) GetSpan() source.Span { return e.Span }

type ArrayLiteralExpr struct {
	Elements          []Expression
	ResolvedType      TypeRef
	InferredGoElement bool // The first value supplies a private Go element type.
	Span              source.Span
}

func (*ArrayLiteralExpr) expression()            {}
func (e *ArrayLiteralExpr) GetSpan() source.Span { return e.Span }

type ObjectField struct {
	// Key holds a scalar literal or a bracketed expression. A bare
	// identifier stays in Name and denotes a string in a map context.
	Key                 Expression
	Name                string
	NameSpan            source.Span
	ResolvedDeclaration source.Span
	Value               Expression
	Span                source.Span
}

func (f ObjectField) MapKey() Expression {
	if f.Key != nil {
		return f.Key
	}
	return &LiteralExpr{Kind: StringLiteral, Text: strconv.Quote(f.Name), Span: f.NameSpan}
}

type MapLiteralType struct {
	Type           TypeRef
	InferFromFirst bool
	FirstKeyType   *TypeRef
	FirstValueType *TypeRef
}

type ObjectLiteralExpr struct {
	ResolvedMapType    *MapLiteralType
	Fields             []ObjectField
	ResolvedFieldTypes []TypeRef
	ResolvedFieldNames []string
	Span               source.Span
}

func (*ObjectLiteralExpr) expression()            {}
func (e *ObjectLiteralExpr) GetSpan() source.Span { return e.Span }

type GoCompositeLiteralExpr struct {
	ResolvedMapType    *MapLiteralType
	Type               TypeRef
	Fields             []ObjectField
	ResolvedFieldNames []string
	Span               source.Span
}

func (*GoCompositeLiteralExpr) expression()            {}
func (e *GoCompositeLiteralExpr) GetSpan() source.Span { return e.Span }

type FieldStoreReceiver uint8

const (
	NoFieldStoreReceiver FieldStoreReceiver = iota
	FieldStoreReceiverValue
	FieldStoreReceiverAddress
)

type MemberExpr struct {
	UnitVariant            bool
	EmbeddedPath           []string // Go field selectors to the declaring struct.
	BoundMethod            bool     // A resolved method value is always a non-nil callable.
	NonNullRead            *TypeRef // Validate a source reference when this value is read.
	Property               bool
	PropertyGetter         string
	PropertySetter         string
	PropertyGetterOwner    string
	PropertySetterOwner    string
	PropertyGetterAbstract bool
	Object                 Expression
	Name                   string
	NameSpan               source.Span
	ResolvedDeclaration    source.Span
	ResolvedName           string
	Static                 bool
	Constant               bool
	Addressable            bool
	StoreReceiver          FieldStoreReceiver
	GoField                bool
	GoFieldViaPointer      bool
	Go                     bool
	Super                  bool
	SuperBase              string
	VirtualDispatch        bool
	VirtualOwner           string

	// MethodExpressionReceiver is a checked native type, not a runtime value.
	MethodExpressionReceiver    *TypeRef
	MethodExpressionTarget      *TypeRef // Receiver after projection to the declaring type.
	MethodExpressionSignature   *TypeRef
	MethodExpressionBoundary    *FunctionValueBoundary
	ReceiverContractArguments   []NativeContract
	ReceiverContractTypes       []TypeRef
	ReceiverContractHelper      string
	ReceiverContractType        *TypeRef
	ReceiverContractReceiver    *TypeRef
	ReceiverContractDereference bool

	// GenericMethod marks an instance method that must lower to a top-level Go
	// helper because Go methods cannot declare their own type parameters.
	GenericMethod                bool
	GenericReceiverAddress       bool
	GenericReceiverSuperBase     string
	GenericReceiverUpcast        string
	GenericReceiverTypeArguments []TypeRef
	Span                         source.Span
}

func (*MemberExpr) expression()            {}
func (e *MemberExpr) GetSpan() source.Span { return e.Span }

// OptionalChainExpr captures Object once and evaluates Value only when it is
// non-nil. Receiver is a synthetic reference to that captured snapshot.
type OptionalChainExpr struct {
	Object             Expression
	Value              Expression
	Receiver           *OptionalReceiverExpr
	ResultType         TypeRef
	GoMethodReceiver   *TypeRef // A Go method expression supplies an inaccessible result type.
	GoMethodParameters int
	Checked            bool // Value uses an explicit (payload, present) representation.
	ForwardChecked     bool // A nested chain already supplies the presence flag.
	Span               source.Span
}

func (*OptionalChainExpr) expression()            {}
func (e *OptionalChainExpr) GetSpan() source.Span { return e.Span }

type OptionalReceiverExpr struct {
	Marker string
	Type   TypeRef
}

func (*OptionalReceiverExpr) expression()          {}
func (*OptionalReceiverExpr) GetSpan() source.Span { return source.Span{} }

// CallbackReceiver specifies how a generic callback obtains its receiver.
type CallbackReceiver uint8

const (
	CallbackNoReceiver CallbackReceiver = iota
	CallbackBoundReceiver
	CallbackExplicitReceiver
	CallbackIndirectReceiver  // (*T).method for a value receiver T.
	CallbackProjectedReceiver // Convert the first argument at each invocation.
)

// CallbackBinding identifies a generic function or method and the shape of the Go
// function accepting it. No private parameter or result names are needed.
type CallbackBinding struct {
	Target                     string
	Receiver                   CallbackReceiver
	Parameters, Results, Index int
	// Consumed counts arguments through this callback when the binder
	// returns a function accepting the remaining arguments.
	Consumed int
	Variadic bool
}

type IndexExpr struct {
	NonNullRead             *TypeRef // Validate a source reference when this value is read.
	FixedArrayStorage       bool     // Preserve addressable array storage rather than copying it.
	MixedArrayStorage       bool     // The type set contains fixed arrays and reference-backed sequences.
	IndexNeedsIntContext    bool     // A runtime shift uses the implicit int index context.
	MapIndex                bool     // Preserve map key context while capturing assignment targets.
	NativeContractArguments []NativeContract
	// TypeArguments retains a possible explicit instantiation. For ambiguous
	// f[T] syntax, Index retains the ordinary index until checking resolves f.
	TypeArguments          []TypeRef
	ResolvedTypeArguments  []TypeRef // Context-inferred arguments; source arguments retain their own spans.
	FunctionBoundary       *FunctionValueBoundary
	Instantiated           bool
	InferGoTypeArguments   bool // Retain the surrounding Go call's callback type context.
	CallbackBinding        *CallbackBinding
	InferredNativeCallback int // One-based index in the source function declaration.
	ResolvedType           TypeRef
	Object                 Expression
	Index                  Expression
	Addressable            bool
	Assignable             bool
	Span                   source.Span
}

func (*IndexExpr) expression()            {}
func (e *IndexExpr) GetSpan() source.Span { return e.Span }

func (e *IndexExpr) InstantiatedGenericMethod() *MemberExpr {
	if member, ok := e.Object.(*MemberExpr); e.Instantiated && ok && member.GenericMethod {
		return member
	}
	return nil
}

// FunctionValueBoundary retains the concrete source contracts erased by a
// generic function's Go signature. Checks run when the bound value is invoked.
type FunctionValueBoundary struct {
	Parameters []Parameter
	Results    []*TypeRef
	Condition  NonNullCondition
}

type SliceExpr struct {
	InitializedOnly   bool // Slicing must not expose zeroed capacity as non-null elements.
	FixedArrayStorage bool
	UTF8              bool // Preserve text validity by checking UTF-8 byte boundaries.
	Object            Expression
	Low               Expression
	High              Expression
	Max               Expression
	Full              bool
	Span              source.Span
}

func (*SliceExpr) expression()            {}
func (e *SliceExpr) GetSpan() source.Span { return e.Span }

type NewExpr struct {
	NativeContractArguments []NativeContract
	ClassName               string
	ClassNameSpan           source.Span
	ResolvedDeclaration     source.Span
	TypeArguments           []TypeRef
	Arguments               []Expression
	Expanded                bool
	Span                    source.Span
}

func (*NewExpr) expression()            {}
func (e *NewExpr) GetSpan() source.Span { return e.Span }

// ClassUpcastExpr is inserted by semantic analysis when a derived reference is
// consumed as one of its base types, or a nullable class is boxed into a
// nullable interface. Both conversions preserve nil and evaluate Value once.
type ClassUpcastExpr struct {
	NonNullRead       *TypeRef // Validate a source reference when this value is read.
	Value             Expression
	SourceClass       string
	TargetClass       string
	SourceType        TypeRef
	TargetType        TypeRef
	NullableInterface bool
	Span              source.Span
}

func (*ClassUpcastExpr) expression()            {}
func (e *ClassUpcastExpr) GetSpan() source.Span { return e.Span }

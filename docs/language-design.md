# Language design

## Principles

Kinmokusei is a TypeScript-inspired statically typed language designed for predictable Go generation. It is not an attempt to reproduce TypeScript semantics in Go.

TypeScript inspiration means familiar type annotations, classes, interfaces, arrow functions, and object literals. It does not imply syntax or runtime compatibility. Kinmokusei may add explicit integers, Go interop types, result handling, concurrency constructs, and other features suited to generated Go.

Priorities are:

1. Predictable generated Go and runtime behavior.
2. Explicit types, ownership, mutation, and external boundaries.
3. Few implicit conversions.
4. Concise ordinary backend code.

### Predictability

- Types and declarations must reveal value versus reference behavior and copy versus alias behavior.
- Classes are consistently reference types. Nominal value objects use the separate implemented `struct` syntax.
- Pointers, nullability, ownership transfer, asynchronous work, dispatch, and interop boundaries should not be hidden by default.
- A syntactic right-hand side is evaluated once unless a construct explicitly documents otherwise.
- Errors must have an explicit path such as raw Go `error`, `Result`, or panic; paths must not silently convert into one another.
- Unsupported operations are rejected at their source location rather than approximated with a similar feature.
- Diagnostics are compatibility-sensitive behavior and must be regression-tested.

## Example direction

```ts
import { App, Context } from "kinmokusei/http";
import { UserService } from "./user-service";

class UserController {
  constructor(private users: UserService) {}

  public function show(ctx: Context): Result<void> {
    const id: string = ctx.params.required("id");
    const user: User | null = this.users.find(id)?;
    if (user === null) {
      return ctx.json({ error: "user not found" }, 404);
    }
    return ctx.json(user, 200);
  }
}
```

The core `Result`, postfix `?`, and nil-backed nullable constructs in this example are implemented. The referenced application libraries remain design direction.

## Statement termination

Semicolons are optional after a complete declaration or simple statement when
the next token is on a later line, is `}`, or is end of file. This includes
imports, bindings, fields, interface signatures, type/constraint declarations,
returns, assignments, updates, branches, sends, and call/effect statements.
Same-line statements still require a separator; three-clause `for` headers
always require their two `;` separators. Braced declarations and control-flow
bodies retain their existing syntax.

Newlines do not split incomplete expressions or types. Calls, indexing,
selectors, and binary operations may continue onto the next line. If the next
line begins with `(` or `[`, it can continue the preceding expression; use an
explicit `;` to separate the statements in that case. Newlines inside comments
count as line breaks.

A newline immediately after `return` ends a bare return; after `throw`, it
ends a bare rethrow (valid only within a catch). Optional break/continue labels
must be on the keyword's line. A value-returning function permits a bare return
when it declares named results. Keep a return/throw operand on the keyword's line, or
start its grouping parenthesis there, to express a multiline value. This
restricted-newline rule also applies to code that uses explicit semicolons.

## Types

Source files must contain valid UTF-8, including string literals and comments.
Malformed bytes are diagnosed at their source location. Ordinary `string`
literals must also decode to valid UTF-8. Arbitrary bytes use `bstring` and
prefixed literals such as `b"\xFF"`; both forms use Go-compatible escapes.

### Built-in types

| Kinmokusei | Go | Notes |
|---|---|---|
| `boolean` | `bool` | No truthy conversion |
| `string` | `string` | Verified UTF-8 text |
| `bstring` | `string` | Immutable arbitrary bytes, including runtime Go strings |
| `int` | `int` | Independent integer type |
| `int8` | `int8` | Explicit signed width |
| `int16` | `int16` | Explicit signed width |
| `int32` | `int32` | Explicit width |
| `int64` | `int64` | Explicit width |
| `uint` | `uint` | Machine-width unsigned integer |
| `byte` | `byte` | Unsigned 8-bit binary data |
| `uint8` | `uint8` | Alias of `byte` |
| `uint16` | `uint16` | Explicit unsigned width |
| `uint32` | `uint32` | Explicit unsigned width |
| `uint64` | `uint64` | Explicit unsigned width |
| `float32` | `float32` | Explicit width |
| `float` | `float64` | Default floating type |
| `number` | `float64` | Alias of `float` |
| `float64` | `float64` | Explicit spelling of `float` |
| `T[]` | `[]T` | Slice |
| `[N]T` | `[N]T` | Fixed array; value-copy semantics |
| `Map<K, V>` | `map[K]V` | Comparable keys only |
| `Result<T>` | `(T, error)` | Function/method return effect; `Result<void>` lowers to `error` |
| `T | null` | same nil-backed Go reference type as `T` | Checked nullable reference |

Numeric types never implicitly widen or cross signedness. Use an explicit conversion. `uint8` is identical to `byte`, matching Go's alias. Integer literals are untyped in context and default to `int` when inferred without another expected type.

Numeric literals follow [Go's literal syntax](https://go.dev/ref/spec#Integer_literals):
binary `0b101`, octal `0o17` (also legacy `017`), hexadecimal `0xFF`, digit
separators `1_000`, decimal floats `.5` / `1e-3`, hexadecimal floats `0x1.fp2`,
and imaginary literals `2i` / `1e-3i`. A leading-zero imaginary literal such as
`0123i` means decimal `123i`, while integer `0123` is octal. Fixed array lengths
and integer constant checks use the same base rules as emitted Go.
Floating-point and imaginary literals are untyped constants; inferred storage
defaults to `float64` and `complex128`. Constant expressions retain precision
until converted or assigned to a concrete type, where representability is
checked. Typed numeric variables still require explicit conversions.

Indices, slice bounds, and collection/channel sizes accept untyped constants
with an integer value, including `2.0` and `2+0i`. Explicitly typed floating or
complex constants and variables are not integer indices. Constant negative,
oversized, or out-of-bounds indices and invalid size/bound ordering are rejected.
Machine-width `int`, `uint` and `uintptr` constants are checked against the
selected Go target at the Kinmokusei source location. The project lock selects
the target when present; otherwise the compiler uses its host architecture.
Generated Go validation uses the same target sizes. For example,
`int(2147483648)` is rejected on 32-bit targets, while `uint32(^uint(0))` is valid
only on 32-bit targets. Untyped constants retain precision until materialized,
and runtime shifts acquire their type from the assignment or argument context.
Since v0.4.0, references to numeric Go-emittable constants retain
precision, explicit types, and representability checks through chains such as
`const copy = original` and `const next = copy + 1`. This includes local and
module bindings, source exports/aliases, and numeric Go imports. An untyped
integral floating constant remains usable in integer-only contexts. Typed
constants preserve their original type and floating-point rounding.

String and boolean constants follow the same reference-chain rules. Untyped
values remain assignable to compatible named scalar types; explicit annotations
remain typed. Concatenation, boolean logic, and unary `!` preserve named operand
types as in Go. Named boolean values are valid conditions, with no truthiness
conversion. Generic inference considers typed arguments before untyped string
and boolean constants, so `pick("text", namedString)` retains the named type.

`len` of a constant string is a constant of type `int`, measured in UTF-8 bytes,
including through aliases and named string conversions. Narrower types require
an explicit conversion such as `byte(len(text))`. Constant string index and
slice bounds are checked against the known byte length. A string slice such as
`text[:2]` is a runtime value, even when its operands are constants.

Source `const` still means an immutable binding, not necessarily a Go compile-time
constant. Function results, copies of mutable/runtime bindings, and three-clause
loop variables remain runtime values. Their aliases cannot become untyped
constants. Checked numeric constant operations also diagnose typed overflow;
scalar compile-time constants cannot have their address taken. Use a `let`
copy when addressable storage is needed.

Explicit conversions use Go convertibility rules for representable source and
target types. `string(bytes)` and `string(rawBstring)` validate UTF-8 and return
`Result<string>`; invalid input is rejected without replacement. `bstring(bytes)`
preserves raw bytes. `string(runes)` encodes code points, replacing invalid
code points with U+FFFD. Compatible named slices have the same rules.
Integer-to-string conversion produces one Unicode code point as Go
does; it is not decimal formatting. Fixed arrays do not convert directly to
strings.

Conversions must also preserve Kinmokusei's source contracts: Go storage
compatibility does not permit dropping or adding nullable qualifiers inside
function signatures, collections or struct fields. This check follows named
types and generic constraint terms. Writable collection element contracts are
invariant; a conversion must not create a view that can store `null` in a
collection whose element type excludes it. The same invariance protects
verified text: shared `string[]` and raw `bstring[]` cannot be reinterpreted.
Runtime Go strings are raw `bstring`. Go generic types and inherited Go methods
must not acquire verified text contracts through source type arguments;
validate raw output explicitly. Opaque Go interface boundaries cannot expose
verified text through shared storage or erase unknown generic storage.
Narrow a nullable value before
converting it, including to an imported Go type.

```ts
alias Maybe = *int | null;
type OptionalLoad = distinct () => Result<Maybe>;
type RequiredLoad = distinct () => Result<*int>;
function invalid(load: OptionalLoad): RequiredLoad {
  return RequiredLoad(load); // error: cannot convert OptionalLoad to RequiredLoad
}
```

Matching `Result<T>` and raw Go result-list function types may still be
converted; their success-slot contracts must match. No runtime conversion
wrapper or implicit null check is added.

The same nested-contract checks apply to assignment, return and argument
passing, including constructor arguments and generic class/interface upcasts.
For example, `List<Maybe>` cannot be assigned to `List<*int>` even if both
instantiate to the same Go storage type. Ordinary value-level widening from
`T` to `T | null` and valid class-to-base/interface assignments remain supported;
this does not make writable containers covariant.

### Go interop types

Go exports may be imported by package alias (`import go time from "time"`) or
by name (`import go { Duration, Second } from "time"`). Named imports retain
the original Go type, constant, function, or variable identity. They are scoped
to the importing file; duplicate bindings and conflicts with top-level
declarations are errors. Locals may shadow imported values and type parameters
may shadow imported types. Both forms can share a package import. Generated Go
always qualifies imported exports; it does not copy imported variables or
introduce runtime wrappers. Names must match exported Go declarations exactly.
Named lists support trailing commas and the ordinary optional-semicolon rules.

Named source and Go imports also support file-local aliases:
`import { User as Account } from "./users"` and
`import go { Sprint as render } from "fmt"`. Only the local spelling is bound;
the selected export retains its original type and storage identity. See
[import syntax](packages-and-interop.md#import-syntax) for collision, re-export
and editor rename rules.


Complex numbers use `complex64` (two float32 components) or `complex128` (two
float64 components). Construct them with `complex(realPart, imaginaryPart)` and
read components with `real(value)` / `imag(value)`. Typed construction arguments
must have the same floating-point type; untyped numeric constants follow Go's
constant rules. Complex arithmetic, equality, width conversions, and map keys
are supported, while ordering, remainder, and bitwise operations are rejected.
Real-valued variables are not implicitly convertible to complex numbers: use
`complex(value, 0)`. Constant precision and rounding follow Go. Go's restrictions
on the complex built-ins with type-parameter arguments also apply.
Imaginary literals can be combined directly, for example `1.5 + 2i`.

An imported Go named type remains qualified and preserves its Go identity:

```ts
import go http from "net/http";
import go time from "time";

const timeout: time.Duration = time.Second * 5;
let client: http.Client = http.Client{ Timeout: timeout };
let pointer: *http.Client = &client;
```

Pointers, interfaces, multiple results, variadics, generics, channels, aliases, anonymous structs, and all Go basic types remain Go types at the direct interop boundary. They do not silently become future Kinmokusei null/result/task wrappers.

Imported anonymous runtime interfaces such as Go `interface { Read() int }`
retain their complete exported method sets. Inferred locals can call or bind
their methods, pass them to compatible Go APIs, and consume multiple results.
They may also occur inside collection and callback types. For an explicitly
typed source callback, an imported Go alias to the same anonymous interface can
provide the annotation. Source code may also spell a method-only anonymous
interface as `interface { read(offset: int): string; }`; it lowers to the
corresponding Go interface without introducing a named source contract.
Source classes still use explicit interface implementation contracts.
Anonymous interfaces with private methods are rejected because re-emitting those
methods in another Go package would change their identity. Type-set constraints
are not runtime interface values, and methods containing `unsafe.Pointer` remain
subject to the Go interop unsafe policy.

### Native defined types and aliases

Kinmokusei distinguishes a new nominal type from a transparent alternate name:

```ts
type UserID = distinct string;
alias UserIDText = string;
alias OptionalValues<T> = T[];
type Values<T> = distinct T[];
type Lookup<K, V> = distinct Map<K, V>;

function parseID(value: UserIDText): UserID {
  return UserID(value);
}
```

`type Name = distinct T` emits Go `type Name T`. Values keep the new identity,
so an ordinary `string`, another defined string type, and `UserID` are not
implicitly assignable to one another. An explicit conversion uses the type name
as a one-argument call and follows Go convertibility and constant-range rules.
As in Go, a representable untyped constant may be assigned directly to a
defined numeric type. Operators preserve the defined result type and require
compatible operands.

`alias Name = T` is transparent for assignment, calls, and returns. A
non-generic alias emits Go `type Name = T`. A generic alias such as
`alias Values<T> = T[]` is expanded to its instantiated underlying type at every
generated-Go boundary. This preserves the Go 1.23 minimum without depending on
Go's later generic-alias declaration support. The public Go signature for
`Values<int>` is therefore `[]int`, while Kinmokusei tooling continues to show
the source alias. Generic aliases support direct identity aliases, composites,
nested aliases, functions, classes, structs, interfaces, explicit conversions,
relative imports, and inferred or explicit `comparable` constraints. Aliases may
refer forward or name a class reference. Defined types and aliases work in
parameters, results, maps, slices, fixed arrays, generic calls, `Result`
payloads, relative imports, and external generated-Go APIs. A defined slice or
map retains Go's reference-bearing storage behavior; a defined fixed array
retains value-copy behavior.

A native struct may also be the underlying type, including a generic
instantiation:

```ts
struct Point {
  public x: int;
  public y: int;
}

type Offset = distinct Point;

struct Box<T> { public value: T; }
type NamedBox<T> = distinct Box<T>;
```

The new type keeps the struct's fields and JSON field names, but has its own
nominal identity and method set. Conversion in either direction is explicit:
`Offset(point)` and `Point(offset)`. A distinct-struct value can also be built
with `Offset { x: 1, y: 2 }`. Methods declared on `Point` are not inherited;
declare value or pointer receiver methods on `Offset` when its API needs them.
This matches the behavior and generated API of Go `type Offset Point`.

Defined types may declare unconstrained parameters and must be explicitly
instantiated wherever they are used. The generated definition uses ordinary Go
generics. A parameter used as a map key receives an inferred `comparable`
constraint, so `Lookup<K, V>` above emits
`type Lookup[K comparable, V any] map[K]V`. Type parameters may occur in
slices, maps, fixed arrays, pointers, nested generic defined types, generic
functions, and `Result` payloads. Different instantiations retain their Go
nominal identity and conversion, assignment, comparability, copy, and aliasing
behavior are checked through `go/types`.

Functions, classes, structs, interfaces, and defined types may also state the
constraint explicitly with TypeScript-shaped syntax:

```ts
function equal<T extends comparable>(left: T, right: T): boolean {
  return left === right;
}

struct Keyed<T extends comparable> {
  public key: T;
  public values: Map<T, string>;
}
```

This emits the corresponding Go `T comparable` parameter. Both explicit and
inferred calls are checked before Go generation; slices, maps, and functions do
not satisfy the constraint.

An exported Go interface constraint can be used with the same syntax:

```ts
import go cmp from "cmp";

function minimum<T extends cmp.Ordered>(left: T, right: T): T {
  if (left < right) { return left; }
  return right;
}
```

This also accepts constraints declared by installed Go modules. Kinmokusei
reads the complete Go type set: a type argument must satisfy it, and an
operator is accepted only when every type in the set supports that operator.
For example, `cmp.Ordered` permits ordering and `+`, but not subtraction because
its set also contains strings; an external integer-only constraint permits
arithmetic, remainder, bitwise operations, and shifts. Go's `~T` terms include
Kinmokusei nominal defined types with the matching underlying type. A
non-interface type, nullable type, collection, pointer, function, or object is
rejected as a constraint. Generic aliases retain their source constraint for
checking while erasing the declaration and any constraint-only import from Go
1.23 output.

Bounds can reference other parameters in the same declaration, including
parameters written later. For an imported `constraints.Slice<E>` whose Go
definition is `type Slice[E any] interface { ~[]E }`:

```ts
function elements<S extends constraints.Slice<E>, E>(values: S): E[] {
  let result: E[] = [];
  for (const value of values) { result = append(result, value); }
  return result;
}
```

Calling `elements` with an `int[]` or a defined slice with underlying `[]int`
infers both `S` and `E`. Constraint inference can also propagate through several
parameters, such as `SS` constrained to slices of `S` and `S` constrained to
slices of `E`. Explicit and partial type arguments are supported; all supplied
and inferred arguments are substituted into the bounds together before
satisfaction is checked. Dependencies that require `comparable` are checked
after their bounds have been installed, including recursive applications such
as `T extends constraints.Equal<T>` when the imported constraint permits them.
A bare bound `T extends U` is not an interface constraint and is rejected.

The same bound scope applies to classes, structs, interfaces, defined types,
and aliases. Generic methods may reference their owner's parameters; each
concrete owner gets separately substituted method bounds. This is compile-time
checking and inference, not runtime type inspection or an allocation scheme.
Parameterized type-set constraints can be declared in source as well as
imported from Go, using the declaration syntax below.

Kinmokusei source can declare a compile-time-only type set directly:

```ts
constraint Integer = ~int | ~int8 | ~int16 | ~int32 | ~int64 |
                     ~uint | ~byte | ~uint16 | ~uint32 | ~uint64;
constraint ExactText = string;

type Score = distinct int;

function add<T extends Integer>(left: T, right: T): T {
  return left + right;
}
```

An exact term such as `string` accepts only that type. An underlying term such
as `~int` also accepts nominal Kinmokusei or Go types whose underlying type is
`int`, so `Score` satisfies `Integer`. Terms lower to the corresponding Go
constraint interface and may be used by generic functions, classes, structs,
interfaces, and defined types, including across relative imports. Overlapping
union terms, `~` applied to a named type, and native source interface terms are rejected before Go
generation; a single declaration follows the Go toolchain limit of at most 100
union terms. A declared constraint is not a runtime value type and cannot be
used for fields, parameters, variables, or `implements`.

Constraint declarations can have checked type parameters of their own:

Whitespace is optional between a closing generic `>` and assignment `=`:
`constraint Slice<E>=~E[]` and `let value: Box<Box<int>>=...` are valid.
The parser splits `>=` and `>>=` only when consuming type closers; comparison
and shift operators retain their usual meaning in expressions.

```ts
constraint Slice<E> = ~E[];
constraint Lookup<K extends comparable, V> = ~Map<K, V>;
constraint Rows<S extends Slice<E>, E> = ~S[];

function elements<S extends Slice<E>, E>(values: S): E[] {
  let result: E[] = [];
  for (const value of values) { result = append(result, value); }
  return result;
}
```

`Slice<E>` emits a Go `interface { ~[]E }` with the corresponding type
parameters. The declaration remains compile-time-only: it does not introduce
a runtime wrapper or boxing. Its source type-set terms and parameter identities
are preserved through checking and Go emission; importing a Go package is not
needed merely to define the constraint.

Type arguments to a constraint are explicit and must satisfy its own bounds.
As with generic functions, all names in its parameter list are in scope in
the bounds, including forward references. Source constraints may be declared
after their users and imported through relative modules. Nested bounds are
completed in the referenced declaration's own scope; declaration cycles are
rejected before emission. Class, struct, and interface types can occur inside
collection terms. A bare parameter term (`E` or `~E`) is not allowed, and a map
key parameter must have a suitable explicit bound such as `comparable`.
Source type-set constraints can reference other source constraints, including
generic instances: `constraint Values<E> = Slice<E>` and
`constraint Number = Signed | Unsigned`. References may be forward-declared or
imported. Validation expands these references, checks disjoint concrete terms,
and applies the 100-term limit to the expanded union as well. Go output retains
the named references. Applying `~` to a constraint is invalid.

Use `&` to intersect source type sets: `constraint Narrow = Number & Scalar`
accepts only types in both operands. Exact terms narrow overlapping underlying
terms, so `constraint OnlyScore = ~int & Score` accepts `Score`, not plain `int`.
Repeated intersection operands are valid. Each operand becomes a separate Go
interface embedding, without a runtime wrapper. Intersections can themselves
be referenced in unions or other intersections, including through export aliases.
Generic operands with matching parameterized terms are supported, for example
`constraint Values<E> = Slice<E> & ~E[]`; inference retains the element type.
When substitution can change the overlap, a generic source declaration keeps
its operand type sets until it receives enough type information to resolve the
intersection. For example, `constraint IntSlice<E> = ~E[] & ~int[]` works with
`S extends IntSlice<int>`. With `constraint Both<E, F> = ~E[] & ~F[]`,
`S extends Both<T, T>` works in a generic declaration because both operands
become `~T[]`. The checker can also exclude alternatives such as `~T[]` and
`~T[][]` because matching them would require the element types `T` and `T[]`
to be identical. A recursive named type still has its own identity. Every
occurrence of a type parameter must also use the same substitution. For
example, `~{A: T, B: T}` cannot overlap `~{A: int, B: bstring}`.
Bounds with fixed type sets can also rule out a match.
If `E` is restricted to `~[2]int` and `F` to `~[3]int`, then `~E[]` and
`~F[]` are disjoint. An exact bound such as `constraint Codes = Code`
matches the named type `Code`, while `~int` can include any defined type
whose underlying type is `int`. A generic bound with concrete arguments is
also fixed. Given `constraint Pair<T> = ~[2]T` and
`constraint Triple<U> = ~[3]U`, `Pair<T>` and `Triple<U>` are disjoint
because array length is independent of `T` and `U`. For `Pair<T>` and
`Pair<int>`, a match remains possible until `T` is known.
When several parameters must share one type, the checker looks for one
substitution that satisfies all of their bounds. For example, arrays with
allowed lengths `2 | 3`, `3 | 4`, and `2 | 4` overlap in pairs but have no
length common to all three.
An explicit `comparable` bound can rule out a candidate that would require
the parameter to be a slice, a map, a function, or an array or struct that
contains one by value. Pointers remain comparable regardless of the type
they point to. Go interface types can still satisfy `comparable` under Go's
constraint satisfaction rule.
The checker also uses the substitutions found while matching candidates. For
example, matching `{Value: T, Ref: *T}` against `{Value: U, Ref: *int[]}`
forces `T` and `U` to be `int[]`. The shared record cannot satisfy
`comparable` because `Value` stores a slice by value.
The checker also checks the newly linked parameters against their own
type sets and explicit `comparable` bounds. For example, matching
`{Value: T}` with `{Value: bstring}` forces `T` to be `bstring`, which
is impossible if `T` is constrained to `~int`.
The same check uses the new substitutions in a dependent bound. For
`constraint Pair<T> = ~[2]T`, a match that requires both `T = int` and
`A = [2]bstring` is impossible when `A extends Pair<T>`.
If matching a nested record makes several type parameters identical, their
bounds also need one shared substitution. A match remains a candidate when
the checker reaches its search limit before proving a contradiction.
Dependent bounds also share substitutions across separate concrete field
matches. For example, if both `A` and `B` extend `Pair<T>`, matching the
fields `{Left: A, Right: B}` to `[2]int` and `[2]bstring` respectively
is impossible because their element types must agree on `T`.
A concrete match also informs fields whose types must agree with each
other. If it fixes `T` to `int`, a field constrained to `Pair<T>` cannot
share a type with a field constrained to `Pair<bstring>`, even when their
shared type is still a parameter.
When a match makes two previously separate parameters equal, their bounds
are checked together. For example, matching a callback from `T` to `U`
with a callback from `V` to `V` requires one type for `T`, `U`, and `V`.
If the dependent bounds require `T` to be an integer and `U` to be a
`bstring`, this match is impossible.
A reference such as `IntSlice<T>` receives a diagnostic when the overlap
depends on the unresolved parameter. A deferred intersection
with `comparable` can keep free parameters if its terms can be checked for
comparability without inspecting those parameters' constraints. For example,
`constraint SamePointer<E, F> = comparable & ~*E & ~*F` supports
`P extends SamePointer<T, T>` even when `T` is unconstrained. Arrays and
records can use an established bound for a parameter stored by value. Declare
that parameter earlier in the same list, as in
`<T extends comparable, A extends SameArray<T, T>>`, so the Go importer can
read its bound first. The intersection can also be used as an operand, as in
`constraint ArrayOf<T extends comparable> = SameArray<T, T> & ~[2]T`. The
enclosing declaration must establish comparability for every parameter the
operand needs to compare by value. The importer still needs those bounds when
an outer intersection removes the corresponding term. Deferred intersections
can also embed generic source `comparable` constraints. For example, with
`constraint Pointer<E> = comparable & ~*E`, the declaration
`constraint SharedPointer<E, F> = Pointer<E> & ~*F` accepts
`SharedPointer<T, T>` without needing a comparable bound for `T`.
The same rule applies to generic Go operands. The compiler follows their
embedded type terms before narrowing the intersection, so a dependency on a
parameter stored by value still requires that parameter's bound to be
available when Go reads the declaration.
Empty intersections and overlapping terms with incompatible source nullability
are diagnosed. A declaration uses either `|` or `&`, not both; name intermediate
constraints to combine the operators. The normalized union still has a 100-term
limit; the count of `&` operands alone is not subject to that union limit.
Ordinary Go interfaces can contribute method requirements:

```ts
import go fmt from "fmt";
import go io from "io";
constraint Printable = ~int & fmt.Stringer;
constraint ReadClosable = io.Reader & io.Closer;
function show<T extends Printable>(value: T): bstring {
  return (value + value).String();
}
```

Method-only declarations (`constraint Named = fmt.Stringer`) and generic Go
interfaces (`constraint Access<E> = api.Getter<E> & api.Setter<E>`) are supported.
Calls use the original Go method spelling, including capitalization. Method
values, dependent inference, generic owners, and linked constraint references
retain the checked method contracts. Duplicate identical signatures coalesce;
conflicting signatures are rejected. Unexported methods retain Go package
identity for satisfaction checks and are not exposed as callable members or
editor completions. Concrete type arguments must satisfy both the finite type
set, when present, and every required method; declaration alone need not prove
that an implementor exists. A nullable value cannot satisfy a method-bearing
bound without first being narrowed.

Since v0.4.7, source generic functions also
accept native classes, structs, source interface values and distinct types whose
public instance methods satisfy the Go contract. Owner type arguments and
inherited methods are substituted before checking; dependent parameters such as
`E` in `api.Getter<E>` can be inferred from those signatures. Public accessors
participate through their generated `GetX`/`SetX` methods. A struct value cannot
satisfy a pointer-receiver requirement; pass its pointer instead. Static,
private and method-local generic methods do not implement a Go method contract.
Signatures are invariant, including nested `string`/`bstring` and nullability;
compatible `Result<T>` methods retain their `(T, error)` lowering.
This does not enable native source interfaces inside composed type-set operands
or remove the separate restrictions on direct imported Go generic calls.

Direct source runtime interface bounds (`T extends Reader<E>`) are supported in
v0.4.7. They match compatible public instance method sets
structurally while preserving source method spelling, verified text, nullable
contracts, native identity, Result effects, multiple results and variadics.
Dependent arguments are inferred from source signatures; source aliases,
inherited/generic interfaces, generic owners and method-local parameters retain
this metadata. Getter/setter requirements remain properties. This does not
change ordinary class-to-interface assignment's explicit implementation rule,
or permit runtime interfaces in source type-set compositions. Early generic
applications are checked again after bounds and receiver methods are complete.

An operand carrying method requirements cannot appear in a `|` union, even
through an intermediate source constraint; combine it using `&` instead.
Imported Go type-set interfaces can also be operands. For example,
`constraint Integer = cmp.Ordered & ~int` narrows an imported numeric contract.
Nested interface embeddings remain intersections; imported interface union
alternatives are normalized even when their type sets overlap legally in Go.
Generic collection terms retain source element shapes through substitution,
so `constraint Items<E> = api.Slice<E>` supports nullable element inference.
Source intersections can defer matching against an imported operand such as
`api.Slice<E>`. An imported Go constraint whose own intersection depends on
substitution must be instantiated with concrete arguments before composition.

`comparable` can be named or intersected directly, and its explicit requirement
is preserved through imported constraints, source references, and export aliases.
Concrete non-strictly-comparable terms are removed from its type set; an empty
intersection is diagnosed. Interfaces embedding `comparable` cannot be operands
of a multi-term union, even when another operand already restricts them to
integers. A numeric type set without an explicit `comparable` embedding can
still participate in a union. Type argument satisfaction retains Go's rules,
including its exception for comparable interface values; dynamic equality can
still panic when those values contain non-comparable data.
Native source interface operands remain unavailable.
When targeting Go 1.23 tooling, put a comparable element parameter before a
parameter whose bound combines that element with `comparable` (for example,
`<E extends comparable, T extends Pair<E>>`). The compiler checks forward bounds,
but Go 1.23's export-data importer can panic on the reversed order during vet.
Go method arguments must round-trip without losing source type information:
nullable or native-only shapes in method signatures are diagnosed, including
when supplied through a later generic substitution. Collection-only parameters
retain their existing nullable inference support.

Nullable qualifiers in collection elements are retained through constraint
inference, range bindings, and concrete generic method owners. Matching Go
storage types alone is insufficient: `Leaf[]` and a slice of `Leaf | null`
cannot be substituted for each other through a generic bound. A nullable
element must still be narrowed before accessing its members.

A direct parameter underlying type such as `type Identity<T> = distinct T` is
rejected because Go cannot declare that distinct type. The transparent form
`alias Identity<T> = T` is supported because it is erased to `T`; wrap the
parameter in a concrete composite type when nominal identity is required.

Distinct defined types may declare Go-compatible value and pointer receiver
methods with the same external receiver syntax as native structs:

```ts
type Score = distinct int;

public function plus(this: Score, delta: Score): Score {
  return this + delta;
}

public function add(this: *Score, delta: Score): void {
  *this += delta;
}
```

Generic receiver declarations bind the receiver's type parameters explicitly.
The binder names may differ from the type declaration and map positionally:

```ts
type Values<T> = distinct T[];

public function size<U>(this: Values<U>): int {
  return len(this);
}

public function push<U>(this: *Values<U>, value: U): void {
  *this = append(*this, value);
}
```

The receiver is not a call argument. Value methods copy the receiver; pointer
methods mutate shared storage and may be selected from an addressable value as
in Go. Method values capture the receiver using Go semantics. Public methods
form the ordinary generated Go method set, so external Go interfaces can use
the value or pointer type directly. Private methods remain module-local.
Aliases, imported receiver declarations, and defined types whose underlying
type is a pointer or interface cannot declare methods.

Distinct types may be recursively defined when at least one slice, map,
pointer, function, or channel boundary makes every cycle finite:

```ts
type Chain = distinct Chain[];
type Tree = distinct Map<string, Tree>;
type Link = distinct *Link;
type Visitor = distinct (next: Visitor) => void;
type Forest<T> = distinct Forest<T>[];
```

Mutually recursive definitions follow the same rule. Their generated forms are
ordinary recursive Go named types, including their methods and external public
APIs. Direct cycles, fixed-array-only cycles, and recursive aliases are rejected
at the source location because they either have infinite size or violate Go's
alias rules.

`type`, `alias`, and `distinct` are contextual declaration words rather than
globally reserved identifiers. The implementation deliberately rejects
`Result`/`Task`/`void` declaration boundaries and distinct definitions over
native classes/interfaces. Use a transparent alias
where those current boundaries apply; unsupported cases produce source
diagnostics instead of approximate Go.

### Native integer enums

An integer enum is a distinct integer type with members selected through its type
namespace:

```ts
enum Status {
  Pending,
  Running = 4,
  Complete,
}

enum WireCode: uint16 {
  Empty = 0,
  Ready = 41,
  Maximum = 65535,
}

function classify(status: Status): string {
  switch (status) {
    case Status.Pending { return "pending"; }
    case Status.Running { return "running"; }
    case Status.Complete { return "complete"; }
  }
  return "unknown";
}
```

The underlying type defaults to `int` and must be an integer type. The first
implicit member is zero; each later implicit member is one greater than the
previous member, including after an explicit value. Explicit initializers must
be compile-time integer constant expressions without enum-member references.
The checker uses the exact value after constant evaluation. Untyped floating
and complex constants are accepted when the result is integral with zero
imaginary part. Typed values of other numeric types need an explicit conversion
to the enum, as in `Code(len("KM"))`. Ordinary function calls remain runtime
values. Imports used only in folded initializers retain package initialization.
Values outside the underlying type's range, including target-dependent `int`,
are rejected at their source location. Empty enums, duplicate
members, the blank member name `_`, and unknown members are also rejected.

An enum is nominal: a runtime `int` is not implicitly assignable to `Status`.
Use `Status(value)` or `int(status)` when an intentional conversion is needed;
representable untyped integer literals retain Go-compatible assignment rules.
Enums may be compared and ordered, used as map keys, passed through generics,
returned in `Result` values, switched over, and imported from relative modules.
Members remain qualified in Kinmokusei source, avoiding collisions between
different enums.

Enums may also declare Go-compatible value and pointer receiver methods using
the same external `this` syntax as defined types. A value receiver observes a
copy, while a pointer receiver can mutate an addressable enum variable:

```ts
public function active(this: Status): boolean {
  return this === Status.Running;
}

public function advance(this: *Status): Status {
  *this = Status(int(*this) + 1);
  return *this;
}
```

Generated Go uses a named integer type and typed constants. For example,
`Status.Pending` becomes `StatusPending Status = 0`. This keeps the generated
package readable and lets ordinary Go consumers use the enum without the
Kinmokusei compiler. `enum` is contextual, so it remains usable as an ordinary
identifier outside declaration position.

### String and data enums

`enum Status: string { Ready = "ready", Done = "done" }` produces a named Go
string type and typed constants. A first string literal infers the base.
Every member needs an explicit UTF-8 string constant. Exhaustiveness uses
distinct values, including the empty string.

A parameterized variant or generic declaration selects the data form,
for example `enum Option<T> { None, Some(value: T) }`. Constructors such as
`Option.Some(1)` and `Option.None<int>()` return nominal Go value structs
with a private tag and separate payload fields. A first fieldless variant
represents zero. Otherwise zero is reserved and source zero initialization
is rejected. Generic constructors support the same inference and constraints
as generic functions. A non-generic unit variant declared without parentheses
uses a bare selector such as `Message.Quit`.

`case Option.Some(value)` matches the tag before reading the payload.
Payloads accept nested patterns and positional bindings. Only unguarded arms
count toward exhaustiveness. Scalar base types and explicit member values
are invalid on data enums.

### Structural object types

Object types may be written explicitly:

```ts
function response(message: string): { message: string, count: int } {
  return { count: 1, message: message };
}
```

Field names and types define identity; declaration order does not. Generated anonymous Go structs use deterministic field ordering, public field names, and JSON tags preserving the Kinmokusei names. Expected object literals diagnose missing, extra, duplicate, and mistyped fields individually.

### Nominal value structs

Native `struct` declarations are implemented as distinct nominal Go value types:

```ts
struct Point {
  public x: int;
  public y: int;
}

function moved(point: Point): Point {
  let copy = point;
  copy.x = copy.x + 1;
  return copy;
}

const origin = Point { x: 0, y: 0 };
```

Assignment, parameter passing, and return copy the entire value exactly as Go does. `&value` and `*pointer` are the explicit way to share mutable struct storage. A copied struct is shallow: class references, slices, maps, pointers, and other reference-bearing fields still refer to the same underlying data after the outer struct is copied.

Struct literals use source field names, evaluate initializers once from left to right, and require every declared field exactly once. Missing, extra, duplicate, and mistyped fields are source diagnostics. `public` fields lower to exported Go field names; `private` fields lower to package-private Go fields. Struct types are never nullable, while an explicit `*StructName` may be `nil` or participate in `T | null`.

Struct methods make receiver identity explicit:

```ts
struct Counter {
  public value: int;

  // A value receiver. Mutating this changes only the receiver copy.
  public function added(delta: int): int {
    this.value += delta;
    return this.value;
  }

  // A pointer receiver. Mutating this changes shared storage.
  public pointer function add(delta: int): void {
    this.value += delta;
  }
}
```

An ordinary struct `function` lowers to a Go value receiver. The contextual `pointer` modifier immediately before `function` lowers to a Go pointer receiver; `pointer` remains available as an identifier everywhere else. As in Go, a pointer method may be selected from an addressable value, fields and value methods may be selected through a pointer, and a pointer method on a non-addressable temporary is rejected. Method values capture their receiver with Go semantics: a value receiver is copied when the method value is formed, while a pointer receiver retains the shared pointer. A nil pointer receiver may be called, but dereferencing it retains ordinary Go panic behavior.

The same methods may be declared outside the struct with an explicit receiver. This is an alternative source organization, not an extension-method mechanism or a different runtime type:

```ts
struct Counter {
  public value: int;
}

public function added(this: Counter, delta: int): Counter {
  this.value += delta;
  return this;
}

public function add(this: *Counter, delta: int): *Counter {
  this.value += delta;
  return this;
}
```

The first parameter must be named `this`; its declared type determines value versus pointer behavior. It is a receiver declaration, not a callable argument, so callers pass only the remaining parameters. The external form does not use the contextual `pointer function` modifier. Visibility defaults to `private`; `public` and `private` may be written before `function`. Nested and external declarations enter one method set, and duplicate names are rejected across both forms. An external receiver must be a native struct declared in the same Kinmokusei module; imported and Go types cannot be retroactively extended.

Two structs with identical fields remain different types. Equality and map-key use require every field to be Go-comparable. Direct or fixed-array recursive containment is rejected; pointer, slice, or map indirection makes recursive shapes finite. Struct fields, nested/external methods, nested structs, fixed arrays of structs, relative-module imports, pointer mutation, empty Go-interface arguments such as formatting calls, source navigation, rename, and document symbols are implemented.

Structs may declare unconstrained type parameters. Instantiations always supply
the complete argument list explicitly; inference belongs to function calls,
not type annotations or literals:

```ts
struct Box<T> {
  public value: T;

  public function get(): T { return this.value; }
  public pointer function set(value: T): void { this.value = value; }
}

function replace(box: *Box<string>, value: string): string {
  const previous = box.get();
  box.set(value);
  return previous;
}

const boxed: Box<int> = Box<int> { value: 42 };
```

Each parameter lowers to Go `any`. Fields, nested collection shapes, value and
pointer receiver signatures, method values, literals, pointers, generic
functions, and `Result` payloads substitute the selected arguments. Different
instantiations such as `Box<int>` and `Box<string>` are distinct types. Value
copying, shallow slice/map/reference sharing, comparability, map-key eligibility,
and recursive pointer indirection remain exactly the corresponding Go generic
struct behavior. Class references and native defined types may be arguments.
Generic structs work across relative imports and as exported generated-Go APIs.
Public struct fields carry JSON tags preserving their Kinmokusei names, so
generic structs can be passed directly to `encoding/json` without changing the
wire keys to exported Go capitalization. Non-public fields remain unexported.

Nested class and struct methods may declare their own type parameters:

```ts
struct Box<T> {
  public value: T;

  public function choose<U>(value: U): U { return value; }
  public pointer function update<U extends Integer>(value: T, marker: U): U {
    this.value = value;
    return marker;
  }
}
```

Calls support inference and angle- or bracket-shaped explicit/partial type
arguments on named, constructed, returned, chained, or indexed receivers, such
as `new Box<string>("value").choose<int>(1)`. Because Go does not permit a
method to declare type parameters, a generic instance method lowers to a typed
top-level helper whose first argument is the receiver. Public methods produce
public helpers such as `BoxChoose[U, T](*Box[T], U) U`; ordinary Kinmokusei calls retain
`box.choose(value)`. This lowering preserves value versus pointer receiver
behavior, single receiver evaluation, constraints, inheritance, and `super`.
Method type parameters retain their declaration identity when an inherited
method and a child class reuse the same name. Instantiating a receiver does not
instantiate the method's independent parameters. Likewise, method inference
cannot bind a type parameter belonging to the enclosing caller or receiver.
Bind a method as a callback with `const choose = box.choose<int>` or supply a
function annotation such as `const choose: (value: int) => int = box.choose`.
The method's constraints apply at binding. The callback captures the receiver
once. A struct value receiver is copied, while a pointer receiver or class
keeps its reference. Inherited methods and qualified `super` select the same
implementation as a direct call.

The type-qualified form `Box<string>.choose<int>` takes a `Box<string>` as its
first argument. Use a pointer type such as `(*Counter).add<int>` to select a
pointer method. Type arguments for the method can also come from a function
annotation or the arguments of a direct call. Generic methods are nonvirtual
and cannot fulfill interface method requirements.

External methods bind generic receiver parameters explicitly, for example
`function get<U>(this: Box<U>): U`; those parameters belong to the receiver and
do not make the method independently generic.

### Fixed arrays, slices, and conversion

Fixed arrays and slices are distinct and never implicitly convert. Assignment and parameter passing copy fixed arrays as Go does. An unannotated literal such as `[1, 2, 3]` is a slice; it becomes a fixed array only under an expected `[N]T` type.

Two- and three-index slicing use Go bounds and aliasing:

```ts
const view = values[low:high];
const limited = values[low:high:max];
```

Bounds are evaluated once. Statically known negative, reversed, or fixed-array-out-of-range bounds are diagnosed early. Dynamic violations retain Go panic behavior. String bounds are byte offsets.

On the development branch after v0.4.0, these operations also accept a type
parameter whose constraint has a common underlying collection shape. Indexing
supports slices, fixed arrays, array pointers, maps (including checked lookups),
and strings; slicing supports the same shapes except maps. A slice/string result
retains the operand's type parameter, while an array/array-pointer slice returns
`E[]`. Source class/interface identities and nullable element qualifiers survive
indexing and slicing. Fixed-array operands must be addressable to slice or write
an element; map elements are writable but not addressable, and strings are
read-only. Numeric constant map keys must be representable by the key type.

```ts
constraint Slice<E> = ~E[];
function first<E, S extends Slice<E>>(values: S): E { return values[0]; }
function tail<E, S extends Slice<E>>(values: S): S { return values[1:]; }
```

Indexing also accepts unions of different array lengths, slices, and array
pointers when every alternative has the identical element type. String terms
can join byte collections, but then indexing is read-only and not addressable.
An array alternative requires an addressable operand for writes; constant
indices must fit every array alternative. Map and non-map terms cannot mix.

```ts
constraint Sequence<E> = ~E[] | ~[2]E | ~*[3]E;
function head<E, S extends Sequence<E>>(values: S): E { return values[0]; }
constraint Text = ~bstring | ~byte[];
function suffix<T extends Text>(value: T): T { return value[1:]; }
```

Two-index slicing supports raw `bstring`/byte-slice unions and retains `T`.
Verified-text-only constraints check UTF-8 boundaries; mixed `string`/byte-slice
slicing is rejected because its result contract cannot be preserved uniformly.
Three-index slicing is forbidden whenever the constraint includes strings.
Other mixed shapes (such as array/slice unions) are not sliceable under the
Go 1.23 baseline. All alternatives and supplied type arguments must preserve
source element nullability; Go storage compatibility alone is insufficient.
Mixed-shape indexing does not imply the same constraint supports range,
append, copy, or slicing. Specify type arguments when inference cannot resolve
the dependent element from the union.

Explicit reverse conversion distinguishes copy and alias:

```ts
const copied: [3]int = copyArray[[3]int](values);
const viewed: *[3]int = viewArray[[3]int](values);
```

`copyArray` returns an independent array value. This is a shallow copy: class
references, maps, and slice elements still share their referenced storage.
`viewArray` shares the source's element slots. Both panic like Go when the
source's **length** is too short, even if its capacity is sufficient. Conversion
to `[0]T` always succeeds; conversion to `*[0]T` returns nil exactly when the
source slice is nil.

The source can be a slice-constrained type parameter, including named slice
unions and imported constraints with a common element type:

```ts
constraint Slice<E> = ~E[];
function pair<E, S extends Slice<E>>(values: S): [2]E {
  return copyArray[[2]E](values);
}
function pairView<E, S extends Slice<E>>(values: S): *[2]E {
  return viewArray[[2]E](values);
}
```

For a type parameter, `copyArray<A>` requires an array bound and
`viewArray<P>` requires a bound whose members are pointers to fixed arrays.
The bound may include different lengths. Concrete pointer targets are also
accepted by `viewArray`, while the array spelling still derives its pointer
type. Element types are invariant, including class identity and nested
nullable qualifiers. Indexing and reslicing preserve those source element
contracts. Ordinary operands execute
once; constant `len`/`cap` of a conversion retains Go's unevaluated-operand rules.

## Operators

### Precedence

Binary precedence is intentionally compatible with the existing expression grammar while grouping bitwise operators as Go does. From lowest to highest:

1. `||`
2. `&&`
3. equality operators
4. ordering operators
5. `+ - | ^`
6. `* / % << >> & &^`

All binary groups are left-associative. Therefore `a + b << c` means `a + (b << c)`, and `a | b + c` means `(a | b) + c`.

### Bitwise and shift

Integer types support binary `&`, `|`, `^`, `&^`, `<<`, and `>>`, plus unary complement `^`. They lower to the corresponding Go operations.

The language includes machine-width `int` and `uint`, fixed-width signed `int8`,
`int16`, `int32`, and `int64`, plus unsigned `uint16`, `uint32`, and `uint64`
alongside the identical `byte`/`uint8` spellings. They preserve Go's overflow
behavior for dynamic operations. Negative
unsigned constants and fixed-width out-of-range constants are rejected at the
source; signed/unsigned and different-width values require an explicit
conversion. Machine-width constant ranges and unsigned complements are checked
against the selected Go build target before generation.

- Typed bitwise operands must have identical types; defined type identity is preserved.
- An untyped integer constant may combine with a typed operand only when representable.
- Shift operands must be integers but need not share a type.
- A shift result always has the left operand's type.
- Negative constant shifts and Go's constant-shift implementation limit are diagnosed before generation.
- Dynamic negative shifts retain Go runtime panic behavior.
- Unary `&value` is address acquisition; binary `left & right` is bitwise AND.

### Compound assignment and increment/decrement

Supported update statements are `+=`, `-=`, `*=`, `/=`, `%=`, `&=`, `|=`, `^=`, `&^=`, `<<=`, `>>=`, `++`, and `--`.

- Updates are statements, never value-producing expressions.
- Targets may be identifiers, writable fields, assignable indexes, or pointer dereferences.
- Compound assignment lowers directly to Go so selectors and indexes are evaluated once.
- The corresponding binary operator and final assignment rules must both succeed.
- Strings support only `+=`; remainder and bitwise updates require integers.
- Numeric `++`/`--` also work for imported Go numeric types.
- Constants, methods, string indexes, and nonaddressable temporary fields/array indexes are rejected. Map indexes are writable.
- Fixed-width overflow, negative constant shifts, and constant integer zero divisors are source diagnostics.
- Dynamic integer zero divisors preserve Go panic behavior.

## Collections

Compiler built-ins map directly to Go:

```ts
const values = makeSlice[int](2, 4);
const extended = append(values, 3, 4);
const lower = min(3, 1, 2);
clear(values);
const copied = copy(values, extended);
const size = len(extended);
const capacity = cap(extended);

const lookup = makeMap[string, int]();
delete(lookup, "obsolete");

const [value, present] = lookup["key"];
let [nextValue, nextPresent] = lookup["next"];
[nextValue, nextPresent] = lookup["replacement"];
```

- `len`: strings, arrays, array pointers, slices, maps, and channels.
- `cap`: arrays, array pointers, slices, and channels.
- `len`/`cap` also accept type parameters when every type-set member supports
  the operation, even if the collection shapes differ. Calls on a type parameter
  remain nonconstant; `[3]T` is a fixed array, while `T extends ~[3]int` is not.
- Since v0.4.0, `len`/`cap` of a fixed array or array pointer retain
  typed `int` constant values when the operand contains no runtime calls or
  channel receives. Such operands are not evaluated, including pointer
  dereferences, indexing, and slice-to-array conversions. No user function is
  run at compile time. Uncalled arrow bodies and nested constant `len`/`cap`
  do not force evaluation. Go's call scan still sees calls/receives inside
  unsafe layout arguments, including through constant conversions, so an outer
  `len`/`cap` can remain nonconstant even though `Sizeof` itself is constant.
  Aliases preserve the resulting constant for bounds/size checks; taking its
  address is rejected. Nullable array pointers follow the same rules without
  establishing a non-null proof.
- `append`: returns the slice; it never silently reassigns the original variable.
- `copy`: returns the number of elements copied.
- `append`/`copy` accept type parameters with one common underlying slice type,
  including dependent element parameters and unions of distinct named slices.
  `append` retains its destination's type; different source/destination slice
  names are allowed when element types are identical. Copying or spread-append
  never widens element types: generic identity and nested source nullability
  must match. Individual appended class values may upcast to a base class,
  preserving virtual dispatch and identity. A byte-slice destination also
  accepts string-constrained source parameters (`...` for append), including
  bounds such as `~bstring | ~byte[]`. The operation transfers bytes from
  either alternative. Nil slices, overlapping storage, slice growth, and
  operand evaluation follow Go. The returned slice carries the new length
  after an append.
- `delete`: removes a map key; missing keys and nil maps are no-ops.
  Type parameters are accepted when all type-set members are maps with the
  same key type; value types may differ. Keys retain source class identity and
  nullability. Unions with incompatible source key nullability are rejected.
  Numeric constant keys must be representable, including through aliases.
  Toolchain caveat: Go 1.26/1.27's `vet` printf analyzer can panic on a valid
  `delete` over a common-key union with different map value types (also for
  handwritten Go). Compilation is unaffected. For such generated modules,
  run `go vet -printf=false ./...` and `go test -vet=off ./...` until that analyzer
  is fixed; the differential test applies this workaround only to this fixture.
- A two-name binding or reassignment from `map[key]` performs Go's checked
  lookup and yields `(value, present)`. Missing and nil maps produce the value
  type's zero value and `false`; a stored zero value produces `true`. The map
  and key expressions are each evaluated exactly once. This form accepts
  ordinary, generic, defined, and imported Go map types, but not arrays,
  slices, or strings.
- `clear`: zeroes every slice element or removes every map entry, including
  named Go collections; nil slices/maps remain safe exactly as in Go.
  Type parameters are accepted when every member is a slice or map, even with
  different element/key types or a mixture of slices and maps. Slice length and
  capacity are unchanged; only elements within the length are zeroed, and aliases
  observe the changes. Map clearing also removes NaN keys. These operations are
  available in generic functions and class methods and evaluate arguments once.
- `min`/`max`: require one or more operands of one ordered numeric or string
  type. Named Go ordered types, mixed typed/untyped numeric literals, NaN,
  signed zero, and left-to-right operand evaluation retain Go behavior.
  Since v0.4.0, all-constant operands produce a checked constant,
  preserving precision, numeric-kind promotion, explicit types, and rounding.
  The result can be reused in narrow assignments, indices, and collection sizes.
  Every operand must be representable in the common type, even one that would
  not be selected. Native named types and ordered type parameters retain their
  identities; type-parameter values remain nonconstant. Untyped nonconstant
  shifts inside these calls receive the peer operand's integer context, with
  left-operand overflow checked before generation. These built-ins are not
  short-circuiting and do not evaluate user functions at compile time.
- `makeSlice`/`makeMap`: typed allocation with static negative/capacity diagnostics and Go dynamic panic behavior. `makeSlice` evaluates length before capacity exactly once; generated code fixes this order independently of Go toolchain intrinsic lowering.
- `new<T>()` and `new[T]()` allocate the zero value of `T` and return `*T`, lowering
  to Go `new(T)`. The same zero-value checks as named results apply, including
  each alternative of a generic bound and fields and elements stored by value.
  Raw Go reference types may retain their nil zero values. Use `new Class(...)`
  to construct a class instance.
- `new(value)` copies the value into a fresh variable and returns its address.
  `new<T>(value)` and `new[T](value)` check the initializer in the context of
  type `T`. Supply a type when the initializer is untyped `nil` or `null`.
  Class references, slices, and other references retain their ordinary sharing
  semantics. The generated code supports Go 1.23.

Visible user declarations may shadow compiler built-ins. Generated names remain deterministic and do not confuse a user call with a built-in lowering.

### Range

```ts
for (const value of values) { consume(value); }
for (const [index, value] of values) { consumeAt(index, value); }
for (const [key, value] of lookup) { consumeEntry(key, value); }
for (const index of 5) { consume(index); } // 0 through 4
```

The single-binding form always binds the value, deliberately differing from the first Go range variable. Slice/array indexes are `int`; map keys keep their type; string indexes are UTF-8 byte offsets and values are `int32` code points. Invalid UTF-8 in raw `bstring` follows Go `RuneError` behavior; verified `string` contains no invalid encodings. Map order is unspecified. Range values are copies.

Range evaluates the source once, with Go's constant-length exception. For a
fixed array or pointer to a fixed array, `[i, _]` or a single `_` requests no
element reads. If `len(source)` is constant, the loop skips evaluation of
`source` in these forms. A named value binding, including an unused one,
requests element reads. A nil pointer to a nonempty array then panics before
the body executes. A source function call still runs once in either form.

Integer ranges require one binding (or `_`) and lower to Go integer range.
They yield zero through the bound minus one; zero and negative bounds do not
execute the body. The binding keeps the bound's integer type, including named
types; an untyped integer bound defaults to `int`. An annotation must match
that inferred type rather than converting the bound. Type parameters are
supported when their constraint has one underlying integer type, such as
`~int`. Bounds execute once even if the binding is unused; each iteration has
a fresh binding, including when captured by a closure. Positive constant bounds
can prove definite constructor field initialization.

Collection-shaped type parameters can also be ranged over:

```ts
constraint IntValues = ~int[];
function sum<S extends IntValues>(values: S): int {
  let total = 0;
  for (const value of values) { total += value; }
  return total;
}
```

Source constraints and imported Go constraints support a common underlying
slice, fixed array, pointer-to-array, map, string, or iterator-function type.
Channel constraints may combine bidirectional and receive-only channels with
the same element type. Incompatible element types, array lengths, collection
shapes, unrestricted type sets, and send-only channels are rejected. Embedded
Go constraints are intersected, not treated as a union of all their terms.
These checks retain the Go 1.23 range boundary on newer host toolchains.

Iteration retains the original source expression and Go evaluation semantics;
it does not copy a collection into an intermediate slice. Native class and
struct element identities, class virtual dispatch, fresh bindings, and inferred
editor types are preserved. A positive fixed-array constraint can prove definite
constructor initialization; slice, map, channel, and iterator constraints cannot
establish that guarantee from their type alone. Collection binding annotations
must match the iterated type; an annotation cannot silently perform a class
upcast that has no generated conversion.

Function iterators also lower directly to Go range. An iterator takes a single
`yield` callback and returns `void`; `yield` takes zero, one, or two parameters
and returns `boolean`. Neither function may be variadic or uninstantiated
generic. Imported `iter.Seq` / `iter.Seq2` values and bound class methods are
supported.

```ts
for (const value of sequence.iterate) { consume(value); }
for (const [index, value] of slices.All(items)) { consumeAt(index, value); }
for (const _ of ticks) { tick(); } // yield() => boolean, no yielded values
```

A one-value iterator requires one binding. A two-value iterator accepts a pair,
or one binding for the second yielded value, matching collection range. A
zero-value iterator requires an unannotated `_`. An annotation must match the
yielded type. Iterator expressions execute once, bindings are fresh on each
iteration, and `break`, `continue`, labels, `return`, and `defer` retain Go
range-function semantics. Yielding after `yield` returned false retains Go's
runtime panic. Iterators do not establish a nonempty-constructor proof.
Nullable iterators must be narrowed before use; member-nullability facts are
invalidated when an iterator starts, advances, and finishes.

### Type-parameter conversions

Inside a generic function, class, or method, `T(value)` converts to an in-scope
type parameter. The conversion must be valid for its entire constraint type
set, not just one possible instantiation. Calls use one argument, no spread,
and no extra type arguments. A closer value binding still shadows the type
parameter as a callable.

```ts
constraint Number = ~int8 | ~int64;
class Counter<T extends Number> {
  private value: T;
  constructor() { this.value = T(0); }
  public function add(value: int): T { this.value += T(value); return this.value; }
}
```

Constants must fit every possible target type. Integer constant bounds are
checked at source level; generated Go validation also enforces floating-point
and target-dependent constant rules. Conversion to a type parameter produces
a nonconstant value, preserving instantiated floating-point rounding. Numeric,
string/slice, slice/array, and identity conversions follow Go convertibility;
nullable values cannot bypass narrowing with a conversion.

## Variables and inference

- `const` cannot be reassigned; `let` can.
- Parameters and public boundaries require explicit types.
- Local inference is limited to Go-like cases: initialized locals, contextual untyped literals, multiple-result bindings, and generic call arguments.
- Return types and class/interface fields are explicit.
- The language should not introduce whole-program TypeScript-style inference.

```ts
const retryCount = 3;          // int
const ratio: float = 1;        // contextual float
let timeout: time.Duration = time.Second;
```

## Functions and arrows

Functions have explicit parameter and return types. Arrow functions support expression and block bodies, function-type annotations, callbacks, and Go function values. A block body with a non-void result must end in a terminating statement.
The checker examines the last nonempty statement even when an earlier
statement always returns. A valid `goto` transfers control. A `for` with no
condition, including `for { ... }`, terminates the block if no `break` targets
that loop. An explicit `true` condition still requires a return after the loop.

Callable result lists may contain two or more ordinary value types. A matching
multiple-result call can be forwarded directly, or each value can be supplied
in a comma-separated return:

```typescript
import go strings from "strings";
function cut(text: string): (string, string, boolean) {
  return strings.Cut(text, ":");
}
function pair(value: int): (int, string) {
  return value, "label";
}
const split: (text: string) => (string, string, boolean) =
  (text) => strings.Cut(text, ":");
```

This is a callable result list, not a storable tuple. Destructuring consumes
its values. Counts, nullable qualifiers and per-element types are checked;
direct forwarding cannot insert a class upcast for an individual result.
Arrow result lists can also be inferred from a forwarded call or an explicit
return list. Block inference takes the first return's result types (defaulting
untyped literals) and checks subsequent returns against them. It does not widen
incompatible branches or guess a type for nil/null; use an explicit annotation
when those types cannot be established. For example:

```typescript
const pair = (value: int) => { return value, "label"; };
const split = (text: string) => strings.Cut(text, ":");
```

Each explicit return expression is checked in its result slot's type context,
including numeric representability and class upcasts. A result-list call cannot
be mixed with other expressions in that list. Returns through try/catch/finally
evaluate all values before executing finally. A return or throw in finally
replaces the pending return. Typed result payloads preserve nil interfaces,
numeric widths and generic type identity. Getters still return one property value.
`void`, `Result<T>` and `Task<T>` cannot be elements of a result list.

A multiple-result call can also supply all arguments to a function,
method or variadic callable, following Go's sole-argument rule:

```typescript
function inputs(): (string, int) { return "hi", 2; }
function repeat(text: string, count: int): string {
  return strings.Repeat(text, count);
}
const repeated = repeat(inputs());
```

The inner call executes once. Its result count and types must match the outer
call; variadic parameters consume any remaining results. This cannot be mixed
with other arguments or a spread marker. Per-value class upcasts require
destructuring before the call. Result effects still require explicit handling.
Generic source and Go functions infer type arguments from the returned values;
explicit type arguments are also supported, including variadic functions.
Native generic functions also infer from callback result lists: for a parameter
`produce: () => (T, U)`, passing a function returning `(int, string)` infers
`T = int` and `U = string`. This applies to direct arrows, generic methods and
partially explicit type arguments; conflicting results remain errors.
Named function types also participate: a value of
`type Pair = distinct () => (int, string)` can supply the same inference to an
unnamed callback parameter. Conversely, an ordinary function or arrow can infer
the arguments of `type Pair<T, U> = distinct () => (T, U)` when used as a
parameter type. This does not make two different distinct function types
assignable, erase nullable qualifiers, or turn a `Result<T>` effect into an
ordinary value.
The same named/unnamed inference applies to slices, fixed arrays, maps,
pointers and channels. For example, `first<T>(values: T[]): T` can infer `int`
from a `distinct int[]` argument, including named slices imported from Go.
Argument compatibility still checks nominal identity, array length, channel
direction and nullable elements; inference does not insert a type conversion.
A caller's type parameter constrained to a common slice, array, map or
receive-capable channel shape can supply these types too. For example,
`function forward<E, S extends Slice<E>>(values: S): E { return first(values); }`
works with `constraint Slice<E> = ~E[]`. The inferred element remains the
caller's `E`; an ambiguous bound such as `~int[] | ~string[]` does not supply
a single element type.
Concrete native class elements are supported at this boundary as well:
`constraint Items = ~Item[]` permits forwarding an `S extends Items` value to
an `Item[]` parameter. Collections remain invariant: a `Child[]` cannot become
an `Item[]`, nor can nullable and non-nullable element contracts be exchanged.
Generic instance methods also support expansion, evaluating the receiver before
the producer exactly once. Deferred calls capture both at registration time.
The built-ins `append`, `copy`, `delete`, `min`, `max`, and `complex` also support
expansion. For example, `complex(parts())` accepts a function returning two
matching floating-point values; typed integers are not implicitly converted.
Other built-ins still require destructuring first. A `go` expression captures
the callee/receiver and the producer's values before starting its Task, just as
it captures ordinary arguments; this also applies to generic calls.

Value-only built-ins such as `min`, `complex`, and `append` require their result
to be used, or explicitly discarded with `_ = min(values());`. They cannot be
used directly as `go` or `defer` statements. This restriction also applies when
their arguments come from a multiple-result call. Side-effect operations such
as `copy`, `delete`, `clear`, and `closeGoChannel` remain valid statements.
Type conversions follow the same result-use rule: `int(value);` is invalid,
while `_ = int(value);` explicitly discards the converted value. Conversions
are not callable operations for `go` or `defer`; ordinary functions returning
values remain usable as statements.

```ts
const add = (left: int, right: int): int => left + right;
const checked = (value: int): int => { return value; };
```

Rest parameters use TypeScript-shaped slice annotations and lower directly to
Go variadics. The rest parameter must be final. Inside the declaration it is a
slice; calls may pass zero or more individual elements or expand one final
slice. The same rule applies to functions, methods, interface methods, arrows,
function types, and constructors.

```ts
function sum(prefix: int, ...values: int[]): int {
  let total = prefix;
  for (const value of values) { total += value; }
  return total;
}

const direct = sum(10, 1, 2);
const values = [3, 4];
const expanded = sum(10, values...);
```

Top-level functions may declare unconstrained type parameters. Calls infer type
arguments from their ordinary arguments, or provide a leading partial or full
list with either TypeScript-shaped angle brackets or Go-shaped square brackets:

```ts
function identity<T>(value: T): T { return value; }
function second<T, U>(left: T, right: U): U { return right; }

const inferred = identity("onsen");
const explicit = identity<string>(inferred);
const goShaped = identity[string](explicit);
const partial = second<int>(1, goShaped);
```

Each native type parameter lowers to a Go `any` parameter. Repeated uses must
infer the same type, every uninferred parameter must be supplied explicitly,
and an uninstantiated generic function cannot be stored as a function value.
Type parameters are scoped to the declaration and may appear recursively in
slices, fixed arrays, pointers, maps, function types, structural objects,
channels, and result signatures. Generic receiver parameters on external
methods are receiver binders rather than independently callable method type
parameters. Native generic classes, structs, interfaces, and defined types are
implemented; generic defined map keys infer `comparable` where required.
Inference also descends through instantiated native classes, structs, and
interfaces, including when nested in collections or pointers. For a derived
class argument, it uses the declared ancestor's type arguments; reordered or
fixed base arguments need not match the child's parameter list. Calls insert
the same nil- and identity-preserving class upcast used by ordinary typed
arguments, without evaluating the argument again. Unrelated nominal types do
not become compatible through inference.

Numeric constant arguments retain their actual value during generic inference
and are checked for representability in the inferred or explicit parameter
type. For a direct parameter `T`, typed arguments (and their constraints) are
processed before untyped numeric constants, independent of argument order:
`pick(1.25, valueFloat32)` can infer `T = float32`. If only untyped numeric
constants determine `T`, their combined kind supplies the default type;
`pick(1, 2.5)` infers `float64`, and `pick(1.5, 2i)` infers `complex128`.
Explicit `keep<byte>(255)` is valid, while `keep<byte>(256)` and
`keep<int>(1.5)` are rejected. This also applies to generic methods, variadics,
and imported Go generic calls. Typed numeric arguments still cannot silently
change width, and immutable bindings lowered as Go variables remain typed.

Multiple Go results are locally destructured:

```ts
let [value, err] = strconv.Atoi(text);
[value, err] = strconv.Atoi(other);
```

Multiple assignment to existing variables also performs derived-to-base class
conversions, including nullable and generic classes. The producer is evaluated
once before any target is updated. This also works with checked map lookups and
channel receives, blank targets, and assignments in a `for` update clause.

Multi-values are not first-class values and cannot silently discard `error`.

## Labels and explicit control transfer

Labels are scoped to one function or method. `break label` may target an
enclosing loop, switch, or select; `continue label` must target an enclosing
loop. `goto label` supports forward and backward transfers. Jumps into nested
blocks, over local declarations, or across lowered `try`/`catch`/`finally`
boundaries are rejected before lowering and generated Go validation remains a
second check. Duplicate, undefined, unused, non-enclosing, and wrong-kind
labels are diagnosed at their Kinmokusei source locations. Nullable flow facts
are conservatively cleared at arbitrary transfers.

```ts
function advance(limit: int): int {
  let value = 0;
  goto check;
  next: value++;
  check: if (value < limit) { goto next; }
  return value;
}
```

## Result and error propagation

`Result<T>` is an explicit function or method return effect. It is not a
storable runtime wrapper: `Result<T>` cannot be used for variables, parameters,
fields, collection elements, or nested results. This keeps the generated Go API
direct and predictable:

```ts
import go strconv from "strconv";
import go errors from "errors";

function parse(text: string): Result<int> {
  const value = strconv.Atoi(text)?;
  if (value < 0) { return fail(errors.New("negative value")); }
  return ok(value);
}

function double(text: string): Result<int> {
  const value = parse(text)?;
  return ok(value * 2);
}
```

`Result<T>` lowers to `(T, error)` and `Result<void>` lowers to one `error`.
`ok(value)` returns the success value and a nil error; `ok()` is the
`Result<void>` form. `fail(error)` returns the value type's zero value and the
error. Returning another Kinmokusei result with the identical type forwards it
directly.

Postfix `?` accepts a Kinmokusei `Result<T>`, a direct Go `(T, error)` operation, or
a single Go `error`. It evaluates the operation once and immediately returns a
non-nil error from the enclosing Result function. A non-void result must be the
initializer of one variable; a void result may be an expression statement.
`?` is not accepted in a nested expression or a `for` initializer, so its
control-flow boundary remains visible.

Raw Go multiple-result expressions never convert implicitly. For example,
`return strconv.Atoi(text);` is rejected in a `Result<int>` function; use
`const value = strconv.Atoi(text)?; return ok(value);`. Explicit split binding
remains available when the caller wants to inspect the `error` without
propagating it:

```ts
const [value, err] = strconv.Atoi(text);
const [cleanupErr] = cleanup();
```

This is direct multiple-result binding, not object destructuring. A real object
is generated only when the called API actually returns an object.

`match (operation())` can consume a `Result<T>` with `case ok(pattern)` and
`case fail(pattern)`. The subject is evaluated once, and the Go `error` slot
determines the outcome before the payload is inspected. For `Result<void>`,
the success pattern is `ok()`. Both outcomes require full unguarded coverage.
`fail(_)` explicitly discards the error. A named error must be read in its
guard or arm expression, just as with a named error from a split binding.

Since v0.4.0, named local error bindings populated by a source
Result split must be read somewhere in source code. An unused error is a
compile error; generated Go unused-variable cleanup does not count as handling.
Checking, returning, passing, or explicitly discarding the error counts as use.
This is binding-level validation, not path-sensitive recovery or per-write
analysis. It does not follow aliases or prove that closures reading an error
are invoked. Raw imported Go errors retain their existing policy.

Explicit discard remains available: `const [value, _] = operation()` keeps
the success value, while local `const _ = operation()`, `let _ = operation()`,
and `_ = operation()` discard all results. These forms evaluate the expression
once without declaring a local named `_`, and preserve side effects and panics.
`const _ = operation()?` discards success but propagates failure. Type annotations
on blank bindings still require assignment compatibility. `Task` cannot be
discarded; it still requires `await` or `detach`.

Since v0.4.0, a function returning Result is an ordinary function
value: `(text: string) => Result<int>` can be a variable, callback parameter,
field, collection/channel element, or another function's success payload.
Only the Result itself is non-storable. Aliases and native defined function
types, including generic instantiations, retain this source return effect and
their nominal identity. Result success nullability remains part of the source
function contract even when Go signatures have the same representation.

Result arrows require an explicit result annotation or a matching function
context. An expression body follows the same checking and lowering rules as
an explicit return in a block body. It can construct `ok(...)` or `fail(...)`,
forward the same Result type, or select a Result in an exhaustive match. Each
arrow resolves its own Result contract. Calls through function values have the
same handling requirements as declared Result functions.

An explicit function annotation can establish a Result contract for an
ABI-compatible Go function, for example
`const parse: (text: string) => Result<int> = strconv.Atoi;`. Calling `parse`
then has the source return effect. No wrapper is introduced: forwarding keeps
both Go results exactly, including a nonzero value returned alongside an error.
Source Result functions also pass to compatible Go callbacks directly. Function
types inferred from imported Go APIs remain Go signatures; annotate a returned
callback explicitly to establish its Result contract.

## Typed exceptions

`try` is reserved for exception handling rather than Result propagation:

```ts
let outcome = "";
try {
  if (invalid) { throw errors.New("invalid input"); }
  outcome = "accepted";
} catch (err: error) {
  outcome = err.Error();
} finally {
  audit(outcome);
}
return outcome;
```

`Exception` is the built-in structured exception root. It has a public
`message: bstring`, implements Go's `error` contract, and can be extended by
application exception classes. A class may also opt into typed throwing and
catching directly with `implements error`. `throw` accepts any `error` value;
the root `Exception` catch also handles such values by preserving their error
message in a structured exception, including across generated package
boundaries.

Catch clauses are tested in source order, so specific exception classes should
precede their base classes or the generic `error` catch. The checker rejects a
duplicate catch or a derived/specific catch already covered by an earlier base,
`Exception`, or `error` catch. Each catch binding has its declared immutable
block-local type; `_` discards it:

```ts
class NotFoundException extends Exception {
  constructor(message: string) { super(message); }
}

try {
  const user = repository.require(id);
  return response.ok(user);
} catch (err: NotFoundException) {
  return response.notFound(err.message);
} catch (err: Exception) {
  return response.internalError();
} finally {
  repository.close();
}
```

Inside a catch block, bare `throw;` rethrows the currently handled exception
without changing its concrete type. It remains available through nested blocks
and nested exception statements in that catch, but not through a nested
function or arrow-function boundary.

`finally` runs after normal completion, a caught or re-thrown Kinmokusei
exception, a `return` from `try` or `catch`, and an ordinary Go/runtime panic. A
`return` in `finally` replaces an earlier return or exception, matching the
usual structured-exception rule. Branches targeting a loop or switch outside
the exception boundary remain rejected; loops and arrow functions wholly
contained in the block retain their local control flow.

Catch handles only values carrying the structural
`KinmokuseiExceptionError() error` marker. Bounds panics, ordinary explicit Go
panics, and FFI panics continue unwinding after `finally`. Generated `throw`
values carry this marker, so independently generated packages can interoperate
without importing a compiler runtime. A Go type opts into catch behavior only
by implementing that explicit marker.

Source `defer` is function-scoped, including inside `try`, `catch` and
`finally`. The callee and arguments are saved at registration; all defers owned
by one function run in reverse registration order after its final `finally`
has completed. A nested function/arrow owns separate registrations. Synthetic
Go functions used for exception handling do not shorten a source defer's
lifetime. Ordinary `panic` values (including legacy `panic(nil)`) and Goexit
retain Go unwinding behavior.

Publishable Go output exposes `Exception`, `NewException`, generated exception
classes and constructors, their `Error()` methods, and the ordinary public class
upcast/downcast helpers. Exception transport and return-unwinding helpers remain
package-private, and generated output has no compiler-runtime dependency.

## Value switches

An ordinary switch compares one value against case expressions.

| Form | Case syntax | At the end of a case body |
| --- | --- | --- |
| Go-style switch | `case value { ... }`, `default { ... }` | Exit the switch. A final explicit `fallthrough;` in a non-final case enters the next body. |
| TS-style switch | `case value: ...`, `default: ...` | Enter the next body, if present. Use `break` to exit the switch. |

The subject is evaluated exactly once. Case expressions are evaluated in source
order only until a match is found. Use the same clause form across the switch.
Both forms give each body its own local scope. A block after a colon, as in
`case value: { ... }`, follows the TS-style rule.
Fallthrough enters the next clause without evaluating its case expressions,
including when it enters or leaves a non-final `default`. `break` exits the
switch. One or more labels may precede the final `fallthrough`. The usual
`goto` scope and declaration rules apply. Trailing empty statements (`;`)
are ignored, but even an empty block (`{}`) counts as a statement.
Explicit `fallthrough` is rejected in the final case, nested blocks,
`if`, type switches, and `select`. The subject
and every case must be comparable under the same rules as generated Go.
Duplicate constant cases, incompatible values, non-comparable types, and
multiple defaults are source errors. Class cases compare explicit reference
identity because classes currently lower to pointers; fixed arrays compare by
value when their element type is comparable.

## Classes and interfaces

Classes are reference types. Visibility, constructor fields, instance/static methods, and explicit interface implementation lower to Go structs, constructors, methods, functions, and conformance checks.

Instance fields also accept `field: Type = expression;`. Expressions run once
per construction in field declaration order, after the base constructor and
before constructor-field parameter assignments and the current constructor body.
They resolve in module/class-type-parameter scope, without `this`, `super`, or
constructor parameters. See [field initialization rules](oop-design.md#instance-field-initializers)
for ordering, isolation, and definite initialization requirements.

Static methods lower to package functions because Go has no type-level methods.
A public static method such as `Meter.create` is exposed to Go consumers as the
idiomatic `MeterCreate`; its parameters and results, including `Result<T>` as
`(T, error)`, remain unchanged. Private and protected static methods lower to
unexported implementation functions, so publishing generated Go does not widen
Kinmokusei visibility. All generated package-level names participate in the
same collision diagnostics before code generation.

```ts
interface Reader {
  function read(index: int): string;
}

class Text implements Reader {
  constructor(private value: string) {}
  public function read(index: int): string { return this.value; }
}
```

Classes may declare type parameters and must be instantiated explicitly in
type positions and `new` expressions. Fields, constructor parameters, instance
methods, method values, nested generic shapes, and implemented generic
interfaces substitute the selected arguments:

```ts
interface ValueReader<T> {
  function read(): T;
}

class Box<T> implements ValueReader<T> {
  constructor(public value: T) {}
  public function read(): T { return this.value; }
  public function set(value: T): void { this.value = value; }
}

const box: Box<string> = new Box<string>("onsen");
const reader: ValueReader<string> = box;
```

Each class parameter lowers to a Go type parameter, and each class value
remains one Go pointer. Consequently assignment preserves reference identity,
while different instantiations such as `Box<int>` and `Box<string>` remain
different static types. `T extends comparable` is available when the class
needs that constraint. Generated constructors and methods form ordinary public
generic Go APIs, and generic classes work across relative imports. Generic
class static methods use the class parameters as function type parameters.
Calls may infer them from arguments or supply them explicitly, and the
generated public API is an ordinary generic Go function. Generic class
inheritance substitutes the selected base arguments through inherited state,
constructors, methods, and interface contracts. A base may use the child type
parameters directly, remap them, or fix some arguments concretely, and the
substitution continues through multi-level hierarchies:

```ts
class Base<T> {
  constructor(protected value: T) {}
  public function get(): T { return this.value; }
}

class Middle<A, B> extends Base<B> {
  constructor(value: B) { super(value); }
}

class Leaf<X> extends Middle<int, X> {
  constructor(value: X) { super(value); }
}

const value: string = new Leaf<string>("onsen").get();
```

Generic inheritance, `virtual`/`override`/`final`, construction-phase-safe
dispatch, implicit upcasts, checked/forced downcasts, and the corresponding
public generic Go APIs are supported. Dispatch lowers to a typed generic Go
interface for each virtual owner, preserving substituted parameters, results,
`super` selection, method values, and ordinary external Go calls. Downcasts use
typed projection interfaces, so an intermediate generic target can safely
recover its embedded view from a deeper generic descendant. Every projected
type argument must match; an incompatible instantiation returns `false` for
`as?` and panics for `as!`.

Public class fields, including constructor fields and inherited generic state,
carry JSON tags preserving their source names. Private and protected fields and
the generated identity/dispatch state are not serialized. Decode into an
instance created by its constructor; JSON updates the public field view while
the dynamic root, virtual targets, and private invariants remain intact.
Automatic `encoding/json` allocation does not run constructors and therefore is
not the default class-decoding path. A class can take control of allocation-time
initialization or its wire format by defining
`public function unmarshalJSON(data: byte[]): error`.

Native interfaces may declare unconstrained type parameters and must be fully
instantiated wherever they are used. Type parameters may appear recursively in
method parameters and results, including collection, function, native generic
struct, and `Result<T>` positions. An implementing class names each explicit
instantiation, and its public instance methods are checked after substituting
the declared type arguments:

```ts
interface Transformer<T, U> {
  function transform(value: T): U;
}

class Length implements Transformer<string, int> {
  public function transform(value: string): int { return len(value); }
}

function apply<T, U>(transformer: Transformer<T, U>, value: T): U {
  return transformer.transform(value);
}
```

Different instantiations such as `Transformer<string, int>` and
`Transformer<int, int>` retain distinct static identities. A class may name
multiple instantiations when one method set satisfies all of them. Generated Go
uses ordinary generic interfaces with `any` parameters, so interface dispatch,
identity, comparability, method values, and public package use follow the same
Go behavior.

Single class inheritance is explicit. `extends` reuses base state and methods,
only `virtual` methods dynamically dispatch, replacements require `override`,
and `super(...)`/`super.method()` statically select the immediate base. Derived
references implicitly upcast through nil-preserving generated helpers, so nil
behavior and repeated-upcast identity remain stable. A base reference uses
`as? Derived` for a checked `(Derived, boolean)` downcast and `as! Derived` for
a panic-on-failure downcast. Both preserve derived identity, accept deeper
descendants when targeting an intermediate class, and evaluate the source
once. Generic conversions preserve the exact instantiated ancestor and target
types.
`protected` members are limited to their declaring class and descendants.
`final class` prevents further inheritance, while `final override` closes an
existing virtual method slot. Ordinary nonvirtual methods are already closed
and therefore do not accept a redundant `final` modifier. This is not a
JavaScript prototype model.

The generated Go package exposes `UpcastDerivedToBase`,
`DowncastBaseToDerived`, and `MustDowncastBaseToDerived` functions for every
declared ancestor relationship. Exported virtual method names are dispatch
entry points, so calls and method values obtained through a base pointer retain
Kinmokusei virtual semantics even in an importing Go package. `super` uses a
separate unexported direct-implementation slot.

## Go interface assertions and type switches

Unchecked assertions panic on failure; checked assertions return value plus `boolean`:

```ts
const forced = value as! *strings.Reader;
const [reader, ok] = value as? *strings.Reader;
```

Type-switch cases explicitly state the case-local static type and support `nil` and `default`.
A typed case or a bound default selects a type switch. A single concrete
case narrows its binding. A grouped case, a named nil case and a bound
default retain the subject's static interface type. Use `default const rest`
or `default let rest` without an `as` annotation. The subject is evaluated
once and each binding is local to its clause. A write to a mutable binding
leaves the original variable unchanged, even if the binding is never read.
Mixing type bindings and ordinary value cases is rejected. A switch containing
only value expressions, `nil`, or an unbound `default` remains a value switch.

## Concurrency primitives

Low-level Go channel interop is implemented:

```ts
const channel = goChannel[int](1);
channel <- 42;
const [value, open] = <-channel;
closeGoChannel(channel);
```

Directional `GoChannel<T>`, `GoSendChannel<T>`, and `GoReceiveChannel<T>` types preserve Go direction rules. `select`, channel range and raw `go` call statements lower directly to Go. `defer` retains Go's function lifetime, including when exception lowering introduces intermediate functions.

Structured task expressions retain a result:

```ts
const task: Task<User> = go loadUser(id);
const user: User = await task;

const checked: Task<Result<User>> = go loadChecked(id);
const checkedUser: User = await checked?;

detach go refreshCache();
```

`Task<T>` is a non-escaping local capability. It cannot be copied, reassigned,
captured by a closure, stored in a field/container/global, or exposed through a
function or method signature. Every task binding must be consumed exactly once
with `await` or `detach` on every continuing path. `go f();` remains the raw Go
statement form; `go f()` in an expression creates a tracked task.

The callee and arguments are evaluated once, in source order, before the worker
goroutine starts. A panic in the worker is contained until `await`, which
re-panics in the awaiting goroutine. `detach` explicitly discards a result; a
detached panic is re-raised in its waiter goroutine and remains process-fatal as
ordinary unhandled Go goroutine panics are. Context values are passed explicitly
today. Automatic request-context inheritance and cancellation propagation remain
future runtime work.

## C ABI exports

Ordinary functions use the Go ABI. Explicit exports use a checked stable gateway:

```ts
function add(left: int32, right: int32): int32 {
  return left + right;
}

const sub = (left: int32, right: int32): int32 => left - right;
export c("kinmokusei_add", "kinmokusei_sub") {add, sub};
```

The symbol and target lists pair by position and must have equal lengths.
Targets may be top-level functions or top-level `const` arrows whose return
types are explicit. Both lists accept multiline formatting and trailing
commas. The single-function inline form
`export c("kinmokusei_add") function add(...): int32 { ... }` remains valid.

The outgoing boundary accepts `boolean`, fixed-width scalar parameters (`byte`/`uint8`, `int8`, `int16`, `int32`, `int64`, `uint16`, `uint32`, `uint64`, `float32`, and float aliases), fixed-width native integer enums, and those results plus `void`. Enum parameters and results use their ultimate fixed-width integer representation in the C header and manifest transport fields while remaining the named enum inside generated Go. v0.4.12 adds semantic type contracts and exact enum member values to outgoing manifest schema 2; compatibility checking detects renumbered/removed members and boolean/integer/enum semantic changes even with the same transport. Legacy schema 1 baselines must be regenerated from their original sources. Unknown representable values pass through without implicit validation. Booleans use a stable `uint8_t` transport: zero is false, any nonzero input is true, and outputs are normalized to zero or one. Machine-width `int`/`uint` and enums based on them, strings, collections, objects, classes, interfaces, pointers, and `error` are rejected.

Generated C functions return an `int32_t` status and write values through a final out parameter. Status `0` is success, `1` is a contained panic, and `2` is an invalid argument such as a null out pointer. Symbols are explicit ASCII identifiers and are checked for duplication and generated-name collisions.

## Error and null direction

The low-level interop boundary exposes Go multiple results and raw `error`.
`Result<T>` and postfix `?` provide an explicit higher-level propagation path
without silently converting raw values. Typed exceptions are a separate,
visible `throw` plus `try`/`catch`/`finally` mechanism.
Nil-backed nullable references, direct-assignment-sensitive local flow rules,
structured joins, declaration-identity local escape/capture invalidation, and
definite constructor initialization for non-null reference fields are
implemented. Stable member facts and direct boolean/integer/string plus
`append`/`makeSlice` constructor proofs are implemented. Those proofs propagate
through local, `for`-initializer, same-file global, and explicitly imported
`const` chains; mutable/dynamic bindings are deliberately not treated as
proofs. A direct guarded branch such as `if (len(values) > 0) { for (... of
values) { ... } }` proves the first range nonempty; the empty branch must still
initialize the field or terminate. Reversed comparisons, equality/inequality,
and negation use the same nonnegative-length reasoning. A terminating guard
such as `if (len(values) === 0) { throw new Exception("empty"); }` also proves
the immediately following matching range nonempty. Side-effect-free `&&` and
`||` conditions combine true- and false-branch facts: conjunction requires both
operands on its true path, disjunction requires both operands on its false path,
and facts shared by every alternative path are retained. This can prove more
than one collection nonempty. The proof also reaches both sides of an
immediately nested condition when evaluating that condition cannot mutate the
collection; length facts established by the nested condition are combined with
the outer facts. Local `const` and `let` declarations with side-effect-free
initializers may intervene before the range or nested condition. Literals,
identifier reads, unary/binary expressions over those values, and built-in
`len` of a tracked identifier preserve existing facts; a shadowing declaration
does not acquire the outer declaration's proof. Calls to user functions,
assignments, and other intervening statements discard the facts.
A mismatched source, effectful compound or nested guard,
nonterminal guard, or channel range is deliberately not
accepted as a proof. A `switch (len(collection))` supplies the same first-range
proof to a case only when every listed constant is positive. If an explicit
case covers zero, its default branch is also known to be positive because
lengths cannot be negative. Fallthrough into either branch discards the proof,
since it bypasses that branch's case condition. An effectful case expression
also discards every switch proof because it could mutate the collection after
the switch subject was evaluated. The same side-effect-free declaration rule
applies inside switch cases and after terminating empty guards.
Broader relational cardinality flow remains
future work.

## Nullable references

`T | null` marks a nil-backed reference as explicitly nullable. The dedicated
`null` literal belongs to this language-level type system; existing `nil`
remains the raw Go interop literal. They do not assign to one another
implicitly.

```ts
class User { constructor(public name: string) {} }

function maybeUser(present: boolean): User | null {
  if (present) { return new User("onsen"); }
  return null;
}

function displayName(present: boolean): string {
  const user = maybeUser(present);
  if (user === null) { return "missing"; }
  return user.name;
}
```

The initial representation is intentionally allocation-free: `T | null`
lowers to the same Go pointer/interface/slice/map/channel or other nil-capable
type as `T`. Scalars, fixed arrays, structural value objects, `void`, and
`Result` itself cannot be nullable because they have no suitable nil
representation. Nullable types may appear inside `Result`, maps, object fields,
and other representable type positions.

Member access, calls, indexing, slicing, pointer operators, and channel
operations require a prior non-null proof. Direct equality/inequality
comparisons with `null` narrow immutable locals and stable mutable locals or
parameters in the proven branch.
An equality guard whose null branch definitely returns also narrows the
remaining statements; the inverse form works when the else branch definitely
returns. Comparisons work with `null` on either side.

A mutable local or parameter now keeps its declared nullable type separately
from its flow-observed type. Direct assignment of `null` or a maybe-null value
invalidates a non-null fact at that statement; direct assignment of a proven
non-null value establishes a new fact. `if` branches retain only facts shared by
all reachable continuing paths, and value/type switches and `select` use the
same conservative join. Loop headers iterate entry, fallthrough, and `continue`
backedges to a stable nullable state; `break` states feed the loop exit instead.
Terminal paths do not let unreachable later assignments overwrite the state
that actually reaches a backedge or exit.

Escape invalidation is keyed by declaration identity and starts at the source
expression that creates the escape. Taking `&local` invalidates later facts for
that local, and creating an arrow that can mutate an outer local invalidates
later facts for that exact captured declaration. Safe accesses before the
address or arrow expression remain valid, and writes to a shadowing declaration
do not affect the outer fact. Nested arrows propagate mutable captures to the
declaration they can reach. A read-only arrow does not invalidate the caller's
fact, but its body does not inherit a temporary mutable narrowing from the
creation site because it may execute later.

An address of a nullable slot preserves the slot type through dereference, so
`*pointer = null` is checked against `T | null`, matching the generated Go
pointer-to-slot representation. After an address escapes, later direct checks
cannot promote the mutable slot; bind a fresh `const` snapshot when a stable
fact is needed.

Direct class-field paths also carry nullable flow facts. A check such as
`holder.user !== null` narrows repeated access through that exact receiver and
field path, including `this` and nested non-null class fields. Direct non-null
field assignment establishes a fact, and structured joins retain it only when
every continuing path agrees. Because class fields are direct storage rather
than overridable getters, repeated reads are stable until an observable
mutation boundary. Any possibly aliased class-field write, receiver
reassignment, address-taking, closure with possible member mutation, or call
with unknown effects invalidates the reachable fact. A later check or non-null
assignment can establish it again. Go fields and structural object properties
are not included in this class-field rule. Precise call-in-place closure effects
and broader alias precision remain future work.

### Target flow-sensitive nullable analysis

The implemented direct-local transfer and structured joins above are the first
path-sensitive step, not the final usability model. The target checker keeps a
variable's declared type fixed while maintaining a separate nullable flow state
at each control-flow point. A declaration such as `let user: User | null`
therefore always accepts both members of its declared type, while a proven
program point may observe `user` as non-null for member access.

The target transfer rules are:

- A comparison with `null` splits the true and false control-flow edges into
  the corresponding null and non-null states.
- Assignment of a non-null expression establishes a non-null state. Assignment
  of `null` establishes a null state, and assignment of an expression that may
  be null restores the maybe-null state. Assignability is always checked
  against the declared type, not the temporary flow state.
- A control-flow join retains non-null only when every reachable incoming edge
  proves non-null. Early return, exhaustive branches, `switch`, `select`, and
  loops participate in the same reachability model; loops are solved to a
  stable fixed point rather than trusting one iteration.
- Direct local writes invalidate only facts that can reach the write. A later
  check or definitely non-null assignment may establish a new fact.
- Address-taking, mutable capture by a nested function, escaping aliases, and
  concurrent mutation prevent a fact from being used across the possible
  write. A future explicit call-in-place contract may preserve facts for
  non-escaping synchronous callbacks, but ordinary unknown calls must not be
  guessed safe when they can reach mutable storage.
- Direct Kinmokusei class fields may be promoted because they have no custom
  getter or override hook, but all possibly aliased field writes and unknown
  effect boundaries conservatively invalidate them. Future properties or
  overridable accessors require a stronger stability contract; otherwise code
  takes an explicit local snapshot.

For example, the final model accepts the first access and rejects the access
after the write without weakening null safety:

```ts
let user: User | null = findUser();
if (user !== null) {
  use(user.name); // proven non-null here
  user = null;
  use(user.name); // error: the assignment invalidated the proof
}
```

When storage is not promotable, the standard recovery is a snapshot whose
identity cannot change:

```ts
const snapshot = this.currentUser;
if (snapshot !== null) {
  use(snapshot.name);
}
```

Diagnostics should identify the write, capture, alias, or control-flow join
that invalidated a proof and suggest either a new null check or a `const`
snapshot. This analysis changes only compile-time acceptance and diagnostics;
`T | null` keeps its existing allocation-free Go representation.

Separately declared class fields whose non-null type has a nil-backed Go
representation must be initialized by their constructor. Constructor parameter
fields are initialized automatically. For ordinary fields, direct `this.field`
assignments in straight-line code, nested blocks, every arm of an `if/else`,
every completing value/type-switch case, and every completing `select` case
establish definite initialization. A switch without `default` also includes
the unmatched path; a `break` contributes the fields initialized before it,
and unreachable assignments after a terminal statement do not count. A
nonempty `select` has no unmatched path, but every communication/default case
that can complete must initialize the field. Assignment in a loop alone is not
a proof when the loop may execute zero times. Conditionless loops and
compile-time-true boolean expressions are recognized as guaranteed to enter.
The constant evaluator covers boolean negation and logical composition,
integer arithmetic/conversion comparisons, and constant string comparison.
Range is guaranteed for a nonempty array literal, nonempty constant string
expression, positive-length fixed array or pointer to one, `append` that
provably preserves or adds at least one element, and `makeSlice` with a positive
constant length. Every reachable `break`, natural range completion, and
`continue` path must already have initialized the field; possibly empty slices,
zero-length arrays, dynamic conditions or lengths, empty append/spread results,
and terminating infinite loops without a proven exit remain conservatively
rejected. These constant and cardinality facts propagate through transitive
local, `for`-initializer, same-file global, and explicitly imported `const`
declarations. Imported resolution follows normal module visibility and can
continue through private dependency-local constants used by the imported
initializer. Resolution uses declaration identity, so shadowing is respected;
`let`, parameters, and `const` snapshots of dynamic values do not become proofs.
The proof changes acceptance only; generated Go retains the original condition,
evaluation order, bindings, and range source.
Constructors cannot return early. An arrow declared inside a constructor is a
separate callable: its `return` exits the arrow, and it cannot call `super()`
to initialize the enclosing instance. Assignments inside that arrow do not
prove constructor field initialization. An intentionally absent field must be
declared as `T | null`.

Operations whose nil behavior is explicitly safe in Go remain null-tolerant for
nullable slices/maps where applicable, including `len`, `cap`, `append`,
`copy`, `delete`, `clear`, and range. Potentially panicking or indefinitely blocking
operations still require narrowing. Raw `nil` APIs retain their existing
low-level Go semantics.

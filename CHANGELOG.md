# Changelog

All notable user-facing changes are recorded here. During pre-1.0 development,
Kinmokusei uses milestone-based minor versions. The v0.4.x series includes
compatible feature additions and fixes in patch releases; v0.5 marks completion
of the audited Go compatibility work. This differs from strict SemVer feature
numbering. Intentional source or public API breaks normally require a minor
release and migration notes; corrections rejecting invalid programs are
documented fixes. v0.4.6 is an explicit exception: its verified-text contract
changes source/public APIs and requires the migration described below.

## [Unreleased]

## [0.4.22] - 2026-12-31

- Keep fixed-array terms such as `~[2]Node<T>` in reduced recursive
  `comparable` bounds when the element layout refers back to `T` through
  indirection. Go callers can instantiate and index these arrays.
- Retain named generic types that take the constrained type as an argument
  inside pointer and channel terms, such as `~*Box<T>`.
- Retain self-referential pointer and channel terms in reduced `comparable`
  bounds, including fixed arrays of pointers and directional channels. Go
  callers can instantiate exported functions and types with these bounds.
- Preserve methods that accept or return the constrained type in reduced
  self-referential `comparable` bounds. Go callers can use these bounds on
  exported generic functions and types.
- Keep independent method requirements when reducing self-referential
  `comparable` bounds. Preserve Go method signatures and source contracts such
  as `Result` while dropping impossible by-value alternatives.
- Preserve independent named types and concrete generic instances in
  self-referential `comparable` bounds. Keep the original Go package and
  exported alias spelling, and filter types that become non-comparable after
  substitution.

## [0.4.21] - 2026-12-29

- Retain independent fixed arrays, pointers, and directional channels in
  self-referential `comparable` bounds after removing impossible by-value
  alternatives. Preserve array indexing and exact type terms in generated Go.
- Support self-referential `comparable` bounds when dropping impossible
  by-value alternatives leaves a scalar type set. Preserve exact and `~`
  terms when external Go code imports the generated functions and types.
- Forward unresolved type parameters between generic declarations with matching
  intersection bounds. Infer the forwarded arguments for ordinary calls,
  multiple-result calls, and generic methods that share a named bound. For
  method-free bounds, also accept equivalent operands in a different order.
- Infer missing type arguments from generic intersection bounds whose common
  types are determined at the call site, including bounds with union
  alternatives and calls that forward multiple results. Preserve nullable and
  verified-text contracts. Request explicit arguments when a type stays
  unresolved.
- Infer private Go return types for optionally chained methods with fixed
  arguments. Nil receivers skip argument evaluation, and promoted and value
  methods retain their receiver binding before arguments run.
- Infer private Go slice and map types for empty literals passed to fixed
  parameters of non-generic Go package functions. Keep the original Go
  function as the direct callee for `go` and `defer`.

## [0.4.20] - 2026-12-28

- Infer private Go return types for optional zero-argument method calls on
  accessible nil-capable Go receivers, including pointers, interfaces,
  named collections and constrained type parameters. A nil receiver skips
  the method, and a checked scalar result distinguishes a present zero from
  an absent result.

- Construct contextual map literals with private Go key or value types
  when the first entry supplies the inaccessible types. The parameter's
  accessible types provide context for constants, interface values and `nil`.

- Pass slice literals to ordinary Go slice parameters with private element
  types when the first value supplies that type. The remaining elements keep
  the Go parameter's assignment context.

- Reject Go constraint-only interfaces such as `cmp.Ordered` in value types
  during `keika check`. They remain valid as generic bounds.

- Run native executables from the directory where `keika run` was invoked so
  relative file paths resolve from the caller's working directory.

- Infer the element type of a slice literal from its first value when the
  type is private to a Go package. A generic Go variadic call can infer its
  type arguments from that slice.

- Construct contextual fixed arrays with private Go element types when the
  first value supplies the type. Pass them to Go functions or use them as
  map keys without exposing the private type name in generated Go.

- Expand variadic slice literals with private Go value types, including
  named numbers, pointers, structs, and function values. Retain Go's
  numeric context and recognize the visibility of a Go alias by its name.

- Let spread literals passed to `append` get private Go element types from
  the destination slice. Empty literals preserve the destination's nil state.

- Let `copy` infer a private Go element type from the destination slice when
  the source is a literal. Preserve eager argument capture in `go` and `defer`.

- Expand slice literals into private Go variadic interface parameters in
  `defer`. Evaluate arguments at registration and preserve direct Go
  `recover()` during unwinding, including across `try/finally`.

- Expand slice literals into private Go variadic interface parameters in
  ordinary calls and `go` statements. Preserve the Go result list, callback
  inference, and the distinction between empty and nil slices.

- Expand inline slice literals when a Task calls a Go variadic function
  with a private interface parameter. Empty literals preserve Go's non-nil
  empty slice semantics.

- Start a Task from a generic Go call when leading arguments infer a private
  type and later concrete arguments are assigned to a private Go interface.
  Preserve callback inference, variadic arguments and eager argument evaluation.

- Preserve Go's default integer type when a deferred runtime shift is passed
  to an interface, including private interfaces and variadic arguments.

- Preserve a private integer type when the argument supplying it follows a
  deferred runtime shift. Evaluate the shift in its original position and
  restore the named type before registering the call.

- Preserve the integer type of a runtime shift in a deferred generic Go call.
  Registration can infer a private integer type from an earlier argument
  with the same type, without evaluating that argument again.

- Capture deferred generic Go calls that infer a private type argument and
  accept an unexported interface parameter. Preserve typed nils, callback
  inference, variadic calls, and panic recovery through exception blocks.

- Register deferred generic Go calls with unexported parameter types when
  the function's type arguments can be emitted. Preserve callback inference,
  variadic arguments, and the integer type of runtime shifts.

- Preserve Go assignment conversions when generic calls are captured by a Task
  or `defer`. Named slices, maps, arrays and function values keep Go's
  assignment rules, and bidirectional channels can supply directional inputs.
  The same conversions apply to results forwarded as Task arguments.

## [0.4.19] - 2026-12-20

- Preserve interface arguments when registering deferred generic Go calls,
  including calls that infer an unexported type and calls inside `try`.

- Preserve runtime shift context when a Task calls a Go function with an
  unexported integer parameter. This also covers void calls, methods,
  variadic arguments, and contextual callbacks.

- Preserve the parameter's boolean type when `defer` or a structured task
  captures a comparison or logical expression. Keep deferred temporary names
  clear of Go import aliases referenced by the call.

- Preserve Go's untyped boolean result for comparisons and logical expressions
  on untyped booleans. Defined boolean destinations and generic calls keep
  their type context when earlier expressions are captured for evaluation order.

- Allow checked map lookups, channel receives and Go interface assertions to
  assign their success flag to an existing defined boolean type.

- Match Go's write and panic timing for two-result select receives into nested
  struct fields and fixed array fields. Keep receive temporaries clear of Go
  import aliases in targets and case bodies.

- Allow multiple assignment to fields, indexed elements, pointer targets and
  properties. Evaluate target operands and results once, then write the
  results in target order.

- Preserve Go's evaluation and store order for a single select receive
  assignment into a nested index or struct field. Evaluate target operands
  only on selection and keep generated bindings clear of Go import names.

- Preserve Go's store timing for plain struct field assignments through
  pointers, promoted fields and indexed receivers. Evaluate the receiver
  operands and RHS before following the field path to write.

- Delay bounds and nil checks performed by indexed stores until after the
  right-hand side runs, including stores through nested slices and arrays.
  Capture each base and index operand once and preserve typed index contexts.

- Support dereferencing and updating a type parameter whose constraint
  alternatives are pointers to the same type. Preserve the source pointee
  contract and evaluate a plain assignment's right side before a nil-pointer
  store panics, as Go does.

- Check constant operands on either side of arithmetic and bitwise operators,
  including representability across generic bounds. Keep zero divisors and
  negative shift counts from runtime loop bindings subject to Go's runtime
  behavior.

- Support forward aliases in recursive distinct types when a pointer, slice,
  map, channel, or function breaks the storage cycle. Check ordinary and
  generic aliases against Go for type identity, argument bounds, and inference.

- Check the range of untyped integer constants in comparisons against the
  operand type, including generic bounds and target-specific integer sizes.
  Structural objects now support equality when all fields are comparable.

- Assign a type parameter with a named source interface bound to that
  interface or one of its declared ancestors. Generic substitutions and
  non-null checks also apply when forwarding multiple results.

- Convert a generic rune slice constrained to `~int32[]` directly to
  verified text, just as with a concrete rune slice. Converting raw bytes
  to verified text still checks UTF-8 and returns a `Result`.

- Infer generic arguments across fields of fresh object literals. For
  example, a parameter of type `{items: T[], fallback: T}` accepts
  `{items: [], fallback: 7}` with `T` inferred as `int`. Nested records
  retain declared map and fixed-array field types.

- Infer missing key and element types from constant entries in generic
  map and fixed-array arguments, including named and nested collections.
  For example, `dict({a: 1})` infers `Map<string, int>` when the parameter
  is `Map<K, V>`. Go calls such as `maps.Clone({a: 1})` use raw string keys.

- Infer the types of fresh array and object literals from later arguments
  in generic calls. For example, `pick([], byte(7))` can now infer `byte[]`
  for the empty slice. This also works with imported Go functions such as
  `slices.Equal` and `maps.Equal`. Stored collections keep their original types.

- Initialize maps with entries using `Map<string, int>{ok: 200}` or
  `{ok: 200}` in a typed map context. Write `{[player]: 10}` to use a
  variable or expression as the key. The compiler checks duplicate
  constants and uses the element type for nested values.
- Diagnose object fields such as `a` and `A` that generate the same Go
  field name. These names remain distinct as map keys.

- Store native class and interface references in named collections such
  as `type Users = distinct User[]` and `List<User>`. Generic calls infer
  the element type and keep its nullability. Indexing and iteration now
  reject bounds that disagree on whether elements can be null.

- Initialize named slices and fixed arrays directly from literals, including
  nested, generic and imported collections. A `Packet` declared as
  `distinct [2]byte` now accepts `[0, 255]` in a typed binding or return.
  Elements are checked against the destination type before Go emission.

- Use fixed-array literals directly as map keys in reads, writes and
  `delete`. A derived instance used as a base-class key now keeps the
  same identity across operations. `delete` diagnoses invalid shifted
  keys during source checking.

- Infer the element type of a fresh source literal from the destination
  in `append(dst, [0, 255]...)` and `copy(dst, [42])`. Empty literals work
  too. `append(dst, nil...)` preserves the original slice, including nil.

- Pass multiple results directly to a generic Go Task, as in
  `go lib.Add(lib.HiddenPair(n))`, even when Go infers a private type.
  The producer runs once before launch. The worker receives the captured
  values and returns a single result.
- Preserve Go interface arguments when starting a generic Task with a private
  type argument. Direct arguments and forwarded results can supply `any`,
  `error`, named interfaces and anonymous method interfaces.

- Accept exact, in-range integer enum values from untyped numeric constants
  and constant calls such as `min`, `max`, `real` and `imag`. Explicit
  conversions can use typed constants such as `len("KM")`.
- Preserve Go package initialization when an import appears only in an enum
  initializer. The generated Go no longer contains an unused package alias.

- Accept `for { ... }` as shorthand for `for (;;) { ... }`. A function
  with a result can end in a `goto` or a conditionless loop with no
  `break` targeting it. This also applies inside switch and select cases.
- Support labels on empty statements and at the end of blocks. The blank
  label `_:` can appear repeatedly and cannot be a jump target.

- Allow a label on the final `fallthrough` of a non-final value switch case.
  A `goto` to that label enters the next body without testing its conditions.
  Empty statements (`;`) in blocks no longer count as syntax errors.
  The checker also rejects constructor paths that rely on a length test
  skipped by a jump into the next case.
- Bind the original interface value with `default const name { ... }` or
  `default let name { ... }` in a Go interface type switch.
- Keep write-only local variables in type switch cases, select receives
  and for initializers. Assigning to an inner binding no longer updates a
  same-named outer variable or produces an undefined name in generated Go.

- Preserve array element reads in `for ... of` when a named value is unused.
  A nil pointer to a nonempty array now panics before the first iteration,
  as in Go. Use `[index, _]` to visit only the indexes.

- Infer a private type shared by a generic Go function and its callbacks.
  Pass generic Go functions or top-level Kinmokusei functions with fixed
  type contracts directly, including in Tasks and deferred calls.
- Infer private Go results when calling a computed function with generic
  callbacks. Tasks can carry a single private Go result through `await`,
  including calls to generic Go functions with explicit, partially
  specified or inferred type arguments.
- Honor the installed Go toolchain selected by `GOTOOLCHAIN` or
  `go env -w` in keika. A missing version now produces an offline error
  instead of silently using the launcher's bundled Go.
- Pass a generic callback that uses an enclosing type parameter to a Go
  function whose callback signature includes a private type. The callback
  retains distinctions such as `string` and `bstring` at invocation.
- Infer private callback types for method expressions such as `Counter.add`
  and `(*Counter).change`, including value methods selected on a pointer
  and methods promoted through embedded structs or pointers.
- Pass a generic instance or static method to a non-generic Go function
  whose callback uses a private type. This also works with function variables
  and functions returned by other calls. Kinmokusei evaluates the callee
  and receiver once in source order, including in `defer` and `go` calls.

## [0.4.18] - 2026-12-13

- Select imports and declarations at compile time with `//km:if`,
  `//km:else` and `//km:endif` using the consuming project's target.
- Wait for `requestAnimationFrame` with `nextFrame()` from
  `kinmokusei/browser`. The [browser example](examples/wasm-browser)
  copies UTF-8 strings and point arrays between independent Wasm memories.
- Define string enums and generic enums with typed payloads. Construct a
  value with `Message.Move(1, 2)`, destructure it with `case Message.Move(x, y)`,
  and check coverage across nested variants. The language server provides
  constructor completion, signature help, navigation and rename.
- Export functions to a WebAssembly host with `//go:wasmexport`. Projects
  targeting Go 1.24 or later can also exchange booleans and pass `string`
  and `bstring` arguments to imported host functions.
- Pass pointers to guest-owned buffers, fixed arrays and host-layout structs
  to Wasm imports on Go 1.24+. Use `kinmokusei/wasm` for checked byte counts
  and UTF-8 text reads.
- Run locked `js/wasm` and `wasip1/wasm` commands with `keika run` using
  Node.js or a custom runner. Build a reusable WASI reactor with
  `keika build -buildmode=c-shared` on Go 1.24+.

## [0.4.17] - 2026-12-13

- Declare numeric WebAssembly host functions directly in `.km` files using
  `//go:wasmimport` and a bodyless function signature on a Wasm target.

## [0.4.16] - 2026-12-12

- Build WebAssembly modules with `keika build`. The accompanying license
  index records the build target, tags, and SHA-256 of the module.
- Allocate a pointer to a zero value with `new<T>()` or to a copy of an
  initializer with `new(value)` and `new<T>(value)`.
- Infer private Go types for eligible generic callbacks passed directly to
  non-generic calls, including calls in `defer` and `go` Task expressions.
- Preserve Go's write order in `select` receive assignments to indexed
  elements and pointer-backed fields, including writes preceding a panic.
- Expand independent Go comparisons for built-ins, shifts, collections,
  channels, receivers, equality, assignments, and deferred calls.

## [0.4.15] - 2026-12-09

- Use generic methods as explicit-receiver functions. For example,
  `(*Counter).add<int>` takes a counter pointer as its first argument.

- Store generic instance methods as typed callbacks using explicit type
  arguments or a function-typed context. The receiver is captured once.

- Ignore the local Go replacements declared by a Kinmokusei dependency.
  Consumers resolve its versioned Go dependencies and can supply their own
  local replacements.

- Copy or spread-append a generic source constrained to strings or byte
  slices into a byte slice. Named destination slices retain their type.

- Use `viewArray<P>(values)` with a target constrained to fixed-array
  pointers. The view preserves the target type and shares the slice's slots.

## [0.4.14] - 2026-12-08

- Restore missing or modified generated Go dependency files with
  `keika deps fetch`. The diagnostics and help distinguish restoring the
  committed lock from resolving intentional manifest changes with
  `keika deps lock`.

- Combine bounds when a constraint match links type parameters that previously
  had separate sets of restrictions.

- Recheck shared type variables after concrete fields resolve dependent
  arguments during a constraint intersection match.

- Use one substitution across dependent bounds when separate parts of an
  intersection candidate match concrete types.

- Check nested dependent bounds jointly when a constraint match requires
  one type to satisfy three or more bounds.

- Recheck dependent bounds using the type arguments resolved while matching
  nested terms in constraint intersections.

- Check fixed type sets and explicit `comparable` bounds on type parameters
  resolved while matching nested terms in constraint intersections.

- Recheck `comparable` after matching generic constraint terms. Exclude
  candidates whose shared substitutions force a non-comparable field.

- Use explicit source and imported Go `comparable` bounds to rule out
  intersection candidates that always require a non-comparable type.

- Check generic bounds together when an intersection requires several
  parameters to share one type. Keep alternatives that can satisfy all
  bounds under the same substitution.

- Rule out impossible intersections using the structure of generic bounds
  even when some arguments are unresolved, such as arrays with different
  lengths or records whose repeated type parameters cannot match.

- Use generic bounds specialized with concrete type arguments to rule out
  impossible constraint intersections, including imported Go bounds and
  source intersections resolved by specialization.

- Exclude impossible intersections using fixed named bounds on exact types
  and composite shapes, such as arrays of different lengths. Preserve
  potential matches through `~` underlying-type terms.

- Exclude impossible intersections using fixed named scalar bounds, such as
  integer and string element constraints with no common underlying kind.

- Check repeated type parameters together when determining whether constraint
  terms can overlap. Exclude matches that need incompatible substitutions.

- Exclude constraint alternatives that would require a type parameter to equal
  a type containing it, such as `T` and `T[]`. Keep the other matching terms.

- Use symbolic arguments in deferred intersections that embed imported Go
  `comparable` constraints. Preserve declaration-order checks across Go
  embeddings, including terms removed by an outer constraint.

- Resolve deferred intersections containing generic source `comparable`
  operands with symbolic arguments. Check the bounds needed by nested
  comparisons, including terms that an outer operand discards.

- Compose named `comparable` intersections with symbolic arguments whose
  bounds establish comparability. Retain Go import-order checks across nested
  constraints, including when the outer intersection removes a compared term.

- Use deferred `comparable` array and record intersections as bounds when
  the compared element or field parameters are declared and resolved first.

- Forward shared type parameters into deferred `comparable` intersections when
  comparison is independent of those parameters, including pointers, channels
  and records with pointer fields.

- Forward shared type parameters into generic constraint intersections when the
  overlap is determined, as in `Both<T, T>` for `~E[] & ~F[]`.

- Use concrete instances of generic constraint intersections such as
  `IntSlice<int>` for `constraint IntSlice<E> = ~E[] & ~int[]`. The checker
  resolves the common type set after substitution and checks source contracts.

- Resolve mutually dependent `comparable` bounds when a pointer or channel
  allows a bound to finish before a dependent array or struct comparison.

- Run an initializer before an `if` or `else if` condition. Its declarations
  are local to that conditional and its branches.

- Group several types and `nil` in one Go interface type switch case. The case
  binding keeps the subject's interface type for a group. Editor completion
  lists the imported Go interface's methods for that binding.

- Run an initializer before a value or type `switch`. Declarations in the
  initializer are visible to the subject and cases within that switch.

- Write `switch { ... }` to test cases against `true` without an explicit
  subject. Both braced and colon case bodies are supported. Switches on
  constant booleans use condition-based narrowing in their cases.

- Compare Go-style `switch` cases when the subject is assignable to the case
  type, including concrete values matched against Go interfaces and
  bidirectional channels matched against receive-only channels.

- Allow repeated `case nil` labels in Go-style value switches. Slices, maps
  and raw Go callbacks can be switched on using `case nil` and `default`.

- Embed named Kinmokusei interfaces in anonymous interfaces and generic
  bounds, preserving specialized methods, properties and Result signatures.

- Embed named Kinmokusei interfaces in structs. Promoted methods delegate to
  the initialized field and preserve generic and Result signatures.

- Embed named Go non-struct types such as `time.Duration` in structs and use
  their promoted methods, including through pointer aliases.

- Diagnose forward `comparable` bounds that can crash a Go consumer while
  importing a generated package. Declare the element type parameters before
  the bounds that use them.

- Inspect console values with `%O` and `%o`, using different depth limits
  and marking circular references.
- Format console arguments as compact JSON with `%j`, including a marker for
  cycles. Use `%c` to consume a style argument in terminal output.
- Emit imports in gofmt order when generated runtime helpers add imports.

- Use Node.js-style placeholders in `console.log`. Send formatted diagnostics
  to standard error with `console.warn` and `console.error`.

- Display verified-text collections and records in direct calls to the
  standard `console.log`, `println`, and `print` functions.

- Write to standard output with `console.log(...)`, `println(...)`, or
  `print(...)` from the embedded `kinmokusei/console` standard module.

- Check enum member coverage inside record fields, fixed-array patterns, and
  `Result` success payloads, including combinations with boolean and nullable
  patterns. Members with the same integer value count once.

- Preserve the zero success value in Result failures and error propagation
  when a parameter, local, or pattern binding shares the result type's name.

- Write expression-bodied arrows that return `Result<T>` or `Result<void>`.
  The explicit or contextual Result type checks `ok(...)`, `fail(...)`,
  forwarding calls, and exhaustive matches.

- Return `Result<T>` directly from a `match`, with `ok(...)`, `fail(...)`,
  or a matching `Result` producer in each arm. `Result<void>` uses `ok()`.

- Use `case const name as Type` in `match` to narrow Go interfaces or downcast
  a class, including in nested patterns. `case nil` can match a nil Go interface.

- Check combinations of boolean and nullable fields or elements for
  exhaustiveness in record and fixed-array patterns, including `ok` arms.

- Use `...const rest` or `..._` in array and slice patterns to match the
  remaining elements. A named rest binding is a shallow slice copy. The
  exhaustiveness checker can combine unguarded patterns by slice length.

- Handle `Result<T>` with `case ok(pattern)` and `case fail(pattern)` in
  `match`. Both outcomes require full coverage, and a bound error must be
  used. `Result<void>` uses `case ok()` for success.

- Match enum members with `case Enum.Member => ...`, including inside record
  and sequence patterns. The compiler reports omitted declared values when a
  match has no fallback. A fallback can handle undeclared integer values
  supplied by conversions or Go callers.

- Diagnose local bindings that shadow the generated Go constant of an enum
  member used through `Enum.Member`.

## [0.4.13] - 2026-11-23

- Use TypeScript-style `case ...:` and `default:` in value switches. A case
  that reaches its end continues into the next clause, and `break` exits the
  switch. Go-style braced clauses use explicit `fallthrough`.

- Write checked regular-expression literals with `re"..."` and use `Regex`
  to test text, extract capture groups, or replace matches.

- Use exhaustive `match` expressions with literal, regex, record, sequence,
  and nullable patterns. Bind values per arm and optionally add a guard.

- Embed native distinct value types or pointers to them. Promote their
  declared methods and the fields of their underlying structs, retaining
  nominal identity and generic receiver contracts.

- Pass native struct values and pointers to Go generic functions whose type
  parameters require methods. Preserve concrete result types, dependent type
  inference, method-set rules, and Go type-set constraints.

- Embed named Go runtime interfaces in Kinmokusei structs. Delegate promoted
  methods to the stored implementation, shadow them with explicit methods,
  and retain Go interface identity and nil behavior.

- Embed imported Go structs and their pointers in Kinmokusei structs, including
  instantiated Go generic structs. Promote exported fields and methods through
  mixed embedding chains, with Go interface assignment and editor navigation.

- Pass native structs directly to Go generic functions with interface
  parameters. Infer type arguments from public and promoted methods, and
  preserve native struct identity in instantiated inputs and results.

- Assign or convert native struct values and pointers to Go runtime interfaces
  when their public method sets match, including promoted methods. Support
  forwarding result lists, assertions, and type switches with those interfaces.

- Embed named Kinmokusei structs or pointers to them as anonymous Go fields.
  Promote unambiguous fields and methods, preserve value and pointer method
  sets, and resolve promoted members in editor completion and navigation.

- Declare named result slots in functions, methods, and block arrows, and
  return their current values with `return`. Preserve zero initialization,
  deferred mutations, and edits to result names in the language server.

- Let named interfaces extend inline or aliased anonymous method interfaces.
  Preserve inherited methods in class implementations, generic bounds, Go
  interop, and editor navigation.

- Embed Go method interfaces and other anonymous interfaces in an anonymous
  interface used as a value type or generic bound. Preserve method spelling,
  source contracts, and Go definitions for editor navigation.

- Use a callback constraint's common signature to infer inline arrow parameter
  types and instantiate generic function arguments. Preserve source contracts
  and check that the resulting callback satisfies the full constraint.

- Infer dependent type arguments from a callback bound's common signature.
  Preserve verified text, nullable references and `Result` payloads when the
  callback's parameters or results supply the type.

- Allow direct invocation of a type parameter whose bound has one function
  signature and one source contract. Preserve variadics, multiple results,
  nullable and verified-text types, and `Result` handling with both source and
  Go constraints. Keep `defer` and Task calls on their existing lowering paths.

- Support more generic constraint intersections over function and record types.
  Exclude terms whose arity, variadic form, field identity, tags, or nested types
  cannot match after substitution. Continue to diagnose unresolved overlaps and
  conflicting source contracts.

- Support class instance method expressions such as `Box<int>.read`. The explicit
  receiver retains its class type, including when the method is inherited, and
  virtual and abstract methods dispatch through that receiver. Preserve source
  callable contracts and check non-null arguments and results when Go invokes
  the function. Add editor support and an executable guide example.

- Compose named and method-only anonymous source interfaces with type sets,
  `comparable`, other source constraints and compatible Go method contracts.
  Preserve source member names, dependent inference, generic owner bounds,
  properties, text/nullability and Result effects. Diagnose conflicting source
  contracts and retain Go boundary checks after generic owner substitution.
  Add independent Go execution comparisons, editor coverage and documentation.

- Support source struct terms in generic constraints, including forward
  declarations, generic instances, aliases, dependent inference and inline
  generic method bounds. Preserve nullable and verified-text contracts through
  inference and structural record matching. Reject unresolved/cyclic value
  storage before Go type-set checks, and retain diagnostics for recursive
  comparable bounds. Add independent Go execution comparisons and editor tests.

- Accept a single call returning two integers as the length and capacity of
  `make<Collection>` and `makeSlice<Element>` slice allocations. Preserve named
  and generic slice types, evaluate the producer once, and retain Go's runtime
  size checks and Kinmokusei's zero-value initialization rules.

## [0.4.12] - 2026-11-17

- Infer generic function values from a destination function type, including
  omitted or trailing type arguments for source and Go declarations. Support
  bindings, assignments, returns, typed collections/fields and higher-order
  calls, including generic callbacks inferred from other arguments. Reject
  unresolved/conflicting types and unnameable private Go arguments; preserve
  source contracts and editor navigation without synthetic rename references.
- Enforce concrete non-null parameter and result contracts on instantiated
  generic function values, including direct Go callers, variadics, multiple
  results and successful Result payloads. Preserve nullable/raw Go contracts,
  typed-nil interfaces and Result failure zeros.

- Validate native non-null references when reading Go-owned fields, collection
  elements, callbacks and other unproven storage (#117). Check each extracted
  reference once before use, including nested and cyclic data, with the original
  source position in failures. Preserve reference identity, addressability,
  explicit discards, raw Go nil rules and typed-nil interfaces. Keep checks in
  evaluated fixed-array `len`/`cap` operands and require matching success proofs
  for checked payloads assigned to nullable bindings.

- Validate non-null references in mixed generic bounds (#117). Select checks
  by storage kind for callable/class alternatives while preserving scalar zeros
  and raw Go nil alternatives. Apply the policy to parameters, storage/results,
  conversions, assertions, checked splits, receives and Result handling.
  Diagnose ambiguous native/raw alternatives of the same storage kind instead
  of guessing. Preserve nominal callback identities in source constraint terms
  and retain nullable flow facts after a selective check.

- Add optional chaining with `?.member`, `?.[index]` and `?.(arguments)`
  (#117). Capture each receiver once and skip the remaining unparenthesized
  chain, arguments and indices when it is nil. Nil-capable results are nullable;
  scalar/record results use `??`, checked split bindings or a checked postfix
  `!`. Keep Go typed-nil interface behavior, normal bounds panics and source
  contracts, with independent Go comparisons and editor support.

- Require success checks before reading unsafe-zero `Result<T>` split payloads
  (#117). Verify the matching error binding against `nil` (or `null` for a
  nullable error) using branches, short-circuit conditions or switches.
  Reading, logging or discarding the error alone does not establish success.
  Track reassignments, shadowing, captures and loop joins; keep safe-zero and
  nullable payloads supported. Check into local bindings before assigning an
  unsafe-zero payload to global storage. Include editor diagnostics and
  independent Go comparisons for ordinary and typed-nil errors.

- Validate non-null native references when forwarding `Result<T>` and
  propagating success values with `?` (#117). Forwarded results check the
  payload on a nil error. Propagated bindings validate after error handling
  and destination interface boxing, including inferred and unused names.
  Cover failure payloads, typed-nil interfaces/errors, private Go callbacks,
  generic references, Task joins, finally behavior and editor navigation.

- Validate inferred non-null native references in ordinary multiple-result
  declarations (#117). Check each named reference before following source
  statements, including unused bindings. For initializers validate before
  their first condition while preserving per-iteration variables, captured
  values, labeled branches and goto reinitialization. Keep private Go result
  types inferred, nullable/raw contracts and explicit discards supported;
  cover multiple slots, typed-nil interfaces, generics and editor navigation.

- Validate successful checked split declarations of non-null references (#117).
  Map lookups, channel receives, assertions and `Result` splits check inferred
  native payloads before source body effects, including for initializers and
  selected receive declarations. Retain the captured success/error result when
  its binding is `_` or unused. Cover Go-supplied nil, failure zeros, typed-nil
  interfaces, generic references and editor navigation with regression tests.
  Retain inferred Go package identity across modules with conflicting import
  aliases, and support selected bindings that shadow their payload type name.
  Keep captured select flags from shadowing Go namespace imports.

- Validate successful checked assignments to non-null references (#117).
  Map lookups, receives, assertions and selected receives use their captured
  `ok` flag. `Result` assignments use the captured error's nil status. A nil
  payload on success panics before any target is written, including native
  class and interface references supplied from Go. Checks retain failure
  zeros, typed-nil interface boxing and the evaluation order of selected
  assignment targets, including when the success flag is discarded.

- Validate non-null references in forwarded ordinary result lists and parallel
  assignments (#117). Evaluate the producer once and check every required slot
  before returning or writing any destination. Preserve typed-nil interface
  boxing, raw/nullable results, discarded slots, duplicate targets, for-post
  assignments and finally behavior. Keep other result-slot type mismatches
  rejected, private Go types inferred and temporary names collision-free;
  add independent Go comparisons, editor coverage and executable documentation.

- Check non-null source reference contracts at single-value storage/result
  boundaries (#117). Validate bindings, assignments, field/literal initializers,
  explicit result slots, `ok` payloads, non-spread append elements and channel
  sends before publishing nil. Retain raw Go/nullable semantics, source-located failures,
  argument evaluation order and checks in fixed-array `len`/`cap`. Cover private
  Go function types, package initialization, failed writes, `finally`, flow
  rechecking and editor navigation with independent Go execution comparisons.

- Ensure malformed anonymous interface members make parser recovery progress,
  preventing an infinite diagnostic loop on invalid tokens or statement keywords.
  Retain the compiler fuzz input as a regression case.

- Check non-null source reference parameters at callable entry (#117).
  Functions, arrows, methods, setters and constructors reject nil before source
  body/initialization effects; rest parameters check each element. Preserve
  nullable and raw Go contracts, typed-nil interfaces, argument evaluation order
  and explicit blank discards. Generic checks require every constraint term to
  promise a nil-comparable non-null reference. Cover Go callers and callbacks
  with independent execution comparisons and source-located panic messages.

- Recognize checked presence guards through boolean constants, negation,
  nested equality and boolean `switch` (#117). Track matching and failed case
  tests, grouped labels, defaults and fallthrough; require the payload's own
  success flag and preserve invalidation after writes, capture and escape.
  Cover map/receive/assertion payloads and generic values, with independent Go
  execution comparisons, editor diagnostics/navigation and executable examples.

- Validate explicit conversions to non-null native references (#117).
  Function aliases, defined functions, compatible generic bounds and anonymous
  source interfaces reject a nil conversion result at its source location.
  Preserve raw Go conversions and interface typed-nil behavior. Share runtime
  reference checks with `!`/`as!`, retain checks in fixed-array `len`/`cap`, and
  preserve operand/panic order. Checked conversions and forced source assertions
  establish flow proofs for nullable snapshots and skipped `??` defaults.

- Add direct map/receive `??` defaults for non-nil-capable payloads (#117).
  Use the success flag for scalars, records, fixed arrays and uniform value-type
  constraints, preserving present zeros and evaluating defaults only on absence.
  Keep reference payload nil semantics and ordinary one-value reads unchanged.
  Diagnose open/mixed generic payloads and unnameable Go result types; retain
  operand order, conditional flow/Task checks and editor result navigation.

- Validate non-null source function contracts at Go type assertions (#117).
  A typed nil function no longer passes `as?` for a non-null source signature;
  `as!` reports a source-located panic at the assertion boundary. Preserve
  nullable targets and imported Go function types, including aliases, defined
  types and constrained generic assertions. Retain checks in fixed-array
  `len`/`cap` operands and single evaluation through `try`/`finally`.

- Preserve absence in single-value channel receives and `select` (#117).
  Unsafe-zero references become nullable; unsafe record/array and unknown
  generic payloads require checked receive. Require the matching `open` proof
  for unsafe checked select bindings, while preserving safe Go zeros, explicit
  discards, nil-channel blocking and range behavior. Retain null on selected
  class/interface conversions, evaluate all selected assignment targets before
  writes, and support checked field/index/pointer/property targets. Preserve
  private Go types, source maps and layout intrinsics' unevaluated operands;
  show inferred nullable select types in editor hover.

- Preserve absence in map reads (#117). A one-value lookup of a class,
  pointer, interface or function without a safe zero returns a nullable value;
  unsafe struct/array and unconstrained generic payloads require a checked
  lookup. Keep map writes and valid Go scalar/container zeros unchanged.
  Require the matching success flag before using unsafe-zero payloads from
  checked map lookup, receive or type assertions. Track reassignment, branches,
  loops, captures and escapes; prevent unchecked assertion-result forwarding.
  Reject constrained map alternatives with incompatible source contracts.
  Update existing examples to check presence or use an explicit `!`/`??`.

- Add lazy null coalescing `value ?? fallback` for nullable and raw Go
  references (#117). Evaluate the left side once and the fallback only when
  nil; retain interface typed-nil behavior, class/interface conversions,
  contextual literals, generics, Task/flow checks and editor navigation.
  Require parentheses when mixing with `&&`/`||`. Support private Go result
  types through static zero-argument fallbacks or explicit public type context;
  diagnose other unnameable result types before Go generation.

- Prevent slice allocation, clearing and reslicing from exposing invalid zero
  values as non-null references (#117). Check nested structs/arrays and every
  generic constraint alternative; allow empty reserved slices and initialized
  appends. Require nullable elements when zero-initializing references, and
  reject reslicing past the current length for elements without a safe zero.
  Preserve Go bounds panics, integer widths, aliases, named/private Go types,
  source locations and checks inside fixed-array `len`/`cap` operands.

- Reject raw `nil` assignments and conversions to non-null source classes,
  interfaces and function signatures, including aliases, defined function types
  and generic constraints (#117). Use `T | null` and `null` for absence. Keep
  defensive nil comparisons and raw Go pointer, collection, interface and
  callback boundaries and their documented nil behavior.

- Read earlier values before later calls or channel receives can change them
  (#111). Preserve callee/receiver, argument, binary-operand, literal-field,
  multiple-return and slice-bound order; freeze assignment targets and compound
  update values before evaluating their right-hand sides. Retain fixed-array
  storage, short-circuiting, contextual constants and private Go argument types.

- Reuse nested-loop checks across exception handlers, inferred arrows,
  constructors/field initializers, labels and escaping branch/capture effects.
  Replay intermediate-flow and return/Task obligations independently of earlier
  paths, preserve diagnostics and capture causes, and keep cached obligations
  immutable when finally consumes tasks. Cover 12/24/40 levels across while,
  for and range loops; replace rather than accumulate catch metadata on repeated
  checks (#105).

- Keep source `defer` calls inside `try`, `catch` and `finally` pending until
  their enclosing function exits, in reverse registration order alongside its
  other defers. Preserve eager operand evaluation, generic/private Go argument
  types, variadics, return values, panic/recover and Goexit behavior; bound
  stack depth for loop registrations. Also preserve legacy `panic(nil)` through
  exception and return-control boundaries (#110).

- Diagnose unbounded generic instantiation cycles during checking and editor
  analysis, using Go's rules on the actual lowering. Cover functions, methods,
  classes and type declarations, including inferred and indirect calls; retain
  finite recursion, permutations and erased aliases. Point to original source
  uses and reject emission before replacing existing outputs (#108).

- Preserve manifest comments, table/key order, spacing and LF/CRLF line endings
  during dependency installation, addition, updates and removal. Edit only
  changed entries, retain removed entries' inline comments as standalone notes,
  and keep unchanged files byte-identical. Validate the edited model before
  writing and preserve exact rollback on resolution failure (#91).

- Reuse completed nested-loop checks when their full entry state is unchanged,
  preserving null-flow diagnostics and avoiding repeated inner fixed-point
  solving for ordinary while/for/range loops. Keep independent callable caches
  and ordinary checks for intermediate exception, label, inference or escaping
  control/capture effects; add timed resource and runtime regressions (#105).

- Accept hyphenated prerelease and complete pseudo-versions consistently in
  dependency commands, manifests, locks and package caches. Use Go's version
  parser/comparator; reject malformed or noncanonical pinned identities and
  module-major mismatches before mutation. Preserve full SemVer project metadata
  and bundle notices for the pinned Go version-handling dependency (#90).

- Diagnose excessive syntax nesting before it can overflow compiler or LSP
  stacks. Bound recursive parsing and iteratively validate syntax-tree depth,
  including long operator/member/type chains; keep the editor responsive and
  allow normal checking/navigation after the file is edited (#104). Reject
  over-deep array literals before inferred-type expansion, with isolated
  memory-budget regressions for the reported nesting sizes (#106).

- Reject outgoing C ABI names that collide with C/C++ keywords, Go predeclared
  identifiers, standard header/cgo declarations or compiler metadata. Check
  exception-runtime and implicit cgo-import collisions before output, and
  isolate gateway locals so source functions named `outResult` or `arg0` remain
  usable. Verify generated gateways from both C and C++ callers (#95).

- Include semantic parameter/result types and exact enum member values in
  outgoing C ABI schema 2 manifests and fingerprints. Detect enum renumbering,
  removal and same-transport semantic changes (including boolean/byte); accept
  unchanged aliases, reordered declarations and additive enum members. Legacy
  schema 1 baselines must be regenerated from their original sources (#96).

- Reject incoming FFI manifests whose derived C/Go helper identifiers collide,
  naming the conflicting manifest entries before writing output. Check callback
  release/state, POD/union conversion, registration, affine wrapper and native
  symbol namespaces while preserving valid neighboring names and aliases (#97).

- Preserve caller returns, Result propagation and typed exceptions across
  function iterators with their own try/catch/finally blocks. Isolate nested
  iterator control signals while retaining cleanup order, multiple results,
  ordinary Go panic identity, legacy `panic(nil)` and `Goexit` behavior. Keep
  direct Go ranges for programs without language exceptions (#112).

## [0.4.11] - 2026-10-26

- Reject `T | null` at the source declaration unless the type parameter's
  constraint guarantees a nil representation. Keep nil-capable unions and
  generic pointer/slice containers supported, and share the same rule with
  postfix non-null assertions (#114).

- Explain opaque Go interface assignment failures caused by verified UTF-8
  string storage or an open generic type. Suggest raw `bstring` input storage
  followed by checked construction, preserving existing boundary restrictions
  (#99).

- Add read-only `keika versions` inventory for active and retained compiler
  bundles, with receipt status, sizes and protected runtimes; add explicit
  `--remote` stable-release metadata listing with target filtering and bounded
  pagination. Support independent `keika-use versions` after downgrade, and
  numeric `keika use X.Y.Z` spelling without weakening installation checks.

## [0.4.10] - 2026-10-25

- Preserve native source contracts in generic class downcasts, including
  `string` versus `bstring`, nested collections and nullable arguments. Keep
  same-contract native round trips, nominal hierarchy identity and public Go
  signatures; reject mismatched or unknown native proofs instead of accepting
  erased Go storage as validation (#140).

- Add the source-written `kinmokusei/input` module with `decodeInput` and
  `bindInput`: concretely typed raw readers, checked construction, and
  publication only after successful validation. Retain opaque Go boundary
  restrictions and document fresh staging, aliasing, callback side effects,
  class/struct destinations and framework policy ownership (#141).

- Add scalar-only `inspect*` operations for generic dynamic type/kind, typed nil,
  runtime comparability, identity/value equality, floating-point and raw string
  observations without exposing reflection capabilities. Add a separate audited
  direct `fmt.Sprintf` contract preserving deferred formatting callbacks. Add
  `jsonSnapshot` for generic values with independent byte output and text-only
  errors that cannot expose writable input aliases. Document and execute a typed
  error-extraction adapter, including custom `As` mutations on false (#138).

- Use explicit generic arguments and preceding typed arguments to contextualize
  fresh array/object literals, including nested, fixed-array and variadic forms.
  Preserve existing shared-text storage restrictions, constant/callback inference
  and argument evaluation order (#137).

- Add explicit Linux/macOS compiler version selection with `keika use vX.Y.Z`,
  including downgrades, checked local-cache reuse and `--offline`. Preserve a
  separate `keika-use` management command so pre-management compilers cannot
  strand the installation. Retain official download, checksum, archive, license
  and executable-version checks; reject changed caches and unrelated files.

## [0.4.9] - 2026-10-21

- Recognize audited, direct Go call contracts for `reflect.DeepEqual`, allowing
  unconstrained native generics and verified-text containers without unsafe
  permission. Check resolved function identity and signature; preserve ordinary
  restrictions for other opaque APIs, unknown function values, nested calls,
  JSON decoding and interface assertions. Support namespace/named import aliases,
  multiple-result arguments and Task/defer calls (#131).

- Preserve `null` when converting a nullable class reference to a nullable
  source/Go interface, including `error | null`, generic interfaces, collection
  elements and multiple assignment. Evaluate the source once; retain ordinary
  Go interface typed-nil semantics for raw Go interface inputs (#116).

## [0.4.8] - 2026-10-18

- Accept safe scalar union constraints containing verified `string` at Go
  interface boundaries, including named text types and forwarded generic
  calls. Inspect each constraint term without relaxing checks for open bounds
  or shared mutable verified-text storage (#127).

- Add `keika update`, `--check` and explicit stable `--version` selection.
  Verify official HTTPS downloads, SHA-256 checksums, archive paths, license
  bundles and the candidate compiler version before switching the launcher on
  Linux/macOS. Preserve existing compilers on failure and versioned symlink
  layouts; reject downgrades, concurrent updates and existing target directories.
  Windows supports availability checks and manual-download guidance.

- Diagnose local bindings that occupy the `__kinmokusei` runtime namespace,
  including exception/Task helpers, parameters, case bindings and type
  parameters. Reject constructor-factory shadowing at `new` expressions before
  Go emission, including `NewException` (#113).

- Parse `keika deps list` flags before resolving the optional project directory.
  Show command usage for help, reject unknown flags, and accept flag-like
  directory names after `--` without changing the manifest or lock (#93).

- Preserve source order for calls and channel receives in structural object
  field initializers, including nested and contextually typed literals. Keep
  generated field declarations canonical so structural type identity and JSON
  names are unchanged (#115).

## [0.4.7] - 2026-10-17

- Replace documentation hero artwork, logo, favicon and social sharing card
  with the approved clockwork osmanthus identity. Retain transparent artwork
  across light/dark layouts and publish PNG sharing metadata.

- Add runtime-checked postfix `!` for nullable and raw nil-capable references,
  with single evaluation and source-file/line/column panic messages. Support
  chained member/index/call access, linked aliases and nil-capable generic
  constraints; retain Result/Task checks and interface typed-nil semantics.
  Keep assertions in fixed-array `len`/`cap` operands nonconstant, expose the
  checked type to editor completion, and preserve nullable `unsafe.Pointer`
  assignments (next part of #117).

- Preserve explicitly nullable bindings and fields when assigning raw Go
  pointers, interfaces, functions and other nil-capable storage. A matching Go
  type is not a non-null proof; require a null guard while retaining proofs
  from checked snapshots, fresh literals, address-taking and collection
  allocation. Cover aliases, callbacks, linked modules, reassignment and
  interface typed-nil behavior against independent Go (first part of #117).

- Defer Map-key and early generic type-argument checks until native storage
  and method sets are complete, preventing `nil underlying` panics on recursive
  defined types. Diagnose invalid keys/constraints before Go emission while
  preserving valid recursive pointer/channel types, canonical struct storage
  and hidden verified-text contracts. Unresolved recursive arguments at direct
  Go generic boundaries now receive a diagnostic (#103).

- Show Go declaration signatures and available source documentation on hover,
  and navigate directly to selected Go source declarations. Support namespace
  and named imports, aliases, fields, methods, promoted members and generic
  method expressions; retain signature hover when dependency sources are missing.

- Preserve declared types in C-style `for` initializers, including narrow
  numbers, named/generic types and typed nil values. Retain fresh per-iteration
  bindings, capture/address identity, initialization order and loop labels;
  verify generated behavior against independent Go (#98).

- Preserve the program's normal exit status in `keika run` by building a private
  temporary executable and launching it directly instead of using `go run`.
  Forward process streams unchanged and remove the temporary executable on
  completion; build/launch failures retain status 1 (#92).

- Support method-only anonymous interface generic bounds with structural
  matching and dependent inference, including aliases and generic owners.
  Preserve source text/nullability/Result signatures, multiple results,
  variadics and editor bound completion/navigation/rename. Generalize runtime
  anonymous-interface matching beyond classes; reject raw Go/source contract
  erasure through assignment or explicit conversion, including nested interface
  signatures, and reject private/static/generic methods. Check hidden text storage for
  value/pointer/defined implementers, diagnose duplicate lowered method names
  instead of panicking, and emit explicit interface types for nil bindings.
  Verify linked generated code and source maps against independent Go.

- Support direct `<T>`/`[T]` receiver instantiation in native and imported Go
  method expressions, including pointer receivers, named imports and linked
  aliases. Reuse type-argument and constraint validation without erasing native
  text/nullability/Result contracts. Preserve lexical indexing when values
  shadow type names; specialize editor completion/signatures and support type
  argument navigation/rename. Compare generated behavior with independent Go.

- Accept direct source runtime interface bounds (`T extends Reader<E>`) with
  structural public instance method matching, inherited/generic contracts,
  dependent inference, source aliases and generic owner/method specialization.
  Preserve verified text, nullable signatures, properties, Result effects,
  multiple results and variadics. Recheck early type applications after complete
  declarations, retain source names in editor completion/navigation/signatures,
  and compare generated behavior with independent Go. Source interface/type-set
  composition remains diagnosed.

- Support fully instantiated native and imported Go generic function values
  using `function<T>` or `function[T]`, including named imports and linked
  source aliases. Share explicit type-argument checks with generic calls;
  preserve native text/nullability contracts, Result effects, multiple results
  and variadics. Add independent Go runtime comparison, source-map verification
  and editor navigation/rename/signature coverage. Missing type arguments and
  generic instance method values remain diagnosed rather than guessed.

- Add explicit-receiver method expressions for native structs, enums, distinct
  defined types and interfaces, including concrete generic aliases. Preserve value/
  pointer method sets, source text/nullability contracts, variadics, Results,
  multiple results and linked identities. Preserve enum constant namespaces in
  editor completion alongside eligible methods; provide method-only completion
  for other native receivers and receiver-aware argument hints; detect
  initialization cycles through native
  method bodies, including stored method values and expressions.

- Fix native-struct collection fields rejecting local slices, maps and nested/
  generic collections of the same source type (#86). Rebuild canonical Go
  storage while retaining nominal, fixed-length, text and nullable contracts.
- Display the source exception class and message for uncaught native exceptions
  instead of an internal panic-wrapper pointer (#87). Preserve dynamic subclass
  names through source linking, bare rethrow, typed catches and message access;
  ordinary thrown Go errors retain their error message.

- Emit versioned Go-to-`.km` source-map sidecars for compiler-managed builds
  and optional `emit-go -source-map` output. Preserve physical Go coordinates,
  capture checked-input hashes and stable source-origin IDs, and support
  source-level failure lookup and cross-executable coverage consumers without
  runtime instrumentation or `//line` directives.

- Preserve explicit receiver parameters in method-expression signature help
  during incomplete calls, including parenthesized pointer types. Recover
  selector offsets across comments/whitespace and close nested delimiters
  without modifying editor documents or suggesting invalid method sets.

- Add imported Go method expressions (`pkg.Type.Method`, `(*pkg.Type).Method`
  and named-import aliases) with an explicit first receiver argument. Preserve
  value/pointer/interface and promoted method sets, variadics, multiple results,
  callback assignment, evaluation order and Go nil/panic behavior. Check unsafe
  policy and reject fields, ambiguous selectors and uninstantiated generic
  receiver types. Add editor completion and explicit-receiver signature help.

- Isolate closure-body nullable flow, loop exits and reachability from the
  enclosing body, with shared callable-flow boundaries for functions,
  constructors and methods. Check nullable mutation and Task return paths even
  when a closure is declared in unreachable outer code. Publish nested capture
  effects only after restoring the enclosing context, so unreachable closure
  creation does not invalidate an otherwise valid enclosing proof.

- Allow native classes, struct values/pointers, source interface values and
  distinct defined types to satisfy Go method constraints on source generics.
  Substitute generic/inherited method signatures and infer dependent arguments
  from their methods. Preserve public instance method sets, pointer-receiver
  rules, `Result` lowering, variadics, finite type sets and `comparable`;
  reject mismatched verified-text/nullability contracts instead of erasing them.

- Accept compile-time integer expressions in fixed-array type lengths, including
  source/imported constants, enum members, class static constants and constant
  `len`/`cap`/`min`/`max`. Fold lengths into ordinary Go array types while preserving
  source definition/reference/rename navigation. Reject runtime lengths, negative
  or fractional values, target-width overflow and declaration cycles.

## [0.4.6] - 2026-10-04

- Preserve verified-text storage checks through source structural interfaces
  and instantiated/inherited generic interfaces. Reject Go reflection/opaque
  interface escapes that conceal mutable `string` fields, while retaining raw
  `bstring` implementations and excluding incompatible generic method sets.

- Rename application attribution directories from `<output>.licenses/` to
  `<output>-licenses/`. Preserve existing legacy directories without modifying
  or deleting them; distribute the newly generated directory with the executable.

- Breaking text-contract change (intentional v0.4.6 compatibility exception): make `string`
  verified UTF-8 and add immutable arbitrary-byte `bstring` with `b"..."`
  literals. Runtime Go strings map to `bstring`; checked raw/byte-slice
  decoding returns `Result<string>` without silently replacing invalid bytes.
  Preserve text contracts through named types, generics and shared storage;
  check UTF-8 boundaries when slicing verified text.
- Migration: use `bstring` for raw Go data, shared Go string collections,
  callbacks and error messages (`Exception.message` / `.error()`). Handle
  `string(raw)` using `?`, an explicit result split, or direct result forwarding.
  `Response.text()` now returns `Result<string>`; use `rawText()` for the
  previous raw-body behavior. Update runnable documentation and Go examples.

- Add incoming FFI `borrowedArray` and registration-owned `retainedArray`
  inputs for scalar, enum and POD elements, with checked allocation sizes and
  transactional cleanup. Validate both C and Go layouts for owned-array results.
- Support multiple opaque handle arguments with stable, deduplicated lock
  ordering and registration leases. Reject copied handle/registration values
  without closing their original resources.
- Add `mainThread` FFI policy for normal Go executables, with startup thread
  pinning and checked wrong-thread errors.
- Support multiple call-scoped callbacks, subscription-only manifests and
  copied/mutable typed callback arrays. Preserve independent callback errors,
  original argument names and panic containment, including legacy `panic(nil)`.
- Isolate generated FFI parameter names from imports, locals and declarations;
  preserve manifest argument identities in callback diagnostics.
- Verify offline distribution/build of C-backed source packages through a
  separately versioned cgo Go module dependency.
- Refresh the user manual, syntax/type/built-in references and FFI documentation
  against implemented behavior, with executable property, decorator and
  multiple-result examples and explicit release availability.
- Correct existing installation, dependency, Go interop and error-handling
  documentation. Verify selected-archive checksum commands against missing
  assets/tampering and JSON check output against success, input and usage errors.
- Document construction-phase dispatch, per-instance defaults and initialization
  cycles with executable/rejected examples. Add generic property and finally/Task
  examples; clarify native JSON mutation versus constructor/validation contracts
  and raw DTO versus verified-text decoder boundaries.
- Document local import aliases with shared-storage examples, distinguish source
  symbol exports from public package submodules, and correct stale manifest/import
  examples. Verify the complete offline source-library workflow, generated output
  and dependency restoration without manifest/lock mutation.
- Document verified text versus raw immutable bytes and UTF-8 source encoding, with
  checked conversion/validation examples, invalid-byte/NUL behavior, slicing
  restrictions and precise escape/code-point documentation.

## [0.4.5] - 2026-10-02

- Collect original redistribution licenses, notices and patent grants alongside
  application binaries as `<output>.licenses/`, with target-specific Go/package
  inventories and executable/notice SHA-256 hashes. Cover Go/module replacements,
  external source packages, cgo source supplements and generated runtime helpers.
  Stop on missing/unsafe attribution; keep dependency operations offline and
  preserve old outputs or manually added notices on failure.

- Let `finally` await or detach a Task before an enclosing `return` or
  Result propagation (`?`) completes. Check Task ownership after the handler
  on each exit edge, while still rejecting missed or repeated consumption.
  Propagation inside `try` now exits the enclosing Result function through
  the same return control path as an explicit return, so `finally` runs and
  generated Go remains valid.

- Include intermediate try/catch states when checking exception handlers and
  finally blocks, rather than only their entry and normal completion states.
  Reject nullable reads after an interrupted path, including early returns and
  nested exceptions. Preserve explicit handler guards, finally restorations,
  normal-path facts and independent nested callable control state.

- Check value-switch case expressions in selection order, carrying nullable
  mutations and Task consumption to later tests, default and unmatched exits.
  Merge the possible first matches of grouped cases, and enter fallthrough
  bodies without rechecking their case expressions. Reject missed/repeated
  awaits while accepting tasks consumed on every real selection path.

## [0.4.4] - 2026-09-27

- Add typed decorator registration for classes, members, constructors and
  parameters, with checked construction and method/accessor invocation adapters.
  External libraries can use these contracts for dependency injection and
  routing without compiler-specific framework names. Concrete generic decorator
  construction/invocation remains outside the supported adapter surface.

- Allow instance field initializers to read earlier initialized fields and
  accessible inherited fields through `this.field`. Preserve base-before-derived
  initialization; reject later-field reads and receiver capture.

- Check all `select` channel operands and send values in source order before
  checking any case body, matching Go evaluation. Carry nullable mutations and
  Task consumption into every case, including `default`, while keeping receive
  assignment targets lazy. Reject repeated awaits across operands or bodies and
  accept tasks consumed by send/receive operands even when another case wins.

- Check three-clause `for` updates on both ordinary body completion and
  `continue`, including labeled continues from nested loops and switches.
  Reject nullable dereferences and repeated Task consumption on these paths,
  accept values restored by the update, and keep `break` paths independent
  of updates they do not execute.

- Check Task ownership across forward and backward `goto` edges. Reject jumps
  that skip an await/detach, repeat consumption, or leave/restart a binding
  while its task is pending. Preserve jumps with matching ownership states,
  fresh tasks on subsequent passes and independent callback labels.

- Track `break` and `continue` against their actual lexical or labeled targets
  across nested loops, switches and selects. Check pending tasks on every
  exited-scope edge, and retain nullable facts from the correct loop/switch
  exit. Tasks in scopes that survive the branch can still be awaited later;
  callbacks have independent branch-target stacks.

- Check Task ownership at Result propagation (`?`) as well as explicit returns:
  other pending tasks must be handled before the possible error exit. Callback
  returns, throws and propagation check only their own tasks, so unrelated
  outer tasks no longer prevent ordinary or mutually recursive local arrows.
  Task capture and unconsumed callback-local tasks remain errors.

- Narrow nullable values through short-circuit `&&`, `||` and `!`, including
  right operands, branches, guard returns and loop conditions. Retain mutation
  effects on each evaluation path and on a loop's false exit; calls cannot
  reuse invalidated member proofs. Track conditional Task awaits without
  treating skipped right operands as consumed. Generated Go keeps its native
  short-circuit evaluation order.

- Preserve source element/key contracts in native named collection ranges,
  channel send/receive/select, map deletion and named iterator ranges. Nullable
  elements require narrowing after reads, while permitted null sends and map
  keys remain usable. Named pointer-to-array views retain their element types;
  range integer identity, channel direction and iterator restrictions are unchanged.
  Editor completion now displays inferred range-binding types as well.

- Apply source nullable-contract checks to assignments, returns, arguments,
  constructors and generic class/interface upcasts, including nested named
  collections and callable types. Keep ordinary nullable widening and valid
  inheritance remapping. Preserve native named collection element qualifiers
  during indexing and slicing. Bound recursive generic storage checks by Go type
  identity rather than transient instantiation objects.

- Reject explicit native/Go type conversions that erase source nullable
  contracts, including function parameters, ordinary/Result/multiple returns,
  collection elements, struct fields and constrained generic conversions.
  Compatible conversions retain direct Go lowering, shared collection storage
  and Result propagation; nullable values must be narrowed before conversion.

- Check import/linker name collisions using the same Go identifier lowering
  as code generation. Avoid captures such as an imported `copy` binding being
  shadowed by an unrelated local `copy_`, including canonical package aliases.
  Diagnose unresolvable root and nested-local captures at the source reference;
  ordinary builtin calls and same-spelling local shadowing remain unchanged.

- Prevent source import/re-export aliases from being captured by unrelated
  local variables or type parameters after linking. Choose dependency and Go
  package names against lexical bindings, preserving source shadowing, shared
  mutable storage and editor identities. Diagnose remaining captures involving
  explicitly supplied root modules instead of silently selecting another value.

- Accept sole multiple-result arguments to permitted `unsafe.Add`, `Slice`
  and `String` calls. Check each result's pointer/integer contract, retain
  generic and nullable element types, and evaluate the producer exactly once.
  Fix inferred `unsafe.Add` result types emitting an invalid qualified name.

- Support `unsafe.Offsetof` on source struct and structural-object fields,
  including pointers, aliases, distinct types, private Go storage names and
  concrete generic instances. Preserve target layout and variable-size generic
  results without evaluating operands or changing native nullable-flow rules.
  Fix stale struct-alias storage metadata rejecting valid distinct conversions.

- Preserve compile-time `uintptr` values from permitted `unsafe.Sizeof`,
  `Alignof` and `Offsetof` calls using the selected Go target. Support constant
  aliases, exported/class constants, bounds checks and duplicate switch cases;
  variable-size generic results remain runtime values. Keep Go's unevaluated
  operands and nested `len`/`cap` constant-classification rules.

- Preserve selected target sizes while checking global and class constant
  initializers, including forward dependencies and unsigned complements.

- Check machine-width integer constants against the selected Go target before
  generation, including conversions, generic arguments, indices, array lengths,
  collection sizes and unsafe offsets. Preserve target-dependent unsigned
  complements and contextual runtime shifts. Use the same target sizes for
  generated Go validation; a locked target takes precedence over ambient GOARCH.

- Restore member completion while editing inside an existing selector, including
  imported generic classes and Go values. Recover unfinished calls, indexes and
  bodies at EOF without modifying the document, changing source offsets or
  exposing private/instance members through an invalid access path.

- Support local aliases in source and named Go imports (`import { A as B }`
  and `import go { Sprint as render }`). Preserve original type/storage identity,
  generic calls, source re-exports and unsafe permissions. Add editor completion,
  navigation, signature help and alias-local rename with collision checks.

- Fix decorator field/parameter type identities losing transparent aliases and
  conflating different generic instances. Use checked nominal types across
  class, interface and struct aliases/re-exports; preserve nullable contracts
  in generic arguments and leave unresolved generic consumer keys empty.

- Fix decorated overrides bypassing further-derived implementations. Method,
  getter and setter adapters now use the ordinary virtual dispatch slot across
  multiple inheritance levels, preserving Result failures and multiple returns.
  Reject uninitialized virtual receivers supplied through Go interop before
  calling a method body.

- Support checked decorator invocation of public getters and setters, including
  static properties, virtual overrides, and generic-independent static
  accessors. Preserve independent visibility, exact property types, receiver
  checks and arity checks.

- Support result-list methods through decorator invocation adapters. Return
  an ordered boxed `DecoratorValue[]` with exact per-slot contracts, preserving
  narrow types, nullable values, interfaces and concrete generic values. Keep
  ordinary error result slots separate from Result failure propagation and
  invoke instance/static, variadic and virtual methods exactly once.

- Harden external package source boundaries: reject entries, exports and
  relative imports under unhashed metadata directories, including symlink and
  case/trailing-dot aliases of `.git` and `.kinmokusei`.

- Preserve declared storage and source contracts across decorator values and
  all callable adapters. Fix numeric-width and typed-nil round-trips; reject
  nullable/context contract confusion, including nested collections/callbacks.
  Interface DI uses an explicitly boxed interface contract; open type-parameter
  payloads now produce a source diagnostic instead of erasing their contract.
  Resolve adapter parameter types before Go generation, including interfaces.

- Accept keyword-named members after `.` so decorator metadata such as
  `context.static` is accessible without special-case parsing.

- Bound LSP header size independently of payload size and reject duplicate
  Content-Length headers, including identical duplicates.

- Fix sending, select sending and closing class-valued channels returned by
  generic helpers. Reconstruct native Go storage without dropping source
  element types, nullable checks or send/receive direction restrictions.
  Accept these channels as generic arguments and prevent a compiler panic
  when storing inferred channels without cached Go storage in local variables.

- Accept constrained collection assignment with native class elements using
  Go storage compatibility plus per-term source nullability checks. Preserve
  invariant elements, array lengths and channel directions. Fix direct and
  checked receives from explicitly typed channels carrying native classes.

- Infer element/key types when generic wrappers forward constrained slices,
  arrays, maps and receive-capable channels to native generic helpers. Preserve
  caller type-parameter identity and contextual callback inference; ambiguous
  collection bounds and incompatible nullable elements remain rejected.

- Infer native generic arguments between named and unnamed slices, arrays,
  maps, pointers and channels, including imported Go collections and dependent
  callbacks. Keep named identity, array lengths, channel directions and nullable
  element checks enforced by argument compatibility.

- Infer native generic arguments across named and unnamed callback signatures,
  including scalar/multiple results, dependent arrows and generic methods.
  Preserve distinct function identity, nullable contracts and Result effects.

- Infer native generic type arguments from each callback result-list slot,
  including named function values, direct arrows, partially explicit arguments,
  generic methods, nested class arguments and dependent callback contexts.
  Diagnose conflicting results, mismatched arity and unsatisfied constraints.
  Preserve inferred arguments explicitly in Go output for interfaces nested
  inside callback result lists, consistently with single-result callbacks.

- Fix identical generic class result-list signatures being rejected for local
  arrows when Go storage types are unavailable. Compare individual result
  contracts while retaining nominal identity, type arguments and nullability;
  cover contextual/inferred arrows and inherited classes with regression tests.

- Apply class upcasts in multiple assignment to existing base-class variables,
  including generic and nullable classes, checked map lookups and channel
  receives. Capture results once before converting and assigning them; preserve
  blank targets, repeated targets, virtual dispatch and for-post use.

- Reject unused type conversions in statement and for-clause positions during
  source checking, including native, imported Go and type-parameter conversions.
  Keep explicit discards and ordinary function calls, with evaluation verified
  against handwritten Go.

- Diagnose unused value-only built-ins (including sole-call result expansion)
  in expression statements and `go`/`defer` statements before Go generation.
  Explicit `_ = ...` discards remain available; copy/delete/clear/close and
  user-defined functions shadowing built-in names retain statement use.

- Accept sole-call multiple-result arguments in `min`, `max`, and `complex`.
  Preserve runtime operand types, generic ordered constraints, complex64 width,
  single evaluation, NaN and signed-zero behavior; reject incompatible result
  types, wrong arity and spread syntax before Go generation.

- Expand collection built-in tuple arguments through explicit bindings in
  generated Go, avoiding a Go 1.26+ vet panic while retaining single evaluation,
  generic result types and eager capture for deferred calls. Vet remains enabled.

- Reuse ordinary call lowering for all Task launches, preserving inferred and
  explicit generic calls, generic method receivers, spread arguments, and
  contextual argument types such as `byte` and nil pointers. Generate fresh
  capture names so user variables cannot be shadowed by Task temporaries.

- Support sole-call multiple-result expansion in `append`, `copy`, and `delete`,
  retaining slice element and map key checks. Fix Task launch argument capture
  for multiple-result producers, including generic functions and methods;
  evaluate the callee/receiver and producer before starting the worker.

- Accept a multiple-result call as the sole unspread argument to functions,
  methods and variadic callables: `consume(produce())`. Generic source and Go
  functions support inferred and explicit type arguments. Check result
  count and each argument type while preserving single evaluation. Calls that
  need per-value source conversions must destructure first. Generic instance
  methods capture the receiver before expanding results, including when deferred.

- Add source function, method, arrow and function-type result lists such as
  `function cut(text: string): (string, string, boolean)`. Matching multiple-result
  calls can be forwarded directly, including contextual callbacks and generic
  function aliases. Preserve nullable contracts and type references in editor
  rename/references. Comma-separated returns (`return a, b`) check each value
  in its declared context, including numeric bounds and class upcasts.
  Multiple-result returns also cross try/catch/finally, preserving evaluation
  order, typed nil values, generic types and finally overrides. Arrow result
  lists can be inferred from forwarded calls or explicit return expressions,
  including forward dependencies and try/finally. Ambiguous nil/null results,
  mismatched branches and numeric overflow are diagnosed; multiple-result
  properties remain unsupported.

- Add method-only anonymous interface type syntax, for example
  `interface { read(offset: int): string; }`. Source declarations preserve
  exported method signatures and lower directly to Go anonymous interfaces;
  fields and unsupported private identities remain rejected.
  Structural class matching substitutes class type arguments and checks source
  nullable parameter/result contracts before Go storage erases their qualifiers.

- Allow enum members in typed class constant initializers. Their existing
  generated Go constant identity and underlying enum type are preserved.

- Add typed `static const` class members with compile-time scalar initializers,
  inherited visibility, forward/module references, generic-independent scope,
  exact constant operations and typed rounding. Emit public Go constants and
  support editor completion, navigation and rename. Reject mutation, address
  taking, runtime initializers and cycles, including cyclic constant array
  `len`/`cap` dependencies.

- Add explicitly initialized mutable static class fields, shared across generic
  instantiations and descendants, with visibility checks, addressable storage,
  collection/callable values and public Go package variables. Exclude static
  state from instance construction and JSON. Diagnose initialization cycles
  through fields, static accessors/methods and constructors. Editor completion,
  navigation and rename recognize static fields and module-level type scope.

- Add static getter/setter properties accessed through class names, with
  inherited owner lookup, independent visibility, ordered updates and public
  Go package functions. Generic classes may declare type-argument-independent
  static accessors. Diagnose global initialization cycles through static
  accessors and methods; keep ordinary assignments independent of getters.
  Reject local bindings that would shadow a selected generated static accessor
  or method, preventing calls from being silently redirected.

- Add instance getter/setter properties with independent visibility, generic
  and inherited types, read/write diagnostics and single-evaluation updates.
  Support virtual/abstract accessors, explicit and final overrides, partial
  accessor overrides and phase-local construction dispatch. Generated Go exposes
  accessor methods; LSP supports completion, navigation and inheritance-aware
  paired getter/setter rename. Interfaces can declare public property contracts,
  including generic/diamond inheritance and class or abstract-class DI.

- Extend permitted `unsafe.Slice`/`SliceData` calls to compatible pointer/slice
  type parameters and source class elements, preserving source nullability.
  Accept integer-valued untyped constants and contextual shifts in unsafe lengths
  and offsets; diagnose negative lengths and overflowing constant reference
  chains. The explicit unsafe permission and Go lifetime obligations are unchanged.

- Extend scalar constant checking for value switches: default the subject's
  type, reject overflowing subjects/cases, recognize constant expression and
  re-export chains, and account for floating-point rounding and interface
  dynamic-type identity when checking duplicates. Preserve Go's first-match
  behavior for repeated boolean/complex cases and runtime bindings. Separate
  value-switch and constant-case checks from channel/type-switch checking.

- Preserve contextual types for nonconstant shifts in assignments, returns,
  conversions, operators and generic calls. Diagnose overflowing left operands
  and floating-point shift contexts before Go generation, while accepting
  integer-valued untyped floating shifts in indices, slice bounds and allocation
  sizes. Keep runtime bindings typed and preserve evaluation and panic behavior.

- Prevent slice-allocation temporaries from shadowing user size bindings,
  including existing `makeSlice` calls with explicit capacity.

- Add `make[T](...)` for concrete, named and constrained slice, map and channel
  targets, preserving the requested type and source nullability. Check type-set
  compatibility, sizes and channel directions; retain ordered size evaluation,
  constructor slice-cardinality proofs and editor signatures/navigation. Existing
  element-oriented allocation helpers remain supported.

## [0.4.3] - 2026-09-19

- Automatically register a source import alias when `keika deps add` installs
  a Kinmokusei package. Derive it from the module name (ignoring a trailing major
  version), allow `--alias` overrides and reject collisions transactionally.
  No manual manifest edit or separate lock operation is needed.

- Split Go generation into declaration, class, type, statement, expression,
  Result, exception and runtime-support modules without changing generated code.

- Split the parser into grammar-focused files while retaining its shared token
  checkpoints, source spans and error recovery. No syntax or diagnostic changes.

- Keep an imported module's `main` binding module-local even when the entry
  has no same-named declaration. Imported constants, variables and ordinary
  functions named `main` no longer inherit entry-arrow restrictions or supply
  an accidental executable entry point. Retain source names in editor features.

- Add manifest `[imports]` aliases for external Kinmokusei source imports and
  re-exports, including submodules. Resolve aliases in the importing package's
  own manifest without changing canonical dependency or type identities.
  Validate reserved/colliding paths, preserve aliases through dependency edits,
  and remove aliases when their direct dependency is removed. Cover offline CLI
  workflows, compiler output identity, package isolation and editor navigation.

- Allow array-constrained type parameters as `copyArray` targets, including
  differing lengths, imported/re-exported constraints and generic class methods.
  Preserve element identity/nullability and shallow-copy semantics; compare
  generated behavior with independent Go implementations and add editor tests.

## [0.4.2] - 2026-09-19

- Include Go and applicable third-party license, patent and source notice
  materials in every CLI archive, collected from the actual build toolchain
  and target dependency graph. Verify their contents before publication and
  refuse unreviewed external dependencies. Preserve existing output directories.

- Broaden generic constraint intersections to safely discard disjoint collection
  shapes, array lengths, channel directions and nominal types. Support combined
  writable/readable bounds and slice/array/map narrowing through source/imported
  constraints, re-exports and generic class methods. Keep substitution-dependent
  matches and nullable conflicts rejected; add Go comparisons and editor/doc tests.

- Support send/receive, checked receives and `select` on channel-constrained
  type parameters, including imported bounds and generic class methods. Preserve
  element identity/nullability and reject incompatible directions or elements.
  Keep directional channel metadata through constraint substitution and class
  upcasts in select sends. Show inferred types for destructured locals in editor
  hover/completion. Add independent Go comparisons and editor/doc tests.

- Support `closeGoChannel` on send-capable channel type parameters, including
  mixed element types, imported constraints and generic class methods. Reject
  receive-only/non-channel bounds; retain evaluation, buffered-drain and panic
  behavior. Add independent Go comparisons, editor and executable-doc tests.

- Treat eligible `len`/`cap` calls on nullable fixed-array pointers as typed
  constants, including named arrays/pointers and generic elements. Preserve
  nil safety and runtime call/receive evaluation; diagnose constant bounds and
  negative sizes without narrowing the pointer. Keep explicit slice/array
  annotations in Go variable declarations, fixing nullable slice initialization
  with `null`. Add independent Go comparisons and editor regression coverage.

## [0.4.1] - 2026-09-19

- Add `keika new app` and `keika new library` with runnable/exported arrow-function
  samples, manifests, offline initial locks, README and ignore files. Support
  custom names, module paths and library license metadata. Refuse existing
  destinations and prepare toolchain-dependent state before publishing output.
  Verify generated libraries can be consumed through local replacements.

- Retain external-package editor context from workspace folders, including legacy
  initialization roots, without requiring an open consumer document. Handle
  workspace additions/removals with refreshed diagnostics and stale-request
  suppression. Restore definition, hover and document symbols for fields declared
  through constructor parameters, including generic classes.

- Resolve external libraries' Go imports from their public source graph rather
  than every file in the checkout. Follow imports, re-exports and public
  submodules; ignore unrelated samples and unfinished tests. Diagnose reachable
  source errors transactionally. Preserve shared local replacements when removing
  direct dependencies and prune replacements that become unreachable.

- Add external Kinmokusei source packages with package metadata, explicit entry
  and submodule exports, exact direct/transitive dependencies, consumer-owned
  sibling replacements, tagged Go-module acquisition, and locked content hashes.
  Integrate ordinary imports with checking, Go emission, builds, execution and
  LSP completion/navigation. Keep local source edits live and generated names
  independent of checkout/cache locations. Add dependency listing, source-package
  updates and lock-preserving fetch; default project commands to their entry.
  Schema 4 locks retain readable Go-only schema 3 compatibility. Normal builds
  and editor analysis disable private VCS and automatic toolchain downloads too.

- Support indexing and slicing type parameters with a common underlying slice,
  array, array-pointer, map, or string shape. Preserve named/parameter slice and
  string results, source OOP/nullability contracts, addressability, checked map
  lookups, bounds diagnostics, and Go runtime aliasing/panic/evaluation behavior.
  Diagnose overflowing or fractional constant map keys before Go generation,
  including ordinary and named maps. Add independent Go comparisons, editor
  tests, fuzz seeds, and executable documentation.

- Extend generic indexing to mixed array lengths, slices, and array pointers
  with identical element types. Support read-only byte indexing and two-index
  slicing over string/byte-slice unions, preserving the operand type. Check
  bounds against every possible array length and retain source nullability
  through generic method specialization and constraint argument validation.
  Reject incompatible nullable fields nested in object element contracts,
  including common-shape constraints.
  Add independent Go runtime comparisons, editor tests, and executable examples.

## [0.4.0] - 2026-09-18

- Share Result error-use tracking with lazy global arrow analysis, preventing
  a crash on split bindings and retaining unused-error diagnostics across
  forward dependencies and nested closures.

- Support `copyArray` and `viewArray` with slice-constrained type parameters,
  dependent elements, named slices/arrays, and generic class methods. Preserve
  class/interface identity and nullable element contracts when indexing or
  reslicing specialized arrays and pointer views. Keep Go's shallow copy,
  shared-view, zero-length/nil, short-source panic, and evaluation semantics.
  Add independent Go comparisons, diagnostics, editor tests, fuzz seeds, and
  executable documentation.

- Support `append` and `copy` with slice-constrained type parameters, including
  dependent element types, named slices, imported/linked constraints, generic
  class methods, contextual callbacks/objects, and byte/string operations.
  Preserve the destination type and Go's aliasing, overlap, growth, nil, and
  single-evaluation behavior. Insert required class upcasts for individual
  appended elements; enforce invariant generic identity and nested nullability
  for slice copies/spreads. Diagnose a missing spread-append source without
  crashing the compiler. Add differential, editor, fuzz, and executable examples.

- Support generic `clear` across slice/map type-set unions, and generic `delete`
  across maps with a common key type even when value types differ. Preserve
  source class identity and nullable keys, linked/imported constraints, generic
  class methods, nil behavior, shared storage, and operand evaluation order.
  Diagnose incompatible key types/qualifiers and numeric constant key overflow
  or fractions, including ordinary maps. Add Go differential, editor, fuzz, and
  executable documentation coverage.
  Isolate a Go 1.26/1.27 printf-vet crash on valid map-union deletion in the
  affected differential fixture; retain runtime tests and all other vet checks,
  and document the generated-module workaround.

- Preserve `min`/`max` constant values, precision, explicit types, and rounding
  through reference chains, source exports, and Go imports. Apply Go's ordered
  operand rules to named types, generic constraints, and mixed typed/untyped
  arguments. Check constant bounds, sizes, fractional results, overflow, and
  address-taking; retain runtime evaluation and storage for nonconstant inputs.
  Preserve contextual nonconstant shifts without losing left-operand overflow
  checks. Split ordered built-in analysis into its own file and add differential,
  editor, fuzz, and executable documentation coverage.

- Preserve typed `int` constants from fixed-array and array-pointer `len`/`cap`,
  including named/imported arrays, generic element types, reference chains, and
  compile-time bounds/size checks. Keep Go's unevaluated-operand behavior without
  suppressing function calls or channel receives. Support `len`/`cap` on generic
  type sets when every member supports the operation; these remain runtime values.
  Add Go differential tests, editor regressions, fuzz seeds, and executable docs.

- Preserve string and boolean constants through reference chains, source
  imports/exports, and Go constant imports. Keep named scalar types in operations
  and prefer typed arguments during generic inference. Support named booleans in
  conditions and constant-string `len` (typed `int`, measured in bytes); diagnose
  constant string index/slice bounds and taking a scalar constant's address.
  Keep calls, mutable copies, string slices, and loop bindings as runtime values.
  Add independent Go comparisons, editor regressions, and executable examples.

- Add abstract classes and bodyless abstract methods with explicit concrete
  overrides, generic dependency-injection types, multi-level inheritance and
  re-abstraction. Preserve interface/method-value dispatch and hierarchy identity.
  Diagnose direct construction, incomplete concrete classes, incompatible
  modifiers/signatures, and abstract super access. Preserve construction-phase
  dispatch with explicit panic on indirect unimplemented slots; omit abstract
  Go constructor factories. Add editor details/completion, regressions, and docs.
- Resolve local callable bindings before same-named top-level functions, so
  extracted methods and callback parameters obey lexical shadowing.

- Preserve numeric constant semantics through local and module reference chains,
  arithmetic, source export aliases, and Go constant imports. Retain precision,
  explicit types and rounding for integer contexts and narrow/generic arguments.
  Diagnose typed constant arithmetic overflow and taking a numeric constant's
  address; retain runtime storage for mutable values, call results, and loop
  initializers.
- Diagnose recursive comparable source type-set bounds that depend on unresolved
  array/struct element constraints instead of hanging during Go type resolution.
  Diagnose source struct constraint terms whose storage is not yet resolved
  instead of panicking. Preserve supported recursive pointer and method constraints.

- Support deliberate Result discard with local `const _ = call()`,
  `let _ = call()`, or `_ = call()`, preserving single evaluation and panics.
  Diagnose unused named local error bindings from Result splits instead of
  silently suppressing them in generated Go. Keep explicit split blanks and
  success-only discard with `const _ = call()?`; preserve type checks and Task
  consumption rules. Blank bindings no longer appear as local editor symbols.

- Compose imported Go type-set constraints with source constraints, including
  nested embeddings, unions, generic collection terms, and explicit
  `comparable` requirements. Preserve source element shapes, method contracts,
  inference, and linked export aliases. Diagnose empty sets and forbidden unions;
  prevent dependent comparable inference from panicking on uninitialized bounds.
- Enforce invariant interface and override method contracts, including nullable
  types nested in callbacks, collections, objects, and generic arguments.
  Reject conflicting inherited contracts and generic methods implementing
  non-generic requirements before Go generation. Preserve compatible source
  `Result<T>` implementations of Go multiple-result methods. Share method
  signature validation and separate interface declaration resolution.
- Compose source constraints with ordinary Go interfaces, including generic
  method contracts, method-only compositions, and type-set intersections.
  Preserve method requirements through constraint reuse and export aliases,
  diagnose conflicting signatures and lossy source type arguments, and offer
  constrained-method completion for generic parameters.
- Support source type-set intersections (`constraint Narrow = A & B`),
  including exact/underlying terms, generic constraint references, inferred
  collection elements, linked export aliases, and editor navigation. Emit Go
  interface embeddings; diagnose empty intersections, erased-nullability
  conflicts, and unmatched parameter-dependent terms before generation.
- Support export aliases (`export { local as publicName }`), including imported
  source bindings and export-from lists. Multiple public names retain one
  declaration and shared storage. Keep implementation-name and public-alias
  rename identities separate across chains, and prevent original names from
  leaking through alias imports. Preserve qualified Go type names when a source
  alias has the same spelling. Split source rewriting from module graph linking.
- Support named source re-exports with `export { name } from "./module"` and
  export lists selecting explicitly imported source bindings. Preserve original
  declaration/type identity, shared mutable storage, dependency initialization
  order, visibility, and editor navigation/refactoring across re-export chains.
- Support function values returning `Result<T>` or `Result<void>` in bindings,
  callbacks, returned closures, fields, collections, and channels. Preserve
  recursive captures, native named/generic function signatures, nullable result
  contracts, Go callback interoperability, and editor navigation/signatures.
  Result calls still require propagation, explicit splitting, or return.
- Support recursive arrows in three-clause loop initializers, preserving
  per-iteration bindings, mutable captures, condition/post evaluation order,
  labeled control flow, and editor navigation.
- Align the architecture and roadmap with Go-only output and direct Go lowering.
- Infer local arrow results through forward dependencies within consecutive
  declaration groups. Check each body once in the group's lexical environment,
  retain generic/receiver context, and preserve source-order capture effects.
  Unresolved recursive result cycles still require annotations.
- Diagnose uninstantiated Go generic functions used as values before Go
  generation, for both qualified and named imports. Direct generic calls and
  ordinary Go function values retain their existing behavior.
- Support local mutual recursion and forward references within consecutive
  direct arrow declarations.
  Peer names shadow outer bindings throughout the group; ordinary statements
  end the group. Preserve mutable storage, captures, initialization order, and
  editor navigation/completion, and show inferred local types in hover.
  Recursive/forward local storage that conflicts with a type, type parameter,
  or Go package name is diagnosed at the source reference.
- Infer module-level arrow results through forward declaration dependencies,
  including later inferred globals and linked-module callables. Check each
  dependency once in its own lexical context without changing runtime order;
  require annotations for unresolved recursive inference cycles.
- Diagnose raw NUL characters in source text, including strings and comments,
  before Go generation. Escaped NUL bytes in string values remain supported.
- Infer direct arrow callback types in native and imported Go generic calls,
  including generic methods, partial type arguments, dependent collection
  bounds, variadic callbacks, and callback-result inference. Resolve callback
  dependencies without reordering runtime arguments; preserve numeric constant
  checks, captures, and editor navigation for inferred parameters.
- Support self-recursive local `const` and `let` arrows with an explicit result
  or binding function type. Preserve lexical captures and mutable binding
  identity across reassignment, source-module linking, and editor operations.
  A direct arrow initializer now sees its own binding rather than an outer
  binding of the same name; other initializer expressions retain their scope.
- Accept an arrow immediately after a generic return type (`Box<int>=>`),
  preserving generic type spans and ordinary comparison/shift tokenization.
- Support arrow-style entry points (`const main = () => { ... }`) and emit
  module-level const arrows with unnamed function types as Go functions.
  Explicit signatures support recursion, mutual recursion, forward calls, and
  references to later globals. These callable declarations are not addressable;
  Go consumers now receive functions rather than assignable function variables.
- Infer arrow parameter and result types from matching function contexts in
  bindings, callbacks, returns, and fields. Infer block-body results when no
  result context is present, including nested arrows and try/finally. Preserve
  mutable function values and lexical captures, and improve arrow navigation,
  rename, completion, and inferred-signature hover.
- Diagnose cyclic global initialization through global/function references at
  the source binding while preserving legitimate function recursion.
- Add source-module exports: `export function`, `export class`, `export const`,
  other named declarations, and `export { name }`. Files with source exports
  expose only selected declarations; `export {}` exposes none. Files without
  source exports retain legacy import behavior. Preserve Go naming and C ABI
  rules, and support export-list navigation, references, and rename.
- Add named Go imports such as `import go { Println } from "fmt"`, retaining
  generic signatures, named types, constant precision, and variable identity.
  Support file-local bindings, qualified-import coexistence, shadowing,
  source diagnostics, editor navigation, completion, and signature help.
- Preserve constructor parameters that share their class's name without hiding
  the allocation type in generated Go, including generic and variadic calls.
- Diagnose malformed UTF-8 at its source byte, including inside strings and
  comments, instead of failing during generated Go validation. Unicode text
  and escaped arbitrary string bytes remain supported.
- Allow omitted statement/declaration semicolons at line breaks, before `}`,
  and at end of file. Expressions can continue across lines; three-clause
  `for` separators remain explicit. A newline immediately after `return` or
  `throw` now ends that statement, and break/continue labels stay on the same
  line. Keep a returned/thrown value on the keyword's line, or start a grouped
  expression there, when migrating multiline code.

## [0.3.0] - 2026-09-09

- Prevent invalid interface members from stalling parser recovery. Require a
  terminating final statement for value-returning functions, matching Go;
  switch/select breaks no longer count as guaranteed returns. Trailing
  unreachable statements after a return must be removed or moved before it.
- Preserve failing CI fuzz inputs as downloadable regression artifacts.
- Diagnose type parameters that hide their enclosing type in generated class
  constructors or generic method helpers; use a distinct type parameter name.
- Preserve actual numeric constant values in imported Go generic inference and
  reject overflow/fractional arguments. Native generic calls infer from typed
  arguments before defaulting mixed numeric constants, with explicit/partial
  arguments, variadics, generic methods, and editor signatures. Imported
  untyped floating/complex constants retain their kind and precision.
- Accept integer-valued untyped numeric constants in indexing, slicing, and
  collection/channel sizes. Check constant bounds and preserve integer context
  in ordered slice construction; retain precision and overflow checks through
  direct floating/complex constant references without folding runtime aliases.
- Add Go numeric literal bases, separators, decimal/hexadecimal floating-point
  exponents, leading-dot floats, and imaginary literals; preserve untyped
  constant precision and check representability at numeric storage boundaries.
- Add `complex64` / `complex128` and `complex` / `real` / `imag`, with Go-checked
  complex arithmetic and conversions, constant overflow diagnostics, typed
  constant rounding, generic operators, and editor completion/signatures.
- Support imported anonymous Go runtime interfaces without erasing their method
  sets, including method values, multiple results, variadics, collections,
  callbacks using Go aliases, generic source qualifiers, and editor completion.
  Preserve rejection of anonymous private methods and unsafe-policy violations.
- Accept generic closers immediately before assignment (`Box<int>=...` and
  nested `Box<Box<int>>=...`). Restore split tokens after speculative generic
  parsing, preserve source spans, and leave caller-owned lexer tokens intact.
- Allow source interfaces to extend imported Go runtime interfaces, including
  generic/diamond contracts, exported-name class implementations, parent
  upcasts, virtual dispatch, Result and variadic methods, and editor completion
  and signature help. Reject incompatible, private, unsafe-policy-denied, and
  unsupported inherited signatures before emission.
- Add reuse and union composition of source constraints, including generic
  references, nullable metadata preservation, cycle/overlap checks, and an
  expanded 100-term limit; generated Go retains named constraint references.
- Add source generic type-set constraints such as `constraint Slice<E> = ~E[]`,
  with checked and forward parameter bounds, declaration-cycle diagnostics,
  native class elements, linked-module isolation, editor navigation, and
  exported generic Go constraint declarations.
- Preserve source nullable qualifiers through collection-shaped bounds,
  dependent inference, and generic method-owner specialization; reject
  constraint matches that only agree after erasing nullability to Go storage.
- Reject concrete class/struct returns to an arbitrary generic type parameter;
  constraint satisfaction alone no longer bypasses assignment checking.
- Add dependent generic bounds with forward references, simultaneous bound
  substitution, constraint-based type inference, and per-owner generic method
  specialization. Preserve linked declarations and editor navigation, and
  distinguish imported Go `Map` types from the native map constructor.
- Document the planned KIR boundary with Go, C++, and Nim-for-C backend routes,
  keeping common semantics separate from target-specific library dependencies.
- Add range over source and imported collection-shaped type constraints,
  including embedded intersections, channel directions, function iterators,
  class/struct element identity, and positive fixed-array constructor proofs.
  Preserve class storage identities during declaration, support class elements
  in fixed arrays, and reject range annotations that imply an ungenerated upcast.
- Add class instance field initializers with per-construction evaluation,
  base/derived ordering, generic and linked-module support, independent lexical
  scope, definite initialization, exception behavior, and editor navigation.
- Run isolated compiler differential tests in bounded parallel groups, retain
  sequential environment-changing fixtures, and preserve explicit test
  parallelism settings.
- Add `T(value)` conversions to in-scope type parameters, with constraint and
  constant checks, generic constructor/method support, linked modules, editor
  navigation, and Go-compatible runtime behavior.
- Add function iterator ranges, including Go `iter.Seq` / `iter.Seq2`, generic
  and virtual class iterator methods, zero/one/two-value yields, control transfer,
  defer, and conservative nullable-field invalidation.
- Show inferred range-binding types in editor hover, preserve escaped Go names
  for type parameters, and recognize returns inside nested lexical blocks.

- Add integer `for ... of` ranges with named types, single-underlying-integer
  generic constraints, fresh captured bindings, and constant-bound constructor
  initialization proofs, backed by handwritten-Go differential tests.
- Add source interface `extends` with multiple and diamond bases, generic
  substitutions and inference, inherited class contracts, ancestor assignments,
  cycle/signature diagnostics, linked modules, and editor support.
- Validate generic class-to-interface assignments using instantiated parameter
  identities, not matching type-parameter spellings from different declarations.
- Report malformed or truncated `else` blocks without a parser panic.

- Add source-declared exact and underlying type-set constraints with
  `constraint Name = T | ~U`, including relative imports, editor support,
  compile-time misuse diagnostics, and handwritten-Go differential coverage.
- Add generic class and struct methods with inference, explicit or partial type
  arguments, constraints, value/pointer receiver behavior, inheritance and
  `super`, arbitrary expression receivers such as `new Box().method<T>()`,
  editor support, and public generated-Go helper functions.
- Keep generic type substitutions scoped to their declarations across
  inherited methods, receivers, and enclosing callers, preventing same-name
  type parameters from being confused or incorrectly inferred.
- Infer function and method type arguments from native generic classes,
  structs, and interfaces, including nested collection/pointer shapes and
  remapped class ancestors. Apply class upcasts to generic-call arguments
  while preserving reference identity and single evaluation.
- Accept constructor field initialization through directly length-guarded
  nonempty collection ranges while preserving conservative rejection for empty
  paths, mismatched collections, intervening mutations, and channels. A
  terminating empty guard clause may prove the immediately following range
  nonempty. Side-effect-free `&&`, `||`, and negated compound guards combine
  proofs for one or more collections without accepting ambiguous branches.
  `switch (len(collection))` also proves grouped positive cases and a default
  branch that follows an explicit zero case, while fallthrough remains
  conservative and effectful case expressions invalidate the proof. An outer
  length fact now also reaches both sides of an immediately nested,
  side-effect-free condition. Side-effect-free local `const` and `let`
  declarations may intervene before the range or nested condition, including
  in length switches and after terminating empty guards.
- Allow block-bodied callbacks declared inside constructors to return from
  their own body, including nested callbacks and `Result` returns. Keep early
  constructor returns and deferred `super()` constructor calls rejected.
- Correct the Visual Studio Code grammar's source suffix to `.km` and add
  compatibility CI for Go 1.24 and 1.25. CI now performs bounded fuzz
  exploration, mandatory C ABI/FFI execution, goroutine-leak checks, compiler
  benchmarks, exact diagnostic contracts, and assertion-aware Go differential
  validation.

## [0.2.0] - 2026-09-04

- Rename the language from **OnsenTamago** to **Kinmokusei** (金木犀, romanized
  *kin-moku-sei*). The command is now `keika`, source files use `.km`,
  project metadata uses `kinmokusei.toml` and `kinmokusei.lock`, and compiler state is
  stored in `.kinmokusei`.
- Rename the Go module, standard-library import prefix, Visual Studio Code
  identity, release artifacts, generated C ABI support names, and generated
  implementation identifiers consistently with the Kinmokusei identity.
- Document the intentionally breaking v0.1 migration in
  [docs/migrating-from-v0.1.md](docs/migrating-from-v0.1.md).
- Add generic class static methods, generic class inheritance and virtual
  dispatch, descendant-aware class downcasts, and stable generic JSON interop.
- Add Go 1.23-compatible generic aliases, exported Go type-set constraints, and
  distinct types whose underlying representation is a native struct.
- Publish the initial VitePress language guide and keep its executable examples
  checked against the compiler.

## [0.1.0] - 2026-08-31

- First public preview, released under the **OnsenTamago** name with the
  `ontama` compiler command, `.otm` source extension, and matching Visual Studio
  Code client.
- TypeScript-inspired language syntax compiling to deterministic, readable Go.
- Go modules and package interop, classes and interfaces, native structs,
  generics, explicit errors and exceptions, null safety, concurrency, HTTP, and
  checked C ABI/FFI boundaries.
- Independent handwritten-Go differential testing for every registered
  Go-equivalent runtime contract.
- Release archives built with Go 1.27 and checked against supported Go 1.23,
  Go 1.26, and Go 1.27 toolchains.

[Unreleased]: https://github.com/puffball1567/kinmokusei/compare/v0.4.22...HEAD
[0.4.22]: https://github.com/puffball1567/kinmokusei/compare/v0.4.21...v0.4.22
[0.4.21]: https://github.com/puffball1567/kinmokusei/compare/v0.4.20...v0.4.21
[0.4.20]: https://github.com/puffball1567/kinmokusei/compare/v0.4.19...v0.4.20
[0.4.19]: https://github.com/puffball1567/kinmokusei/compare/v0.4.18...v0.4.19
[0.4.18]: https://github.com/puffball1567/kinmokusei/compare/v0.4.17...v0.4.18
[0.4.17]: https://github.com/puffball1567/kinmokusei/compare/v0.4.16...v0.4.17
[0.4.16]: https://github.com/puffball1567/kinmokusei/compare/v0.4.15...v0.4.16
[0.4.15]: https://github.com/puffball1567/kinmokusei/compare/v0.4.14...v0.4.15
[0.4.14]: https://github.com/puffball1567/kinmokusei/compare/v0.4.13...v0.4.14
[0.4.13]: https://github.com/puffball1567/kinmokusei/compare/v0.4.12...v0.4.13
[0.4.12]: https://github.com/puffball1567/kinmokusei/compare/v0.4.11...v0.4.12
[0.4.11]: https://github.com/puffball1567/kinmokusei/compare/v0.4.10...v0.4.11
[0.4.10]: https://github.com/puffball1567/kinmokusei/compare/v0.4.9...v0.4.10
[0.4.9]: https://github.com/puffball1567/kinmokusei/compare/v0.4.8...v0.4.9
[0.4.8]: https://github.com/puffball1567/kinmokusei/compare/v0.4.7...v0.4.8
[0.4.7]: https://github.com/puffball1567/kinmokusei/compare/v0.4.6...v0.4.7
[0.4.6]: https://github.com/puffball1567/kinmokusei/compare/v0.4.5...v0.4.6
[0.4.5]: https://github.com/puffball1567/kinmokusei/compare/v0.4.4...v0.4.5
[0.4.4]: https://github.com/puffball1567/kinmokusei/compare/v0.4.3...v0.4.4
[0.4.3]: https://github.com/puffball1567/kinmokusei/compare/v0.4.2...v0.4.3
[0.4.2]: https://github.com/puffball1567/kinmokusei/compare/v0.4.1...v0.4.2
[0.4.1]: https://github.com/puffball1567/kinmokusei/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/puffball1567/kinmokusei/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/puffball1567/kinmokusei/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/puffball1567/kinmokusei/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/puffball1567/kinmokusei/releases/tag/v0.1.0

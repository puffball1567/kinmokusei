---
title: Releases and compatibility
description: Understand Kinmokusei pre-1.0 release status, version matching, generated API expectations, and migration policy.
---

# Releases and compatibility

Kinmokusei is currently pre-1.0. Released behavior is tested and documented, but source syntax, CLI details, and generated public APIs may change between minor versions while the language converges.

## Documentation version and release tag

The navigation label **v0.4** identifies the language version described by this site. Published compiler and editor artifacts are identified by a matching release tag; use the release list to confirm which artifacts are available before installing.

When a version is tagged, use these sources for different questions:

| Question | Authoritative source |
| --- | --- |
| What does this compiler accept? | Documentation matching the installed compiler release |
| What changed in the repository? | [`CHANGELOG.md`](https://github.com/puffball1567/kinmokusei/blob/main/CHANGELOG.md) and the tagged release notes |
| Which files can I install? | Assets and `SHA256SUMS` on the tagged GitHub release |
| Is a generated C boundary compatible? | The prior manifest plus `keika abi check` |

A migration requirement exists when the release notes identify a source, lock, CLI, generated-API, or boundary change. The documentation version alone does not replace those notes.

## Version policy

The pre-1.0 v0.4.x series delivers compatible feature additions and fixes in
patch releases. This project policy differs from strict SemVer feature numbering.
Intentional source or public API breaks normally require a minor release and
migration notes; compiler fixes may newly reject invalid programs and are
documented. v0.4.6 is an explicit exception: verified text changes source/public
APIs in this patch release. Review the migration notes below before upgrading.

v0.5 is the milestone for completing the audited Go language compatibility work,
with independent runtime comparisons and documented deliberate language
differences. Statement coverage and package import counts are not measures of
complete language compatibility. OOP improvements continue during v0.4.x.

## v0.4.22 highlights

- Use [recursive `comparable` bounds](../book/functions-and-generics#constraints)
  with named alternatives and methods that accept or return the constrained type.
- Preserve pointer and channel alternatives such as `~*Box<T>` and fixed-array
  alternatives with finite recursive element layouts. Go packages can consume
  exported functions and generic types with these bounds.

On supported Linux and macOS installations, run
`keika update --version v0.4.22`. Install the matching VSIX separately.

## v0.4.21 highlights

- Infer and forward type arguments across
  [generic intersection bounds](../book/functions-and-generics#constraints),
  including matching unions and multiple-result calls.
- Use [self-referential `comparable` bounds](../guide/functions-and-generics)
  with independent scalar, fixed-array, pointer, or channel alternatives.
- Call eligible fixed-argument Go methods with
  [optional chaining](../reference/types#nullability) when they return a private
  Go type.
- Pass [empty slice and map literals](../reference/go-interop#type-shapes)
  to fixed parameters of non-generic Go functions, including parameters with
  private Go types.

On supported Linux and macOS installations, run
`keika update --version v0.4.21`. Install the matching VSIX separately.

## v0.4.20 highlights

- Pass [collection literals](../reference/go-interop#type-shapes)
  to Go APIs whose slice elements, fixed-array elements, or map keys or values
  use private Go types.
- Use [optional chaining](../reference/types#nullability) on eligible Go
  receivers when a zero-argument method returns a private Go type.
- Preserve Go's assignment and evaluation rules for private interface
  arguments and runtime shifts in generic Tasks and deferred calls.
- Native `keika run` uses the caller's working directory, so relative paths
  resolve from where the command ran.

On supported Linux and macOS installations, run
`keika update --version v0.4.20`. Install the matching VSIX separately.

## v0.4.19 highlights

- Initialize maps with [literal entries and computed keys](../reference/types#map-literals).
  Fresh collection literals can infer their types from other arguments or the
  destination.
- Pass [generic callbacks](../guide/functions-and-generics) whose Go
  signatures infer private types, and forward multiple Go results to a Task.
- Assign multiple results to fields, indexed elements and pointers with Go's
  evaluation and write order. Deferred generic Go calls preserve argument
  types when registering the call.
- Keika uses the installed toolchain selected by
  [`GOTOOLCHAIN`](../reference/compatibility#toolchains-and-platforms).

On supported Linux and macOS installations, run
`keika update --version v0.4.19`. Install the matching VSIX separately.

## v0.4.18 highlights

- Use [string enums and typed data variants](../book/types-and-values#string-enums).
  The compiler checks nested `match` coverage. The editor understands
  variant constructors, references and renames.
- Select declarations and imports with [target branches](../reference/project-files#target-branches-in-source).
  The consumer's locked platform controls selection in dependencies.
- Call [`nextFrame()`](../reference/standard-library#waiting-for-a-browser-frame)
  in a browser loop. [Run Wasm commands](../reference/cli#running-webassembly)
  with Node.js or a custom host.
- Set `[project].go-version` to `"1.24"` or higher, use a matching or newer
  toolchain and run `keika deps lock` to use [Wasm exports, strings and
  buffers](../reference/go-interop#calling-kinmokusei-from-the-host) or
  [WASI reactors](../reference/cli#building-a-wasi-reactor).

On supported Linux and macOS installations, run
`keika update --version v0.4.18`. Install the matching VSIX separately.

## v0.4.17 highlights

Declare a WebAssembly host function in a `.km` file with `//go:wasmimport`
and a top-level function signature. Use `export` to share the binding with
other Kinmokusei modules. The compiler checks the target and numeric
signature before emitting Go.
[Host declarations and JavaScript setup](../reference/go-interop#webassembly-host-functions)

On supported Linux and macOS installations, run
`keika update --version v0.4.17`. Install the matching VSIX separately.

## v0.4.16 highlights

- Build a browser module with `keika build -o app.wasm` after locking a
  `js/wasm` target. Go dependencies can declare host imports with
  `//go:wasmimport`. [Target settings](../reference/project-files#target)
- Use `new<int>()` to allocate a zero value or `new(42)` to allocate a
  copy of an initial value. [Pointer allocation](../reference/built-ins#allocation)
- Pass generic callbacks directly to functions whose signatures determine
  private Go types, including deferred calls and Tasks.
  [Go interoperability](../reference/go-interop)
- Receive into multiple destinations in a `select` case with Go's write
  order. If a later write panics, earlier writes remain visible.

On supported Linux and macOS installations, run
`keika update --version v0.4.16`. Install the matching VSIX separately.

## v0.4.15 highlights

- A Kinmokusei library can keep a local Go replacement such as `./ffi` in its
  development manifest. Consumers resolve the declared Go dependency version
  and apply their own replacement table.
  [Project-file reference](../reference/project-files)
- Store a generic method as a callback with `counter.add<int>`. Use
  `(*Counter).add<int>` when the caller supplies the receiver.
  [Method expressions](../guide/classes-and-structs#native-method-expressions)
- Use generic string-or-byte-slice sources with `copy` and spread `append`.
  Use `viewArray<P>` to share a slice's storage through a fixed-array pointer.
  [Built-in functions](../reference/built-ins)

On supported Linux and macOS installations, run
`keika update --version v0.4.15`. Install the matching VSIX separately.

## v0.4.14 highlights

- Restore missing or modified generated Go dependency files with
  `keika deps fetch`. Use `keika deps lock` after intentional changes to
  `kinmokusei.toml`. [Dependency workflow](../guide/external-packages#update-inspect-and-restore)
- Use the embedded `kinmokusei/console` module for `console.log`,
  `console.warn`, and `console.error`.
- Match enums, `Result`, checked types, and slice rest patterns with more
  precise exhaustiveness checks.
- Use Go-style scoped initializers, grouped type-switch cases, and
  subjectless value switches.
- Embed named interfaces and apply tighter checks to dependent generic
  bounds and `comparable` intersections.

On supported Linux and macOS installations, run
`keika update --version v0.4.14`. Install the matching VSIX separately.
Existing locks with restorable Go module files can be used with
`keika deps fetch`.

## v0.4.13 highlights

Use matching v0.4.13 compiler and editor artifacts.

- Checked `re"..."` literals produce a `Regex` with methods to test text,
  extract captures and replace matches.
- Exhaustive `match` expressions support literal and regex tests, record and
  sequence patterns, nullable bindings and guards.
- [Go-style and TS-style value switches](../book/control-flow#value-switch)
  use different clause forms. Go-style braced cases use `fallthrough`.
  TS-style colon clauses continue at the end of a case and use `break` to exit.
- Embed source and Go structs, native distinct value types, and named Go
  interfaces. Native structs can satisfy Go interfaces and method bounds in
  Go generic calls while preserving their concrete types.
- Use named results and bare returns, explicit-receiver class method
  expressions, source interface and struct constraints, and calls through
  constrained callback types.

### Upgrading from v0.4.12

On supported Linux and macOS installations, run
`keika update --version v0.4.13`. Release archives and the matching VSIX are
available on the [v0.4.13 release](https://github.com/puffball1567/kinmokusei/releases/tag/v0.4.13).
Libraries using these features can declare `min-kinmokusei = "0.4.13"`.

## v0.4.12 highlights

Use matching v0.4.12 compiler and editor artifacts.

- Optional member/index/call chains (`?.`), lazy `??` defaults and checked
  absence handling for map reads, channel receives and optional value results.
- Destination-type inference and leading partial arguments for source/Go
  generic function values, including higher-order callbacks and editor support.
- Stronger native non-null contracts across parameters, storage, multiple
  results, Result success paths and mixed generic bounds. Go-owned nested and
  cyclic data is checked when a native reference is read.
- Correct source evaluation order, function-scoped `defer` across handlers and
  enclosing-function control flow through iterators; faster nested-loop checks
  and bounded syntax/generic-instantiation diagnostics.
- Comment-preserving dependency edits, canonical prerelease/pseudo-version
  handling, C ABI semantic/enum compatibility checks and FFI name isolation.

### Migrating from v0.4.11

Update with `keika update --version v0.4.12` on supported Linux/macOS
installations, or install the release archive manually. Install the matching
VSIX separately. Libraries relying on these changes should require
`min-kinmokusei = "0.4.12"`.

Recheck programs that used absent map/receive/assertion/Result payloads or raw
`nil` as a native non-null value. Use `T | null` for absence, `??` for defaults,
and the matching success flag/error before reading checked payloads. Zero-filled
reference slices need nullable elements or initialization through appends.
Postfix `!` remains a runtime assertion with a source-located panic.

Outgoing C ABI manifests now use schema 2. Regenerate schema 1 baselines from
their original sources before comparing new manifests. Review the
[v0.4.12 release notes](https://github.com/puffball1567/kinmokusei/releases/tag/v0.4.12),
[nullability](../reference/types#nullability),
[generic function values](../guide/functions-and-generics#contextual-function-values)
and [ABI checks](../guide/c-ffi#detect-abi-breaks).

## v0.4.11 highlights

Use matching v0.4.11 compiler and editor artifacts.

- `keika versions` lists retained compiler bundles, including inactive versions,
  without network access or execution. `keika versions --remote` explicitly
  lists official stable release candidates for the current platform.
- `keika use X.Y.Z` also accepts the numeric version spelling. The independent
  `keika-use versions` command keeps inventory available after a downgrade.
- Opaque Go interface errors explain verified UTF-8 storage restrictions and
  recommend raw input DTOs followed by checked construction (#99).
- `T | null` is rejected at its declaration unless the constraint guarantees
  a nil representation. Valid nil-capable unions and generic pointer/slice
  containers remain supported (#114).

### Migrating from v0.4.10

Use `keika update --version v0.4.11` on supported Linux/macOS installations,
or install the release archive manually, then install the matching VSIX.
Run `keika use v0.4.11` from the newer compiler to refresh an existing management
snapshot before downgrading if you want to retain `keika-use versions` support.

Unconstrained nullable parameters previously passed checking but could fail
generated-Go validation. Add an appropriate nil-capable constraint, use a
pointer/collection container, or represent presence explicitly for arbitrary
scalar and struct types. No nullable wrapper is introduced. Libraries relying
on these additions should declare `min-kinmokusei = "0.4.11"`.

See [version inventory](../reference/cli#version-inventory-since-v0411),
[nullable types](../reference/types#nullability),
[input staging](../guide/input-adapters) and the
[v0.4.11 release notes](https://github.com/puffball1567/kinmokusei/releases/tag/v0.4.11).

## v0.4.10 highlights

Use matching v0.4.10 compiler and editor artifacts.

- Generic native class downcasts preserve source contracts rather than relying
  only on erased Go type identity. `Box<bstring>` does not become `Box<string>`;
  nested, nullable and nominal arguments remain distinct (#140).
- Safe scalar `inspect*` observations, audited direct `fmt.Sprintf`, generic
  `jsonSnapshot` encoding with text-only errors, and typed error-extraction
  adapters improve reusable generic libraries without exposing reflection
  capabilities (#138).
- `kinmokusei/input` supplies staged raw reading, checked native construction
  and success-only publication for JSON/query/URI/form adapters. Framework
  policies remain explicit; callback side effects are not rolled back (#141).
- Fresh generic literals use explicit and preceding typed arguments as context
  while existing shared text storage remains invariant (#137).
- Linux/macOS `keika use` and independent `keika-use` select exact stable
  versions, including downgrades, with verified cache reuse and `--offline`.

### Migrating from v0.4.9

Update with `keika update --version v0.4.10` on supported Linux/macOS
installations, or install the release archive manually. Install the matching
VSIX separately. Libraries using these additions should require
`min-kinmokusei = "0.4.10"`.

Native generic checked casts now reject mismatched or unknown source proofs;
forced casts panic. A direct generic Go entry point does not establish native
text/nullability contracts. Use a Kinmokusei factory when a value must later
round-trip through a native downcast; public Go projection helpers are not
native validators.

Generic JSON input still needs a concrete raw reader and checked constructor;
the new module does not authorize unclassified writable `*T` boundaries.
Snapshot errors preserve text rather than reflection-bearing error identity
or unwrap chains. Review [generic Go adapters](../guide/safe-go-adapters),
[input staging](../guide/input-adapters), [version switching](../learn/installation#switch-compiler-versions)
and the [v0.4.10 release notes](https://github.com/puffball1567/kinmokusei/releases/tag/v0.4.10).

## v0.4.9 highlights

Use matching v0.4.9 compiler and editor artifacts.

- An audited direct-call contract for `reflect.DeepEqual` permits unconstrained
  native generic values, verified-text containers, nested records and nullable
  classes without unsafe permission. Namespace/named aliases, multiple-result
  arguments and Task/defer calls retain ordinary Go comparison behavior (#131).
- Nullable source classes converted to nullable source/Go interfaces preserve
  null instead of boxing a typed nil pointer. This includes `error | null`,
  generic owners, linked modules and collection elements. Non-null references
  and dispatch are preserved, and the source is evaluated once (#116).

### Migrating from v0.4.8

Linux/macOS installations with write access can use `keika update`; Windows
users still replace the compiler manually. Install the matching VSIX separately.
Libraries using the comparison contract or null-conversion correction should
declare `min-kinmokusei = "0.4.9"`.

The comparison permission belongs to the resolved package function and exact
signature, not to similarly named methods or arbitrary function values. Keep
the direct `reflect.DeepEqual` call inside a source wrapper. `reflect.ValueOf`,
JSON, formatting and interface assertions retain their existing checks.
Existing raw Go interfaces containing typed nil retain Go semantics; this fix
does not complete the broader null/zero-value audit. See
[read-only comparison](../guide/go-interop#read-only-comparison) and the
[v0.4.9 release notes](https://github.com/puffball1567/kinmokusei/releases/tag/v0.4.9).

## v0.4.8 highlights

Use matching v0.4.8 compiler and editor artifacts.

- `keika update` verifies and installs official stable compiler releases on
  Linux/macOS. `--check` reports availability without changes, including on
  Windows; `--version vX.Y.Z` selects an exact stable release. Bundled license
  files and older versioned installations are retained.
- Safe scalar union bounds containing verified `string` now work at Go
  `any`/interface boundaries. Open type parameters and unions with shared
  mutable verified-text storage remain rejected (#127).
- Structural object initializers preserve source order for calls and channel
  receives without changing structural type identity or JSON names (#115).
- Compiler diagnostics reject local bindings in the `__kinmokusei` runtime
  namespace and constructor-factory shadowing before emitting Go (#113).
- `keika deps list --help` shows usage before project-directory resolution;
  unknown flags are rejected and `--` allows flag-like directory names (#93).

### Migrating from v0.4.7

Install v0.4.8 once using a release archive or `go install`: v0.4.7 does not
yet provide `keika update`. Later Linux/macOS updates can use that command.
Windows users can check availability but still replace the compiler manually.
See [compiler installation and updates](../learn/installation#update-the-compiler).

Recheck code that declares compiler-runtime names or shadows a generated
constructor factory at a `new` expression. Such programs now receive an early
diagnostic instead of invalid generated Go or runtime helper capture. The
verified `string` / raw `bstring` split and null-safety boundaries are unchanged.
Libraries relying on the scalar-union correction should declare
`min-kinmokusei = "0.4.8"`. See the
[v0.4.8 release notes](https://github.com/puffball1567/kinmokusei/releases/tag/v0.4.8).

## v0.4.7 highlights

Use matching v0.4.7 compiler and editor artifacts. This patch publishes the
accumulated compiler/editor improvements and the clockwork osmanthus artwork.

- Runtime-checked postfix `!`, conservative nullable assignments from Go values,
  and direct completion for asserted receivers.
- Go and native explicit-receiver method expressions, including direct generic
  receiver applications and aliases of concrete instantiations.
- Fully instantiated generic function values and structural source/anonymous
  interface bounds with dependent inference and checked source contracts.
- Native values satisfying Go method constraints without erasing text,
  nullable, Result, variadic or method-set requirements.
- Compile-time constant expressions in fixed-array lengths, with editor
  definition/reference/rename support.
- Go declaration/documentation hover, direct Go-source definition navigation,
  and Go-to-`.km` source-map sidecars for diagnostics and coverage consumers.
- Recursive-type validation, native collection storage, `for` initializer types,
  closure flow, native exception messages and `keika run` exit-status fixes.
- New transparent mechanical-osmanthus hero, logo, favicon and PNG social card.

### Migrating from v0.4.6

An explicit `T | null` variable receiving a raw Go reference stays nullable.
Check it before accessing members or use [postfix `!`](../reference/operators#assertions-and-conversions)
when absence is a programming error. Postfix `!` evaluates once and panics at
the source location on nil; it is not an erased assertion or a Result handler.
Go interfaces containing typed nil pointers retain Go's interface semantics.
The verified-text contract from v0.4.6 is unchanged.

Recheck source libraries against the stronger type/contract diagnostics, and
declare `min-kinmokusei = "0.4.7"` when relying on the new functionality.
See the [v0.4.7 release notes](https://github.com/puffball1567/kinmokusei/releases/tag/v0.4.7)
for the complete upgrade summary. The broader null/zero-value safety audit is
still in progress; this release is not a declaration of complete Go coverage.

## v0.4.6 highlights

Use matching v0.4.6 compiler and editor artifacts. This release includes an
intentional source/API compatibility change despite its patch version number.

- Application attribution directory naming changes from `<output>.licenses/`
  to `<output>-licenses/`, without modifying or deleting legacy directories.
- Incoming FFI typed `borrowedArray` inputs and registration-owned
  `retainedArray` inputs for scalar, enum and POD elements.
- Verified UTF-8 `string` and raw immutable `bstring`, checked decoding and
  text slicing. Go strings and error messages are raw;
  `Response.text()` returns `Result<string>` and `rawText()` preserves bytes.
- Multiple opaque handle arguments with ordered, deduplicated locking and
  registration lifetime leases; value-copy protection for resource objects.
- `mainThread` policy for normal Go executables, including startup
  `runtime.LockOSThread` and wrong-thread errors instead of implicit dispatch.
- Multiple call-scoped callbacks, copied/mutable typed callback arrays,
  subscription-only manifests and checked array allocation bounds.
- Stronger FFI cleanup, callback failure attribution, generated parameter-name
  isolation and `panic(nil)` containment.
- Verified-text storage checks across structural interfaces and instantiated
  generic/interface inheritance, preventing hidden-field reflection escapes.
- Updated user manual, syntax/type/built-in references and executable examples,
  including offline source-library and C-backed package workflows.

The [FFI guide](../guide/c-ffi) and [manifest reference](../reference/c-ffi-manifest)
describe the expanded surface. The matching
[v0.4.6 release notes](https://github.com/puffball1567/kinmokusei/releases/tag/v0.4.6)
include migration examples; use tagged documentation for older compilers.

### Migrating from v0.4.5

Use `bstring` for arbitrary Go strings, shared Go string collections and callback
parameters. Ordinary `string` literals and scalar text can widen to `bstring`,
but raw data cannot become verified text by assignment or interface assertion.
Decode it using `string(raw)` and handle the `Result<string>` with `?`, an
explicit split or direct result forwarding. Byte-slice decoding copies a
snapshot; invalid bytes are rejected without replacement.

`Response.text()` now returns `Result<string>`. Use `rawText()` when the previous
arbitrary-byte behavior is intended. `Exception.message` and `.error()` return
raw text. Verified string slicing checks UTF-8 boundaries; slice `bstring(text)`
for arbitrary byte offsets. Go-generated public APIs still use Go `string`, so
external callers must honor verified-text contracts or use a raw-data facade.

Libraries relying on this behavior should declare `min-kinmokusei = "0.4.6"`
and release updated versions. Already published dependencies may need their own
source migration. See [text at the Go boundary](../guide/go-interop#text-at-the-go-boundary)
and [strings and Unicode](../book/types-and-values#strings-and-unicode).

## v0.4.5 highlights

- Application binaries from `keika build` now include `<output>.licenses/` with
  original Go/module/source-package notices, generated-runtime attribution and
  a target-specific inventory with executable and notice hashes.
- Missing dependency license text stops the build. Offline dependency policy,
  old outputs and manually added notice files are preserved.
- Nullable/Task checking follows intermediate exception states, `finally`
  cleanup and ordered value-switch selection.

Ship the complete notice directory with redistributed executables. Review
actual terms and separately linked native/system libraries; see
[application redistribution notices](../reference/cli#application-redistribution-notices).
Use matching compiler/editor v0.4.5 artifacts and the
[v0.4.5 release notes](https://github.com/puffball1567/kinmokusei/releases/tag/v0.4.5).

## v0.4.4 highlights

- Instance and static getter/setter properties, interface property contracts,
  virtual/abstract overrides, mutable static fields and typed class constants.
- Typed decorator registration and checked construction, method and accessor
  invocation for external DI and routing libraries.
- Source multiple-result signatures and forwarding, sole-call argument
  expansion, method-only anonymous interfaces, local import aliases and `make[T]`.
- Improved generic inference, target-sized constant checks, nullable contracts,
  Task ownership and branch/select evaluation analysis.
- Stronger external-package boundaries, name isolation and editor diagnostics,
  with 103 implemented runtime contract groups backed by independent Go tests.

Use matching compiler and editor versions. Libraries depending on these additions
should declare `min-kinmokusei = "0.4.4"`. Stronger diagnostics may reject programs
that previously erased nullable contracts, reused/unhandled tasks, or depended
on captured generated names. See the
[v0.4.4 release notes](https://github.com/puffball1567/kinmokusei/releases/tag/v0.4.4)
for upgrade guidance and remaining boundaries.

## v0.4.3 highlights

- Short source imports are configured automatically by `keika deps add`, with
  optional `--alias` overrides and transactional conflict checks. Aliases are
  package-local and preserve canonical dependency and type identities.
- Imported `main` bindings remain ordinary module-local data or functions;
  applications still declare their own entry point.
- `copyArray` supports array-constrained generic target types, including
  mixed lengths and generic class methods.
- Parser and Go generation are split into smaller responsibility-focused files.

Existing dependencies can opt into short names through `[imports]` followed by
`keika deps lock`. Libraries that use manifest aliases should declare
`min-kinmokusei = "0.4.3"`. See [external packages](../guide/external-packages).

## v0.4.2 highlights

- CLI archives include Go and third-party attribution materials in
  `THIRD_PARTY_NOTICES.md` and `licenses/go/`. Keep these alongside redistributed
  binaries. Kinmokusei remains Apache-2.0; the Go compiler is an external dependency.
- Channel-constrained generics support send, receive, checked receives, `select`
  and closing, preserving direction and source nullability.
- Constraint intersections can discard provably disjoint parameter-dependent
  shapes. Nullable array-pointer constants and select-send class upcasts are fixed.
- Destructured locals show inferred types in editor hover and completion.

## v0.4.1 highlights

- External `.km` libraries with tagged acquisition, direct/transitive dependencies,
  locked content hashes, public submodules and local development replacements.
- Shared compiler/LSP package resolution, including editor workspace context
  without an open consumer document.
- `keika new app` and `keika new library` with offline initial locks and usable
  samples; library templates declare Kinmokusei `0.4.1` as their minimum.
- Generic collection indexing/slicing, mixed array/slice bounds and string/byte
  slice operations with preserved Go behavior and source type contracts.

### Migrating from v0.4.0

Existing Go-only schema 3 locks remain readable. Explicit dependency operations
write schema 4; commit the updated lock and use `keika deps fetch` to restore
locked state after cloning. Normal compilation never downloads packages or
rewrites the graph. External package authors should declare
`min-kinmokusei = "0.4.1"`, a public entry and matching module/version metadata before tagging.
See [external packages](../guide/external-packages) for the package format and
current exact-version selection rules.

## v0.4.0 highlights

- Optional semicolons, named Go imports, arrow-style functions and entry points,
  contextual/forward inference, and recursive local arrow groups.
- Source exports, re-exports, and aliases retaining declaration identity and
  shared storage through module chains.
- Abstract classes and methods, generic dependency-injection contracts, and
  stricter interface/override signature checks.
- Result-returning function values, explicit Result discard, and diagnostics
  for unused named local error bindings.
- Constraint intersections, imported Go type sets and method interfaces,
  generic callback inference, and generic collection built-ins/conversions.
- Preserved scalar, ordered-operation, and array-length constants, with
  stronger bounds, overflow, initialization, and source-encoding diagnostics.
- Semantic-analysis refactoring, editor integration, executable documentation,
  and independent Go comparisons across 100 covered runtime contract groups.

This example combines the new source syntax, abstract dependency injection,
generic array copies, and explicit Result handling:

<<< ../snippets/release-v0-4.km{ts}

It prints `hello 5 1 2`.

### Migrating from v0.3.0

- Keep a returned/thrown value on the `return`/`throw` line, or open its grouped
  expression there. A newline directly after the keyword now ends the statement.
  `break`/`continue` labels must also stay on the keyword line.
- A module-level `const` arrow with an unnamed function type now emits a Go
  function rather than an assignable variable. Use a mutable binding where
  reassignment or addressable function storage is required.
- A directly initialized local arrow sees its own binding; consecutive local
  arrows see peer bindings throughout their group. Rename accidental shadowing.
  Unresolved recursive result types still need annotations.
- A file using source exports exposes only its selected declarations. Export
  every name that other source modules need; `export {}` exposes none.
- Use, propagate, return, or explicitly discard Result errors. Numeric overflow,
  incompatible nullable/generic method contracts, cyclic global initialization,
  and uninstantiated Go generic function values are checked more precisely.
- Scalar and eligible `len`/`cap` bindings may now be real Go constants and are
  not addressable. Use `let` when runtime storage is needed; do not rely on side
  effects inside unevaluated constant array-length operands.

## v0.3.0 highlights

- Generic class/struct methods, reusable source type-set constraints, dependent
  bounds and inference, and type-parameter conversions.
- Multiple interface inheritance, imported Go interface bases, anonymous Go
  runtime interfaces, and per-instance class field initializers.
- Integer and function-iterator ranges, including collection-shaped generic
  bounds and Go `iter.Seq` / `iter.Seq2`.
- Go numeric literal forms, complex numbers, precise numeric constants, and
  improved generic numeric inference.
- Editor support for the new constructs, stronger constructor initialization
  checks, bounded parallel differential tests, and 98 covered runtime contracts.

Kinmokusei targets Go. Abstract classes were added later, in v0.4.0.

When upgrading from v0.2.0, recheck code that relied on permissive numeric or
generic assignment diagnostics. Overflow, fractional integer contexts, and
incompatible nullable/generic assignments are rejected more precisely. A
value-returning function must end with a terminating statement; remove trailing
unreachable statements. Type parameters used by generated constructors or
generic method helpers must not hide their enclosing type name.

See the [complete changelog](https://github.com/puffball1567/kinmokusei/blob/main/CHANGELOG.md)
for detailed behavior and fixes.

This runnable example combines constraints, interface inheritance, instance
defaults, generic methods, iterator/integer ranges, and complex literals:

<<< ../snippets/release-v0-3.km{ts}

It prints `3 3 2 2.5 4`.

## Match compiler and editor versions

Use the compiler and Visual Studio Code extension from the same release. Direct Go package loading also depends on the Go toolchain version used to build `keika`; the release notes identify the supported Go range.

## Compatibility boundaries

- `.km` behavior is defined by the matching compiler and documentation release.
- `kinmokusei.lock` records the selected Go/target/module graph and is validated before normal compilation.
- Generated Go is standalone for consumers, but exact public generated API changes before 1.0 must be reviewed like any source API change.
- Published C ABI symbols use a canonical manifest/fingerprint and an explicit compatibility checker.
- Incoming FFI manifests are schema-versioned; unsupported ownership shapes are rejected rather than inferred.

## Upgrading

Projects moving from v0.1 should begin with
[Migrate from v0.1](../guide/migrating-from-v0-1).

Before changing a project compiler version:

1. Read the release notes for syntax, diagnostic, CLI, lock, Go-version, and generated-API changes.
2. Use the matching editor extension.
3. Run `keika deps check` and refresh the lock only with an explicit dependency command when required.
4. Run application tests against generated artifacts and external Go/C consumers.
5. For a published C boundary, run `keika abi check` against the prior manifest.

Versioned documentation snapshots and formal breaking-release migration pages are planned as the release history grows. Until then, the [release list](https://github.com/puffball1567/kinmokusei/releases) and repository [`CHANGELOG.md`](https://github.com/puffball1567/kinmokusei/blob/main/CHANGELOG.md) are the authoritative change history.

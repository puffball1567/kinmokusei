# Packages and interoperability

## Policy

Kinmokusei uses explicit package paths:

1. Relative imports between Kinmokusei modules.
2. Compiler-managed standard modules under reserved `kinmokusei/*` paths.
3. Versioned Kinmokusei source packages distributed through Go module acquisition.
4. Direct Go imports through `import go`, using qualified or selected names.

Direct Go interop is the low-level ecosystem boundary. Higher-level Kinmokusei wrappers should improve ergonomics without hiding the underlying Go package or changing values implicitly.

Kinmokusei packages distribute `.km` source, manifests, and licenses rather
than prebuilt library binaries. Native C source compiled through cgo belongs in
a separately versioned Go module declared by the Kinmokusei package; see
[Distributing a C-backed Kinmokusei package](c-ffi.md#distributing-a-c-backed-kinmokusei-package).
They compile into the consumer's ordinary generated Go module. Source-package
acquisition uses the existing Go module repository/proxy/cache infrastructure;
there is no dedicated binary registry or requirement for a Kinmokusei package
server. `keika deps add` registers a consumer-local short import alias while
the canonical module path continues to identify the dependency.

This makes Kinmokusei a source dialect in the Go ecosystem rather than a
parallel runtime or binary ecosystem. It is not Go-source-compatible: the
compiler owns `.km` parsing and semantics, while the completed dependency and
build graph is an ordinary Go module. Direct Go modules continue to be fetched
as source by Go tooling, exposed to Kinmokusei through export/type information,
compiled by the selected Go toolchain, and reused from Go's build cache.

## Project manifest and lock

The project files are `kinmokusei.toml` and canonical JSON `kinmokusei.lock`.

```toml
[project]
name = "example"
version = "0.1.0"
go-module = "example.com/example"
go-version = "1.23"

[target]
goos = "linux"
goarch = "amd64"
cgo = "disabled"
tags = "production"

[go.interop]
unsafe = "deny"

[go.dependencies]
"github.com/google/uuid" = "v1.6.0"
"example.com/local/api" = "v0.1.0"

[go.replacements]
"example.com/local/api" = "./local-api"
```

Rules:

- The four `[project]` keys shown above are required; `source` is not a supported key. Unknown/duplicate sections and keys are rejected.
- `[target]` accepts only `goos`, `goarch`, `cgo`, and `tags`. CGO is `auto`, `enabled`, or `disabled`; tags are unique and canonicalized in sorted order.
- Omitted GOOS/GOARCH use the compiler host, not ambient process overrides. Cross-target `auto` CGO becomes disabled.
- `[go.interop].unsafe` is `deny` by default and may be explicitly `allow` project-wide.
- Go dependencies use complete versions, including complete pseudo-versions. Source `[dependencies]` use complete tags matching their library manifests.
- Go replacements are project-relative local paths inside the project root and
  must correspond to Go dependencies. Source `[replace]` overrides may point
  to sibling checkouts, including overrides of transitive source dependencies.
  When a library is used as a dependency, only the consuming project's
  replacement tables are used. The library's versioned Go requirements still
  join the dependency graph.
- The lock records manifest hash, Go version, resolved target/tags/CGO, module graph/checksums, project-relative replacements, generated `go.mod`/`go.sum` hashes, and license file hashes. It contains no machine-specific absolute paths.
- Dependency locking parses the project's `.km` files, collects explicit
  `import go` paths, and lets the selected Go toolchain materialize the required
  indirect module graph. The resulting locked module builds with
  `-mod=readonly`; comments, ordinary strings, non-source files, and generated
  `.kinmokusei` state cannot fabricate dependencies.

Only explicit dependency mutation commands (`install --go-module`, `deps add`,
`deps update`, `deps remove`, and `deps lock`) may resolve the graph and update
`.kinmokusei/deps/` or the lock. `--offline` uses `GOPROXY=off` and existing caches.
`deps fetch` separately restores the exact locked graph and module files without
resolving new versions or changing the manifest/lock. Schema 4 locks include
source package identities, dependencies, manifest/content hashes and licenses,
as well as the Go module file contents needed for restoration.

Explicit commands:

- `keika install --go-module <module>@<version> [project]`
- `keika deps add [--offline] [--replace path] [--alias name] <module>@<version> [project]`
- `keika deps update [--offline] [module[@version]] [project]`
- `keika deps remove <module> [project]`
- `keika deps lock [--offline] [project]`
- `keika deps check [project]`
- `keika deps list [project]`
- `keika deps fetch [--offline] [project]`
- `keika deps licenses [--strict] [project]`
- `keika target [project]`

`install --go-module` explicitly adds a direct Go module. `deps add` recognizes a
Kinmokusei source package by its `[package]` manifest and otherwise adds a Go
dependency. Both are transactional and accept `--offline` and `--replace`, with
the distinct replacement rules above. `--alias` applies only to source packages.
An update without an explicit version selects the latest of the declared source
package, or all direct source packages when no module is given; exact versions
remain required for Go updates and offline source updates.

Source libraries declare `[package]` entry/minimum compiler version/backend/license
and optional `[exports]` submodule mappings. Applications declare direct source
dependencies in `[dependencies]`; `[imports]` shortens their module paths and is
written automatically on add. Resolution uses the importing package's own
dependencies and aliases, not every package in the consumer's transitive graph.
See the [project-file reference](../website/reference/project-files.md) and
[external package guide](../website/guide/external-packages.md) for complete,
current manifests and the offline two-project workflow.

Add/update/remove are transactional: failed resolution keeps the previous manifest, lock, and locked state. Normal check/build/run/emit/LSP paths only validate and use the locked graph read-only and offline.

The lock's target controls export loading, checking, and building. Cross-build is allowed. Wasm support in v0.4.18 lets `run` execute `js/wasm` and `wasip1/wasm` commands through Node.js or a selected runner. Other cross targets are rejected before execution. Ambient GOOS/GOARCH/CGO variables cannot override locked values.

## Import syntax

```ts
import { User, findUser } from "./users";
import { App } from "kinmokusei/http";
import { console } from "kinmokusei/console";
import go http from "net/http";
import { User as Account } from "./users";
import go { Println as println } from "fmt";
```

- Each `.km` file has an independent module scope.
- Only local declarations and explicitly imported names are visible.
- Transitive imports do not leak names.
- Import aliases, imported names, and local declarations share collision checks.
- Multiple root files never share names implicitly.
- Go symbols can be selected by named imports or referenced through a package
  alias namespace.
- `kinmokusei/*` is reserved for standard/compiler-managed packages.
  The compiler embeds `kinmokusei/console`, `kinmokusei/http`,
  `kinmokusei/input`, `kinmokusei/wasm`, and `kinmokusei/browser`. Unknown, differently cased, traversal-like, or otherwise
  noncanonical paths are rejected.

Go package internals may use reflection, unsafe, assembly, generated code, or CGO if the selected Go target can build them. Only public boundary types affect Kinmokusei source compatibility.

`as` introduces a file-local binding: `Account` and `println` above do not also
introduce `User` and `Println`. Different local names can select the same export;
they keep its nominal type and mutable storage identity without wrappers or
copies. Source aliases can be re-exported with `export { Account }`. Local
declarations/imports cannot collide, and aliases cannot replace reserved types,
channel helpers or compiler-internal names. A local variable or parameter may
shadow an imported value. Go imports retain the same visibility and `unsafe`
permission checks regardless of spelling.

Dependency implementation names and canonical Go package aliases avoid local
variables, parameters and type parameters. For example, importing `read as load`
does not let an unrelated local `read` replace the target of `load()`. Explicitly
shadowing `load` itself still selects the local binding. This also applies through
re-exports and does not copy imported mutable storage. When multiple root files
are supplied explicitly, their Go names are preserved; an alias that would be
captured by a root-name collision is diagnosed and requires renaming the local
binding.

Collision checks also use the emitted Go spelling: for example, source `copy`
is escaped to `copy_`. A dependency imported as another name is isolated from
an unrelated local `copy_`. If escaping would instead redirect a root or outer
local reference, compilation reports the source reference and asks for a local
rename; it does not silently call or update the shadowing binding. Builtin
operations such as `len` and `copy` keep their ordinary Go names.

Editor rename stops at explicit `as` boundaries: renaming a local alias updates
its uses, not the imported declaration. Renaming the selected source export
updates its import selectors without changing local aliases. This is separate
from manifest `[imports]`, which shortens module paths rather than symbol names.

## Direct Go interop model

The compiler loads package export data from the selected Go toolchain and preserves:

- Basic and untyped constants.
- Defined types and aliases.
- Pointers, arrays, slices, maps, structs, field tags, interfaces.
- Function signatures, multiple results, variadics, callbacks.
- Channels and directions.
- Type parameters, constraints, and instantiated types.
- Package-path-based identity.
- Method sets and addressability.

Current connectivity includes package constants/functions/variables, all Go basic types, named/alias/anonymous structs, fields/tags, pointers, nil, methods, explicit conversions, multiple results, raw errors, variadics, function/method values, callbacks, interfaces, assertions, type switches, generics, named collections, Go-compatible `clear`/`min`/`max` and other collection built-ins, channels, select, defer, goroutines, target-aware packages, CGO loading, and explicit unsafe operations.

### Compatibility principles

- Package import success is separate from individual symbol support.
- Unsupported unused exports never reject an entire package.
- Check only referenced symbols and reachable call/type shapes lazily.
- Never collapse `time.Duration` into a plain `int64` or otherwise erase identity.
- Use `go/types` for assignability, method sets, addressability, constants, and generic constraints where possible.
- Never silently convert `(T, error)` to `Result<T>`, erase Go pointer identity when forming nullable types, or convert Go interfaces to class hierarchies. Postfix `?` is the explicit bridge from `(T, error)` or `error` into an enclosing `Result` function. `null` is the checked Kinmokusei literal; `nil` retains raw Go semantics.
- Keep generated code directly connected to the original Go package without reflection proxies.
- Record environmental availability in the locked target.

## Public API audit

`keika interop audit --stdlib` inspects actual export data for package declarations, direct fields, and value/pointer methods.

Classifications:

- `supported`: lossless under the default safe policy.
- `requires_unsafe`: usable only when `unsafe = "allow"` because `unsafe.Pointer` appears publicly.
- `unsupported`: a reachable public type shape is not representable.
- package load failures: reported separately and never counted as support.

`--json` emits the full machine-readable inventory. The audit measures public API type connectivity, not implementation coverage of all Go syntax or runtime behavior.

## Low-level syntax correspondence

Examples:

```ts
import go strconv from "strconv";
import go strings from "strings";

const [value, err] = strconv.Atoi("42");
const reader = strings.NewReader("text") as! *strings.Reader;
const [checked, ok] = reader as? *strings.Reader;
```

Higher-level propagation remains explicit:

```ts
function parse(text: string): Result<int> {
  const value = strconv.Atoi(text)?;
  return ok(value);
}
```

The direct destructuring form keeps the raw `error` available to the caller;
the postfix `?` form checks it and returns it from the enclosing Result function.

Go interface type switches use explicit case-local types:

```ts
switch (value) {
  case const reader as *strings.Reader { use(reader); }
  case nil { handleNil(); }
  default { handleOther(); }
}
```

- The subject is a Go interface and executes once.
- Typed cases require `const`/`let`, one binding (or `_`), `as`, and one type.
- Duplicate types, `nil`, or `default` are errors.
- Case bindings are scoped to mandatory blocks.
- Typed nil enters its pointer/interface case; `case nil` matches a nil interface.
- Overlapping interfaces are tested in source order with no fallthrough.

Raw channel select preserves Go semantics:

```ts
select {
  case const value = <-input { consume(value); }
  case let [value, open] = <-channel { inspect(value, open); }
  case output <- value { sent(); }
  default { idle(); }
}
```

Receive cases may discard, declare one/checked bindings, or assign existing targets. Sends/receives evaluate operands with Go's count and order. Each case has its own block scope; there is no fallthrough. Nil/closed channels, send-on-closed panic, readiness selection, blocking, and empty-select behavior match Go.

## Unsafe boundary

`unsafe = "deny"` still permits packages that use unsafe internally without exposing `unsafe.Pointer`. Explicit allow is required for direct `unsafe` imports or any used public signature containing unsafe pointers, including nested collections/callbacks/generics.

Supported special built-ins have dedicated type rules rather than guessed function signatures:

- `Sizeof`, `Alignof`, `Offsetof` -> `uintptr`
- `Add` -> `unsafe.Pointer`
- `Slice` -> slice of pointer element
- `SliceData` -> element pointer
- `String` -> `string`
- `StringData` -> `*byte`

They are not first-class function values. `Offsetof` accepts source struct,
structural-object and imported Go struct field selectors, and rejects invalid
pointer-embedding paths. Named pointer/slice underlying types determine element
types. Nil, alias, lifetime, GC reachability, pointer arithmetic, and panic
behavior remain exactly as unsafe Go; enabling the capability does not make
them safe.

`Add`, `Slice` and `String` also accept a single call returning both arguments,
as in `Slice(pointerAndLength())`. Each result must satisfy the corresponding
pointer or integer contract; a runtime floating-point length is not accepted.
The producer runs exactly once, and generic/nullable slice element contracts
are preserved. Named Go imports and aliases support the same form. Mixing a
multiple-result call with other arguments, spreading it, or passing an
unhandled `Result` is rejected. Unsafe permission is still required.

`Sizeof`, `Alignof` and `Offsetof` retain typed `uintptr` constants when the
operand's storage layout is fixed. Sizes, alignment and field offsets use the
selected Go target, including 32-bit targets. Constant references, source
exports, static constants, bounds checks and duplicate switch checks preserve
those values. Their operands are not executed, including function calls,
channel receives and nil-pointer field selections permitted by source typing.
Untyped arguments must still fit their default Go type.

Following [Go's layout rules](https://go.dev/ref/spec#Package_unsafe), a type
parameter or an array/struct containing variable-size elements produces a
nonconstant result. Concrete pointer and slice headers remain fixed-size even
when their element is a type parameter. Source struct aliases, distinct types,
pointers and generic instances use their actual generated field order and
types. Structural-object layout uses its deterministic generated field order,
not literal property order. Source private fields retain their package-private
Go names; imported Go private fields remain inaccessible. Class storage,
properties and methods are not accepted as `Offsetof` selectors.

```ts
import go { Offsetof } from "unsafe";
struct Packet {
  public tag: byte;
  public value: int64;
}
function valueOffset(packet: *Packet): int {
  const offset = Offsetof(packet.value);
  return int(offset);
}
```

The offset includes target-specific alignment padding; this expression does
not dereference `packet` at runtime. Source nullable pointers still require a
non-null proof before field selection.

`Slice` and `SliceData` also accept constrained pointer/slice parameters with a
common underlying shape and identical source element contracts. Source class
elements and their nullability survive both operations; conflicting element
types or nullability are rejected. Lengths and offsets accept integer-valued
untyped constants, including aliases and arithmetic, and contextual shifts such
as `1.0 << n`. Constant lengths must be nonnegative and representable as `int`;
offsets may be negative but must also fit `int`. Runtime bounds and pointer
validity remain the caller's responsibility.

## Environment-dependent packages

- Pure Go packages are the primary compatibility target.
- Reflection, unsafe, assembly, and code generation inside a package are not rejection reasons.
- CGO packages work when the selected target has the required C toolchain/libraries.
- OS/architecture packages and build tags are checked for the locked target.
- Go toolchain limitations such as plugins are inherited.
- Public CGO-specific/unsafe types require explicit boundary handling.

## Licensing

The lock records deterministic hashes for recognized root license files (`LICENSE`, `LICENCE`, `COPYING` families). `deps licenses` lists direct/transitive modules, multiple files, and unknowns; strict mode fails on unknown. `NOTICE` alone is not treated as a license, and the compiler does not infer SPDX identifiers from prose or claim legal compliance. Modified/missing files are lock mismatches.

## Diagnostics

Interop diagnostics include:

- Unresolvable package/module.
- Target/build-constraint/CGO unavailability.
- Missing or unexported symbol.
- Defined-type assignment mismatch.
- Pointer, nil, addressability, and assignability violations.
- Method-set/interface mismatch.
- Multi-value used as one value.
- Variadic expansion or generic constraint mismatch.
- Unsafe policy violation.
- Stale/tampered manifest, lock, module files, or licenses.

## Go-facing output and handwritten integration

Generated packages should expose clean Go APIs where their Kinmokusei types have stable Go representations. Advanced wrappers may be written in Kinmokusei on top of direct interop or in ordinary Go beside generated packages. Handwritten Go remains a supported integration path for optimizations, adapters, and APIs not yet expressible safely.

C ABI/cgo integration is a separate explicit boundary described in [c-ffi.md](c-ffi.md); direct Go interop must not disguise C ownership or lifetime concerns.

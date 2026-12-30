# Kinmokusei

**[Read the official documentation →](https://puffball1567.github.io/kinmokusei/)**

Kinmokusei (金木犀, Japanese: きんもくせい, romanized *kin-moku-sei* and
pronounced roughly "keen-moh-koo-say") is a programming language for writing
web backends and Go libraries with TypeScript-inspired syntax and compiling
them to readable Go source. The CLI is named `keika`, and source files use the
`.km` extension.

The name is the Japanese word for sweet osmanthus, an evergreen known for its
small, fragrant autumn flowers. The shorter CLI name **keika** comes from 桂花,
another name for osmanthus.

## Public identity

| Use | Name |
| --- | --- |
| Formal language name | Kinmokusei Programming Language |
| Normal display name | Kinmokusei |
| CLI and executable | `keika` |
| Go command path | `cmd/keika` |
| CLI release archive | `keika_<version>_<os>_<arch>.*` |
| Source extension | `.km` |
| Compiler-managed state | `.kinmokusei/` |
| Project metadata | `kinmokusei.toml`, `kinmokusei.lock` |
| Standard-library namespace | `kinmokusei/*` |
| Generated C ABI namespace | `kinmokusei_*`, `KINMOKUSEI_ABI_*` |
| VS Code language ID and VSIX | `kinmokusei` |
| Language-server command | `keika lsp --stdio` |

Kinmokusei is a TypeScript-inspired source dialect for the Go ecosystem. It is
neither TypeScript-compatible nor Go-source-compatible: its source packages are
distributed as `.km`, then compiled into ordinary readable Go modules that use
the Go toolchain, module graph, ABI, runtime, and library ecosystem directly.

The project is currently a pre-1.0 public preview. Start with the
[Language Manual](website/book/index.md) and
[syntax reference](website/reference/language.md) for implemented behavior.
[Release compatibility](website/project/releases.md) distinguishes published
features from unreleased development changes.

Kinmokusei was published as **OnsenTamago** in v0.1. The v0.2 identity change is
intentionally breaking; existing users should follow the
[v0.1 migration guide](docs/migrating-from-v0.1.md).

## Core principles

- Use TypeScript-inspired static syntax while adding explicit language-specific constructs where needed.
- Treat `number` as an alias of `float`, while keeping `int` as a separate integer type.
- Emit human-readable, deterministic Go as an intermediate artifact.
- Keep emitted Go standalone and suitable for ordinary Go repository publication; authors may distribute `.km`, generated Go, or both.
- Target web backends, Go libraries, and goroutine-based workloads first.
- Provide classes, encapsulation, interfaces, composition, and reference semantics explicitly.
- Lower object-oriented features to Go structs, methods, and interfaces.
- Allow Kinmokusei packages to import one another.
- Use `import go` as an explicit low-level escape hatch into the Go ecosystem.
- Build safer, idiomatic Kinmokusei libraries on top of direct Go interop.
- Keep the compiler and `keika lsp --stdio` in the same versioned distribution.
- Preserve the Go ABI internally and generate a checked C ABI gateway only for explicitly exported functions.

## Currently implemented

- `boolean`, verified UTF-8 `string`, immutable arbitrary-byte `bstring`, machine-width `int`/`uint`, fixed-width `int8`/`int16`/`int32`/`int64` and `byte`/`uint16`/`uint32`/`uint64`, the Go-compatible `uint8` alias, floating-point types, and `void`.
- Identical `number`, `float`, and `float64` types.
- Typed functions, top-level generic functions, generic class/struct methods, native generic structs, interfaces, and defined types, arrow functions, function types, and local type inference. Native parameters support TypeScript-shaped `T extends Constraint` bounds across functions, methods, and named generic types. TypeScript-shaped rest declarations such as `...values: int[]` work across functions, methods, interfaces, arrows, and constructors, with individual or spread calls and Go-compatible variadic output. Native generic calls support inference plus TypeScript-shaped `<T>` and Go-shaped `[T]` explicit or partial type arguments; generic named-type instantiation is explicit.
- Reference-type classes, including generic classes with explicit instantiation and constrained parameters, constructors, `this`, `new`, public/private/protected visibility, instance/static methods, method-local generics with inference or explicit/partial arguments, idiomatic public Go helper APIs, and explicit single inheritance with `extends`, `virtual`, `override`, `final`, `super`, multi-level dispatch, nil/identity-preserving implicit upcasts, checked/forced class downcasts, and public Go hierarchy conversion APIs. Generic classes support substituted base state, constructors, inherited methods and interfaces, concrete or remapped bases, multi-level hierarchies, virtual dispatch with explicit override and construction-phase safety, and type-safe descendant-aware hierarchy conversions.
- Nominal value-type `struct` declarations, including generic structs with constrained parameters, with complete named literals, Go-compatible assignment/argument/return copying, explicit pointer sharing, nested or external value/pointer receiver methods, method-local generics, ordinary non-generic method values, shallow reference-field copying, comparability, recursive indirection, and relative-module linking.
- Native nominal defined types with `type Name = distinct T`, including native-struct underlyings, generic definitions such as `type NamedBox<T> = distinct Box<T>`, and finite recursive definitions through slice, map, pointer, function, or channel indirection; transparent aliases such as `alias Values<T> = T[]`; explicit Go-compatible conversions; inferred `comparable` constraints for map keys; untyped-constant assignment; collection/operator support; generic and non-generic value/pointer receiver methods; method values; JSON field preservation; and relative-module linking. Generic aliases are expanded in generated Go so the minimum Go 1.23 target is preserved.
- String enums with typed UTF-8 constants, and generic data enums with typed constructors, nested payload patterns and exhaustive `match`.
- Native integer enums with optional fixed-width underlying types, automatic and explicit constant values, namespaced members such as `Status.Pending`, explicit numeric conversion, switches, map keys, generics, relative-module linking, and ordinary generated-Go type/constant APIs.
- Interfaces, explicit `implements`, interface inheritance and property contracts; abstract classes/methods/accessors for shared implementations and dependency injection.
- Instance/static getter/setter properties with separate read/write visibility, virtual and abstract instance accessors, shared typed static fields and class constants.
- Typed decorators for classes, fields, constructors, methods, accessors and parameters, with checked construction/invocation adapters for external DI and routing libraries.
- `const`, `let`, simple and compound assignment, statement-only `++`/`--`, `return`, and `if`/`else`.
- `while`, C-style `for`, collection/channel `for-of` range, `break`, `continue`, labels, labeled branches, and `goto`.
- Slices `T[]`, fixed arrays `[N]T`, expected-type literals, indexing, two/three-index slicing, and `Map<K, V>`.
- `len`, `cap`, `append`, `copy`, `delete`, `clear`, `min`, `max`, `makeSlice`, `makeMap`, and explicit copy/view slice-to-array conversion.
- Explicit structural object types, object literals, member access, deterministic anonymous Go structs, and JSON tags.
- Arithmetic, comparison, logical, bitwise, shift, address, and pointer-dereference operators.
- Relative and locked external source imports, automatic short import aliases, source exports/re-exports, cycle detection, deterministic module loading and file-scoped bindings. Go imports support both namespace and named forms.
- Namespaced Go interop for standard and external modules: constants, functions, variables, all Go basic types, named/alias/anonymous types, structs, fields/tags, pointers, `nil`, methods, multiple results, raw `error`, and explicit conversions.
- Checked raw/byte-slice decoding to `Result<string>`, arbitrary-byte conversion to `bstring`, UTF-8 encoding from rune slices/integers, and verified-text slice boundary checks.
- Go callbacks, function/method values, and explicit class conformance to Go interfaces.
- Go generic function inference, partial/full explicit type arguments, constraints, generic named types, and methods.
- Ordinary value switches with grouped cases, plus checked (`as?`) and unchecked (`as!`) Go interface assertions and explicit type-binding switches.
- `defer`, raw goroutine `go` statements, directional channels, send/receive, checked receive, close, range, and `select`.
- Structured `Task<T>` values from `go` expressions, single-consumption `await`/`detach`, `Task<Result<T>>` propagation, eager call evaluation, and task-boundary panic transport.
- Read-only existing Go module graphs, local `replace`, offline checks, strict `kinmokusei.toml`, canonical `kinmokusei.lock`, and dependency/license commands.
- Locked GOOS, GOARCH, CGO, and build tags; target-aware checking and cross-builds. v0.4.18 adds `//km:if` source selection, checked Wasm host buffers, command execution, WASI reactors and [browser frame waits](examples/wasm-browser).
- Default-deny `unsafe` interop with explicit project policy and typed lowering for supported `unsafe` built-ins.
- Source multiple-result signatures, forwarding and sole-call argument expansion; local destructuring, blank bindings, multiple-result reassignment and Go-compatible checked map lookups with `[value, present]`.
- Explicit `Result<T>`/`Result<void>` returns with `ok`, `fail`, postfix `?` propagation, and explicit split bindings across both Kinmokusei results and Go `(T, error)` APIs.
- A built-in extensible `Exception`, ordered typed `catch` clauses, and return-safe `try`/`catch`/`finally`, isolated from ordinary Go/runtime panics.
- Nil-backed `T | null` reference types with a dedicated `null` literal, separation from raw Go `nil`, checked nullable operations, assignment-sensitive local flow narrowing and joins, and definite constructor initialization for non-null reference fields.
- Source-positioned lexical, syntax, and type diagnostics.
- `version`, `check` with text or machine-readable JSON diagnostics, plus `build`, `run`, `emit-go`, `emit-c-abi`, checked incoming `ffi generate`, ABI compatibility checks, transactional `install --go-module` and dependency commands, and `interop audit`.
- Standard output and diagnostics through `console.log`, `console.warn`, `console.error`, `println`, and `print` from the embedded `kinmokusei/console` standard module.
- An embedded source-written `kinmokusei/http` kernel with bounded context-aware fetch, a Go `ServeMux`-compatible `App`, method routes, path/query/header/context/cookie access, direct `http.Handler` use, and structured-task compatibility.
- A 118/118 implemented Go-equivalent runtime contract registry backed by isolated handwritten-Go differential tests. New runtime features extend both the registry and its tests.
- Explicit fixed-width scalar/enum and normalized-boolean C ABI exports with status/out parameters, panic isolation, headers, canonical manifests and fingerprints. Checked incoming C FFI supports ownership-aware scalars, strings, buffers, typed-array results, POD structs, enums, tagged unions, opaque handles and callbacks. See the [C ABI and FFI guide](website/guide/c-ffi.md) for supported combinations, lifetimes and thread policies.
- `gofmt`-formatted Go AST output, generated-Go validation, and `.kinmokusei/gen/` modules.
- LSP lifecycle, transactional incremental document synchronization, stale-version suppression, asynchronous semantic requests, explicit request cancellation, content-modified result suppression, UTF-16 diagnostics, hover, semantic definition/references, scope-safe rename for values, types, enums and their members, classes, native structs and their literal fields, methods, interface implementation families, and import aliases, document symbols, lexical/import/Go package and value API completion, visibility-aware Kinmokusei enum/class/struct/interface member completion, and signature help for Kinmokusei callables, constructors, compiler built-ins, Go package functions, and Go value methods.
- An official thin Visual Studio Code client with `.km` syntax highlighting, configurable `keika` discovery, serialized restart behavior, visible retryable startup failures, real Extension Host end-to-end coverage, and reproducible local VSIX packaging.

Type inference must determine a single static type; supply annotations when it
cannot. Nullable flow and constructor initialization are checked conservatively,
and structured tasks require explicit consumption. A JSON API using direct
`net/http` and `encoding/json` interop already compiles and runs.

v0.4.22 expands recursive `comparable` bounds for named types, generic
instances, and methods that use the constrained type.
[v0.4.22 release summary](website/project/releases.md#v0422-highlights)

v0.4.21 expands generic intersection inference and forwarding. It also supports
more self-referential constraints and Go calls involving private types.
[v0.4.21 release summary](website/project/releases.md#v0421-highlights)

v0.4.20 expands Go interop for private types in collection literals, optional
method calls, generic Tasks and deferred calls. Native `keika run` keeps the
caller's working directory.
[v0.4.20 release summary](website/project/releases.md#v0420-highlights)

v0.4.19 expands collection literal inference, generic Go callbacks and Tasks,
and Go-compatible assignment and defer behavior. Keika honors the installed Go
toolchain selected by the user.
[v0.4.19 release summary](website/project/releases.md#v0419-highlights)

v0.4.18 adds string and generic data enums, target branches, browser frame
waits, Wasm exports, host buffers and Wasm command execution.
[v0.4.18 release summary](website/project/releases.md#v0418-highlights)

v0.4.17 lets you declare WebAssembly host functions directly in `.km` files
with `//go:wasmimport`. [v0.4.17 release summary](website/project/releases.md#v0417-highlights)

v0.4.16 adds WebAssembly builds, pointer allocation with `new`, and inference
for generic callbacks that use private Go types. It also fixes write ordering
in `select` receive assignments. [v0.4.16 release summary](website/project/releases.md#v0416-highlights)

v0.4.15 adds generic method values and expressions, expands generic byte-slice
operations and array views, and supports libraries that keep local Go
replacements for development. [v0.4.15 release summary](website/project/releases.md#v0415-highlights)

v0.4.14 directs dependency recovery to `keika deps fetch` to preserve the lock.
It extends pattern matching, adds the `kinmokusei/console` standard module,
and improves Go-compatible control flow, interface embedding, and generic
bounds. See the [v0.4.14 release summary](website/project/releases.md#v0414-highlights).

v0.4.13 adds checked regular-expression literals, exhaustive pattern matching,
and TS-style switch clauses. It adds named results, structural generic bounds,
and struct embedding across Kinmokusei and Go. See the
[v0.4.13 release summary](website/project/releases.md#v0413-highlights).

v0.4.10 preserves native contracts in generic class downcasts, adds generic
observations and JSON snapshots, and provides staged input construction through
`kinmokusei/input`. It also improves fresh generic literals and adds exact
compiler version switching with `keika use`. Opaque Go API checks remain in place.
See the [v0.4.10 release summary](website/project/releases.md#v0410-highlights).

Compiler self-update and the scalar-union, initialization-order, generated-name
and dependency-list corrections released in v0.4.8 remain available.

Method expressions, checked postfix `!`, instantiated generic function values,
source maps, Go-source navigation and clockwork osmanthus artwork remain
available from v0.4.7.

v0.4.6 introduced typed borrowed/retained FFI arrays,
multiple handle arguments, multiple call-scoped callbacks, callback array inputs
and a checked main-thread policy. This patch also intentionally changes string
contracts; review [v0.4.5 migration](website/project/releases.md#migrating-from-v045)
before upgrading applications or external source libraries.

## Editor integration

The official Visual Studio Code client lives in
[`editors/vscode`](editors/vscode/README.md). It is intentionally a small
launcher around `keika lsp --stdio`, keeping all semantic behavior in the same
versioned binary as the compiler. Other LSP-capable editors can invoke that
command directly for `.km` files.

## Go interop

Go packages support explicit namespace imports:

```ts
import go strings from "strings";

function normalize(value: bstring): bstring {
  return strings.ToUpper(strings.TrimSpace(value));
}
```

Go packages also support named imports, for example
`import go { ToUpper, TrimSpace } from "strings"`, followed by
`ToUpper(TrimSpace(value))`. Both forms retain the original Go export identities.

The compiler uses the current standard library, a discoverable existing `go.mod`, or a module graph locked by `kinmokusei.toml` and `kinmokusei.lock`. Only explicit dependency operations may resolve or update dependencies; normal check/build/run/code-generation paths validate the locked graph read-only and offline.

`keika interop audit --stdlib` inspects actual Go export data and classifies package-level declarations, direct fields, and value/pointer method sets under safe-default and unsafe-enabled policies. The result measures public API type connectivity, not coverage of the entire Go syntax. Use `--json` for the complete machine-readable report.

```ts
import go uuid from "github.com/google/uuid";

function newID(): Result<string> {
  return string(uuid.NewString());
}
```

Variadic calls accept individual values or explicit slice expansion with `values...`. Fixed array length is part of type identity, and fixed arrays never implicitly convert to slices. Slicing preserves Go storage aliasing and panic behavior. `copyArray[[N]T](slice)` produces an independent value; `viewArray[[N]T](slice)` produces a pointer view over the same backing storage.

Range syntax deliberately binds values in its single-binding form:

```ts
for (const value of values) { consume(value); }
for (const [index, value] of values) { consumeAt(index, value); }
for (const [key, value] of table) { consumeEntry(key, value); }
```

String range yields an `int` UTF-8 byte offset and an `int32` Unicode code point. Map iteration order is unspecified. Range sources are evaluated once, and range values are copies; mutate original elements explicitly through an index or key.

`string` is verified UTF-8 text; `bstring` is immutable arbitrary bytes and the
runtime Go string boundary. Both lower to Go `string`. Use `b"\xff"` for raw
literals and checked `string(raw)` / `string(bytes)` decoding, which returns
`Result<string>`. Verified text slices check UTF-8 boundaries; explicitly slice
`bstring(text)` when byte boundaries may split a code point. See the
[string rules](website/book/types-and-values.md#strings-and-unicode) and
[Go boundary guide](website/guide/go-interop.md#text-at-the-go-boundary).

Integer bitwise and shift operators lower directly to Go and preserve Go operator groups and named-type identity. Unary address `&value` and binary `&` are distinct syntax contexts. Nested generic closers and `>>` are resolved by parser context. Negative constant shifts, excessive constant shifts, fixed-width constant overflow, and constant integer division by zero are diagnosed at the Kinmokusei source location. Dynamic negative shifts and zero divisors retain Go runtime panic behavior.

Compound assignment lowers directly to Go assignment operators rather than duplicating the target expression. Indexed and selected targets therefore execute once. `++` and `--` are statements and never produce values.

Unsupported APIs and operations are rejected at their Kinmokusei use site instead of being silently passed through to generated Go.

## Try it

Go 1.23 through Go 1.27 are supported. The released compiler is built with Go
1.27 so it can read package export data produced by every supported toolchain.

Install a released `keika` binary and matching Visual Studio Code extension
using the [installation guide](docs/installation.md). Developers with Go
installed can instead install the latest tagged compiler with:

```sh
go install github.com/puffball1567/kinmokusei/cmd/keika@latest
keika version
```

The following commands run from a source checkout:

```sh
go run ./cmd/keika check examples/basic/main.km
go run ./cmd/keika check --json examples/basic/main.km
go run ./cmd/keika emit-go examples/basic/main.km
go run ./cmd/keika emit-c-abi -o ./generated-c-abi examples/c-abi/library.km
go run ./cmd/keika abi check --baseline ./previous/kinmokusei_abi.json examples/c-abi/library.km
go run ./cmd/keika interop audit --stdlib
go test ./...
./scripts/coverage.sh
```

`check` performs lexical, syntax, import, and type/semantic validation without
generating Go or running the program. It exits with status 0 for a valid input,
1 for invalid source or a project/input error, and 2 for invalid command usage.
`--json` writes a stable report to standard output, including half-open source
ranges with one-based lines/columns and zero-based byte offsets, so editors and
AI coding tools do not need to parse human-readable diagnostics.

## Full-stack example

[`examples/react-web-frameworks`](examples/react-web-frameworks/README.md)
contains a React and TypeScript frontend with interchangeable Gin and Fiber
backends written in Kinmokusei. Both backends use the real external Go
framework packages, expose the same CRUD API, compile to ordinary Go, and are
checked against independently handwritten Go implementations under the race
detector. The React state transitions have their own automated coverage gate.

## Compatibility checks

Kinmokusei's [quality and Go compatibility policy](docs/quality-and-go-compatibility.md)
requires every implemented Go-equivalent runtime contract to match an
independently handwritten Go program. The compatibility workflow builds and
tests the compiler with Go 1.27 on Linux, macOS, and Windows; race detection
runs on Linux. Generated
direct-Go-interop programs are also cross-built with CGO disabled for
`linux/amd64`, `linux/arm64`, `darwin/arm64`, and `windows/amd64`.

The compiler reads Go package export data through the Go toolchain it was built
with. When installing from source, build `keika` with the newest Go version it
will target. A future Go minor release may require a corresponding Kinmokusei
release before its packages can be imported.

`scripts/coverage.sh` measures repository-wide Go statement coverage with
cross-package instrumentation. It enforces both the current 87.0% repository
floor and an 80.0% floor for every implementation package, preventing a strong
area from hiding a weak one. This is separate from the 100% independent-Go
contract gate: statement coverage measures executed implementation statements,
while contract coverage proves that every registered Go-equivalent runtime
behavior has a handwritten oracle.

## License

Kinmokusei is available under the [Apache License 2.0](LICENSE).

CLI binary distributions also include Go runtime/standard-library attribution
materials. See [third-party notices](THIRD_PARTY_NOTICES.md); retain the bundled
`licenses/` directory when redistributing a release.

`keika build -o app` also writes `app-licenses/` with
original Go and dependency notices and a target-specific inventory. Keep the
entire directory with redistributed applications. Missing dependency license
text stops the build; this collection does not replace reviewing license terms
or notices for separately linked native/system libraries.

Application attribution was introduced in v0.4.5 as `app.licenses/`; v0.4.6
uses `app-licenses/` and leaves existing legacy directories untouched.

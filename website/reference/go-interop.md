---
title: Go interoperability matrix
description: Detailed support matrix for Go declarations, types, calls, generics, interfaces, channels, targets, CGO, and unsafe boundaries.
---

# Go interoperability matrix

The compiler loads real export/type information for the selected Go version, module graph, target, tags, and CGO state. Support is determined lazily for referenced declarations and reachable shapes.

Namespace and named `import go` forms select the same original exports. Named
imports can supply local aliases without changing Go type identity; manifest
source import aliases never rewrite Go package paths.

## Declarations and values

| Go surface | Status | Kinmokusei boundary |
| --- | --- | --- |
| Package constants | Implemented | Qualified namespace member; untyped constant rules preserved |
| Package variables | Implemented | Qualified value with Go mutability/addressability |
| Functions | Implemented | Ordinary call; multiple results remain multiple |
| Named and alias types | Implemented | Package identity and alias transparency preserved |
| Structs, fields, tags | Implemented | Go literal/field selector rules for exported fields |
| Pointers and `nil` | Implemented | Raw low-level Go pointer/nil semantics |
| Methods and method values | Implemented | Value/pointer method sets and addressability preserved |
| Imported Go method expressions | Implemented since v0.4.7 | `pkg.Type.Method` / `(*pkg.Type).Method`; explicit first receiver, interface/promoted methods, imported aliases and direct `<T>`/`[T]` receiver instantiation with checked type arguments |
| Function values/callbacks | Implemented | Checked against the original Go signature |

## WebAssembly host functions

**Since v0.4.17.** With a [locked Wasm target](./project-files#target), place
`//go:wasmimport` on its own line immediately above a top-level function
signature in a `.km` file.

```ts
//go:wasmimport canvas getWidth
export function width(): int32

//go:wasmimport console report
function report(value: int32): void

function main(): void {
  report(width())
}
```

The two names in the directive identify the host module and its function.
The name in the signature is the local Kinmokusei binding. An optional
`export` makes the binding available to other `.km` modules.
Keika emits the directive and a Go declaration without a body.

For a browser build, register the host functions on the Go runtime's import
object before instantiating `app.wasm`. With the matching `wasm_exec.js`
loaded, the example prints the canvas width.

```js
const go = new Go()
go.importObject.canvas = { getWidth: () => document.querySelector("canvas").width }
go.importObject.console = { report: value => console.log(value) }
const { instance } = await WebAssembly.instantiateStreaming(
  fetch("app.wasm"), go.importObject
)
await go.run(instance)
```

Go 1.23 supports numeric parameters and one optional numeric result.
Use `int32`, `uint32`, `int64`,
`uint64`, `float32` or `float64`. Use `void` for a function with no result.
JavaScript represents Wasm 64-bit integers as `BigInt`. Imports require
fixed signatures without type parameters, receivers or rest parameters.
The `gojs` module is reserved for the Go runtime.

### Calling Kinmokusei from the host

**Since v0.4.18.** Set `go-version = "1.24"` or later under `[project]` and
refresh the lock with `keika deps lock`. Use a matching or newer Go toolchain.
The numeric imports above continue to work with Go 1.23.

Place `//go:wasmexport` immediately above a top-level function with a body.
The directive names the function in `instance.exports`. The separate
Kinmokusei `export` keyword controls visibility to other `.km` files.

```ts
//go:wasmexport canvasWidth
function width(scale: int32): int32 { return 320 * scale }

//go:wasmimport host show
function show(label: string, value: int32): void

function main(): void { show("金木犀", width(1)) }
```

For `js/wasm`, the host can call back while the Go runtime is running.
This example logs `金木犀 320 640`. Load the matching `wasm_exec.js` first.

```js
const go = new Go()
const decoder = new TextDecoder()
go.importObject.host = {
  show(ptr, len, value) {
    const bytes = new Uint8Array(instance.exports.mem.buffer, ptr >>> 0, len >>> 0)
    const label = decoder.decode(bytes)
    console.log(label, value, instance.exports.canvasWidth(2))
  }
}
const { instance } = await WebAssembly.instantiateStreaming(
  fetch("app.wasm"), go.importObject
)
await go.run(instance)
```

| Type | Import parameter | Export parameter | Single result | Wasm representation |
| --- | --- | --- | --- | --- |
| Numeric types listed above | Yes | Yes | Yes | `i32`, `i64`, `f32` or `f64` |
| `boolean` | Yes | Yes | Yes | `i32` with value 0 or 1 |
| `string`, `bstring` | Yes | No | No | Two `i32` values for byte offset and byte length |
| Pointer to supported guest storage | Yes | No | No | `i32` byte offset in guest memory |

Read string arguments synchronously from the module's current memory.
Decode `string` as UTF-8 and treat `bstring` as arbitrary bytes. Copy bytes
before retaining them, calling back into the module, or passing them to a
second Wasm module with its own memory. The memory export is `mem` on
`js/wasm` and `memory` on `wasip1/wasm`.

Exports require fixed signatures and unique host names across linked files.
Keika reserves `run`, `resume`, `getsp` and `mem` on JS, and `_start`,
`_initialize` and `memory` on WASI. Call exports only after runtime startup
and before the program exits.

### Sharing buffers and structures

**Since v0.4.18.** With Go 1.24 or later, a synchronous import can read or
write memory owned by the caller. For example, the host can fill an array
of two points in one call.

```ts
import go structs from "structs"

struct Point {
  structs.HostLayout
  public x: float32
  public y: float32
}

//go:wasmimport canvas points
function fillPoints(out: *[2]Point): void

function firstX(): float32 {
  const points = new<[2]Point>()
  fillPoints(points)
  return points[0].x
}
```

The host receives one byte offset. In this example, write four little-endian
`float32` values in order (`x0`, `y0`, `x1`, `y1`). A pointer can address
fixed-width integers, floats, booleans, fixed arrays of permitted elements
or structs whose fields all meet these rules. Each nonempty struct must
include Go's `structs.HostLayout`. Slices, strings and further pointers
inside the shared data are rejected.

Use a trusted host that honors the buffer bounds. Finish all accesses
before returning or calling back into Go. Never store the offset for a
later frame. For incoming bytes or text, use the
[checked host readers](./standard-library#reading-wasm-host-data).

### Copying to a second Wasm memory

A byte offset only identifies data in its own memory. In a synchronous
browser import, copy a string into a destination buffer owned by the
receiving module. This example assumes a wasm32 C API that reads a
NUL-terminated UTF-8 string during the call.

```js
function copyLabel(ptr, length, destination) {
  if (length < 0 || length + 1 > destination.byteLength) throw new RangeError()
  const bytes = new Uint8Array(instance.exports.mem.buffer, ptr >>> 0, length)
  if (bytes.includes(0)) throw new TypeError("Embedded NUL")
  destination.set(bytes)
  destination[length] = 0
}
```

Pass a bounded `Uint8Array` over the library allocation. Refresh views after
memory growth. For a `*[2]Point` argument from the example above, copy exactly
16 bytes with no terminator if both layouts agree. For variable lengths,
pass the count alongside a pointer to the first element and handle empty
input before taking its address.

See the [browser example](https://github.com/puffball1567/kinmokusei/tree/v0.4.18/examples/wasm-browser)
for a runnable host, Emscripten allocation notes, and
[frame waits](./standard-library#waiting-for-a-browser-frame).

## Type shapes

| Shape | Status | Notes |
| --- | --- | --- |
| All Go basic types | Implemented | Identity/width preserved; explicit conversions |
| Go runtime `string` | Implemented as `bstring` | Arbitrary bytes; checked `string(raw)` returns `Result<string>` |
| Arrays, slices, maps | Implemented | Named collections and copy/alias behavior preserved |
| Anonymous structs | Implemented | Exported reachable fields/tags preserved |
| Interfaces | Implemented | Method sets, assignment, assertions, and type switches |
| Channels and directions | Implemented | Send/receive/close/range/select behavior preserved |
| Multiple results | Implemented | Destructuring/reassignment, matching return forwarding and sole-call argument expansion; never tuple values |
| Raw `error` | Implemented | Explicit split or postfix `?` bridge |
| Generic named types | Implemented | Explicit instantiation and identity |
| Generic functions/methods | Implemented | Inferred, partial, or full explicit arguments |
| Instantiated generic function values | Implemented since v0.4.7 | Full explicit arguments, including named Go imports. v0.4.12 also infers omitted or trailing arguments from function-type contexts and other call arguments. |
| Generic instance method values and expressions | Implemented since v0.4.15 | Explicit arguments or a function-typed context produce a Go callable with a concrete signature. Type-qualified expressions take the receiver as their first argument. |
| Constraints | Implemented when reachable/representable | Checked using Go type information |
| `unsafe.Pointer` in public shape | Requires policy | `[go.interop].unsafe = "allow"` |

**Since v0.4.16.** Kinmokusei can infer private Go arguments when an imported generic
Go function or a top-level generic Kinmokusei function is passed directly
to a non-generic call. The callback signature must determine the same
instantiation in Kinmokusei and Go. Kinmokusei functions also require fixed
source type contracts. The caller may supply an explicit prefix of type
arguments and let the receiving call infer the remaining types. In
`defer` and `go` Task expressions, the callback remains in that call's type
context while the callee and ordinary arguments are captured.

**Since v0.4.19.** A generic Go function can also supply this context if its
other arguments or explicit type arguments determine the callback type.
The compiler checks that Go infers the same type arguments for the function
and each callback, including when a helper captures them for `defer` or a
Task. See [generic callbacks](../guide/functions-and-generics.md) for examples.

**Since v0.4.19.** A generic Go Task can receive all the results of a
single call, including values of private types. In
`go lib.Add(lib.HiddenPair(n))`, the caller evaluates `HiddenPair` once
before launching `Add`. The compiler checks that capture preserves the
Go function signature and every inferred type argument. Fixed and variadic
parameters are supported. A Task still carries at most one raw Go result.

The caller can pass a concrete value to an interface parameter even when
a different argument fixes a private type. This includes `any`, `error`
and accessible named and anonymous interfaces. The argument must satisfy
the original interface. Variadic arguments are converted individually.
Expanding a slice still requires an assignable slice type. For example,
`[]int` cannot expand into `...any`.

In ordinary calls, `go` statements, Tasks, and `defer`, a fresh spread
literal uses the Go variadic element type. The type can be private to the
Go package when the callable signature supplies it, including a signature
inferred from fixed arguments. For example, `lib.Inspect([lib.Item(3), nil]...)`
can supply pointers to a private type, and `lib.Sum([1, 127 << bits]...)`
uses the width of the Go numeric element type. Spreading `[]...` passes
a non-nil empty slice with zero capacity. A `defer` evaluates the callee
and literal elements when it registers the call, and the deferred Go
function can call `recover()` directly during unwinding.

For an ordinary slice parameter, `lib.Batch([lib.Seed(3), 1])` can also
use a private Go element type. The first value must already have the
parameter's element type. Later values use the same assignment rules as
elements in a Go slice literal. This works with unnamed slices and Go
parameters declared with a private named slice type.

A slice literal can also supply the type argument to a generic Go call.
In `lib.Total([lib.Seed(3), 1]...)`, the first element determines the slice
element type when no parameter context fixes it. Go then infers the type
argument from that slice, even when `Seed` returns a private type.

With `append(dst, [1, 2]...)`, the destination slice determines
the element type even if it is private to a Go package. The output retains
the destination's Go slice type. `append(dst, []...)` preserves its length,
capacity, and nil state.

`copy(dst, [1, 2])` writes `1` and `2` into the first two positions of `dst`
when it has room for both. It returns the number of elements written and
leaves any remaining positions alone. The destination supplies the element
type, including a private Go type. `go copy(...)` and `defer copy(...)`
evaluate the destination and source when the call is scheduled.

If `lib.UsePair` takes a fixed array of two private Go values, you can call
`lib.UsePair([lib.Element(1), 2])` when `Element` returns the array's element
type. The first value supplies that type, and the parameter supplies the
length. The same rule applies when a Go map key supplies the fixed array
type.

For a map parameter with private Go types, the first entry supplies the
types that cannot be named from the caller. If the key type is private and
the value type is `byte`, `lib.UseTable({[lib.Key(1)]: 255})` gets the key
type from `Key` and the value type from the parameter. An accessible pointer
or interface type can also give `nil` its type. Later entries use the same
map types.

**Since v0.4.21.** In a direct call to a non-generic Go package function, an
empty `[]` or `{}` can get its type from a fixed slice or map parameter,
even when that type is private. For example, `lib.Batch([])` and
`lib.UseTable({})` create non-nil empty collections. The same inference
works through a named Go import and in `go`, `defer`, and Task calls.
When the callable itself is a variable or still requires generic
inference, use an empty collection returned by the Go package.

When a public Go bound uses `comparable` to filter array or struct types,
declare the element type parameters before the bound that depends on them.
For example, with `Pair<E>` combining `~[2]E` and `comparable`, write
`<E extends comparable, T extends Pair<E>>`. This order lets Go load the
generated package from a separate module.

Go interfaces with type sets, such as `cmp.Ordered`, can be used as generic
bounds (`T extends cmp.Ordered`) and in constraint declarations. `keika check`
reports an error when a value type such as a parameter or slice element uses
`cmp.Ordered` directly. Parameters and slice elements may use the bound type
parameter `T`.

## Calls and operations

| Operation | Status |
| --- | --- |
| Variadic calls and final `slice...` expansion | Implemented |
| Explicit Go-compatible conversions | Implemented |
| Interface assignment and explicit class conformance | Implemented |
| Checked `as?` and forced `as!` assertion | Implemented |
| Explicit type-binding switch | Implemented |
| Channel send/receive/checked receive/close/range/select | Implemented |
| Raw goroutine and `defer` calls | Implemented |
| Supported `unsafe` compiler built-ins | Implemented behind allow policy |

With explicit unsafe permission, `unsafe.Slice` and `unsafe.SliceData` accept
constrained pointer/slice types with a common element contract, including native
class elements. Source nullability is preserved. Lengths and offsets support
integer-valued untyped constants and contextual shifts; negative constant lengths
and overflowing constants are rejected. These checks do not make pointer arithmetic,
lifetimes, aliasing, or `unsafe.String` backing storage safe automatically.

No implicit bridge turns `(T, error)` into a hidden wrapper, erases pointer identity for nullability, or converts a Go interface into a Kinmokusei class hierarchy.

Pointers to nominal native structs keep their source identity in matching source
signatures and pointer receiver methods. Passing shared verified-text storage
through unclassified Go `any`/interfaces is rejected: reflection could write unchecked
bytes or invoke a callback with raw input. This includes `string[]`, pointers to
text-bearing records, classes and hidden implementation fields; generic storage
must prove the same property for its complete bound. Go containers/callbacks use
`bstring`, not a no-copy view of verified text. Scalar text and scalar-only
by-value DTOs can be copied safely. Named generic interfaces are checked with
their instantiated owner arguments, including inherited interface contracts.
Source structural interfaces also inspect compatible class implementations;
method signatures alone do not prove the absence of hidden verified-text fields.

A union bound is checked term by term, not by whether all terms share a single
Go storage shape. For example, this wrapper accepts verified text as well as
numbers and booleans:

```ts
import go reflect from "reflect";

constraint Scalar = ~int | ~string | ~boolean;
function inspect<T extends Scalar>(value: T): reflect.Value {
  return reflect.ValueOf(value);
}
```

An unconstrained `T`, a `comparable`-only bound, or a union containing shared
verified-text storage such as `~string[] | ~int` is still rejected at this
boundary. Adding a safe alternative does not make an unsafe term safe.

The compiler recognizes an audited borrowed-input contract for direct calls to
Go's `reflect.DeepEqual`. It observes inputs without writing reachable storage,
retaining references after return, invoking input methods/callbacks, or returning
a mutation capability. This permits unconstrained native generic values,
verified-text containers, records and nullable class values. Comparison retains
Go semantics, including typed nil, nil versus empty slices, cycles, functions
and NaN; no data-copy adapter is inserted.

The contract requires the resolved package function and its exact signature,
not its source spelling. Namespace and named import aliases are supported.
Unknown function values, same-named source functions/methods, `reflect.ValueOf`
and unclassified APIs receive no exemption. Nested expressions still undergo
all ordinary checks. Use a source wrapper that directly calls `DeepEqual` rather
than storing it in an unclassified function value. See the
[comparison example](../guide/go-interop#read-only-comparison).

Since v0.4.10 the compiler separately recognizes direct `fmt.Sprintf(string, ...any)`
calls. Unlike `DeepEqual`, this audited operation invokes formatting callbacks;
ordinary effect invalidation remains enabled. It returns only raw text and
does not expose the arguments through its result. The exception does not extend
to `fmt.Errorf`, whose `%w` result can retain an error, or arbitrary writers.
Identity/signature checks and rejection of unsafe nested expressions remain
unchanged.

Direct calls to `console.log`, `console.warn`, `console.error`, `print`, and
`println` can also borrow verified-text storage for formatting. This contract
is attached to the resolved standard module declarations. Formatting callbacks
still trigger the ordinary call-effect checks. See the
[console API](./standard-library#kinmokuseiconsole-api).

For generic reflection, compiler-owned `inspect*` operations expose only scalar
observations. For generic JSON encoding, `jsonSnapshot` returns bytes and a
text-only error instead of an error containing a writable reflection value.
Neither feature grants a general `any` escape or weakens decoding/assertion
checks. Open-ended error extraction uses concrete typed callbacks rather than
unproven `*T` assertions or writable Go calls. These v0.4.10 APIs and the
required library adaptations are documented together in
[safe generic Go adapters](../guide/safe-go-adapters).

For `encoding/json` decoder targets, use a raw DTO with `bstring` fields, then
validate text before constructing the domain model. Native struct pointers with
raw fields are supported too; see the
[checked class-input example](../guide/classes-and-structs#json).

Go assertions/type switches cannot establish UTF-8 validity. Use raw `bstring`
at that boundary, then a checked conversion. Valid Go string constants may be
verified at compile time. External Go code calling or mutating generated APIs
must respect their source contracts: Go `string` itself carries no UTF-8 proof.
See [text at the Go boundary](../guide/go-interop#text-at-the-go-boundary).

## Package and target behavior

| Boundary | Contract |
| --- | --- |
| Standard/external package | Same importer and type model |
| Existing module graph | Read-only during normal compilation |
| Locked project graph | Canonical, offline, target-aware validation |
| OS/architecture files | Selected by locked GOOS/GOARCH/tags |
| Package-internal reflection/unsafe/assembly | Allowed when the selected Go toolchain builds it |
| CGO package | Available only with selected target/toolchain/libraries |
| Go `internal` and semantic versions | Original Go rules apply |

## Classification

`keika interop audit` reports:

- `supported`: lossless under the default safe policy;
- `requires_unsafe`: representable only with explicit unsafe permission;
- `unsupported`: a reachable public shape cannot be represented;
- package-load failure: the selected environment could not load the package.

Package load success does not guarantee that every export is supported. Conversely, an unused unsupported export does not prevent using the rest of the package.

## Current explicit non-goals

- Parsing or translating arbitrary Go source syntax into `.km`.
- Reflection proxies that hide original package identity.
- Automatic approximation of unsupported reachable shapes.
- Treating public API connectivity as proof that every Go language feature has a Kinmokusei spelling.
- Silently making unsafe or CGO boundaries portable across targets.

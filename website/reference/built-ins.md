---
title: Built-ins reference
description: Signatures and runtime contracts for numeric, collection, result, channel, decorator-value, and task built-ins.
---

# Built-ins reference

Compiler built-ins have dedicated type rules and lower directly to predictable Go constructs. Most collection names can be shadowed by visible user declarations; `goChannel` and `closeGoChannel` are reserved.

## Safe observations

Available since v0.4.10.

These operations accept native generic values and verified-text storage without
returning `reflect.Value`, `reflect.Type`, pointers or writable aliases. They do
not call input methods. They are observations of the generated Go value, not
proof of a source type's UTF-8 or nullability contracts.

| Form | Result and behavior |
| --- | --- |
| `inspectTypeName(value)` | `bstring`: dynamic Go type label, or `b"<nil>"` for a nil interface |
| `inspectSameType(a, b)` | `boolean`: exact dynamic Go type identity, including nil interfaces |
| `inspectKind(value)` | `bstring`: Go reflection kind, such as `b"ptr"`, `b"slice"`, `b"string"` or `b"invalid"` |
| `inspectNil(value)` | `boolean`: true for nil interfaces and typed nil pointers/maps/slices/channels/functions; false for non-nil-capable kinds |
| `inspectComparable(value)` | `boolean`: reflection's runtime comparability, including interface contents; false for a nil interface |
| `inspectEqual(a, b)` | `boolean`: `reflect.Value.Equal` semantics, not deep equality; panics for same-type non-comparable operands |
| `inspectFloat(value)` | `float`: `reflect.Value.Float` semantics for float32/float64; other kinds panic |
| `inspectString(value)` | `bstring`: `reflect.Value.String`, without calling `String`/`GoString`; nonstrings get reflection's descriptive label |

Type labels are diagnostic text, not unique identities: use `inspectSameType`
for identity. `string` and `bstring` share a Go representation, so neither type
observation authorizes a conversion between their storage contracts. Equality
retains pointer identity and IEEE NaN/signed-zero behavior; use `inspectFloat`
with the usual math operations when deliberately distinguishing signed zero.
Use `reflect.DeepEqual` when deep comparison is intended.

Arguments evaluate once, left to right. No explicit type arguments or spread
arguments are accepted. Results must be used or explicitly discarded with `_`.
Tasks must be awaited and Result values consumed before inspection. Nested
opaque calls retain their ordinary safety checks. These names can be shadowed
by visible source declarations, just like `len`.
As with other compiler built-ins, wrap an operation in an ordinary function
before launching it with `go`.

## JSON snapshots

Available since v0.4.10.

```ts
function snapshot<T>(value: T): Result<byte[]> {
  return jsonSnapshot(value, "", "  ");
}
```

`jsonSnapshot(value)` uses `encoding/json.Marshal`.
`jsonSnapshot(value, prefix, indent)` uses `MarshalIndent`; prefix and indent
are `bstring` parameters and must be supplied together. Native generic records
and verified-text containers are accepted. Normal Go JSON rules apply to fields,
tags, custom marshalers, unsupported values, cycles and invalid raw UTF-8.
The result is independent mutable bytes, not verified text.

This is an explicit serialization bridge, **not** an exemption for direct Go
JSON calls. On failure it evaluates the original error's `Error()` once and
returns a text-only error. The message is preserved; error identity, concrete
type and `Unwrap`/`errors.As` chains are intentionally not preserved. In
particular, `json.UnsupportedValueError.Value` must not leak a writable alias
back into verified storage. Panics are not converted to Result failures.

Custom marshalers, text marshalers, zero-value predicates and error renderers
may run checked application code and mutate state. Nullable field facts are
invalidated just as for an effectful call. The bridge provides neither purity
nor synchronization: callers must prevent concurrent mutation during encoding.
Consume the Result normally with `?`, split binding, forwarding, or an explicit
intentional discard. See [generic Go adapters](../guide/safe-go-adapters).

## Text conversions (since v0.4.6)

| Form | Result |
| --- | --- |
| `string(rawBstring)` / `string(bytes)` | `Result<string>`; reject invalid UTF-8 without replacement |
| `bstring(text)` / `bstring(bytes)` | Raw immutable bytes; byte slices are copied |
| `string(text)` | Already verified text, without revalidation |
| `string(codePoint)` / `string(int32Slice)` | UTF-8 encoding; invalid code points encode as U+FFFD |

These conversions are ordinary type-call syntax with compiler-checked contracts.
Use `?` in a Result initializer, split `[text, err]`, or forward a checked result
directly. They are distinct from decimal formatting. See
[strings and Unicode](../book/types-and-values#strings-and-unicode).

## Complex numbers

| Form | Inputs | Result |
| --- | --- | --- |
| `complex(realPart, imaginaryPart)` | Compatible floating-point operands | `complex64` for `float32`, `complex128` for `float64` |
| `real(value)` | Complex operand | Corresponding floating-point real component |
| `imag(value)` | Complex operand | Corresponding floating-point imaginary component |

Untyped numeric constants retain constant precision until a concrete type is
required. Runtime widths do not mix implicitly. Complex values support
arithmetic and equality, not ordering or remainder.

<<< ../snippets/complex-numbers.km{ts}

This prints `3 4 -7 24 (1+2i)`. Imaginary literals, explicit complex-width
conversions, named types and compatible type-set constraints use the same
checked numeric rules.

## Collection inspection

| Form | Accepted values | Result |
| --- | --- | --- |
| `len(value)` | string, array, array pointer, slice, map, channel | `int` length |
| `cap(value)` | array, array pointer, slice, channel | `int` capacity |

Nil slices, maps, and channels follow Go's `len`/`cap` behavior where the operation is defined.

`cap` is not defined for maps:

<<< ../snippets-invalid/cap-map.km{ts}

## Slice operations

```ts
const grown = append(values, item, other);
const spread = append(values, suffix...);
const copied = copy(destination, source);
```

`append` accepts a destination slice followed by zero or more compatible elements, or exactly one expanded compatible slice. Expanding a string into `byte[]` follows Go behavior. It returns the resulting slice and never reassigns the original binding implicitly.

`copy` requires a destination slice and a source slice with the same element type. A string is also a valid source for a `byte[]` destination. It returns the number of elements copied; overlap behavior matches Go. Fixed arrays are values rather than slice arguments, so slice them explicitly when shared storage is intended.

**Since v0.4.19.** In `append(dst, [...]...)` and `copy(dst, [...])`, the
destination supplies the element type of a fresh literal, including `[]`.
For a `byte[]` destination, `[0, 255]` works and `[256]` is a compile error.
An existing `int[]` keeps its type and cannot serve as a `byte[]` source.

`append(dst, nil...)` adds zero elements and preserves the destination's
length, capacity and backing storage. A nil destination stays nil.
`append(dst, nil)` supplies one element, which must accept `nil`.
For an empty copy, use `copy(dst, [])` or a typed nil slice.
`copy(dst, nil)` is invalid.

**Since v0.4.15.** For a byte-slice destination, `copy(dst, src)` and
`append(dst, src...)` also accept a generic source with a bound such as
`~bstring | ~byte[]`. Either alternative supplies bytes. The append result
retains the destination's type, including a named byte slice.

## Map operations

```ts
delete(lookup, key);
clear(lookup);
const [value, present] = lookup[key];
```

`delete` removes a key; a missing key or nil map is a no-op. `clear` removes every entry. Checked lookup evaluates the map and key exactly once and distinguishes a stored zero value from a missing key.

**Since v0.4.19.** If the map key is a fixed array, indexing and `delete`
use its length and element type for a fresh literal. For a
`Map<[2]byte, int>`, both `m[[0, 255]]` and `delete(m, [0, 255])` work.
Supply exactly two elements in the byte range. A previously bound `byte[]`
remains a slice and cannot serve as the key. See the
[coordinate example](../examples/collections#use-a-coordinate-as-a-map-key).

## Clear, minimum, and maximum

| Form | Contract |
| --- | --- |
| `clear(slice)` | Zero every element; nil is safe |
| `clear(map)` | Remove every entry; nil is safe |
| `min(first, ...rest)` | One or more operands of one ordered numeric or string type |
| `max(first, ...rest)` | One or more operands of one ordered numeric or string type |

Named Go ordered types, compatible untyped constants, NaN, signed zero, and left-to-right evaluation retain Go behavior.

## Allocation

**Since v0.4.16.** Kinmokusei supports `new<T>()` and `new[T]()`. Both return a pointer
to a new zero value of type `T`, using Go's `new(T)`.

```ts
const count = new<int>();
*count = 42;
```

A source type must allow its zero value. This check covers fields of records,
fixed-array elements, and every alternative of a generic bound. Nullable
source types and raw Go references can start with a nil value. Use
`new Class(...)` to run a class constructor.

To start with a value, use `new(value)` or specify the pointee type with
`new<T>(value)` or `new[T](value)`.

```ts
const score = new(42);           // *int
const small = new<byte>(42);    // *byte
```

The initializer runs once and is copied into fresh storage using the type's
ordinary assignment semantics. A copied class reference still refers to the
same instance. Use an explicit type for untyped `nil` or `null` initializers.
The generated program can be built with Go 1.23.

Since v0.4.4, `make[T](...)` allocates a complete collection type, preserving
named types and generic type parameters:

| Form | Target | Result |
| --- | --- | --- |
| `make[T](length, capacity?)` | Slice | Initialized slice of type `T` |
| `make[T](capacity?)` | Map | Empty, non-nil map of type `T` |
| `make[T](capacity?)` | Channel | Empty channel of type `T`, unbuffered by default |

<<< ../snippets/collection-make.km{ts}

A constrained target must have one underlying slice or map type. Channel
alternatives must have identical element types and compatible directions.
The target itself cannot be nullable; nullable element types remain supported.
Generic class methods and imported/re-exported constraints follow the same rules.
The result is not a constant and must be used (or explicitly discarded with `_`).
Empty slices and maps are non-nil; a map capacity
is only a hint, not an initial number of entries. Channel capacity likewise
does not enqueue values. Positive known slice lengths can establish a
constructor's nonempty-range proof; map hints and channel capacities cannot.

<<< ../snippets-invalid/collection-make.km{ts}

The existing element-oriented helpers remain supported:

```ts
const values = makeSlice[int](length);
const buffered = makeSlice[int](length, capacity);
const lookup = makeMap[string, int]();
const sized = makeMap[string, int](capacity);
```

`makeSlice[T]` requires one length and accepts one capacity. `makeMap[K, V]` accepts zero or one capacity. Negative constant sizes and statically known capacity smaller than length are source diagnostics. Dynamic invalid sizes retain Go panic behavior. `K` must be comparable.

Length is evaluated before capacity, exactly once, independently of Go toolchain intrinsic lowering.

::: info Available since v0.4.13
For slice allocation, a single call returning two integers can supply both
length and capacity. The first result is the length. The producer runs once,
and invalid dynamic sizes panic as in Go. For element types with unsafe zero
values, continue to pass an explicit zero length and append initialized values.
:::

<<< ../snippets/slice-make-result-sizes.km{ts}

This prints `2 4` on each line.

A constant capacity smaller than the slice length is rejected before Go generation:

<<< ../snippets-invalid/make-slice-capacity.km{ts}

## Slice-to-array conversion

```ts
const copied: [3]int = copyArray[[3]int](values);
const viewed: *[3]int = viewArray[[3]int](values);
```

`copyArray` returns an independent fixed-array value. `viewArray` returns a pointer view over the slice backing storage. Each takes one explicit fixed-array target type and one compatible slice. Both panic like Go when the source is shorter than the array length.

Since v0.4.3, `copyArray` also accepts an array-constrained target type
parameter. All members must be arrays with identical element types and nullable
qualifiers, although lengths may differ. The result keeps the target's identity.

<<< ../snippets/generic-array-target.km{ts}

A target set containing a slice is rejected before Go generation:

<<< ../snippets-invalid/generic-array-target.km{ts}

**Since v0.4.15.** `viewArray<P>(slice)` accepts an explicit array-pointer
target or a type parameter whose bound contains only pointers to fixed arrays
with matching element types and nullable qualifiers. The result has type `P`.

<<< ../snippets/generic-array-view-target.km{ts}

## Channels

```ts
const unbuffered = goChannel[int]();
const buffered = goChannel[int](2);
closeGoChannel(buffered);
```

`goChannel[T]` accepts zero or one integer capacity and returns `GoChannel<T>`. A negative constant capacity is rejected before generation; a negative data-dependent capacity retains Go's runtime panic. `closeGoChannel` requires one bidirectional or send-capable channel. Closing a nil or already closed channel, and later send/receive behavior, retain Go semantics.

Since v0.4.2, `closeGoChannel` also accepts a type parameter whose type set
contains only send-capable channels, including differing element types and
imported constraints. Empty/unrestricted sets, non-channels and receive-only
members are rejected. No common element type is required for closing.

## Results

| Form | Valid context |
| --- | --- |
| `ok(value)` | Return from `Result<T>` |
| `ok()` | Return from `Result<void>` |
| `fail(error)` | Return from any `Result` function/method |
| `operation()?` | Propagate Kinmokusei result, Go `(T, error)`, or single Go `error` |

These forms implement a return effect; they do not construct a storable result object.

## Decorator values

| Form | Result | Contract |
| --- | --- | --- |
| `decoratorValue(value)` | `DecoratorValue` | Box using the inferred concrete source type |
| `decoratorValue<T>(value)` | `DecoratorValue` | Check assignability and box using explicit contract `T` |
| `decoratorValueAs<T>(value)` | `Result<T>` | Extract only when the stored source contract matches `T` |

These operations support checked decorator construction/invocation and
external registries without exposing an unchecked `any`. A mismatched
extraction is a Result failure, not a numeric or interface conversion. For DI,
box an implementation as `decoratorValue<Service>(implementation)` when the
consumer expects `Service`. Open type parameters and Result/Task effects are
not payload types. See [typed decorators](../book/structs-classes-interfaces#typed-decorators)
for a runnable construction example.

## Tasks

`go call()` is an expression producing `Task<T>`; `await task` consumes it and returns `T`; `detach task` consumes and discards it. `await task?` joins a `Task<Result<T>>` and propagates its operation error. These are syntax with dedicated lifecycle rules rather than ordinary first-class functions.

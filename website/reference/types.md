---
title: Type-system reference
description: Precise Kinmokusei type representations, identity, assignability, generics, nullability, and special effects.
---

# Type-system reference

## Type syntax

| Family | Syntax | Representation |
| --- | --- | --- |
| Scalar | `int`, `string`, `bstring`, `boolean` | Corresponding Go scalar; text contracts remain distinct |
| Multiple results | `(T, U)` in a callable result position | Separate Go results, not a tuple value |
| Slice | `T[]` | `[]T` |
| Fixed array | `[N]T` | `[N]T` |
| Map | `Map<K, V>` | `map[K]V` |
| Pointer | `*T` | `*T` |
| Channel | `GoChannel<T>` | `chan T` |
| Send channel | `GoSendChannel<T>` | `chan<- T` |
| Receive channel | `GoReceiveChannel<T>` | `<-chan T` |
| Function | `(name: T, ...rest: U[]) => R` | Go function type |
| Structural object | `{ name: T, count: int }` | Deterministic anonymous Go struct |
| Named generic | `Box<T>`, `Lookup<K, V>` | Instantiated native named type |
| Nullable | `T \| null` | Nil-capable `T` without a wrapper |
| Result | `Result<T>` | Function return `(T, error)` effect |
| Task | `Task<T>` | Compiler-tracked local task state |

Parentheses and generic brackets disambiguate nested shapes. `Result` and `Task`
have restricted positions described below.

### Fixed-array lengths

Since v0.4.7, `[N]T` accepts a compile-time
integer expression for `N`, not just an integer literal. The value must be
non-negative and fit the selected Go target's `int`. Integer-valued untyped
floating/complex constants are allowed; typed floating values are not. Length
is part of type identity: `[1 + 2]int` and `[3]int` are the same type.

<<< ../snippets/array-type-lengths.km{ts}

The expression can use source or imported Go constants, enum members and
accessible static class constants, including forward-declared constants.
Ordinary constant arithmetic/conversions and constant `len`, `cap`, `min` and
`max` use the same rules as value expressions. `len("湯")` is three UTF-8 bytes,
not one code point. Compile-time lengths produce ordinary numeric Go array
types; there is no runtime allocation or expression evaluation for the length.

A `const` initialized by a runtime call is not a compile-time constant. Function
parameters and `let` scalar bindings likewise cannot supply runtime lengths:

<<< ../snippets-invalid/array-type-runtime-length.km{ts}

`len`/`cap` of a concrete array or array pointer can be constant even when the
array is mutable or the pointer is nil. An explicitly annotated global array's
initializer is not needed to obtain its length. Calls or channel receives inside
the operand make these operations nonconstant; a generic type-set value also
does not supply a constant length. Declaration cycles are rejected:

<<< ../snippets-invalid/array-type-length-cycle.km{ts}

The older v0.4.6 compiler requires a non-negative representable integer literal
in `[N]T`. Both versions reject negative lengths and integer overflow.

## Built-in correspondence

| Kinmokusei | Go | Notes |
| --- | --- | --- |
| `boolean` | `bool` | No truthiness |
| `string` | `string` | Immutable verified UTF-8 text |
| `bstring` | `string` | Immutable arbitrary bytes; runtime Go string boundary |
| `int`, `uint` | `int`, `uint` | Target machine width |
| `int8`…`int64` | same Go type | Fixed signed width |
| `byte`, `uint8` | `byte`, `uint8` | Identical aliases |
| `uint16`…`uint64` | same Go type | Fixed unsigned width |
| `float32` | `float32` | Fixed width |
| `float`, `number`, `float64` | `float64` | Identical types |
| `complex64`, `complex128` | same Go type | `complex`, `real`, `imag`, and imaginary constants |
| `T[]` | `[]T` | Slice |
| `[N]T` | `[N]T` | Fixed array |
| `Map<K, V>` | `map[K]V` | Comparable key |
| `T \| null` | same nil-backed Go type | Checked nullable reference |
| `Result<T>` | `(T, error)` | Return effect only |

`error` and imported Go named/interface types keep their original Go package identity. Kinmokusei does not clone or structurally approximate them.

## Inference and expected types

Local initialized bindings may infer their type:

```ts
const count = 1;          // int
const label = "hello";   // string
const values = [1, 2, 3]; // int[]
```

Empty collections, `nil`, and `null` need an expected or explicit type when no element/value establishes one. Public fields, parameters, results, and interface members remain explicit. Expected types flow into literals, generic calls, and untyped constants but never perform an implicit numeric conversion.

**Since v0.4.19.** A fresh literal can take the type of a named slice or
fixed array from a binding, assignment, return, call argument or enclosing
literal. For example, after `type Packet = distinct [2]byte` you can write
`const p: Packet = [1, 255]` or `const packets: Packet[] = [[1, 255]]`.
A fixed array still requires exactly its declared number of elements.
An empty slice literal creates a non-nil slice.

This also works for instantiated generic collections, imported types such
as `net.IP` and type parameters with a common array or slice shape and
consistent element contracts. A previously bound `const xs = [1, 255]`
keeps its inferred `int[]` type. See the
[named collection example](../examples/collections#initialize-named-arrays-and-slices).

## Assignability

- Identical types are assignable.
- Scalar `string` may widen to `bstring`; the reverse requires checked decoding.
- Shared storage and function signatures preserve text contracts: `string[]`
  cannot become `bstring[]` by assignment or a no-copy conversion.
- A representable untyped constant may adopt a compatible expected numeric type.
- Numeric widths and signedness do not change implicitly.
- Go named types preserve package identity and Go assignability.
- `alias Name = T` is transparent.
- `type Name = distinct T` is nominal and requires an explicit conversion except for compatible untyped constants.
- Scalar enum types require explicit conversion from a runtime integer or string.
- Generic instantiations with different arguments are different types.

Go values use `go/types` assignability, addressability, method-set, and constraint rules where possible.

### Recursive generic instantiations

v0.4.12 diagnoses unbounded generic instantiation during
`keika check`, including checks in the editor. For example, this does not reach
Go emission:

<<< ../snippets-invalid/generic-instantiation-cycle.km{ts}

The type argument would grow through `T`, `T[]`, `T[][]`, and so on. The same
rule applies across mutually recursive functions, generic methods, and type
declarations such as `class Node<T> { public next: Node<T[]> | null = null; }`.
The diagnostic identifies a recursive source use, rather than a generated Go
line. Correcting the source clears the editor diagnostic.

Recursion that reuses the same arguments or a finite set of arguments is
allowed, including type-parameter permutations. Transparent aliases are checked
after their Go 1.23 expansion, so an unused, erased alias argument does not
create a false cycle. This restriction concerns compile-time type expansion;
ordinary runtime recursion still needs an appropriate stopping condition.

An incompatible initialized binding is rejected at its declaration:

<<< ../snippets-invalid/type-mismatch.km{ts}

## Explicit conversions

Write the destination type as a one-argument call:

```ts
const wide = int64(count);
const text = string(codePoint);
const id = UserID(raw);
const rawAgain = string(id);
```

- Numeric conversions follow Go width, signedness, truncation, and constant representability.
- `string(integer)` creates the UTF-8 encoding of one Unicode code point; use `fmt` or `strconv` for decimal formatting.
- `string(bstringValue)` and `string(byteSlice)` return `Result<string>` and
  reject invalid UTF-8. Conversion to a native defined `string` type likewise
  returns `Result<ThatType>` when the input needs validation.
- `bstring(bytes)` preserves arbitrary bytes; `string(int32Slice)` encodes
  code points, including compatible named slice types. Converting either
  string type to a byte/code-point slice uses a corresponding
  type or transparent alias, for example `alias Bytes = byte[]; Bytes(text)`.
  Byte conversions preserve raw bytes; decoding raw bytes into code points
  replaces invalid encodings with U+FFFD, and encoding invalid code points
  likewise uses U+FFFD. Checked byte-to-`string` decoding never does that. See
  [strings and Unicode](../book/types-and-values#strings-and-unicode).
- Named defined types convert to/from compatible underlying types explicitly.
- Conversions to a non-null source function signature or method-bearing
  anonymous source interface validate the converted reference at runtime.
  A nil result panics at the conversion's source filename, line and column.
  The operand runs once; this includes function aliases, native defined
  functions and compatible nil-capable generic bounds. Raw Go target types
  retain Go conversion behavior. An interface holding a typed nil pointer
  remains a non-nil interface. Direct `nil` and nullable source operands still
  need the appropriate explicit guard rather than an unchecked conversion.
- Enum conversion is explicit in both directions.
- Slice and fixed array do not convert implicitly; use `copyArray` or `viewArray` for the checked supported boundary.
- Class upcasts are implicit only along the declared inheritance chain; downcasts use `as?` or `as!`.
- Go interface assertions use `as?`/`as!`. Raw Go target types retain Go assertion
  failure behavior. When the target is a non-null source function signature,
  `as?` also returns `false` for a typed nil function; `as!` panics at the assertion
  with its source filename, line and column. This includes transparent aliases,
  native defined function types and nil-capable generic constraints. Use a
  concrete assertion target for constraints mixing non-null source references
  with non-nil-capable value types. A nullable function target accepts a matching
  nil function, so check that payload against `null` before calling it.
  An assertion cannot establish a UTF-8 contract: assert `bstring`, then decode
  explicitly rather than asserting `string` or a verified-text-containing type.

<<< ../snippets/function-assertions.km{ts}

<<< ../snippets/function-assertions.stdout{text}

An explicitly checked non-null conversion or forced source assertion can
establish a non-null local snapshot even when its declared type is nullable:

<<< ../snippets/reference-conversions.km{ts}

<<< ../snippets/reference-conversions.stdout{text}

For an optional Go callback, bind it to a nullable source function type and
check `null` before calling it. A raw Go target conversion supplies no proof.

<<< ../snippets-invalid/nil-function-conversion.km{ts}

Conversions do not implicitly change reference ownership, recursively copy
reference-bearing collection elements, or turn `null` into raw Go `nil`.
String/byte/code-point conversions copy or encode/decode their scalar content;
later slice mutations do not change an already converted string.

A defined type does not accept its underlying runtime type without that explicit conversion:

<<< ../snippets-invalid/defined-type-mismatch.km{ts}

## Copy and alias behavior

Scalar, fixed array, native struct, enum, and structural object assignment copies the value. A copied struct/object is shallow: a nested slice, map, pointer, channel, or class continues to share its referenced storage.

Slice assignment copies a header and aliases backing storage. Map/channel assignment copies a descriptor for the same runtime object. Class assignment copies a reference and preserves identity. Pointer assignment copies an address.

Address acquisition with `&` requires a named binding, an addressable field/index, or dereferenced pointer. Call results, conversion results, map indexes, string indexes, and other temporary values are not addressable. Pointer receiver methods likewise require a pointer or an addressable value from which the compiler can take one.

A pointer type parameter supports `*value`, `*value = replacement`, and
`&*value` when every constraint alternative points to the same type. With
`constraint Pointer<T> = ~*T` and a type parameter declared as
`P extends Pointer<T>`, dereferencing a value of type `P` produces a `T`.
Pointee types must agree on their source nullability, text and callback
contracts.

Raw nil pointers follow Go's runtime behavior. A plain assignment through a
pointer evaluates the pointer operand and the right-hand side before the store
can fail. A pointer declared as `P | null` requires a null check before
dereferencing.

## Zero values and absence

Generated code preserves the corresponding Go zero value: numeric zero, `false`, empty string, zeroed array/struct/object, and nil for nil-backed reference shapes. Source-level construction rules may require explicit initialization even when Go has a zero value—for example, every non-null class field must be initialized on every completing constructor path.

| Form | Use |
| --- | --- |
| `null` | Checked absence for a declared `T \| null` |
| `nil` | Raw Go nil at nil-capable low-level boundaries |
| Missing map key | Plain safe-zero reads retain Go zeros; use checked lookup or a direct `??` default for value payloads |
| Closed channel receive | Plain safe-zero reads retain Go behavior; use checked receive or a direct `??` default for value payloads |

v0.4.12 builds require a safe element zero value for nonempty `makeSlice`
and slice `make`, and for slice `clear`. Numbers, booleans, text, `T | null`,
slices, maps and channels have valid zeros. Native structs, structural objects
and fixed arrays require safe zeros in every stored field/element; a zero-length
array contains no elements. All alternatives of a generic bound must qualify;
an unconstrained `T` does not provide this guarantee. Imported Go implementation
state remains a platform boundary rather than a checked native field contract.

A non-null class, pointer, interface or function cannot be zero-initialized:

<<< ../snippets-invalid/slice-non-null-zero.km{ts}

Use `makeSlice<User | null>(count)` when empty slots are intended. Otherwise,
use `makeSlice<User>(0, capacity)` and append initialized users. The empty
allocation must have a compile-time zero length. See
[initialized collection elements](../examples/collections#non-null-elements-and-initialization).

When a slice's element zero is unsafe or unknown, slicing also checks that the
new high bound does not exceed its current length. The check reports the source
location and remains active inside fixed-array `len`/`cap` expressions. Three-index
slicing can reserve capacity beyond the length, but cannot expose those slots.
After shortening a view, keep the original longer view if you need its full range.
Safe-zero elements retain ordinary Go reslicing up to capacity. Fixed arrays
remain fully initialized storage and retain their ordinary slicing behavior.

v0.4.12 builds type a one-value map read as `T | null` when `T` has a nil
representation and its zero would violate a non-null contract: classes,
pointers, interfaces and functions. Use a null guard, `??`, or an explicit `!`.
The stored element type is unchanged: `Map<int, User>` still accepts only a
non-null `User` on writes. Safe Go zeros (including scalar zeros and nil
slices/maps/channels) retain their ordinary one-value behavior.

For a struct/array payload, use a checked `[value, ok]` or a direct
`values[key] ?? initializedDefault` / `(<-channel) ?? initializedDefault`.
The latter tests success and preserves present zero values. An unconstrained
`T` still requires a checked pair because its absence representation is unknown.
For ordinary checked map, channel and `as?` bindings whose
payload zero is unsafe or unknown, the checker rejects any use of the payload
before its matching flag proves success. A flag cannot prove that an explicitly
nullable stored value is non-null; check that independently.

<<< ../snippets/map-absence.km{ts}

Use the original local flag in `if (ok)`, `if (!ok)` with an early exit, a
boolean comparison or short-circuit expression. Compile-time boolean constants
and nested equality/negation preserve this relation. Boolean switches support
`switch (ok)`, `switch (!ok)`, comparisons of the guard, and `switch (true/false)`
with guard case expressions. A failed `case false` test can prove success for
later labels or a default, including a default written first.

<<< ../snippets/presence-guards.km{ts}

<<< ../snippets/presence-guards.stdout{text}

Every path entering a grouped/fallthrough body must prove success. A case
label alone does not prove success when failure can fall through into it:

<<< ../snippets-invalid/presence-fallthrough.km{ts}

Reassigning the flag/payload or
letting mutable storage escape can invalidate the relation. Copying a boolean
does not copy a proof. Copy a verified payload into a stable local before
capturing it; direct assignment of an unverified unsafe payload to global
storage is rejected. Safe-zero payloads do not require a presence check.

<<< ../snippets-invalid/map-value-without-guard.km{ts}

These checks preserve raw Go boundaries: a successful lookup can still contain
a nil raw Go pointer/interface explicitly stored by Go. Success proves presence,
not the behavior of foreign implementations.

v0.4.12 builds apply the same rule to `<-channel`: an unsafe-zero reference
has type `T | null`, while an unsafe record/array or unknown generic element
requires `[value, open]`. A checked `select` binding likewise requires `open`
before an unsafe payload can be read. Nullable payloads still need a null guard
after success. Bare receives and `_ = <-channel` discard without exposing a
payload. Safe-zero elements and channel range retain their Go behavior; range
does not yield a zero element after close.

<<< ../snippets/channel-absence.km{ts}

To require a non-null received reference, use `(<-channel)!`; for expected
absence, use a null guard, `??`, or the checked pair. A nil raw Go channel still blocks, and
nil select channels still disable their cases. Selected class-to-interface
assignment preserves null rather than boxing it into a non-null interface.

`null === null` without a concrete nullable context is rejected because it supplies no base type. A nullable value must be narrowed before member access, indexing, slicing, calling, dereference, or channel operations that require a concrete non-null receiver.

## Comparability

Scalars, pointers, channels, class references, interfaces, and enums are comparable where the corresponding Go value is comparable. Arrays, structs, and structural objects support equality when every element or field is comparable. Slices, maps, and functions are not comparable except for permitted nil/null checks at their boundary.

An untyped integer constant in a comparison must fit the other operand's
type. For example, comparing a `byte` with `256` is a compile-time error.
When the other operand is a type parameter, the constant must fit every
type in its bound.

Map keys and `T extends comparable` use the same constraint.

## Collections

Fixed array length is part of identity. No implicit array/slice conversion exists. Slice bounds use Go byte/index rules and aliasing; static invalid bounds are rejected and dynamic invalid bounds panic.

For a missing key, a single lookup follows the [absence rules](#zero-values-and-absence).
A two-name binding or reassignment yields `[value, present]` and evaluates the map and key once.

Slices support two-index and full three-index slicing. The result aliases the original backing array. `append` may reuse or replace that array exactly as Go does; use the returned slice. Map iteration order is unspecified. Channel operations retain blocking, close, nil-channel, and panic behavior.

### Map literals

**Since v0.4.19.** Write `Map<string, int>{ok: 200}` or use a named map
such as `Codes{ok: 200}`. A known map type in a binding, assignment,
argument, return or nested collection also allows just `{ok: 200}`.
Without a map context, `const x = {ok: 200}` still creates a structural
object. An empty map literal `{}` allocates a writable map.

- Bare identifiers are case-sensitive string keys. Use quotes for reserved
  words, punctuation and empty strings.
- Quoted strings, `b"..."` byte strings, booleans and numeric literals
  must be assignable to the map key type. Numbers may have a leading sign.
- Use `[expression]` for a computed key. In `{[player]: 10, player: 20}`,
  the first key uses the value of `player` and the second is `"player"`.
  The expression follows the same key type rules as `m[expression]`.
- Duplicate constant keys are a compile-time error. For example, `ok` and
  `["o" + "k"]` denote the same key. Numeric keys use the precision of
  the destination. If runtime keys coincide, the later entry wins.
- Each key is evaluated before its value, in source order. Values use the
  map's element type, including nullability, fixed-array length and callback
  signature. Map iteration order remains unspecified.

For updates after construction use `m[key] = value`. See the
[example with nested maps](../examples/collections#initialize-a-map-with-entries).

## Native named types

- `struct Name` creates a nominal Go-style value type.
- `class Name` creates a pointer-backed reference type.
- `interface Name` creates an explicitly implemented interface contract.
- `enum Name` supports integer and string constants or [variants with typed payloads](../book/types-and-values#data-enums).
- Enum values have [value and pointer receiver methods](../book/types-and-values#enum-methods)
  declared at the top level of the enum's module.
- `type Name = distinct T` creates a Go-compatible defined type.
- `alias Name = T` or `alias Name<T> = U` creates a transparent alias; generic aliases are expanded in generated Go.

Finite recursive struct/defined shapes require slice, map, pointer, function, or channel indirection. Direct and fixed-array-only cycles are rejected.

An alias can appear before the distinct type that closes the recursion. For
example, `alias Link = *Node` followed by `type Node = distinct [1]Link` defines
an array of pointers to `Node`. The same declaration order works with
`alias Link<T> = *Node<T>` and `type Node<T> = distinct [1]Link<T>`. A recursive
alias must reach a distinct type, struct, or another declaration with its own
type identity.

Structural objects differ from native structs: their field-name/type set determines identity and declaration order is irrelevant. They are useful at Go data-transfer boundaries but cannot declare methods. Native structs and classes are nominal even when their fields match.

## Functions, interfaces, and method sets

Function identity includes parameter order/types, variadic status, and result. A variadic `(prefix: int, ...values: int[]) => int` is not assignable to a function taking one ordinary `int[]` parameter.

v0.4.12 builds check named non-null source class, interface and function
parameters when entering a callable, including Go calls into exported functions
or callbacks. A nil argument panics with its source parameter's filename, line
and column before body effects. Constructor checks precede field initialization
and `super()`; methods, setters and expression/block arrows follow the same rule.
Rest parameters check each element, while an empty rest slice is valid.

<<< ../snippets/parameter-boundaries.km{ts}

`T | null`, raw Go pointers/interfaces/function types and explicit `_` parameter
discards retain their existing behavior. An interface containing a typed nil
pointer is still a non-nil interface, following Go semantics. A type parameter
receives an entry check only when every constraint alternative requires a
nil-comparable non-null source reference. Open/mixed bounds do not prove this.
These entry checks validate parameter references, not nested fields or collection
elements. Single-value storage/result transfers also have the checks described
under [nullability](#nullability).

Interfaces are reference-bearing contracts. Kinmokusei classes name contracts explicitly with `implements`; imported Go interface connectivity is checked against the generated public method set. Value versus pointer receiver methods affect native struct method sets just as in Go. A pointer method requires addressable storage when automatic addressing is used.

A struct can satisfy a named Kinmokusei interface by
[embedding the interface or a derived interface](../book/types-and-values#embedding-a-kinmokusei-interface).
The effective method set must preserve the source signatures, including their
text, nullability, and Result contracts.

**Since v0.4.19.** A type parameter bounded by a named Kinmokusei interface
can be assigned to that interface or to a declared ancestor. For example,
`T extends Store<int>` can be returned as `Reader<int>` when
`Store<V> extends Reader<V>`. The destination's generic arguments must
match, and publication to a non-null interface checks for a nil interface
value. The same rules apply to forwarded results.

Source and imported Go callables may have multiple results. A matching result
list can be destructured, forwarded by `return call();`, or expanded as the sole
argument to a matching call. An explicit `return first, second;` is also valid.
Result lists cannot be stored as tuple values or mixed with additional call
arguments. `Result<T>` remains a separate checked error effect.

v0.4.12 builds check non-null source references when forwarding an ordinary
result list or assigning it to existing bindings. The producer runs once; all
required slot checks finish before returning values or writing any destination.
If a later slot fails, earlier assignment targets retain their old values.
Explicit `_` assignment targets discard their results without a reference check.
Checks preserve raw Go and nullable contracts, as well as interface boxing of
typed nil pointers. A boolean in an ordinary function result list does not make
another result optional: use a nullable type or an explicit checked/Result API
when failure may produce absence.

<<< ../snippets/multiple-storage-boundaries.km{ts}

Ordinary multiple-result declarations also validate inferred non-null source
references. In `const [user, count] = createUser()`, each named non-null reference
is checked before the next source statement, including unused names. An explicit
`_` discards its result. Private Go companion result types retain their inferred
type identity. Nullable and raw Go reference results retain their own contracts.

For an ordinary multiple-result for initializer, validation runs once before
the first condition. Go's per-iteration variable behavior is preserved through
post statements, captured values and labeled continue/break. A goto that restarts
the loop repeats initialization and validation.

<<< ../snippets/inferred-tuple-boundaries.km{ts}

Checked assignments to existing non-null reference bindings validate the
payload on a successful map lookup, receive or assertion. `Result`
assignments use a nil error as the success condition. A successful nil payload
panics before either target is written. Failure can still supply a zero
payload, and the matching `ok` proof is required before reading an unsafe
zero from a checked lookup, receive or assertion. The check uses the original
success value even when its destination is `_`.

In a `select` receive assignment, the selected case evaluates its assignment
targets before validation and performs the writes after validation.

<<< ../snippets/checked-storage-boundaries.km{ts}

Checked split declarations such as `const [value, ok] = values[key]` also
validate inferred non-null source reference payloads on success. The producer
runs once and validation finishes before the following statements, including
when `ok` is discarded or a named payload is unused. This applies to map reads,
receives, `as?`, `Result` splits, for initializers and select declarations.
An explicit `_` payload discards the value. Nullable payloads can contain null.

<<< ../snippets/split-storage-boundaries.km{ts}

## Generics

Functions, class/struct methods, classes, structs, interfaces, aliases, and
distinct defined types accept generic parameters. Bounds support `comparable`,
native `constraint` declarations, dependent parameters, and imported Go type
sets/method interfaces. Exact terms, underlying `~T` terms, unions, and
intersections are checked rather than approximated.

Generic named types require explicit full instantiation. Function and generic
method calls can infer arguments or accept a partial/full explicit prefix.
Explicit type arguments and earlier typed arguments supply the expected type
for fresh array and object literals, including nested and variadic arguments.

```km
function accept<T>(values: T[]): void {}
accept<bstring>(["a", "b"]);
```

The call constructs fresh `bstring[]` storage. Existing arrays keep their
element type, even inside another literal. Passing a stored `string[]` to
`accept<bstring>` is an error.

For literals made entirely of other literals and constant expressions, a
later argument can also supply the type. Here `fallback` fixes `T` to `byte`,
so both `[]` and `[255]` become `byte[]`. The same rule applies to imported
Go functions such as `slices.Equal`.

<<< ../snippets/generic-literal-context.km{ts}

<<< ../snippets/generic-literal-context.stdout{text}

The compiler checks the elements against the inferred type, so
`pick([256], fallback)` fails. If no argument determines the element type
of `[]`, supply an explicit type argument. For literals containing variable
reads, function calls or closures, provide the context before the literal,
for example `pick<byte>([nextByte()], fallback)`. Arguments still run once
in source order.

**Since v0.4.19.** A generic parameter such as `Map<K, V>` or `[2]T` supplies
the collection shape. If typed arguments leave a key or element type open,
a fresh literal can supply it. In the example below, `scores` has type
`Map<string, int>`. The `active` entry gives both values in `groups` the
type `int[]`, even though the first slice is empty.

<<< ../snippets/generic-collection-shapes.km{ts}

<<< ../snippets/generic-collection-shapes.stdout{text}

A bare map key is verified text in a native call. Go calls such as
`maps.Clone` use `bstring` for Go string storage. The checker validates all
entries, including duplicate keys and numeric ranges, against the inferred
types. Fixed arrays must have the declared length. For an empty map without
another source of type information, write `dict<string, int>({})`.
An object literal outside a map context keeps its record semantics.

The compiler also matches object fields by name. In `pick` below, the
`fallback` field supplies `T` as `{id: int}`, so `items` can be empty.
In `scores`, the declared type of `rows` makes the inner braces a map.
The values `12` and `8` give it the type `Map<string, int>`.

<<< ../snippets/generic-records.km{ts}

<<< ../snippets/generic-records.stdout{text}

The same inference works through nested records, slices and fixed arrays.
All required fields must be present exactly once. When a field contains a
variable read or a call, give the compiler the type up front if needed,
as in `pick<int>({items: [], fallback: nextId()})`.

Generic classes support inherited state, virtual dispatch, abstract contracts,
and static methods. Static fields/accessors remain shared across instantiations
and cannot refer to class type parameters. Generic aliases expand transparently;
distinct native-struct definitions preserve nominal identity without inheriting
the underlying struct's methods.

**Since v0.4.19.** Named slices, fixed arrays and maps can contain native class
and interface references. For example, `type Users = distinct User[]`
stores references to `User` instances. With `type List<T> = distinct T[]`,
a function that takes `List<T>` infers `User` from a `List<User>` argument.
Class keys in maps compare by instance identity.
See [the counter example](../examples/collections#store-classes-and-interfaces-in-named-collections).

A fresh `List<User>` literal can contain subclasses of `User`. An existing
`List<Admin>` cannot be assigned to `List<User>`, since writing a different
`User` would break the original list's element type. The same protection
applies to nullable elements. Use `alias MaybeUser = User | null` and
`List<MaybeUser>` when slots can be empty. Creating a distinct type directly
from a class or interface, such as `type Other = distinct User`, remains
unsupported.

## Nullability

`T | null` requires a nil-capable representation, including functions as well as
classes, pointers, slices, maps, channels and interfaces. The union does not
allocate a wrapper. Scalars, fixed arrays, native structs, structural objects,
`void` and `Result` cannot be nullable directly.

Since v0.4.11, a type parameter also needs a constraint
that guarantees a nil representation for every member of its type set:

```ts
constraint Pointer = ~*int;
function orElse<T extends Pointer>(value: T | null, fallback: T): T {
  if (value === null) { return fallback; }
  return value;
}
```

An unconstrained `T | null`, or a bound mixing pointers and scalar values, is
rejected at the declaration even if the function is never called. `*T | null`
and `T[] | null` still work with unconstrained element types because the
container itself has a nil representation. Use an explicit presence/result
representation when arbitrary scalar or struct values may be absent.

v0.4.12 builds validate native non-null alternatives of mixed bounds at
parameter entry and value publication. A bound containing a callback and `int`
rejects a nil callback supplied from Go while accepting integer zero. A bound
containing a callback and a raw pointer preserves the pointer's nil contract.
This also applies to stored/returned values, checked bindings, receives and
Result success values; failure zeros remain governed by their success checks.

<<< ../snippets/mixed-non-null.km{ts}

When native non-null and raw nil-capable alternatives have the same storage
kind, the checker requires a concrete type or separate uniform constraints.
It does not infer which source contract a nil value intended. Assertions to a
bound mixing reference and value types also require a concrete target.

<<< ../snippets-invalid/mixed-non-null-ambiguous.km{ts}

The compiler tracks maybe-null, definitely-null, and non-null facts separately from declared types. Facts join by guarantees across reachable flow and are invalidated by writes or effect boundaries that may change storage.

Raw Go `nil` remains separate and is used at the low-level Go boundary.

v0.4.12 builds reject raw `nil` assignments and conversions to non-null
source classes, native interfaces, source anonymous method contracts and source
function signatures. Aliases, native defined function types and generic bounds
retain that rule. For example, this is rejected:

<<< ../snippets-invalid/native-raw-nil.km{ts}

Migrate `const user: User = nil` to `const user: User | null = null`, then
narrow the value before use. For callbacks, declare an alias such as
`alias Callback = () => int` and use `Callback | null`. Defensive `nil`
comparisons remain permitted; a nil-backed representation alone does not make
raw `nil` a valid initializer for a non-null source reference.

Raw pointers, slices, maps and channels retain Go nil storage. Imported Go
interfaces and callback types, including aliases of those types, also retain
Go's raw nil rules. Inferred Go values keep that behavior until consumed by a
source non-null storage contract.

v0.4.12 builds insert a runtime reference check when an unproven nil-capable
value is stored into a non-null source reference type. This covers explicit
local/global bindings, assignments, field and explicitly typed aggregate
initializers, single-value returns, each expression in a return list, `ok`
payloads, non-spread append elements and channel sends. A nil result panics at the source
value expression before it is published; a failed assignment retains the old
destination value. The operand runs once, and checks survive fixed-array
`len`/`cap` optimization. Ordinary call arguments continue to use callable entry
checks after all arguments have been evaluated.

<<< ../snippets/storage-boundaries.km{ts}

Nullable destinations retain absence, and raw Go destinations retain Go nil
behavior. Interface checks preserve Go's distinction between a nil interface and
an interface containing a typed nil pointer. Mixed generic contracts use the
selective storage-kind checks described above.

v0.4.12 builds also check native non-null references when reading fields,
collection elements, callback results and other storage whose current value is
not proven. This protects source references inside aggregates supplied or
modified by Go, including nested and cyclic data. A failed check panics with
the original `.km` file, line and column before the reference is used. The
expression runs once, and ordinary pointer/interface checks do not scan the
object graph. A checked local snapshot retains its identity; subsequent reads
of shared fields or elements validate their current values again.

<<< ../snippets/reference-reads.km{ts}

Declare fields as nullable when absence is part of their contract. Raw Go
references keep Go nil behavior, and explicit whole-value discards do not
require a non-null result. Interface checks concern the interface itself, not
hidden implementation pointers. Concurrent mutation from Go still requires
normal synchronization. For a checked split into an existing nullable binding,
the matching success flag establishes non-null only when the payload type
promises a native non-null reference; success alone does not establish that a
raw Go pointer or callback is non-nil.

A raw Go pointer, interface or function type does not imply that its value is
non-nil. Assigning one to an explicit `T | null` local or field preserves the
nullable state; check it against `null` before access. Aliases and generic named
types obey the same storage rule. Slices, maps and channels also permit nil
storage, so their unqualified type alone does not establish a non-null proof.
Fresh literals, address-taking, collection allocation, and already checked
nullable snapshots can establish a proof without another guard.

<<< ../snippets/nullable-go.km{ts}

This prints `missing`. Converting a source `Class | null` value to a compatible
`Interface | null` preserves absence: a null class becomes a nil interface, not
an interface boxing a typed nil pointer. This also applies to nullable Go
interfaces, including `error | null`. The source expression is evaluated once,
and a non-null class retains its reference identity and method dispatch.

An existing raw Go interface containing a typed nil pointer is not a nil
interface: its comparison with `null` is false, just as comparison with `nil`
in Go would be. The guard checks the interface value, not hidden pointees or
the behavior of the implementation's methods. Direct raw Go use retains Go's
nil behavior; this rule does not add automatic runtime boundary assertions.

Postfix `value!` explicitly checks a nullable or raw nil-capable reference and
yields its non-null type, panicking at the assertion when the value is nil.
The operand is evaluated once; an interface check concerns the interface
itself, not a typed nil pointer it may contain. This does not validate arbitrary
Go-owned mutable storage. See [assertions](./operators#assertions-and-conversions).

v0.4.12 builds also support `value ?? fallback`: the operand runs once,
and a nil value evaluates the fallback. Direct map/receive expressions with
non-nil-capable payloads instead use the success flag to select the fallback.
A compatible non-null fallback
gives a non-null result; a nullable fallback retains `T | null`. This does not
narrow the original binding or inspect typed nil pointees inside Go interfaces.
See [null coalescing](./operators#null-coalescing).

v0.4.12 builds support optional chaining: `value?.member`,
`value?.[index]` and `callback?.(arguments)`. Each optional receiver is captured
once. When it is nil, the remaining unparenthesized chain, index expressions
and call arguments are skipped. An existing non-nil Go interface holding a
typed nil pointer still invokes its implementation, following Go equality.

<<< ../snippets/optional-chaining.km{ts}

A nil-capable result has type `T | null`. Scalar, struct and fixed-array
results cannot represent null directly: consume the checked result with `??`,
`const [value, present] = ...`, or checked postfix `!`. A present zero value is
preserved. `!` panics at the assertion's source location when the chain is
absent. Optional void calls can stand alone as statements. Result, Task and
ordinary multiple-result calls require an explicit receiver guard and their
normal handling.

**Since v0.4.20.** An imported Go value with an accessible, nil-capable type
can call a zero-argument method through `?.` even if it returns a private Go
type. This also works with a type parameter whose bound permits a nil
comparison and declares the method. If `Score()` returns a private integer
type, use `const [score, present] = holder?.Score()` and check `present`. If
`Payload()` returns a pointer to a private type, use
`const payload = holder?.Payload()` and check `payload !== null`.
Postfix `!` requires a type accessible to the generated Go package.

**Since v0.4.21.** This also works with fixed-argument methods such as
`holder?.Lookup(key)`. The receiver runs once, and a nil receiver skips
the argument expressions. Go method selection retains its usual receiver
binding before the arguments run. A call to a variadic Go method with a
private result still needs an explicit receiver guard or an accessible
result type.

The operator protects only the receiver immediately before `?.`. For example,
if `user.next` is nullable, use `user?.next?.name`, rather than
`user?.next.name`. Parentheses end the short-circuited chain:
`(user?.self()).name` requires a null check or assertion. Optional chains are
not assignment/address targets and do not narrow the original receiver.

<<< ../snippets-invalid/optional-chain-group.km{ts}

Narrowing applies to stable bindings and member paths only while the proof remains valid. Assignment, aliasing writes, address-taking, mutable capture, unknown effects, and control-flow joins may discard it. The declared `T | null` type does not change; only the current flow fact does.

Loop checks include facts arriving from later iterations; a proof valid only
on the first iteration does not make an access safe. v0.4.12
reuses completed nested-loop checks when their full entry state and enclosing
analysis context are unchanged. This includes exception handlers, inferred
arrows, constructors, field initializers, labels and captured writes. Diagnostics,
intermediate exceptional paths and Task ownership checks are preserved; a cache
hit never treats a first-iteration proof as valid on later iterations. Checking
cost still depends on source size and the number of distinct flow states.

<<< ../snippets-invalid/null-proof-invalidated.km{ts}

## Result and Task

`Result<T>` is valid only as a function/method return effect. It cannot be stored or nested. `Task<T>` is a local non-escaping single-consumption capability; it cannot appear in public signatures or storage positions.

`Result<void>` lowers to one `error`; `Result<T>` lowers to `(T, error)`. `Task<Result<T>>` retains both layers: `await` joins the worker, and the following `?` propagates the operation error. Neither form is an ordinary heap wrapper visible to Go callers.

v0.4.12 builds validate a forwarded `Result<T>` payload when its error is
nil and `T` requires a nil-comparable non-null source reference. The producer
runs once. An invalid nil reports the forwarding expression's source location.
Error results retain their payload and error values.

For `const value = operation()?`, propagation first handles the error branch,
then validates a named non-null source reference before following statements.
An explicitly typed binding performs interface boxing before validation.
Unused named bindings receive the check; `_` discards the payload. Raw Go and
nullable destinations retain their own contracts. These checks also apply to
Task results and returns crossing try/finally.

<<< ../snippets/result-boundaries.km{ts}

When a split `Result<T>` payload has an unsafe or unknown zero value, v0.4.12
builds require a success check before using it. Check the matching local error
binding against `nil`; an error declared as `error | null` also supports
`=== null`. Early returns, short-circuit conditions and switches carry this
proof. A typed-nil pointer held inside an error interface still counts as an
error, following Go interface equality.

<<< ../snippets/result-presence.km{ts}

Reading, logging or discarding the error does not prove success:

<<< ../snippets-invalid/result-success-proof.km{ts}

Error/boolean aliases do not transfer the proof. Reassigning the pair requires
a fresh check; shadowing, address escape and mutable captures can invalidate
the relation. Once checked, the payload snapshot stays valid if the error alone
changes. Check into local bindings before assigning an unsafe-zero payload to
global storage. Scalar, nullable and other safe-zero payloads can be read
without this proof; ordinary error-use diagnostics still apply. These rules
apply to source `Result<T>`, including Result-annotated callbacks.

## Decorator contexts and values

Decorator context types are compiler-provided nominal contracts, not
interchangeable structural object literals. `DecoratorContext` accepts any
supported target; target-specific contexts restrict application to a class,
field, constructor, method, getter, setter or parameter. See the
[target table](../book/structs-classes-interfaces#typed-decorators).

All context types expose this surface:

| Fields | Type and meaning |
| --- | --- |
| `kind` | `string`: target kind |
| `identity`, `classIdentity`, `baseIdentity` | `string`: target, declaring class and base identities |
| `overrideChain` | `string[]`: inherited slot identities |
| `className`, `memberName`, `parameterName` | `string`: source names |
| `parameterIndex` | `int`: zero-based parameter position, otherwise `-1` |
| `static`, `visibility` | `boolean`, `string`: member access contract |
| `valueType`, `valueIdentity` | `string`: source type description and nominal identity when applicable |
| `constructible`, `constructUnavailableReason` | `boolean`, `string`: construction availability |
| `construct` | `(arguments: DecoratorValue[]) => Result<DecoratorValue>` |
| `invocable`, `invokeUnavailableReason` | `boolean`, `string`: instance invocation availability |
| `invoke` | `(receiver: DecoratorValue, arguments: DecoratorValue[]) => Result<DecoratorValue>` |
| `staticInvocable`, `staticInvokeUnavailableReason` | `boolean`, `string`: static invocation availability |
| `invokeStatic` | `(arguments: DecoratorValue[]) => Result<DecoratorValue>` |

`DecoratorValue` is opaque apart from its readable `typeIdentity: string`.
Boxing and extraction preserve concrete source contracts, including nullable
qualifiers, numeric widths, nominal identities and nested type structure.
Extraction does not implicitly convert a concrete implementation to an
interface: box using that interface contract explicitly. Open type parameters
cannot be transported. The [decorator built-ins](./built-ins#decorator-values)
perform checked boxing and extraction.

## Type-related runtime failure

The checker rejects statically known type, range, comparability, addressability, and nullability violations. Operations whose validity depends on runtime data preserve Go behavior, including bounds panic, nil dereference, integer division by zero, send on a closed channel, and forced assertion/downcast panic. Checked lookup, checked receive, `as?`, `Result`, and nullable flow are the explicit non-panicking alternatives for their respective boundaries.

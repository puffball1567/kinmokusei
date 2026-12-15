---
title: Types and values
description: Build a precise model of scalar, collection, structural, nominal, pointer, class, interface, nullable, and special effect types.
---

# Types and values

Types describe more than allowed operations. They tell you whether assignment copies an independent value, copies a descriptor that aliases storage, or preserves object identity.

## Scalar types

```ts
const ready: boolean = true;
const name: string = "hello";
const count: int = 42;
const code: uint16 = 200;
const ratio: float64 = 0.5;
```

`boolean` has no truthy conversion. `string` is immutable, valid UTF-8 text;
`bstring` is an immutable arbitrary-byte sequence. Both lower to Go `string`,
but the compiler preserves their different source contracts.
Integers retain signedness and width; `int`/`uint` use the target machine width.
`byte` and `uint8` are identical. `float`, `number`, and `float64` are identical;
`float32` is distinct.

Runtime numeric values do not widen implicitly. Convert intentionally:

```ts
const total: int64 = int64(count);
```

`complex64` and `complex128` store complex values. Use imaginary literals or
`complex(realPart, imaginaryPart)` to construct them, and `real(value)` /
`imag(value)` to extract their components. Complex values support arithmetic
and equality, but not ordering.

### Scalar constant references

Since v0.4.0, scalar `const` references and constant operations
retain Go constant semantics through local/module bindings and source imports:

<<< ../snippets/constant-aliases.km{ts}

Untyped constants retain precision until a concrete type is needed. An explicit
type annotation stays attached to the constant and its copies; a typed
`float32` constant is not an integer index just because its value is integral.
Overflow is still rejected through a chain of constant references:

<<< ../snippets-invalid/constant-alias-overflow.km{ts}

`const` still means an immutable binding, not necessarily a compile-time value.
Function results, copies of runtime variables, and three-clause loop bindings
remain runtime values. No user function is evaluated at compile time. Scalar
compile-time constants have no address; use a `let` copy when storage is needed.

String and boolean aliases keep their constant values and explicit types too.
Untyped constants can be assigned to compatible named types. Concatenation,
boolean logic, and `!` preserve named operand types; named booleans can be used
in conditions. Generic inference prefers typed arguments over untyped constants.

<<< ../snippets/scalar-constants.km{ts}

`len` of a constant string is a constant **of type `int`**, not an untyped
integer. It counts UTF-8 bytes, so `len("温泉")` is `6`. Use an explicit
conversion when a narrower integer type is needed. Constant string index and
slice bounds are checked, including through aliases:

<<< ../snippets-invalid/scalar-string-bounds.km{ts}

String slices and `len` of runtime strings remain runtime values. Constant
evaluation does not call user functions or read mutable storage.

### Constant minimum and maximum

Since v0.4.0, `min` and `max` retain a constant result when all
arguments are constants. Untyped results keep their precision until a concrete
type is needed. Named types and explicitly typed constants keep their types;
runtime arguments do not silently change width.

<<< ../snippets/ordered-constants.km{ts}

The operands must have a compatible ordered type, including inside constrained
generic functions and classes. Typed operands require every untyped constant
argument to fit that type, even if it would not be selected. The result must also
fit its destination:

<<< ../snippets-invalid/ordered-constant-overflow.km{ts}

Calls containing runtime values remain nonconstant and evaluate every argument
once in source order. `min` and `max` are not short-circuiting. Use a `let` copy
when a compile-time result needs addressable storage.

## Strings and Unicode

The verified `string` / raw `bstring` split is available in v0.4.6. Older compilers
retain the previous Go byte-string behavior; see
[migration notes](../project/releases#migrating-from-v045).

Strings are immutable values, not JavaScript UTF-16 strings or arrays of
characters. A `let` string may be replaced with another string, and `+=` may
concatenate and reassign it, but an indexed byte cannot be changed:

<<< ../snippets-invalid/string-index-assignment.km{ts}

| Operation | Meaning |
| --- | --- |
| `len(text)` | Byte count, not character count |
| `text[index]` | One `byte` (`uint8`), not a one-character string |
| `text[low:high]` | Selected bytes; a `string` slice checks UTF-8 boundaries, high is exclusive |
| `for (const codePoint of text)` | Decoded `int32` code points |
| `for (const [offset, codePoint] of text)` | `int` byte offset and decoded `int32` code point |
| `string(integer)` | UTF-8 encoding of one Unicode code point, not decimal formatting |

Index/slice bounds follow Go: constant invalid bounds are rejected when known;
runtime out-of-range bounds panic. String slices may omit low or high, but
cannot use a three-index capacity bound:

<<< ../snippets-invalid/string-full-slice.km{ts}

`string` slicing panics when either boundary splits a UTF-8 code point.
For example, `"湯a"[:3]` is valid but `"湯a"[:1]` panics. To work with raw
byte offsets, explicitly use `bstring(text)[:1]`; the result is `bstring`.
Indexing either type still returns a byte and need not return a complete code point.

Ordinary literals must decode to valid UTF-8: `"\xff"` is a compile error,
whereas `b"\xff"` is a `bstring` literal. Embedded NUL is valid in both types;
raw NUL in source text is not. Range over `bstring` decodes each invalid byte
as U+FFFD and advances one byte, without validating or repairing its storage.

<<< ../snippets-invalid/string-invalid-utf8.km{ts}

A raw value stays raw even when its bytes happen to be valid:

<<< ../snippets-invalid/raw-string-assignment.km{ts}

| Conversion | Result |
| --- | --- |
| `bstring(text)` or passing `string` to a `bstring` parameter | Raw immutable bytes; no validation required |
| `string(raw)` where `raw` is `bstring` or `byte[]` | `Result<string>`; validates UTF-8, rejects invalid bytes without replacement |
| `string(text)` where `text` is already `string` | `string`; no revalidation |
| `string(codePoints)` where the element type is `int32` | UTF-8 encoding; invalid code points encode as U+FFFD |

Consume a checked decode with `const text = string(raw)?` inside a `Result`
function, explicitly split `const [text, err] = string(raw)`, or return the
result directly. `string[]` and `bstring[]` are not interchangeable shared
storage; convert elements into a separate collection.

Runtime strings received from Go have the raw contract (`bstring`), including
nested fields and callbacks. A known-valid Go string constant may be verified
at compile time. See [Go interoperability](../guide/go-interop#text-at-the-go-boundary).

Use transparent aliases to name the slice types for conversions:

<<< ../snippets/string-values.km{ts}

Its output is shown in the [string recipe](../examples/unicode-strings#conversion-and-validation).
`Bytes(text)` copies the encoded bytes into a mutable `byte[]`;
`CodePoints(text)` decodes into `int32[]`. `bstring(bytes)` copies raw bytes;
`string(bytes)` validates a copied snapshot, while `string(codePoints)` encodes
the code points.
Mutating the input/output slice afterwards does not modify an already converted
string. Invalid code points, including negative values or values above U+10FFFF,
encode as U+FFFD; decoding invalid UTF-8 into code points likewise loses the
original invalid bytes. Empty or nil byte/code-point slices convert to `""`.

Equality compares exact bytes, and ordering is byte-wise lexicographic, not
locale-aware. No implicit Unicode normalization occurs: `"\u00e9"` and
`"e\u0301"` are unequal. Code points are not grapheme clusters; combining marks
and emoji sequences may contain several code points. Go packages such as
`strings`, `strconv`, `fmt` and `unicode/utf8` provide text operations and
formatting explicitly; methods such as JavaScript's `.length`/`.slice()` and
template interpolation are not implicit string APIs.

## Regular expressions

A literal such as `re"^([\p{L}]+)-(\d+)$"` produces a `Regex` value.
Use `\"` for a double quote inside the literal. Other backslashes are passed
to the regular-expression engine, so `\d` needs only one backslash. Inline
flags such as `(?i)` are part of the pattern. Kinmokusei checks the pattern
at compile time and compiles each distinct literal once in the generated Go
package. The syntax follows Go's RE2 dialect.

```ts
const label: Regex = re"^([\p{L}]+)-(\d+)$"

const valid = label.test("温泉-42")
const parts = label.captures("温泉-42")
const swapped = label.replaceAll("温泉-42", "${2}:${1}")
```

| Method | Result |
| --- | --- |
| `test(text)` | Whether any part of the text matches |
| `captures(text)` | The first full match followed by its capture groups. No match yields a slice of length zero. |
| `replaceAll(text, replacement)` | Text with every match replaced. Use `${1}` or `${name}` to insert a capture and `$$` for a literal dollar sign. |

These methods take verified UTF-8 `string` values. Use `string(raw)` and
handle its `Result<string>` when the input comes from unvalidated bytes.
A zero-initialized `Regex` behaves like `re""`. You can also use the literal
directly in a [match pattern](./control-flow#match-expressions).

## Slice and fixed array

```ts
const values: int[] = [1, 2, 3];
const pair: [2]int = [10, 20];
```

`T[]` is a Go slice: assignment copies its header and shares backing storage. `[N]T` is a fixed value: length is part of its type and assignment copies all elements.

Since v0.4.7, the length may be a compile-time integer expression.
For example, `const Width = 3` allows `[Width + 1]int`. Source/Go constants,
enum members and accessible static constants work in these expressions, as do
constant `len`, `cap`, `min` and `max`. Older v0.4.6 array
type lengths require integer literals. The result must be non-negative and fit
the target's `int`; runtime values and declaration cycles are compilation errors.
See the [array-length reference](../reference/types#fixed-array-lengths) for
runnable and rejected examples.

Since v0.4.0, `len` and `cap` of a fixed array or array pointer can
be typed `int` constants even when the array is mutable. When the argument has
no runtime calls or channel receives, it is not evaluated. In particular, a nil
array pointer can supply its type's length without being dereferenced:

<<< ../snippets/array-length-constants.km{ts}

Constant length aliases participate in bounds checks:

<<< ../snippets-invalid/array-length-bounds.km{ts}

Calls and channel receives inside the argument keep it nonconstant. No user
function is evaluated at compile time. Use `let size = len(array)` if the result
needs addressable storage.

Since v0.4.2, the same constant rules apply to
`*[N]T | null` and nullable named array pointers. The pointer may be null, but
its length is still `N`; `len(pointer) > 0` does **not** prove it is non-null.
Indexing or dereferencing still requires a null check. A `const` initialized
with such a constant length is no longer addressable; use `let` for storage.
Nullable slices, maps and channels remain runtime values whose length can be
zero. Calls returning array pointers and channel receives remain evaluated.

Generic type sets can use `len` or `cap` when every member supports that operation.
These calls remain runtime values, even for a constraint such as `~[3]int`.
A concrete array shape `[3]T`, in contrast, has a constant length. Supported
`unsafe.Sizeof`, `unsafe.Alignof` and `unsafe.Offsetof` use the selected target's
layout and retain Go constant rules; variable-sized generic layouts remain
nonconstant. These operations require explicit
[unsafe permission](../guide/go-interop#unsafe-policy).

```ts
let copiedPair = pair;
copiedPair[0] = 99; // pair[0] remains 10

const alias = values;
alias[0] = 99; // values[0] is now 99
```

No implicit array/slice conversion exists. `copyArray[[N]T](slice)` copies into an independent fixed array; `viewArray[[N]T](slice)` returns a pointer view over shared storage.

Since v0.4.0, both operations accept slice-constrained type parameters.
Targets can have a concrete array shape, possibly containing an
element type parameter or using a named array type:

<<< ../snippets/generic-array-conversion.km{ts}

Since v0.4.3, `copyArray` additionally accepts array-constrained target
parameters, with matching element types and nullable qualifiers across all
members. Lengths may differ.
The length of a type-parameter result is not a Go constant: evaluating
`len(copyArray[A](values))` still performs the conversion and may panic.

<<< ../snippets/generic-array-target.km{ts}

**Since v0.4.15.** `viewArray<P>(values)` also accepts a type parameter bounded
by pointers to fixed arrays. Use pointer terms such as `~*[2]E` in the bound.
Writes through the returned pointer also change the slice.

<<< ../snippets/generic-array-view-target.km{ts}

The copy is shallow: class references and nested slices/maps retain their shared
objects, although replacing a copied array slot does not replace the source
slot. A view shares the slots themselves. A source shorter than the target
length panics even with spare capacity. A zero-length copy always succeeds;
a zero-length view is nil exactly when the source slice is nil.

Element types must match exactly, including nullable qualifiers; conversions do
not implicitly upcast classes or remove null checks:

<<< ../snippets-invalid/array-conversion-nullability.km{ts}

## Maps

```ts
const scores: Map<string, int> = makeMap[string, int]();
scores["Aki"] = 100;
```

Map assignment shares the same runtime map. Keys must be comparable. One-result lookup returns a zero value when missing; checked lookup adds presence:

```ts
const [score, present] = scores[name];
```

## Structural objects

```ts
function payload(): { message: string, count: int } {
  return { count: 1, message: "ready" };
}
```

A structural object's field-name/type set determines identity; field order does not. It is a copied data value with deterministic generated Go field names and JSON tags. Structural objects do not declare methods and cannot be nullable directly.

Field order does affect initialization: calls and channel receives in field
initializers run in the written order, not alphabetical field-name order.
For example, `{ zeta: first(), alpha: second() }` calls `first()` before
`second()`, even though the generated Go type lists `alpha` before `zeta`.

## Native structs

```ts
struct Point {
  public x: int;
  public y: int;
}

const origin = Point { x: 0, y: 0 };
```

A struct is a nominal Go-style value. Assignment, parameters, and results copy the outer value. Copying is shallow: a nested slice, map, pointer, channel, or class still refers to its original storage.

Use `*Point` and `&point` when shared mutable identity should be explicit.

### Embedded fields

Write a named Kinmokusei struct type on its own inside another struct to embed
it. A pointer to a named struct, a generic struct instance, and a transparent
alias for a struct can also be embedded.

```ts
struct Coordinates {
  public x: int
  public function readX(): int { return this.x }
}

struct Position {
  Coordinates
}

function positionX(): int {
  const p = Position { Coordinates: Coordinates { x: 4 } }
  return p.x + p.readX()
}
```

`p.x` and `p.readX()` access promoted members. The shallowest declaration wins.
If two fields at the same depth supply the same member, qualify the selector
with the embedded field name. Struct literals use the embedded field's name,
which follows the type or alias written in the declaration.

Copying an outer struct copies a value embedding and shares the target of a
pointer embedding. A pointer-receiver method on a value embedding requires an
addressable outer value for a call. The pointer embedding also promotes those
methods into the outer value's method set.

### Embedding an imported Go struct

```ts
import go bytes from "bytes"
import go io from "io"

struct Output {
  bytes.Buffer
}

function sizeAfterWrite(data: bstring): int {
  let output = Output { Buffer: bytes.Buffer {} }
  const writer: io.Writer = &output
  const [_, err] = io.WriteString(writer, data)
  if (err != nil) { return -1 }
  return output.Len()
}
```

Use the type name `Buffer` as the key in a struct literal and access promoted
members by their Go spelling, such as `Len`. Writing `*bytes.Buffer` embeds a
pointer and promotes pointer-receiver methods into the outer value's method
set. Embedded generic Go structs take explicit type arguments.

### Embedding other named Go types

Named Go types such as `time.Duration` can also supply promoted methods.

```ts
import go time from "time"

struct Interval {
  time.Duration
}

function describe(value: time.Duration): bstring {
  const interval = Interval { Duration: value }
  return interval.String()
}
```

The same rules apply to defined Go collection and function types. For example,
embedding an instantiated named slice type promotes its methods, and an
embedded named function remains callable through its field. An alias of
`*T` uses the alias as the field name and promotes pointer-receiver methods.

### Embedding a Go interface

A named Go interface can serve as a delegate. A struct that embeds
`io.Writer` accepts an implementation through its `Writer` field and
promotes the implementation's `Write` method.

```ts
import go io from "io"

struct CountingWriter {
  io.Writer
  public calls: int

  public pointer function write(data: byte[]): (int, error) {
    this.calls++
    return this.Writer.Write(data)
  }
}

function countWrites(target: io.Writer, data: byte[]): int {
  let counter = CountingWriter { Writer: target, calls: 0 }
  const writer: io.Writer = &counter
  const [_, err] = writer.Write(data)
  if (err != nil) { return -1 }
  return counter.calls
}
```

The declared `write` method takes precedence for Go calls on `&counter`.
`this.Writer.Write(data)` explicitly delegates to the current implementation.
A nil embedded interface follows Go's runtime behavior and panics when a
promoted method dispatches through it. The field type must be a named Go
interface usable as a runtime value.

### Embedding a Kinmokusei interface

Embed a named interface to delegate its methods to an initialized field.
The struct's promoted methods retain the interface's source types, including
generic type arguments and `Result` signatures.

```ts
interface Reader<T> {
  function read(): T
}

struct Forward<T> {
  Reader<T>
}

function relay(delegate: Reader<string>): Reader<string> {
  const wrapper = Forward<string> { Reader: delegate }
  return wrapper
}
```

The wrapper can serve as the embedded interface or one of its base interfaces
when its effective method set matches. An explicit method on the wrapper can
take precedence over the delegate. Access a property through its interface
field, such as `wrapper.Reader.value` when `Reader` declares `value`.

### Embedding a distinct type

```ts
type Count = distinct int

public function read(this: Count): int { return int(this) }

struct Tally {
  Count
}

function total(): int {
  const tally = Tally { Count: Count(4) }
  return tally.read()
}
```

The embedded field keeps its declared `Count` type. Use `*Count` when the
outer value should share the target. If a distinct type is based on another
struct, it keeps that struct's fields and embedded members. Its direct
methods come from declarations on the distinct type itself.

## Classes

```ts
class Session {
  constructor(public id: string) {}
  public function label(): string { return "session:" + this.id; }
}
```

A class value is a reference with identity. Assignment and parameter passing preserve the same instance. Classes may implement interfaces and use explicit single inheritance.

## Interfaces

```ts
interface Reader {
  function read(): string;
}
```

A Kinmokusei class names its interface contracts with `implements`. Imported Go interfaces retain Go package identity and method-set rules. Interface assertions use `as?` or `as!`; Go interface type switches narrow case bindings.

### Anonymous interface embeddings

An anonymous interface can embed a named Kinmokusei interface, an exported
Go method interface, or another anonymous interface. Embedded methods are
available on values and in generic bounds. Go methods keep their spelling
and types, including `bstring` for a Go `string` result.

```ts
import go io from "io"

alias Input = interface {
  io.Reader
  size(): int
}

interface BufferedInput extends Input {
  function remaining(): int
}

function read(input: BufferedInput, buffer: byte[]): (int, error) {
  return input.Read(buffer)
}
```

A named interface can extend an anonymous type inline or by using an alias,
including a generic alias. Classes implementing the named interface must
provide its inherited methods.

Named Kinmokusei bases retain their specialized method and property types.
For example, the `label` getter in this anonymous interface returns a verified
`string`.

```ts
interface Labeled<T> {
  get label(): T
}

alias LabelView = interface {
  Labeled<string>
}

function labelOf(view: LabelView): string {
  return view.label
}
```

Overlapping embedded methods can share a Go method name when their spelling
and source signatures agree. A conflicting result type, nullable contract, or
`Result` effect is a compile-time error.

## Pointers

`*T` is the corresponding Go pointer. `&value` requires addressable storage; `*pointer` dereferences it. Pointer assignment copies an address. Nil dereference remains a runtime panic.

A named binding, an addressable field or index, and a pointer dereference provide storage whose address can be taken. A call result is temporary and does not:

```ts
const point = makePoint();
const valid: *Point = &point;
const invalid = &makePoint(); // rejected: temporary call result
```

Bind a returned value first when its lifetime should extend through a pointer. Map indexes and string indexes are also non-addressable; use an ordinary binding when you need independently addressable storage.

Pointer receiver methods can observe nil where their implementation permits it. A pointer method on a non-addressable temporary is rejected before generation.

## Enums

```ts
enum Priority: uint8 {
  Low = 1,
  Normal,
  High = 9,
}
```

An integer enum is a nominal type. Its default underlying type is `int`. The first implicit member is zero; later implicit members increment the previous value. Initializers must be integer constant expressions representable by the underlying type. Convert explicitly between enum and integer.

An initializer can use a constant expression such as `min(maxPayload, 1500)`.
A typed integer constant like `len("KM")` needs an explicit conversion to the
enum. This example uses the SHA-256 digest size without repeating its value.

<<< ../snippets/enum-constants.km{ts}

It prints `2 32 1500`. The compiler also accepts untyped numeric constants
whose exact value is an integer. For example, `real(7 + 0.5i)` gives `7`.
A fraction like `7.5` or a value with a nonzero imaginary part is rejected.
Integer initializers cannot reference other enum members.

### String enums

Use a string enum when a protocol or configuration file uses stable text
values. The first member can supply the type with a string literal.

```ts
enum Status: string { Pending = "pending", Running = "running", Done = "done" }
enum Color { Red = "red", Blue = "blue" }

function wireValue(s: Status): string {
  return string(s)
}
```

Every member needs an explicit UTF-8 string constant. Write `: string` if
the first initializer is a constant expression such as `"in" + "box"`.
Members with the same value count as one case for exhaustive matching.

### Data enums

Give a variant named, typed parameters to carry data. Pass the arguments in
declaration order. A variant declared without parentheses, such as `Quit`,
is a value on a non-generic enum.

```ts
enum Message { Quit, Move(x: int, y: int), Text(value: string) }

function score(m: Message): int {
  return match (m) {
    case Message.Quit => 0
    case Message.Move(x, y) if (x < 0) => y - x
    case Message.Move(x, y) => x + y
    case Message.Text(value) => len(value)
  }
}

const distance = score(Message.Move(1, 2))
```

Use a type parameter to reuse a variant with different payload types.
Constructors on a generic enum are functions, including variants with no
payload. Supply the type argument when the arguments cannot establish it.

```ts
enum Option<T> { None, Some(value: T) }

function unwrap<T>(o: Option<T>, fallback: T): T {
  return match (o) {
    case Option.Some(value) => value
    case Option.None => fallback
  }
}

const five = unwrap(Option.Some(5), 0)
const nine = unwrap(Option.None<int>(), 9)
```

In [match patterns](./control-flow#match-expressions), use the variant name
without type arguments. Each position accepts a binding, `_`, or another
pattern. Use constructors to create values. A data enum cannot specify an
underlying type or constant initializers. Its zero value is available for
operations such as `new<Option<int>>()` only if the first variant has no
payload.

Generated Go stores a private tag and fields for all variants in one value
struct. Copies include those fields and retain any shared references in them.
For large payloads, take the size of the entire struct into account. Define a
separate wire format for JSON because the stored fields are private.

### Enum methods

Declare an enum method at the top level in the same module as the enum, using
`this: Status` as the first parameter. Call it on a value with
`status.active()`, or use `Status.active` as a method expression that takes
the receiver explicitly. A method with `this: *Status` can update an
addressable enum variable, as `finish` does below.

<<< ../snippets/enum-methods.km{ts}

Run the example with `keika run enum-methods.km`.

<<< ../snippets/enum-methods.stdout{text}

## Defined types and aliases

```ts
type UserID = distinct string;
alias DisplayName = string;
```

`UserID` is nominal and may have its own methods. Crossing its underlying boundary normally requires `UserID(raw)` or `string(id)`. `DisplayName` is transparent and interchangeable with `string`.

Generic defined types are supported over representable underlying shapes:

```ts
type Lookup<K extends comparable, V> = distinct Map<K, V>;
```

Generic aliases are expanded during lowering, so they do not require Go's generic alias syntax in the generated source.

## Channels and functions

`GoChannel<T>`, `GoSendChannel<T>`, and `GoReceiveChannel<T>` preserve Go channel direction. Function types name parameters, variadic status, and result:

```ts
const transform: (value: string) => string = (text: string): string => text;
const sum: (...values: int[]) => int = calculate;
```

Function values are not comparable. A variadic signature is distinct from a function accepting one ordinary slice.

## Nullable types

```ts
import { console } from "kinmokusei/console";

let user: User | null = null;
if (user === null) { return; }
console.log(user.name);
```

Only nil-backed types—classes, pointers, slices, maps, functions, channels and
suitable interfaces—can use `| null`. No wrapper is allocated. Scalars, fixed
arrays, structs, structural objects, `void` and `Result` cannot be nullable
directly. A nullable function must be narrowed before calling it; see the
[nullable function example](../guide/errors-and-nullability#nullable-references).

The declared type stays nullable; control flow tracks separate definitely-null/non-null/maybe-null facts. Mutation and aliases may invalidate a proof.

## Copy and identity summary

| Type | Assignment effect |
| --- | --- |
| Scalar, enum, fixed array | Copy value |
| Struct, structural object | Shallow-copy outer value |
| Slice | Copy header; share backing storage |
| Map, channel | Copy descriptor; share runtime value |
| Pointer | Copy address |
| Class | Copy reference; preserve instance identity |
| Interface | Copy interface value; preserve contained dynamic value semantics |

Once copy and identity behavior are clear, [Functions and generics](./functions-and-generics) shows how those values cross call boundaries.

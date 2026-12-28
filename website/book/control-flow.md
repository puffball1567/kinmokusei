---
title: Control flow
description: Learn conditions, loops, switches, pattern matching, channel select, labels, defer, and try/catch/finally.
---

# Control flow

Conditions use parentheses and must be `boolean`. Statements usually use
braced bodies. Value switches also support colon-delimited case bodies.

## `if` and `else`

```ts
if (temperature >= 40) {
  return "hot";
} else if (temperature >= 20) {
  return "warm";
} else {
  return "cool";
}
```

Every branch is a lexical block. A non-`void` function must return on every continuing path; the checker accounts for terminating branches.

An `if` or `else if` header may start with an initializer followed by `;`.
For a map `users` with non-null `User` values, a successful lookup makes the
payload available in its branch.

```ts
if (const [user, found] = users[id]; found) {
  return user.name;
} else {
  return "guest";
}
```

The initializer runs once before the condition. Its declarations are visible
in the condition and throughout the attached branches.

Null checks also refine flow facts:

```ts
if (user === null) { return "guest"; }
return user.name;
```

The declared type remains `User | null`; only the reachable path carries a non-null proof.

## `while`

```ts
while (pending()) {
  poll();
}
```

The condition is evaluated before each iteration. `break` leaves the loop; `continue` begins the next condition check.

## Three-clause `for`

```ts
for (let index = 0; index < len(values); index++) {
  consume(values[index]);
}
```

The header contains initializer, condition, and post statement separated by semicolons. Any clause may be empty:

```ts
for (; ready(); ) {
  work();
}
```

The initializer has loop scope. The post clause accepts a simple assignment/update/call form without a trailing semicolon. Loop backedges conservatively join nullable and task-flow state.

Both normal body completion and `continue` execute the post clause before the
next condition check. This also applies to `continue label` targeting the loop
from a nested loop or switch. Nullable and Task checks include all of these
paths: an update cannot dereference a value that a continue path made nullable,
or await the same Task on repeated iterations. An update that restores a
non-null value can establish that fact for the next iteration. `break` leaves
the loop without running its post clause.

## Loops without a condition

`for { ... }` means the same thing as `for (;;) { ... }`. For example, this
function counts how many times a positive integer can be halved before it
reaches zero.

```ts
function bitLength(value: int): int {
  let bits = 0;
  for {
    if (value <= 0) { return bits; }
    value = value / 2;
    bits++;
  }
}
```

The loop has no condition and no `break` targeting it, so the function
needs no further `return`. A `break` that exits a nested switch leaves this
rule intact. A labeled `break` that exits the loop itself requires a return
after the loop, even when that branch is unreachable. The same requirement
applies if you write an explicit condition such as `for (; true; )`.

## Range loops

One binding receives values:

```ts
for (const value of values) {
  consume(value);
}
```

Two bindings receive index/key and value:

```ts
for (const [index, value] of values) { }
for (const [key, value] of lookup) { }
for (const [offset, rune] of text) { }
```

Supported sources and bindings:

| Source | One binding | Two bindings |
| --- | --- | --- |
| Slice, fixed array, pointer to array | value | `int` index, value |
| Map | value | key, value |
| String | `int32` rune | `int` UTF-8 byte offset, `int32` rune |
| Receive-capable channel | value | Not supported |
| Integer | successive values from zero, excluding the bound | Not supported |
| Function iterator yielding one value | yielded value | Not supported |
| Function iterator yielding two values | second yielded value | both yielded values |

Bindings may be `const` or `let` and may carry explicit annotations. Map order is unspecified. Channel range continues until close and drain.

A loop normally evaluates its source once. When you discard the value with
`_`, an array loop can use a constant length without reading the array.
A named value still requests a read even if the loop body never uses it.

```ts
const p: *[3]int = nil;
for (const [i, _] of p) { visit(i); } // visits 0, 1, 2
for (const unused of p) { work(); }   // panics before work() runs
```

If you replace `p` with a call such as `getArrayPointer()`, the loop calls
that function once even when it only needs the indexes.

Integer ranges with a nonpositive bound execute zero times. Function iterators
include Go `iter.Seq` / `iter.Seq2` and compatible source functions or methods;
the yield callback returns `boolean` to indicate whether iteration should
continue. A zero-value iterator uses `for (const _ of ticks) { ... }`.
Collection-shaped generic bounds also support range when all permitted types
agree on the required range behavior.

Since v0.4.12, loop-body returns and Result propagation
cross iterator cleanup and return from the enclosing source function, including
when the iterator has its own try/catch/finally. A typed exception from the loop
body leaves the iterator before matching a handler surrounding the loop. The
iterator's cleanup still executes. Calling the same callback directly, outside
range iteration, retains ordinary function-call exception handling.

## Value switch

The subject evaluates once. The first matching case starts execution, and
`default` is selected when no case matches. Each case has its own local scope.
Use one form throughout a switch.

Write `switch (const size = len(items); size)` to declare a value before
dispatch. The initializer runs before the subject, and `size` is visible to
the subject, case labels, and case bodies. Use `switch (const size = len(items);)`
to test boolean cases with the same scoped binding.

Use `switch { ... }` to test boolean conditions in order. It behaves like
`switch (true)` with either case body form.

```ts
switch {
  case score >= 90 { grade = "A" }
  case score >= 80 { grade = "B" }
  default { grade = "C" }
}
```

### Go-style switch

Put a braced body directly after each case label. At the end of the body,
execution leaves the switch. To enter the next body, put `fallthrough` as the
last direct statement of a non-final case.

```ts
switch (n) {
  case 0 {
    text += "A"
  }
  case 1 {
    text += "B"
  }
  default {
    text += "D"
  }
}
```

When `n` is `0`, this appends `"A"`. Go-style switches also allow `case nil`
for slices, maps, and raw Go callbacks. An empty, initialized slice or map
does not match `nil`.

You can jump to the final `fallthrough` from within the same case. Here a
cached item skips `refresh()`. Both paths from `case 1` run `render()` without
testing whether `n` is `2`.

```ts
switch (n) {
  case 1 {
    if (cached) { goto ready; }
    refresh();
    ready: fallthrough;
  }
  case 2 { render(); }
}
```

### TS-style switch

Put a colon after each case label. At the end of the body, execution continues
into the next body. Use `break` to leave the switch. You can add a block after
the colon, as in `case 0: { ... }`, and it still follows the TS-style rule.

```ts
switch (n) {
  case 0:
    text += "A"
  case 1:
    text += "B"
    break
  default:
    text += "D"
}
```

When `n` is `0`, this appends `"AB"`. The `break` in `case 1` exits the
switch before the `default` body.

### Case evaluation and control flow

Case expressions are tested in source order until the first match. Mutations
and Task consumption in a case expression affect subsequent tests and the
selected body. In a grouped case such as `case 0, await task`, a match on `0`
skips the await.

Fallthrough enters the next body without evaluating its label. The checker
joins direct selection and fallthrough paths, and nullable proofs must hold on
both. `return` and `throw` transfer control as usual.

## Go interface type switch

```ts
switch (input) {
  case const reader as *strings.Reader {
    return reader.Len();
  }
  case let writer as io.Writer {
    writer = wrap(writer);
    return 1;
  }
  case nil { return 0; }
  default { return -1; }
}
```

A type switch requires a Go interface subject. Typed cases use `const` or `let`, and each narrowed binding exists only in its case. `_` may ignore the value. Duplicate or impossible types, mixed value/type cases, and duplicate `nil`/`default` are rejected. Type switches do not support fallthrough.

Use `case const reader as *strings.Reader, *bytes.Buffer, nil` to share one
body across those alternatives. If `input` is an `io.Reader`, the grouped
binding `reader` is also an `io.Reader`. Match the `nil` interface with `nil`.
A typed nil pointer held by the interface matches its pointer type.

Use a bound default when you need the unmatched value. In this example
`openReader()` runs once. If the reader has a different concrete type,
`rest` still has the `io.Reader` interface, so you can pass it to
`readStream` without opening the stream again.

```ts
switch (openReader()) {
  case nil { return 0; }
  case const text as *strings.Reader {
    if (text == nil) { return 0; }
    return text.Len();
  }
  default const rest { return readStream(rest); }
}
```

Use `default let rest` if you need to reassign the local copy.

## Match expressions

`match (value) { ... }` evaluates its subject once. Arms are tried in source
order. Bindings in a matching arm are available to its optional `if (condition)`
guard and the expression after `=>`. The first arm whose pattern and guard
succeed supplies the result. Use a comma or a newline between arms.

```ts
struct Request {
  public path: string
  public params: int[]
}

function route(request: Request): string {
  return match (request) {
    case { path: "/health" } => "health"
    case { path: re"^/items/\d+$", params: [const id] } if (id > 0) => "item"
    default => "not found"
  }
}
```

| Pattern | Meaning |
| --- | --- |
| `1`, `"text"`, `true` | Compare a literal with a value of a compatible type |
| `Status.Ready` | Match a declared enum member by its integer or string value |
| `Message.Move(x, y)` | Test the [data enum](./types-and-values#data-enums) variant and bind its fields in declaration order |
| `re"^/items/\d+$"` | Match a [regular expression](./types-and-values#regular-expressions) against a `string` |
| `_`, `const name` | Accept any value and optionally give it a name |
| `const name as Type` | Bind a value when a checked type assertion succeeds |
| `null`, `const name!` | Match null or bind a non-null value of a nullable type |
| `{ x: const x, y: 0 }` | Check selected direct fields of a value struct or object |
| `[const first, _]` | Match exactly two elements of an array or slice |
| `[const first, ...const middle, const last]` | Match at least two elements and bind a shallow copy of the middle |

Field and sequence patterns can be nested. In a value-producing match, each
arm produces one value of the surrounding expected type. When there is no
surrounding type annotation, the first arm supplies the result type. An
explicit return or an expression-bodied Result arrow can also
[return a Result from each arm](./errors-results-exceptions#returning-a-result-from-match).

A match requires an exhaustive set of arms. Use a final `default` or
`case _` for a fallback. Both boolean literals cover a boolean. The pair
`null` and `const value!` covers a nullable type. A record with only
unconditional field patterns or a fixed-length array with only unconditional
element patterns also covers its subject type. Guarded arms do not count
toward exhaustiveness.

The compiler can combine boolean, nullable, and enum tests on record fields
and fixed-array elements. An omitted field covers every possible value of that
field. The same check applies to nested patterns and patterns inside `ok(...)`.

```ts
enum Phase { Running, Waiting }
struct State { public phase: Phase; public retry: boolean }

function label(state: State): string {
  return match (state) {
    case { phase: Phase.Running } => "active"
    case { phase: Phase.Waiting, retry: true } => "retry"
    case { phase: Phase.Waiting, retry: false } => "idle"
  }
}
```

Keep a fallback arm for combinations the compiler cannot prove exhaustive.

A sequence pattern can have one rest pattern, at the start, middle, or end.
It matches zero or more elements. `...const name` binds a new `T[]` containing
those elements, with an empty slice when no elements remain. Replacing an
element in the copy leaves the subject's slots intact. Any references held by
the copied elements stay shared. `..._` skips the remaining elements without
copying them.

When each arm accepts every slice of the lengths it matches, the compiler
combines those lengths for exhaustiveness. These two arms cover both the empty
and nonempty cases.

```ts
function beforeLast(values: int[]): int[] {
  return match (values) {
    case [] => []
    case [...const prefix, _] => prefix
  }
}
```

For a data enum, cover each variant and all of its possible payloads.
For example, `Option.None`, `Option.Some(true)`, and `Option.Some(false)`
cover `Option<boolean>`. A single `Option.Some(_)` covers both boolean values.
Guarded patterns still need unguarded coverage.

For a scalar enum subject or a scalar enum inside a pattern, unguarded arms covering each
distinct declared value satisfy the exhaustiveness check. Members that share
an integer or string value are covered by the same arm.

```ts
enum Status { Waiting, Ready, Failed }

function label(status: Status): string {
  return match (status) {
    case Status.Waiting => "waiting"
    case Status.Ready => "ready"
    case Status.Failed => "failed"
    default => "unknown status"
  }
}
```

Explicit conversions and Go callers can supply an enum value outside its
declared members. If no arm accepts an undeclared value, the exhaustive match
panics with its `.km` location. A `default` arm handles those values in an
ordinary match. Use an unguarded `case ok(_)` after more specific success
patterns to handle them in a Result match.

Match a [`Result<T>`](./errors-results-exceptions#matching-a-result) with
`case ok(pattern)` and `case fail(pattern)`. A `Result<void>` has a success
arm of the form `case ok()`. Each outcome must have full coverage without
relying on guarded arms. Use `_` within a variant to explicitly discard its
payload or error.

### Type patterns

A pattern such as `case const reader as *strings.Reader` uses the same
type check as `as?`. The binding is available in the guard and arm expression.
Use `const _ as Type` to check the type and discard the value. Type
patterns also work inside other patterns and support checked class downcasts.

```ts
import go io from "io"
import go strings from "strings"

function remaining(input: io.Reader): int {
  return match (input) {
    case const reader as *strings.Reader if (reader != nil) => reader.Len()
    case nil => 0
    default => -1
  }
}
```

`case nil` matches a nil Go interface. A Go interface holding a typed nil
pointer still has a dynamic type, so it can match a raw Go pointer pattern.
The guard above checks that the pointer can be used before calling `Len`.
Use `case null` for a nullable source value, and a fallback arm to cover
other values.

## Channel `select`

```ts
select {
  case const value = <-input { consume(value); }
  case let [value, open] = <-other { inspect(value, open); }
  case output <- pending { sent(); }
  default { idle(); }
}
```

Each communication's operands evaluate according to Go select rules. If multiple communications are ready, one is selected pseudo-randomly. `default` runs only when none is ready. Without default, select blocks; `select {}` blocks forever.

All receive-channel expressions and send-channel/value expressions evaluate
once, in source order, before any case body runs—even those for cases that are
not selected. Their mutations and Task consumption therefore affect every case,
including `default`. For example, `case output <- await task` consumes `task`
even if the select chooses `default`; it must not be awaited again there.
Receive assignment targets, such as `values[index()]`, evaluate only when their
case is selected.

Receive cases may discard, declare one value, declare checked `[value, open]`, or assign to existing targets. Case bodies have independent lexical scopes and never fall through.

In a two-result assignment such as `case [values[index()], record.open] = <-input`,
the selected case evaluates the destinations and writes the value and status
from left to right. If a later Go storage write panics, for example on an
out-of-bounds index, earlier writes remain visible.

## Labeled branches

Labels give `break` and `continue` an explicit enclosing target:

```ts
outer: for (let row = 0; row < 3; row++) {
  for (let column = 0; column < 3; column++) {
    if (column === 1) { continue outer; }
    if (row === 2) { break outer; }
  }
}
```

`continue label;` must target an enclosing loop. `break label;` must target an enclosing loop, switch, or select.

## `goto`

`goto label;` supports controlled transfer within one function:

```ts
goto dispatch;
dispatch: if (ready) { run(); }
```

A `goto` can be the final statement in a function with a result. The target
still needs a valid continuation. For example, jumping to `done:` immediately
before the closing brace leaves the function without a result. In a `void`
function you can use that form to skip the rest of a block.

```ts
function report(ready: boolean, notify: () => void): void {
  if (!ready) { goto done; }
  notify();
  done:
}
```

Use `done:;` to label an empty statement before another statement.
The blank label `_:` can appear multiple times and declares no jump target.

The checker rejects undefined/unused/duplicate labels, jumps into nested blocks, jumps over declarations, and jumps across `try`, `catch`, or `finally` boundaries. Task consumption and definite initialization must remain valid along every jump path.

## `defer`

```ts
defer resource.Close();
```

`defer` requires a function or method call. Its target and arguments evaluate when the defer statement executes; the call runs when the surrounding function exits, using Go-compatible last-in-first-out order. A deferred call does not replace structured `finally` when cleanup belongs to a specific try/catch region.

A defer inside `try`, `catch`, `finally` or a loop still belongs to that
surrounding function. Nested functions and arrows have their own defer lifetime.
An untyped comparison argument takes its boolean type from the deferred
call's parameter. Its value is captured when the defer is registered.
An imported generic Go call uses its inferred parameter types when registering
a defer. A concrete argument passed to an interface retains its dynamic type,
including a typed nil pointer. A named array passed to an unnamed array
parameter is copied at registration, while an equivalent slice argument
continues to share its backing storage.
If the generic function can be instantiated with accessible type arguments,
its signature can also supply an unexported interface or integer parameter
type. Callback inference, spread and shift expressions use that context.
Calls that infer an unexported type argument can capture typed values and
preserve the original Go call. A runtime shift can use the exact integer type
of another argument, including an unexported type. The shift still evaluates
in argument order. If the shift needs an unexported type and no other argument
has that type, the call must supply the type through its callable signature
or pass an already typed value.
A shift passed to an interface keeps Go's concrete value type. For example,
`1 << count` has dynamic type `int`, and a shift of an untyped Go rune
constant has dynamic type `rune`.
The [exception-block example](../examples/control-flow-boundaries#defer-inside-exception-blocks)
shows the difference between leaving a block and returning from a function.

## `try`, `catch`, and `finally`

```ts
try {
  load();
} catch (err: NotFoundException) {
  recoverMissing(err.message);
} catch (err: error) {
  recoverGeneral(err);
} finally {
  cleanup();
}
```

Catch clauses are tested in source order. The checker rejects a specific catch already covered by an earlier base or `error` catch. `throw value;` requires an error-compatible value; bare `throw;` rethrows the current catch value.

`finally` executes for normal completion, handled/rethrown language exceptions, return, and ordinary Go/runtime panic. A return or throw from finally replaces the earlier completion. Ordinary panics run finally but do not become catchable typed exceptions.

Handler checks conservatively include intermediate states, not just the state
at the normal end of the try block. If a nullable variable becomes `null` before
a later assignment restores it, an exception can skip that assignment. Likewise,
`finally` can run after an early return or an interrupted catch body. Check the
value again inside the handler, or assign a non-null value before using it there.

Control flow determines which names and facts remain valid at each program point. [Modules and imports](./modules-and-imports) explains how those checked regions combine across files and package boundaries.

---
title: Language syntax reference
description: Searchable declaration, expression, and statement forms implemented by the Kinmokusei compiler.
---

# Language syntax reference

This page indexes implemented forms. Detailed semantic rules live in the linked guide and type/reference pages.

v0.4.12 bounds recursive syntax and syntax-tree depth.
Extremely deep expressions, types or control flow produce a positioned
[nesting diagnostic](./diagnostics#excessive-syntax-nesting). Large files with
many shallow declarations/statements remain supported.

## Lexical conventions

Source is UTF-8 and files use `.km`. Identifiers are case-sensitive and may contain Unicode letters; generated public Go names are checked for collisions after normalization. Keywords such as `function`, `class`, `go`, `null`, and `select` cannot be declaration names.

```ts
// line comment
/* block comment */
const enabled = true;
const count = 1000;
const ratio = 1.25;
const label = "hello\nたまご";
const raw = b"\xff";
```

String escapes and Go-shaped numeric literals are validated lexically. Integers
accept decimal, binary (`0b`), octal (`0o` or a leading zero), hexadecimal (`0x`),
and valid underscore separators. Floating-point literals accept decimal and
hexadecimal exponents, and an `i` suffix produces an imaginary constant.
A malformed escape, separator, literal, unterminated comment/string, invalid
UTF-8 byte, or overflowing constant is reported against the original source span.
Ordinary decoded literals must be valid UTF-8. Immediately prefixed `b"..."`
literals instead have type `bstring` and permit arbitrary decoded bytes.

Semicolons terminate imports, bindings, fields, type declarations, interface signatures, returns, expression statements, assignments, updates, branches, `throw`, `defer`, and grouped C exports. They may be omitted after a complete statement when the next token is on a later line, is `}`, or is end of file. Three-clause `for` separators remain explicit. Braced declaration/control-flow bodies do not take a trailing semicolon.

Calls, indexing, selectors, operators, and unfinished expressions/types can continue across newlines. Use `;` if a new statement beginning with `(` or `[` could otherwise continue the previous expression. Newlines inside comments count. Immediately after `return` or `throw`, a newline instead ends a bare return/rethrow; optional break/continue labels must stay on the keyword's line. These newline rules apply with or without explicit semicolons elsewhere.

## Top-level declaration inventory

| Declaration | Core form |
| --- | --- |
| Relative import | `import { A, functionName } from "./module";` |
| Go import | `import go alias from "package/path";` |
| Named Go import | `import go { Name, Other } from "package/path"` |
| Local import alias | `import { Name as LocalName } from "./module"`, `import go { Println as print } from "fmt"` |
| Source export | `export function name(): T { ... }`, `export const name = value`, `export { name as publicName }`, `export { name } from "./module"` |
| Binding | `const name: T = value;`, `let name = value;` |
| Function | `function name<T>(value: T): T { ... }` |
| Class | `class Name extends Base implements Contract { ... }` |
| Decorated class/member | `@Register class Name { ... }`, `@Route("/users") public function list(): T { ... }` |
| Struct | `struct Name { public field: T; ... }` |
| Interface | `interface Name { function method(): T; }` |
| Integer enum | `enum Name: int32 { First, Second = 4 }` |
| String enum | `enum Status: string { Ready = "ready" }` |
| Data enum | `enum Option<T> { None, Some(value: T) }` |
| Transparent alias | `alias Name = T;` |
| Defined type | `type Name = distinct T;` |
| Type-set constraint | `constraint Number = ~int \| ~float64;` |
| External receiver method | `public function method(this: *T): void { ... }` |
| C export | `export c("symbol") function name(): int32 { ... }` |

Declarations may refer to later types in supported finite shapes. Duplicate source names and generated Go public-name collisions are diagnosed rather than renamed silently.

Relative source imports are explicit and do not infer visibility from capitalization. In emitted Go, top-level identifiers preserve their written case: an initial uppercase Unicode letter makes the declaration exported under Go rules. Class and struct members instead use the documented `public`/`protected`/`private` contract before their Go names are generated.

Any source export opts its file into explicit visibility:
only selected local declarations or explicitly re-exported source bindings can be imported, and `export {}`
exports none. Without a source export, all top-level declarations retain legacy
selective importability. Export lists can precede declarations, cannot repeat
names, and support trailing commas and omitted semicolons. C ABI `export c(...)`
does not opt into this mode. See [modules and imports](../book/modules-and-imports).

## Decorator applications

`@Name` selects a decorator callback; `@Factory(arguments)` calls a factory
that returns one. Namespace-qualified and imported/re-exported names are
supported. Place applications before a class or class member, or before a
constructor/method parameter. Callbacks have a single compiler-provided
decorator context parameter and return `void`. They execute during package
initialization, not on each construction or method call. See
[typed decorators](../book/structs-classes-interfaces#typed-decorators) for
supported targets, registration order and checked adapters.

## Files and imports

```ts
import { Name, functionName } from "./relative-module";
import go alias from "go/package/path";
import go { Name, Other } from "go/package/path";
import { Name as LocalName } from "./relative-module";
import go { Println as print } from "fmt";
```

Files use `.km`, have independent scopes, and expose no transitive imports. `kinmokusei/http` is the implemented compiler-managed standard module.

Source imports are selective. Relative paths resolve from the importing file,
with optional `.km`. Standard modules and locked external Kinmokusei packages
use the same `import { Name } from "path"` form; manifest import aliases may
shorten an external path without changing its module or type identity.
Missing declarations, cycles, duplicate imports, and conflicts with local
declarations are errors. Go packages always use `import go`; a bare side-effect
import without named bindings is not supported.

`as` introduces only the selected local name and retains declaration identity,
signatures and mutable storage. Selecting an export twice is permitted when the
local names differ. This differs from `[imports]`, which renames package-path
prefixes rather than individual symbols. See
[local import aliases](../book/modules-and-imports#local-import-aliases).

## Bindings and functions

```ts
const immutable: int = 1;
let mutable = 2;

function name<T extends comparable>(value: T): T { return value; }
const arrow = (value: int): int => value + 1;
function variadic(prefix: int, ...values: int[]): int { return prefix; }
```

`const`/`let` apply to bindings. Functions, arrows, function types, methods, interfaces, and constructors support final rest parameters. Generic calls accept inference, `<T>`, or `[T]` type arguments.

Module-level const arrows with inferred/unnamed function
types emit callable declarations, including `const main = () => { ... }`. Explicit
signatures enable recursion and forward calls. Callable declarations are not
addressable or reassignable; `let` retains mutable function storage. Expected
function types can supply omitted arrow parameter/result annotations. Without a
result context, block arrows infer a default result from their first return and
check the remaining returns against it; no value returns means `void`.
See [arrow semantics](../book/functions-and-generics#arrow-functions).

Destructuring is limited to compiler-known multiple results:

```ts
const [value, err] = operation();
let [next, open] = receive();
[next, open] = receive();
[values[index], record.value] = readPair();
```

An assignment target may be a mutable name, a writable field, an index, a
pointer dereference, or a property with a setter. Use `_` to discard a result.
Target operands and the producer are evaluated once before the writes, which
run from left to right. A panic during a later write can leave earlier writes
in place. For a checked map lookup, channel receive or `Result` with no safe
zero payload, bind the payload and its status to locals and check the status
before storing the payload.

The success flag of a checked map lookup, channel receive, or assertion against
a Go interface adapts to an existing defined boolean destination. A fresh
binding infers `boolean`.

```ts
type Found = distinct boolean
let found: Found = false;
[_, found] = scores[name]
```

Multiple results are not tuple values and cannot be stored as one value. Source
functions, methods, arrows, interfaces, and function types may declare a result
list such as `(int, boolean)`. Use `return value, present;` or forward a matching
multiple-result call. A sole call argument may expand into matching parameters;
it cannot be mixed with additional arguments. Bind every returned position or
use `_` explicitly. See [multiple results](../book/functions-and-generics#multiple-results).

## Named type declarations

```ts
enum Status: uint16 { Pending, Running = 4, Complete }
alias Text = string;
type UserID = distinct string;

struct Point<T> { public value: T; }
interface Reader<T> { function read(): T; }
class Box<T> implements Reader<T> { /* ... */ }
```

Generic aliases such as `alias Values<T> = T[]` are transparent and expand in
generated Go. Native constraints support exact/underlying terms, unions,
intersections, and compatible method interfaces, for example
`constraint NumberOrText = ~int | ~string`. A `distinct` definition may use a
native struct, including a concrete generic struct; it does not inherit that
struct's methods. Distinct definitions over native classes and interfaces remain
unsupported. Generic named types require explicit complete instantiation.

Integer enum initializers must be compile-time constants assignable to the
enum. Integral untyped values such as `3.0`, `complex(3, 0)` and `imag(3i)`
are valid. Typed constants of another numeric type need an explicit conversion.
A member cannot reference another enum member. Implicit members start at zero
or increment the previous value. Each value must fit the underlying type.
See [integer enum examples](../book/types-and-values#enums).

String enums require explicit string constants for every member. A string
literal on the first member allows omission of `: string`.

An enum with type parameters or a parenthesized variant is a
[data enum](../book/types-and-values#data-enums). It has no scalar base or
member initializers. Call `Option.Some(1)` or `Option.None<int>()` and
match with `case Option.Some(n)` or `case Option.None`.

Declare an [enum method](../book/types-and-values#enum-methods) at the top
level in the enum's module with `this: EnumName` or `this: *EnumName` as its
first parameter.

## Struct methods

```ts
struct Counter {
  public value: int;
  public function snapshot(): int { return this.value; }
  public pointer function increment(): void { this.value++; }
}

public function reset(this: *Counter): void { this.value = 0; }
```

The nested default is a value receiver; `pointer function` is a pointer receiver. External receiver functions require `this` and a same-module native struct/enum/defined type as supported.

## Classes and inheritance

```ts
final class Derived extends Base implements Contract {
  constructor(public value: int) { super(); }
  public final override function render(): string { return super.render(); }
  public static function create(): Derived { return new Derived(1); }
}
```

Only `virtual` base methods dispatch dynamically. Generic classes support
single inheritance, substituted base arguments, virtual overrides, and static
methods. Static fields and properties are shared across instantiations and
cannot use class type parameters; static methods may use those parameters
through their generated generic function API.

`implements` is explicit even when a method set happens to match. `super(...)` is available in a derived constructor, and `super.method()` statically selects the immediate base implementation. `override` must match a virtual base member; `final` closes a class or override.

### Member modifier forms

| Context | Accepted shape | Contract |
| --- | --- | --- |
| Top-level receiver method | `[public \| private] function name(this: T, ...): R` | Visibility precedes `function`; `this` must be first |
| Class field | `[public \| protected \| private] name: T;` | Defaults to private |
| Static field/constant | `[visibility] static [const] name: T = value;` | Explicit type and initializer; shared class storage or constant |
| Class constructor | `constructor([visibility] name: T, ...) { ... }` | At most one; a parameter visibility declares a field |
| Class method | `[visibility] [static \| virtual \| override \| final \| abstract]* function ...` | Checked compatible modifier combinations; no duplicates |
| Instance accessor | `[visibility] [virtual \| override \| final \| abstract]* get name(): T`, `set name(value: T)` | Separate read/write visibility; abstract forms have no body |
| Static accessor | `[visibility] static get name(): T`, `static set name(value: T)` | Class-qualified calls without virtual dispatch |
| Interface accessor | `get name(): T;`, `set name(value: T);` | Public contract, no body |
| Struct field | `[public \| private] name: T;` | Defaults to private |
| Struct method | `[public \| private] [pointer] function ...` | `pointer` selects a pointer receiver; default is a value receiver |

Class fields may have per-instance initializers or be `static`, but are not
virtual, overriding, or final members. Instance initializers may read earlier
initialized fields and accessible inherited state through `this.field`; later
field reads and receiver capture are rejected. Constructors reject method-kind
modifiers. `protected` is class-only; struct members and top-level receiver
methods use public/private visibility. Abstract classes cannot be constructed;
concrete descendants must supply all abstract method/accessor implementations.
See [classes and structs](../guide/classes-and-structs).

## Expressions

| Family | Examples | Notes |
| --- | --- | --- |
| Literals | `42`, `1.5`, `"text"`, `true`, `nil`, `null` | `nil` and `null` belong to different boundaries |
| Collections | `[1, 2]`, `{ key: value }`, `Point { x: 1 }` | Context distinguishes object and struct literals |
| Selection | `value.field`, `Type.staticMethod()` | Visibility is checked before Go generation |
| Index/slice | `values[i]`, `values[a:b]`, `values[a:b:c]` | Bounds and addressability follow the documented Go model |
| Calls | `call(a)`, `call(values...)`, `identity<int>(a)` | Arguments evaluate once in source order |
| Construction | `new Class(args...)` | `new` is for classes, not native structs |
| Conversion | `int64(value)`, `UserID(text)` | Explicit and type-checked |
| Assertion | `value as? T`, `value as! T` | Checked pair versus panic-on-failure |
| Function | `(value: int): int => value + 1` | Expression or block body |
| Task | `go call()`, `await task`, `await task?` | Structured exactly-once capability |
| Receive | `<-channel` | May initialize one value or `[value, open]` |
| Result propagation | `operation()?` | Only in a compatible `Result` return context |

Object, call-target, receiver, index, assertion source, and arguments are evaluated once at observable boundaries. See [Operators](./operators) for precedence and valid operands.

## Control flow

### Statement inventory

| Statement | Form | Terminator or body |
| --- | --- | --- |
| Binding | `const name[: T] = expression;`, `let name[: T] = expression;` | `;` |
| Multiple-result binding | `const [first, second] = call();` | `;`; function-local only |
| Assignment | `target = expression;`, `target += expression;` | `;` |
| Multiple-result assignment | `[values[index], record.value] = call();` | `;`; ordinary writable targets |
| Update | `target++;`, `target--;` | `;` |
| Expression | `call();` | `;`; the value is discarded |
| Channel send | `channel <- value;` | `;` |
| Return | `return;`, `return expression;` | `;` |
| Throw/rethrow | `throw errorValue;`, `throw;` | `;`; bare form is catch-local |
| Branch | `break [label];`, `continue [label];`, `goto label;`, `fallthrough;` | `;` |
| Raw goroutine | `go call();` | `;`; distinct from task expression context |
| Task discard | `detach task;` | `;`; consumes exactly once |
| Deferred call | `defer call();` | `;` |
| Block | `{ statements }` | no trailing `;` |

An assignment target is a mutable name, writable selector/index, or pointer dereference. Assignment, send, increment, and decrement do not produce expression values. A three-clause `for` accepts binding/simple-statement forms in its initializer and a simple statement in its post clause; header clauses omit their ordinary trailing semicolon where the header punctuation already separates them.

```ts
if (condition) { } else { }
while (condition) { }
for (let i = 0; i < limit; i++) { }
for { if (done) { break; } }
for (const value of values) { }
for (const [key, value] of map) { }
break; continue; goto label; label: statement;
defer call();
```

Conditions are parenthesized and must be `boolean`. `if`, `while`, `for`, `switch`, `select`, and `try` own braced bodies; a label instead prefixes one following statement as `name: statement`.

`for { ... }` is short for `for (;;) { ... }`. A function with a result
can end in a conditionless loop if no `break` targets it. A `break` that
only leaves a nested loop, switch, or select is allowed. An explicit
condition such as `true` does not qualify.

An `if` or `else if` may start with a declaration or simple statement followed
by an explicit `;` and a boolean condition, as in `if (const count = len(items); count > 0)`.
The initializer runs before the condition. Its bindings are scoped to that
conditional, including its attached `else if` and `else` branches.

`defer call();` evaluates the callee and arguments immediately and invokes the
saved call when the enclosing function exits. Calls run in reverse registration
order, including those registered inside `try`, `catch`, `finally` or loops.
Leaving those blocks does not run their source defers. Each nested function or
arrow owns its own defers; `finally` still runs when its exception block exits.
See the [executable example](../examples/control-flow-boundaries#defer-inside-exception-blocks).

### Go-style switch

```ts
switch (value) {
  case item { handle(); }
  default { fallback(); }
}
```

Reaching the end of a case body exits the switch. Use a final `fallthrough;`
in a non-final case to enter the next body. You can label that statement
(`next: fallthrough;`) and use `goto next;` within the case. A trailing
semicolon is an empty statement. A block after `fallthrough`, even `{}`,
makes the branch invalid.

Go equality permits assignment in either direction between the subject and the
case type. For example, a `*bytes.Reader` subject can match an `io.Reader` case
that holds the same pointer. Kinmokusei's source type checks still apply.

`case nil` can repeat, even within a grouped case. The first matching clause
is selected. A slice, map, raw Go callback, or type parameter whose constraint
permits `nil` for every type can be the subject when every case compares it
with `nil`.

### TS-style switch

```ts
switch (value) {
  case item: handle(); break;
  default: fallback();
}
```

Reaching the end of a case body enters the next body. `break` exits the
switch. The colon also selects this behavior in `case item: { handle(); }`.
Repeated `case nil` labels are rejected in this form.

### Shared value switch rules

Use the same form for all clauses in a switch. Each body has its own local
scope. Value switch cases accept comma-separated expressions.

Put an initializer before the subject with an explicit `;` separator, as in
`switch (const size = len(items); size)`. An initializer can be a `let` or
`const` declaration (including destructuring) or a simple statement such as
an assignment, increment, channel operation, or call. It runs once before
evaluating the subject.
Bindings declared there are visible through the cases of that switch. The
subject may be omitted as in `switch (const size = len(items);)`.

Omit the subject and its parentheses as `switch { ... }` to compare each case
expression with `true`. Braced and colon clauses keep their respective
fallthrough rules. A case such as `case user !== null` can narrow `user` in
its body when every path into the body establishes that `user` is present.

An untyped subject defaults before its cases are checked (`int` for integer
constants, `float` for floating-point constants). Constant cases include scalar
expressions and imported/re-exported constants. Duplicate integer, floating-point
and string cases follow Go's constant-case rules, including rounding to a concrete
subject type. For interface subjects, equal values with different dynamic types
(such as `int(1)` and `int64(1)`) remain distinct. Boolean/complex cases and runtime
expressions can repeat; the first match wins. Duplicate `case null` labels
are rejected in both forms.

<<< ../snippets/switch-constants.km{ts}

<<< ../snippets-invalid/switch-rounded-duplicate.km{ts}

### Go interface type switch

```ts
switch (reader) {
  case const text as *strings.Reader { return text.Len(); }
  case nil { return 0; }
  default { return -1; }
}
```

A type switch requires a Go interface subject. Each typed binding is scoped to its case and may be `const`, `let`, or `_`. Duplicate/impossible types, duplicate `nil`/`default`, and mixing typed/value cases are rejected.

Separate alternatives with commas, as in
`case const matched as *strings.Reader, *bytes.Buffer, nil { ... }`.
A single type narrows the binding to that type. A group, or a named `nil`
case, gives the binding the subject's interface type.

Use `default const rest { ... }` or `default let rest { ... }` to bind the
unmatched value with the same interface type. No `as` annotation is needed.
The binding exists only inside that body. Assigning to `rest` changes only
the local copy. A bound default selects a type switch even without any
typed cases and requires an explicit Go interface subject.

Type switches also accept scoped initializers, as in
`switch (const reader = open(); reader)`.

### Labels and jumps

`name:;` labels an empty statement. The semicolon can be omitted immediately
before `}`. A blank label `_:` never declares a target. A final `goto`
transfers control, but jumping to an empty label at the end of a function
with a result still leaves a missing return.

Labels may target loops, switches, selects, or ordinary statements as appropriate. `goto` cannot enter a nested block, jump over a declaration, cross a `try`/`catch`/`finally` boundary, or leave a task unconsumed. Updates are statements, not expressions.

## Results and exceptions

```ts
function load(): Result<Value> {
  const value = operation()?;
  if (invalid) { return fail(errorValue); }
  return ok(value);
}

try { throw errorValue; }
catch (err: Exception) { throw; }
finally { cleanup(); }
```

`Result<T>` is a function/method return effect only. Catch clauses are ordered and typed; ordinary panics do not become exceptions.

## Nullability

```ts
let user: User | null = null;
if (user !== null) { use(user.name); }
```

Only nil-backed reference types accept `| null`. `null` is distinct from raw imported Go `nil`.

## Concurrency

```ts
go call();
const task: Task<T> = go call();
const value = await task;
detach go call();

channel <- value;
const [value, open] = <-channel;
select { case const value = <-channel { } default { } }
```

Task values are local, non-escaping, and exactly-once consumed. Channels preserve Go direction and runtime behavior.

Select receive cases support a discarded receive, one binding, checked `[value, open]`, or reassignment. A send case uses `case channel <- value`. Each case body is a block; `fallthrough` is invalid. `select {}` blocks forever, and `default` makes selection non-blocking when no communication is ready.

In a single-target receive assignment, the channel operation is selected and
the value is received before the target operands run. An indexed or struct
field target follows the captured path at the store. The case body runs after
the assignment succeeds.

After a case receives a value, it evaluates the assignment targets' operands before writing the results from left to right. In an ordinary assignment such as `case [values[i], flags[j]] = <-channel`, a bounds panic while writing `flags[j]` leaves the earlier write to `values[i]` visible.
The same write order applies to direct pointer-backed fields and fields reached through accessible embedded pointers. For example, a nil `status` in `case [values[i], status.ready] = <-channel` panics at the field write, after `values[i]` has been written.
Writing `grid[i][j]` in a fixed array or slice of fixed-array rows evaluates both indexes before checking their bounds at the write. When `grid[i]` holds a slice, evaluating the destination loads that slice before evaluating `j`.

## C export

```ts
export c("symbol") function name(value: int32): int32 { return value; }
export c("one", "two") { first, second };
```

Only explicit fixed-width compatible signatures cross the stable outgoing C boundary.

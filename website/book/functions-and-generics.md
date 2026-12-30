---
title: Function semantics and generics
description: Declare functions, returns, arrows, callbacks, variadics, generic constraints, methods, and separate result lists.
---

# Function semantics and generics

Functions make parameter, result, and failure effects visible in their signature.

## Function declarations

```ts
function greet(name: string): string {
  return "Hello, " + name;
}
```

The general shape is:

```text
function name [<type parameters>] (parameters) : ResultType { body }
```

Parameters and results are explicit. `void` means the function produces no ordinary value. A non-void function must return on every continuing path.

## Parameters are local bindings

Parameters are initialized mutable local bindings. Reassigning a value parameter never changes the caller's binding. Shared effects come from reference-bearing values or explicit pointers.

```ts
function rename(user: User): void {
  user.name = "Aki"; // class instance is shared
}

function move(point: Point): Point {
  point.x++;
  return point; // caller receives a changed copy
}
```

## Return

```ts
function absolute(value: int): int {
  if (value < 0) { return -value; }
  return value;
}
```

`return;` is the void form. `return expression;` must be assignable to the result type. Returned structs/arrays/objects copy; slices/maps/classes/pointers retain their documented reference-bearing behavior.

## Arrow functions

```ts
const double = (value: int): int => value * 2;
const clamp = (value: int): int => {
  if (value < 0) { return 0; }
  return value;
};
```

Arrows have statically checked function types. Captured bindings use lexical
scope; captures do not create a JavaScript runtime or dynamic closure environment
beyond the generated Go closure.

Each arrow body has its own return, loop-exit, nullable-flow and Task checks.
An enclosing null proof for a mutable capture is not inherited: the value may
change before the arrow is invoked. An immutable local snapshot can retain its
proof. Even an arrow declared after an unconditional `return` is type-checked;
unreachable outer code does not disable checks inside the arrow's body.

### Arrow definitions and main

Arrow-style entry points and function definitions are supported:

<<< ../snippets/arrow-functions.km{ts}

Running this example prints `120 42`. A module-level `const` initialized directly
with an arrow, with an inferred or unnamed function type, is a callable
declaration. It emits an ordinary Go function and can be exported with
`export const`. Its name follows the same Go capitalization rules as `function`.
`main` must have no parameters and return `void`; `const main = () => { ... }`
supplies that result context automatically.

Calls to later module-level arrows infer their results by following declaration
dependencies, including later inferred globals. Definition order does not change
the inferred result or reorder runtime initialization:

<<< ../snippets/forward-arrow-inference.km{ts}

This prints `42 42`. Dependencies use their own module's lexical scope, not the
locals of the function that references them. This also works for explicitly
imported module-level arrows.

Give a callable declaration an explicit result annotation, or a complete
function-type annotation on the binding, to break a recursive result-inference
cycle. Calls before a declaration do not otherwise require result annotations.
Its body can refer to later globals. For example,
`const twice: (n: int) => int = (n) => { return n * 2 }` declares the whole signature
without repeating it on the arrow.

Callable declarations cannot be reassigned or addressed with `&`. Since
v0.4.0, Go consumers receive a function rather than an
assignable function variable. `let` bindings remain function storage that can be
reassigned. An explicit named Go function type retains its named storage/type
contract; local arrows continue to be lexical function values.

`main` is not a keyword: parameters and local constants, variables and functions
may use that name. A top-level arrow named `main` in an explicitly selected input
file must be a `const` with no parameters and a `void` result. Since v0.4.3,
an imported module's `main` is consistently an ordinary module-local binding,
including data and value-returning functions. It does not become the importing
application's entry point; the application must declare its own entry. Importing
`main` and declaring another `main` in the same source module is still a duplicate
binding; a re-export alias can give the imported symbol a different name.

### Local recursive arrows

Local `const` and `let` arrows can call themselves when the binding has a complete
function type or the arrow has explicit parameter and result types:

<<< ../snippets/local-recursive-arrows.km{ts}

This prints `120 11`. A recursive call reads the same binding as any other use:
after a `let` is reassigned, even a previously saved closure sees the replacement
through that name. `const` still rejects reassignment. Captures remain valid when
a closure is returned from its enclosing function.

A direct arrow initializer sees its own binding, shadowing an outer binding of
the same name. An arrow parameter or inner local can shadow that name in turn.
Other initializers keep their existing scope: `const n = n + 1` inside a nested
block still reads an outer `n`.

An inferred recursive result requires an annotation.

### Recursive loop-initializer arrows

A three-clause `for` initializer can also declare a recursive arrow:

<<< ../snippets/recursive-loop-arrows.km{ts}

This prints `120`. The closure is created once before the first condition is
evaluated. As in other three-clause loops, each iteration has its own binding;
the next binding copies the previous value before the post statement runs.
An escaped closure keeps the binding from the iteration where it was created.
In particular, the initializer's self-reference retains the first iteration's
binding; copying the function into later iterations does not rebuild it or
retarget its captures. A `let` can be reassigned, while `const` remains immutable.
The loop binding is not visible after the loop.

### Local mutually recursive arrow groups

Consecutive direct arrow declarations form a group. Each arrow body can refer
to any peer in the group, including later declarations:

<<< ../snippets/local-arrow-groups.km{ts}

This prints `true false 7`. Both `const` and `let` participate; a peer reference reads the same storage,
so replacing a `let` also changes what earlier or escaped closures call.

Group names shadow outer bindings throughout the group, including in earlier
arrow bodies. Arrow parameters and inner locals can shadow a peer in turn.
Recursive or forward-referenced local arrows must not share a name with a type,
type parameter, or Go package namespace; rename the local binding if diagnosed.
Closure storage is prepared before the group and closures are initialized in
source order. Only direct arrow declarations participate: comments and blank
lines do not break a group, but a call, assignment, ordinary variable initializer,
label, or other statement does. A body cannot use this feature to capture a
later ordinary local, and calls before a group do not see its declarations.

Keep mutually recursive definitions together, and call or publish them after
the group. This avoids exposing a not-yet-initialized peer.

### Local forward result inference

Within a group, results can also be inferred through references to later peers:

<<< ../snippets/local-arrow-result-inference.km{ts}

This prints `43`. The later function captures the group's `offset`, not the
earlier function's same-named parameter. Each body is checked once in that
shared lexical environment; runtime initialization order does not change.
Generic type parameters, receiver access, nested closures, and capture-write
checks are preserved. Parameters still need annotations or a matching function
type on the binding. A cycle whose result cannot be determined requires an
explicit result or binding function type to break the inference dependency.

### Contextual types and block results

When a binding, field, callback parameter, assignment, or return position supplies
a matching function type, arrow parameters can omit their type annotations and
the result annotation can be omitted for either body form:

```ts
function apply(value: int, transform: (n: int) => int): int {
  return transform(value)
}

const result = apply(21, (n) => { return n * 2 })
```

The parameter count and rest-parameter shape must match the expected function
type. Without such a context, parameter types are explicit. An explicit arrow
annotation is still checked against the expected function type.

Without a result context, a block arrow infers its result from its returns: the
first return establishes the default value type and subsequent returns must be
assignable to it. A block with no value returns is `void`. Mixed bare/value returns,
incompatible results, and inference from `nil`/`null` require a correction or an
explicit result annotation. Non-void arrows must return on every continuing path.
Nested arrows have independent return inference; `try/finally` keeps the enclosing
arrow's inferred result and cleanup behavior.

## Callbacks

```ts
function apply(value: int, transform: (value: int) => int): int {
  return transform(value);
}

const result = apply(21, (value: int): int => value * 2);
```

### Generic callback inference

Direct arrow arguments can also omit parameter types when a generic call supplies
their context, including imported Go generic functions:

<<< ../snippets/generic-callbacks.km{ts}

This prints `42 1 3`. Other arguments, explicit type arguments, callback signature
annotations, and dependent constraints supply the callback's input types. The
callback may appear before the argument that determines its input type. An
inferred callback result can determine another type parameter, including the
input type of another callback in the same call. Generic methods and variadic
callbacks use the same rules.

Ready typed callbacks take precedence over defaulting untyped numeric constants.
If a callback needs a numeric default to determine its input type, that default
unlocks checking its body. Runtime argument order and single evaluation do not
change; creating an arrow does not execute its body.

Inference does not guess parameter types from operations inside a body. If no
argument or annotation supplies an input type, or callbacks depend on each other
without an initial type, add a parameter annotation or explicit type arguments.
Constraint failures, incompatible results, numeric overflow, and unsafe nullable
captures remain errors.

Imported Go callbacks connect when the generated function shape is representable. Parameter/result types, variadic status, and named Go type identity must match.

## Variadic parameters

```ts
function sum(prefix: int, ...values: int[]): int {
  let total = prefix;
  for (const value of values) { total += value; }
  return total;
}
```

The rest parameter must be final and has slice type inside the function. Call with individual arguments or one final spread slice:

```ts
sum(10, 1, 2);
sum(10, values...);
```

Methods, constructors, interfaces, arrows, and function types use the same rule.

The expanded slice element type must match the rest parameter:

<<< ../snippets-invalid/variadic-spread-type.km{ts}

## Generic functions

```ts
function identity<T>(value: T): T { return value; }
function pair<T, U>(left: T, right: U): { left: T, right: U } {
  return { left: left, right: right };
}
```

Calls may infer all type arguments:

```ts
const value = identity("hello");
```

Or supply a leading partial/full list:

```ts
identity<string>("hello");
identity[string]("hello");
pair<int>(1, "one");
```

Every uninferred parameter must be supplied. A stored function needs a concrete
signature, fixed by explicit arguments or a function-typed context.

Since v0.4.7, a fully instantiated generic function is an
ordinary typed callable: `const integerIdentity = identity<int>` fixes the
parameter and result types without invoking `identity`. The bracket spelling
`identity[int]` has the same meaning. This works for imported Go functions too,
including named imports. v0.4.12 builds also infer missing arguments from
assignment, return, collection/field and callback function types. A leading
explicit list can fix some arguments while the context supplies the rest.
Higher-order calls use other arguments to establish a generic declaration
callback's context, without changing evaluation order. Unresolved cycles
and conflicting contracts are rejected.

An imported Go function can accept a callback whose parameter type is
private to its package. Since v0.4.16, a generic Go function or a top-level
Kinmokusei function with fixed type contracts can use the receiving call to
infer that private type. Since v0.4.19, the callback can also retain
its caller's type arguments. For example, `check<T>` can fix the first
argument of `check<Marker, N>` and let the Go function supply `N`.

This inference also works for generic methods passed to non-generic Go
functions. Use `keeper.id` to capture a receiver, or `Counter.add` if the
Go callback takes the receiver as its first parameter. If `Outer` embeds
`Counter` and Go supplies an `Outer`, pass `Outer.add` instead. The callback
selects the embedded counter each time Go calls it. Both
`native.Accept(keeper.id)` and `native.Factory()(keeper.id)` can infer
the parameter of `id<T>(value: T): T`. You can store the receiving function
in a variable first. Storing `keeper.id` separately loses the context.
The result of the call can also be private. Keep it in an inferred local
and pass it to another function from the Go package. A Task can carry one
such result through `await`, even when the Go function is generic. For
example, `const task = go lib.Wrap(42)` can infer the type argument from
`42` and pass the private result back to Go with `lib.Read(await task)`.
Since v0.4.19, a call such as `lib.Apply(value, lib.Twice)` can
infer the same private type for both generic Go functions. Pass the
callback directly so the type of `value` supplies its context.
v0.4.19 also accepts `go lib.Add(lib.HiddenPair(n))` when both
results determine the same private integer type. The caller evaluates
`HiddenPair` once and the worker calls `Add` with both values.
If a parameter expects a Go interface, the caller converts that argument
before launch. Other arguments can still determine a private type.
See [function values](../guide/functions-and-generics.md) for the limits.
Constraints are checked at instantiation, and native text/nullability and
Result contracts remain visible through the callable. Concrete non-null
parameters and results receive invocation checks when needed, including for Go
callers. Result failure zeros retain their error-controlled semantics.

**Since v0.4.15.** Generic instance method values such as `box.choose<int>`
capture a receiver at binding time. A value receiver keeps a copy. A pointer
receiver or class keeps its reference. Type arguments can also come from a
function annotation. A type-qualified expression such as
`Box<string>.choose<int>` receives the box as its first argument when called.
[Function-value examples](../guide/functions-and-generics#instantiated-function-values)

A value-returning body must end in a terminating statement, as required by Go.
Remove unreachable statements after a final return. A switch or select that
can exit through `break` does not by itself prove that a value is returned.

## Constraints

```ts
function choose<T extends comparable>(value: T, fallback: T): T {
  if (value === fallback) { return fallback; }
  return value;
}
```

`comparable` follows Go comparability, including contained array/struct fields. Slices, maps, and functions do not satisfy it. A source declaration such as `constraint Numeric = ~int | ~float64` names a union of permitted types. Constraint references can be reused in other unions; overlapping terms and cycles are rejected.

::: info Available since v0.4.13
Source struct terms now support forward references, generic instances, aliases,
and dependent inference, including generic method bounds.
:::

<<< ../snippets/struct-constraints.km{ts}

This prints `7 9`. `Box<E>` is an exact named term; it does not accept a different
struct with matching fields. Nullable and verified-text arguments are preserved
when inferring `E`. Arrays and slices containing source structs can also appear
in constraint terms. `~Box<int>` is invalid under Go's underlying-type rule.
Field selection on a constrained type parameter remains unavailable; compose a
method contract to expose operations, or use the concrete struct type.

Recursive constraints can resolve when one bound's comparability is independent
of the type it refers to. A pointer is comparable regardless of its pointee,
so the pointer bound can be resolved before the array bound here.

```ts
constraint PointerOf<E> = comparable & ~*E;
constraint ArrayOf<E> = comparable & ~[1]E;
function equal<A extends PointerOf<B>, B extends ArrayOf<A>>(left: B, right: B): boolean {
  return left === right;
}
```

**Since v0.4.21.** A method-free self-bound can resolve when removing impossible
by-value terms leaves types independent of the parameter. Supported terms
include built-in scalars and fixed arrays, pointers, and channels formed from
them. This example prints `42` and `true`.

<<< ../snippets/recursive-scalar-constraints.km{ts}

Here `[1]T` would require `T` to contain itself by value. The generated
bounds preserve `~int` and `~[2]int` respectively, including named Go types
with those underlying types. An exact `int` or `[2]int` term would accept
only that type.
Unresolved recursive comparability produces a compile-time error. To express a
real array bound whose element has a separate type, declare `E extends
comparable` before `T extends ArrayOf<E>`.

**Since v0.4.22.** An exact named term such as `Key<int>` or `time.Duration` can
also survive this reduction. The term keeps its type identity through Go
exports, so a different named type with the same fields or underlying type
does not satisfy it. A term that becomes non-comparable after substitution is
excluded by `comparable`.

This reduction can also retain an independent method requirement. For example,
adding `fmt.Stringer` to a bound with `~[1]T | ~int` leaves `~int` and
`String() string` in the generated bound. An `int` value still needs a named
type with that method to satisfy it. Source interface methods keep their source
contracts, including `Result`.

Methods can also use the constrained type in their parameters and return types:

```ts
interface Peer<E> { function same(other: E): boolean; }
constraint Alternatives<E> = ~[1]E | ~int;
constraint Choice<E> = comparable & Alternatives<E> & Peer<E>;

function equal<T extends Choice<T>>(left: T, right: T): boolean {
  return left.same(right);
}
```

A named integer type with `same` accepting that same named type satisfies this
bound. The generated Go constraint retains the same relationship between the
function's argument type and the method's argument type.

An alternative can also refer to the constrained type through a pointer or
channel. For example, `~[1]E | ~*E` with `comparable` leaves `~*T` in a
self-bound. A type declared as `type Link = distinct *Link` satisfies the
reduced bound. Fixed arrays of such pointers and directional channels can also
remain in the type set.
The referent or element can use the constrained type as a generic argument.
For example, when `Box<E>` is a generic struct, `~*Box<E>` can survive the
same reduction and accept `type Link = distinct *Box<Link>`.

A fixed array can store a generic struct with a pointer field, as in
`~[2]Node<T>` where `Node<E>` has a field of type `*E`. The generated bound can
be instantiated from Go with `type Ring [2]Node[Ring]`.

Generic constraints can describe collection element relationships:

```ts
constraint Slice<E> = ~E[];
function size<S extends Slice<E>, E>(values: S): int {
  let count = 0;
  for (const _ of values) { count++; }
  return count;
}
```

Bounds may refer to later parameters. Calls infer dependent parameters from typed arguments and constraints before defaulting untyped numeric constants. Mixed untyped numeric arguments select a common numeric kind, while every actual constant must remain representable in the inferred type. `T(value)` explicitly converts to an in-scope type parameter when its bound permits the conversion.

Intersect source type sets with `&` to accept only types satisfying both:

<<< ../snippets/constraint-intersections.km{ts}

The program prints `12`, `8`, and `3`. An exact term such as `Score` narrows
`~int` to that one nominal type. Intersections emit separate Go interface
embeddings, and can be reused through imports, re-exports, and export aliases.
Matching generic collection terms retain element inference and nullable types.

A declaration uses either `|` or `&`; name intermediate constraints to combine
the operators. Empty intersections and conflicting nullable shapes are rejected.
Since v0.4.2, intersections can discard terms whose
shapes cannot overlap under any substitution. For example, intersecting writable
and readable channel bounds keeps only bidirectional channels. Slices and arrays,
different array lengths, channel directions, and distinct nominal declarations
can also be distinguished, including stable mismatches inside collection elements:

<<< ../snippets/parameter-constraint-intersections.km{ts}

v0.4.13 also narrow intersections of function and record terms.
Function arity and variadic form stay fixed when type arguments change. Record
identity includes the emitted field names, order, and tags. A fixed mismatch in
a nested type can also establish that two terms are disjoint.

<<< ../snippets/structural-constraint-intersections.km{ts}

This prints `14 7`. `UnaryOnly<E>` keeps the one-argument function and
`ValueOnly<E>` keeps the record with a single field. Parameter names do not
distinguish function types. Use aliases to write function alternatives in a
union and supply the generic arguments explicitly when inference cannot fix them.

The example calls `callback(value)` directly through the type parameter `F`.
Every type in its bound must have the same underlying function signature and the
same source contracts. Named function types can share that signature. Calls
retain variadics, multiple results, nullable and verified-text types, and normal
`Result` handling. A `Result<T>` callback and a callback returning `(T, error)`
have different source contracts even though Go uses the same result types.

The common signature can also determine a type argument that appears only
inside the callback. With `constraint Reader<E> = ~() => E` and
`function read<E, F extends Reader<E>>(fn: F): E { return fn(); }`, a call to
`read` with a callback returning `string` infers `E` as `string`. A callback
returning `Item | null` infers `E` as `Item | null`. The same rule applies to
callback parameters and `Result` payloads. If the bound has no common
signature or the argument types do not agree, inference does not choose an
arbitrary signature.

This signature also supplies the types of an inline arrow's parameters.
In `invoke((value) => value * 2, cell.value)`, the bound supplies `int` for
`value`, and the arrow body determines the result type `E`. An existing generic
function can use a fully determined signature as its instantiation context.
The constructed callback must still satisfy the original bound. For example,
a bound listing only exact named types requires one of those types as the type
argument.

When an overlap depends on the type arguments, the compiler checks the operands
after substitution. In the first call below, `IntSlice<int>` intersects
`~int[]` with itself. In the second, `Both<T, T>` intersects `~T[]` with itself
while `T` is still generic. The channel comparison also works when its element
type is a slice because the channel itself is comparable. `SharedChannel`
embeds a generic source `comparable` constraint as one of its operands.
`ArrayOf<T>` embeds
the array intersection and supplies a comparable element bound. The function
declares `T extends comparable` before its array parameter so the Go importer
can read the element bound first. The program prints `7`, `42`, `true`, and `false`.

<<< ../snippets/dependent-constraint-intersections.km{ts}

`IntSlice<boolean>` has an empty type set and is rejected. A direct bound can
delay checking an overlap that depends entirely on a call's type arguments,
including an overlap between union operands. When matching alternatives
leave a type argument unresolved, supply it explicitly. A bound with a
known match and additional possible matches after substitution still requires
a concrete specialization. A function can forward a still-unresolved type
parameter under the same named bound with matching source type arguments.
For method-free bounds, it can also forward between distinct declarations if
their operands, union alternatives and source contracts agree after
substitution. For example, exchanging the intersection operands leaves the
bound valid. If the call cannot infer the type arguments that identify those
matches, supply them explicitly. The compiler discards an impossible match
between `~T[]` and `~T[][]` because `T` and `T[]` cannot be identical. If both
operands also include `int`, that common alternative remains in the set.
The same check rules out a match between `~{A: T, B: T}` and
`~{A: int, B: bstring}` because both fields must use a single type for `T`.
Fixed bounds can also rule out a match. For example, the slices
`E[]` and `F[]` cannot coincide if their bounds restrict `E` to `~[2]int`
and `F` to `~[3]int`. Two different defined types constrained by their exact
names remain distinct even when both have `int` as their underlying type.
This also works with concrete arguments to generic bounds, such as `Pair<int>`
and `Pair<bstring>` for `constraint Pair<T> = ~[2]T`. If `E` is constrained
by `Pair<T>` and `F` by `Triple<U>` with `constraint Triple<U> = ~[3]U`,
`E[]` and `F[]` are disjoint even before `T` and `U` are known.
If three parameters must use the same array type, each pair can overlap
without all three sharing a type. For example, no length satisfies all three
sets `2 | 3`, `3 | 4`, and `2 | 4`.
If `E` has a `comparable` bound, `~E[]` and `~int[][]` are disjoint. Their
match would require `E` to be `int[]`, a slice type. Pointers to slices and
Go interface types can still satisfy `comparable`.
Matching two candidate types can also settle a previously unknown field type.
If matching the pointer fields forces a slice type into a field stored by
value, the resulting record cannot satisfy `comparable`.
Each type parameter resolved during a match must also respect its own
type set. A field of type `T` with `T` bounded by `~int` cannot match a
field of type `bstring`. If `A extends Pair<T>`, a match that requires
`T` to be `int` and `A` to be `[2]bstring` is also impossible.
The rule about a common type applies to nested bounds too. When a match makes
several inner parameters identical, their bounds must share a single type.
Separate fields can also share a type parameter through their bounds. If
both field types extend `Pair<T>`, they cannot match `[2]int` and
`[2]bstring` in the same candidate because both arrays must use `T`.
The same applies when one field fixes `T` to `int` and two other fields
must share a type. The remaining fields cannot share a type if their
bounds require `Pair<T>` and `Pair<bstring>`.
Matching a callback from `T` to `U` with one from `V` to `V` can also link
previously separate parameters. All three then have to share a type that
satisfies their combined bounds.
Imported generic Go `comparable` constraints
follow the same declaration-order rule for parameters compared by value,
including dependencies in terms removed by an outer intersection.

<<< ../snippets-invalid/parameter-constraint-intersections.km{ts}

The expanded union limit remains 100 terms, but repeated
`&` operands do not consume that union limit. Constraints cannot be stored as
runtime values.

This intersection has no common types:

<<< ../snippets-invalid/constraint-intersection-empty.km{ts}

Ordinary Go interfaces can contribute methods to a constraint:

<<< ../snippets/constraint-methods.km{ts}

This prints `42`. Both the underlying integer type and the `String()` method
are required. `constraint Stream = io.Reader & io.Closer` combines two method
interfaces; `constraint Named = fmt.Stringer` names just a method contract.
Generic Go interfaces can be composed too, for example
`constraint Access<E> = api.Getter<E> & api.Setter<E>`. Calls retain Go's method
capitalization, and method values and dependent type inference are supported.

Repeated identical methods are valid; conflicting signatures are errors.
Interfaces with methods cannot be operands of `|`, including via a named
constraint. Go's private methods retain their package identity and cannot be
called from Kinmokusei. An argument must satisfy all method requirements when
the constraint is instantiated; declaring a constraint does not guarantee that
an implementor exists.

Nullable or native-only arguments in Go method signatures are
diagnosed if conversion would lose source type information, including through
later generic substitutions. Existing collection-only nullable inference is
unchanged.

### Native values with Go method contracts

Available since v0.4.7; the following example is not accepted by older v0.4.6.

<<< ../snippets/native-constraint-methods.km{ts}

This prints `gold`. The native interface is the argument type, while the generic
bound remains Go's `fmt.Stringer`. Native classes, structs and distinct defined
types can satisfy the same bound through compatible public instance methods.
Inherited methods and generic owner signatures are checked after substitution.
Dependent arguments such as `E` in `api.Getter<E>` can be inferred from those
method signatures; getters/setters count through their generated `GetX`/`SetX`
names. Finite type sets and `comparable` remain additional requirements.

A struct value has only its value-receiver methods; use a pointer for a
pointer-receiver requirement. Private/protected, static and method-local generic
methods do not satisfy a Go method contract. Parameter and result contracts are
invariant: `string` is not interchangeable with Go's raw `bstring`, including
inside collections and callbacks, and nullable signatures cannot be erased.
Compatible `Result<T>`/`Result<void>` methods implement `(T, error)`/`error`
returns, and variadic signatures must agree.

This addition concerns source generic declarations, not direct imported Go
generic calls. Direct source interface bounds and development-build constraint
composition are described below.

Use `&`, not a union, to combine method contracts:

<<< ../snippets-invalid/constraint-method-union.km{ts}

### Source interface bounds

Available since v0.4.7; this example is not accepted by older v0.4.6.

<<< ../snippets/source-interface-constraints.km{ts}

This prints `gold`. `Reader<E>` remains a runtime interface and can also appear
directly in a bound. The implementation's checked method signatures determine
dependent arguments such as `E`; inference preserves verified text, native
identity and nullable types. If the methods disagree or do not determine all
arguments, supply explicit arguments; incompatible contracts are errors.

For generic constraint satisfaction, compatible public instance method sets
are structural: `Label` does not need an `implements` clause. This does not
change ordinary class-to-interface assignment, which still requires an
explicit declared implementation. A struct value supplies value-receiver
methods only; its pointer also supplies pointer-receiver methods. Static,
private/protected and method-local generic methods cannot satisfy the bound.
A nullable receiver cannot satisfy a method-bearing bound without narrowing.

Source generic bodies use source names, for example `value.read()`, not the
generated Go `Read` spelling. Inherited and generic interfaces, source aliases,
generic owners, method-local constraints and fully instantiated function values
retain these contracts. Getter/setter requirements use property access and
still distinguish read-only and write-only properties. `Result` effects,
multiple results and variadic signatures remain checked.

A Go implementer can satisfy a compatible raw method contract, for example
an interface with `function String(): bstring`. Its Go string-returning method
cannot establish `function String(): string`: those bytes are not proven UTF-8.
Method parameters and results must match invariantly, including nested
nullable, text and native type contracts; constraint checking does not insert
implicit validation wrappers.

### Composing source interface contracts

::: info Available since v0.4.13
Named and method-only anonymous source interfaces can also be constraint
operands, including generic aliases, forward references and reused constraints.
:::

<<< ../snippets/source-constraint-composition.km{ts}

This prints `gold 4 true`. The composed contract retains source method names,
properties, nullable/text signatures, Result effects, multiple results and
variadics. Method matching remains structural; type-set and `comparable`
requirements are checked as well. The same rules apply to generic owners,
method-local parameters and instantiated function values.

Use `&` to combine contracts. Methods with matching emitted Go names must have
compatible source signatures; incompatible Result effects are rejected instead
of selecting a contract by operand order. Properties combined from separate
interfaces must retain identical getter/setter types. Go method operands keep
their exported Go spelling and raw signatures. Nonpublic methods and unsupported
Go signatures are diagnosed; raw Go generic method arguments still cannot erase
source-only types after owner substitution.

### Reusing Go type sets

You can narrow an imported constraint, then reuse it in functions and other
constraints:

<<< ../snippets/imported-constraints.km{ts}

This prints `42 true`. Imported generic collection constraints also compose:
`constraint Items<E> = api.Slice<E> & ~E[]`. The element type remains available
for inference and null checks. Go method interfaces can be combined with these
type sets using `&`.

An explicit `comparable` requirement survives constraint reuse. It may be named
on its own or combined with `&`, but cannot appear in a multi-term `|` union,
including indirectly through an imported or source constraint. Empty
intersections are errors. v0.4.13 also allow source interface
operands as described above.

For example, an ordered type cannot also have boolean as its underlying type:

<<< ../snippets-invalid/imported-constraint-empty.km{ts}

## Generic named types

```ts
struct Page<T> {
  public items: T[];
  public function size(): int { return len(this.items); }
}

const page: Page<string> = Page<string> { items: ["one", "two"] };
```

Classes, structs, interfaces, and defined types may have type parameters. Named type positions require full explicit instantiation. Methods may use the enclosing parameters and introduce separate method-local parameters. Those methods lower to standalone Go helpers; they are excluded from virtual dispatch and Go interface method sets.

Generic class inheritance, virtual methods using class parameters, static methods, and generic aliases are available. Class type parameters and generic method parameters must not hide the enclosing type name in generated helper signatures. Instance properties can use class parameters; static fields and accessors are shared across instantiations and cannot use them. See [properties and shared class storage](./structs-classes-interfaces#properties-and-shared-class-storage).

### Abstract classes and dependency injection

Since v0.4.0, an abstract class can share state and concrete methods
while requiring descendants to implement selected methods. It is also a type for
parameters, fields, results, and dependency injection:

<<< ../snippets/abstract-classes.km{ts}

Abstract methods have no body and are implicitly virtual. They must be public or
protected; implementations require `override` with the same visibility and full
signature. Abstract intermediate classes may retain unresolved methods or use
`abstract override` to require a new implementation. Class generics are supported,
but virtual methods cannot have their own type parameters. Static/final abstract
methods and final abstract classes are rejected.

Every concrete class must implement all inherited abstract methods. Abstract
classes cannot be instantiated, including those with no abstract methods:

<<< ../snippets-invalid/abstract-instantiation.km{ts}

Interfaces remain state-free method/accessor contracts; abstract classes may additionally own
state and behavior and use single class inheritance. An abstract class declaring
`implements` must explicitly declare (or inherit) each required method signature.
`super` cannot access an abstract method without a base implementation.

Constructors keep phase-local virtual dispatch. Direct abstract-method access on
`this` in a constructor is an error. Indirect access through a helper or callback
to an unimplemented slot during construction panics; call abstract-dependent
behavior after construction. Generated Go has no public constructor factory for
abstract classes. Manually created zero-value Go structs do not establish source
class invariants and also panic on unimplemented abstract slots.

## Multiple results

Source functions can declare separate results, just as imported Go functions
expose their actual result list:

<<< ../snippets/multiple-results.km{ts}

This prints `7 true 8`. Destructuring remains function-local; source result
signatures and forwarding do not enable top-level multiple bindings.

Methods, interface signatures, arrows, and function types can also declare a
result list. A multiple-result call expands only when it is the sole argument
of a call; its result types and count must match the parameters. It cannot be
combined with additional arguments or stored as one tuple value.

Imported Go results use the same explicit binding rules:

```ts
const [value, err] = strconv.Atoi(text);
```

There is no hidden error discard and no tuple wrapper. Bind every result or use
`_` explicitly, or forward a matching result list. Use `Result<T>` and `?` when
the signature should expose a checked error effect instead of an ordinary list.

### Named results

Functions, methods, and block arrows can name their results. Each name is a
mutable local initialized to the zero value of its type. A `return` with no
operands returns the current values.

```ts
function double(value: int): (answer: int, err: error) {
  answer = value * 2
  return
}
```

An explicit `return answer, err` is also valid. `finally` and deferred
closures can update the result slots before the function returns. In a scope
that shadows a result name, use an explicit return. `_` leaves a slot unnamed
in the body. Result names do not affect function type identity.

Named result types must have a valid zero value. For a non-null class result,
use an ordinary return type and return an initialized object, or declare the
named result as `Item | null` when absence is part of the API.

## Result functions

`Result<T>` is a return effect, lowering to `(T, error)`; `Result<void>` lowers to `error`. The Result itself cannot be stored, nested, or used as a field/parameter. `ok`, `fail`, and `?` make the result paths explicit.

A result-producing function therefore advertises the effect at the boundary:

```ts
function validatePort(value: int): Result<int> {
  if (value < 1 || value > 65535) {
    return fail(errors.New("port out of range"));
  }
  return ok(value);
}
```

### Result-returning function values

Since v0.4.0, a function returning Result is an
ordinary value. Store it in a binding, pass it as a callback, return a closure,
or use it in fields and collections. The callback's type keeps the error path
visible to its callers:

<<< ../snippets/result-function-values.km{ts}

The matching callback context supplies the arrow's parameter and Result types.
Without such a context, write an explicit return annotation, such as
`(value: int): Result<int> => ok(value)`. A Result arrow can use an expression
body or a block body with explicit returns. Both forms accept `ok(...)`,
`fail(...)`, a call returning the same Result type, or a
[match returning that Result](./errors-results-exceptions#returning-a-result-from-match).
Handle the arrow's call result with the same rules as a declared Result
function.

Native aliases and defined function types can carry this signature, including
generic payloads. Explicitly annotating an ABI-compatible Go function also works:
`const parse: (text: string) => Result<int> = strconv.Atoi;`. This adds no wrapper
and forwards the original Go values and error. An unannotated Go function keeps
its raw Go result list.

## Methods as functions with receivers

Class methods use implicit reference `this`. Struct methods default to a value receiver and may declare `pointer function` for shared mutation. External receiver syntax keeps a native named type's methods near other functions:

```ts
public function label(this: UserID): string {
  return "user:" + string(this);
}
```

The receiver type must be declared in the same module; this is not extension syntax for imported packages.

[Structs, classes, and interfaces](./structs-classes-interfaces) applies these call rules to value receivers, object identity, and contracts.

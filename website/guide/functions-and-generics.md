---
title: Functions and generics
description: Define functions, arrows, callbacks, variadics, generic functions, and generic named types.
---

# Functions and generics

Functions make parameters and results explicit. Local call sites may infer generic arguments, but exported and stored shapes remain statically visible.

For the connected syntax treatment, read [Functions and generics](../book/functions-and-generics) in the Language Manual.

## Functions and return paths

```ts
import { console } from "kinmokusei/console";

function greet(name: string): string {
  return "Hello, " + name;
}

function log(message: string): void {
  console.log(message);
}
```

A block body with a non-`void` result must return on every continuing path. `Result<T>` is a distinct return effect covered in [Errors and nullability](./errors-and-nullability).

## Arrow functions

Arrows support expression and block bodies, function-type annotations, callbacks, and imported Go function values:

```ts
const add = (left: int, right: int): int => left + right;
const checked = (value: int): int => { return value; };
const transform: (value: string) => string = (text: string): string => text;
```

Call targets, receiver expressions, and arguments evaluate once in source order at the boundaries where order affects behavior.

You can also use `const main = () => { ... }`, omit arrow
parameter/result annotations when a matching callback type supplies them, and
infer block-body results. The [Manual's arrow section](../book/functions-and-generics#arrow-functions)
explains callable declarations, recursion, mutable bindings, and the generated-Go
API change.

## Rest parameters

Rest parameters use a TypeScript-shaped slice annotation and lower to Go variadics:

```ts
function sum(prefix: int, ...values: int[]): int {
  let total = prefix;
  for (const value of values) { total += value; }
  return total;
}

const direct = sum(10, 1, 2);
const values = [3, 4];
const expanded = sum(10, values...);
```

The rest parameter must be last. Inside the function it is a slice. Functions, methods, interfaces, arrows, function types, and constructors use the same rule.

## Generic functions

```ts
function identity<T>(value: T): T { return value; }
function second<T, U>(left: T, right: U): U { return right; }

const inferred = identity("hello");
const explicit = identity<string>(inferred);
const goShaped = identity[string](explicit);
const partial = second<int>(1, goShaped);
```

Calls may infer all arguments or provide a leading partial/full list with `<T>` or `[T]`. Repeated parameter uses must infer the same type, and every uninferred type parameter must be supplied. A stored function value must have a concrete signature, supplied by explicit type arguments or a function-typed context.

Direct arrow callback parameters can also be inferred in native and Go
generic calls. See [generic callback inference](../book/functions-and-generics#generic-callback-inference)
for examples and inference boundaries.

### Instantiated function values

::: info Available since v0.4.7
Fully instantiated generic function values are released in v0.4.7.
:::

Supply all type arguments when no function-typed context is available:

```ts
function identity<T>(value: T): T { return value; }

const integerIdentity = identity<int>;
const sameIdentity = identity[int];
const callbacks: ((value: int) => int)[] = [integerIdentity, sameIdentity];
const answer = callbacks[0](42);
```

The resulting value can be returned, stored in collections, or used as a
callback. Native `string`, nullable types, `Result<T>`, multiple results and
variadics retain their checked contracts. A Result-returning function value does
not permit silently discarding the result. Concrete native non-null parameters
and results receive an invocation wrapper when needed, so Go callers also
receive the checks. Variadic elements are checked before the body; Result
payloads are checked only on success, preserving failure zeros and typed-nil
error behavior.

Imported Go functions work too:

```ts
import go { Clone } from "slices";

const cloneIntegers = Clone<int[], int>;
const copy = cloneIntegers([1, 2, 3]);
```

### Contextual function values

::: info Available since v0.4.12
A destination function type can infer all missing generic arguments.
:::

<<< ../snippets/contextual-function-values.km{ts}

This prints `7 8 9 raw [1 2 3]`. The same inference applies to assignments,
returns, typed collection/object elements, class fields and callbacks. Both
`pair<int>` and `pair[int]` can supply a leading explicit list. Generic call
arguments can use other arguments to determine a declaration callback's type,
including when the callback comes first. Checking does not reorder runtime
argument evaluation or execute the callback during inference.

Inputs and results must determine one consistent instantiation. Verified text,
nullable references, nominal types, Result and variadic contracts remain part
of that signature. If the context cannot determine a parameter, supply type
arguments or a concrete function annotation:

<<< ../snippets-invalid/contextual-function-values.km{ts}

**Since v0.4.16.** You can pass an imported Go generic function, such as
`cmp.Compare`, directly to a non-generic call whose callback signature uses a
private Go type. The receiving call supplies the signature and Go infers the
private type. This also works in `defer` and `go` Task expressions. The callee
and ordinary arguments are evaluated at defer registration or Task launch.
Top-level Kinmokusei generic functions also work here when the source
type arguments have fixed contracts that the compiler can preserve.
Storing the callback separately needs a public function-type context or
wrapper. Mutually dependent generic callbacks without a concrete context
are rejected.

**Since v0.4.19.** A top-level callback can now use a type parameter from
its caller. Suppose a Go package declares `Check(f func(hidden) bool, n int) bool`.
Inside `run<T>`, you can write `native.Check(matches<T>, n)` for a callback
`matches<Marker, N>(value: N): boolean`. The compiler takes `Marker` from
`T` and infers `N` from the private Go parameter. A type check inside
`matches` can still distinguish `Box<string>` from `Box<bstring>` even
though Go stores both kinds of text as strings. The same applies to a
composite argument such as `matches<T[]>`.

Suppose the package also exports `Accept(f func(hidden) hidden) int`.
If `keeper` has a method `id<T>(value: T): T`, write `native.Accept(keeper.id)`.
The same call works with a generic static method, such as
`native.Accept(Keeper.same)`. Neither call needs to spell `hidden`.

When the callback expects a receiver as its first argument, use a method
expression. For a callback of type `func(Counter, hidden) int`, pass
`Counter.add`. For `func(*Counter, hidden) int`, pass `(*Counter).add`.
If `add` has a value receiver, Go copies the pointed-to value on each
invocation. A pointer method such as `(*Counter).change` can update the
original counter.

This also works for promoted methods. If `struct Outer { Counter; }`
embeds the counter by value, pass `Outer.add` for a callback of type
`func(Outer, hidden) int`, or `(*Outer).change` to update the embedded
counter through a pointer. If `struct Link { *Counter; }` embeds a pointer,
`Link.change` can update the original counter even when Go passes `Link` by
value. Each invocation selects the embedded field again. A nil embedded
pointer reaches a pointer method unchanged, while calling a value method
through it panics. Private-type inference still requires a signature that
needs no additional non-null checks.

The receiving function can also come from a variable or another call.
In `native.Factory()(makeKeeper().id)`, the factory runs once, before
`makeKeeper()`. If evaluating the receiver reassigns a function variable,
the current call still uses its original value. With `defer` or `go`, both
expressions run when you register the defer or launch the work.

The receiving function can return a private Go type, too. Suppose
`native.Factory()` returns a function of type `func(func(hidden) hidden) hidden`
and `native.Read` accepts a `hidden`. You can pass the result back to Go
without spelling the type:

```ts
const value = native.Factory()(keeper.id)
const first = native.Read(value)

const task = go native.Factory()(keeper.id)
const second = native.Read(await task)
```

An ordinary call also supports multiple private results and variadic
callbacks. A Task can carry one private Go result. The callee, receiver
and arguments are evaluated at launch. A panic in the worker is raised
again at `await`. Wrap a raw multiple-result Go call before launching it.

The Go function itself can be generic. Suppose `lib` exports
`Wrap[T any](value T) receipt[T]` and `Read[T any](r receipt[T]) T`.
You can let Go infer the type argument or supply it explicitly. For a
function with several type parameters, you can also supply just the first
few and let Go infer the rest.

```ts
const task = go lib.Wrap(42)
const value = lib.Read(await task) // 42
const other = go lib.Wrap<int>(7)
const second = lib.Read(await other) // 7
```

**Since v0.4.19.** Suppose `lib.HiddenPair(n)` returns two values of the
same private Go integer type and `lib.Add[T ~int](a, b T) T` adds them.
You can pass both results directly as the entire argument list.

```ts
const total = go lib.Add(lib.HiddenPair(n))
const result = await total
```

`HiddenPair` runs once on the caller before the worker starts. If it
panics, the launch fails immediately. If `Add` panics, `await` raises it.
This also works with variadic functions and partial type arguments when
Go infers the same types at launch.

For a Go signature such as `Record[T ~int](id T, value any) T`, the first
argument determines `T`. The second keeps its dynamic type inside `any`.
Both ordinary arguments and a single call returning multiple values work.

```ts
const record = go lib.Record(lib.HiddenPair(n))
const id = await record
const next = go lib.Record(id, 42)
const saved = await next
```

The same rule applies to `error` and accessible Go method interfaces.
A typed nil pointer stored in an interface keeps its pointer type, so the
interface itself is non-nil. If a conversion needs to name an unexported
interface or Go would infer a different instantiation, use a non-generic
Go wrapper.

**Since v0.4.19.** The receiving Go function and its callback can infer
the same private type. Suppose `lib.Secret(7)` returns an unexported
integer type, `lib.Apply` has signature `Apply[T any](x T, f func(T) T) T`,
and `lib.Twice[T ~int]` doubles its input. The first argument fixes
`T` for both functions. The callback can also be a top-level Kinmokusei
function with fixed type contracts.

```ts
function identity<T>(value: T): T { return value }

const input = lib.Secret(7)
const kept = lib.Apply(input, identity)
const task = go lib.Apply(kept, lib.Twice)
const result = lib.Read(await task) // 14
```

Pass the generic callback directly so it keeps the receiving function's
type context. You can supply a prefix of the type arguments on either
function. This works with variadic callbacks and `defer` too, provided
Go infers the same types when capturing the arguments. If the types
would change, use a callback with a fixed signature or a non-generic Go
wrapper. Generic methods that capture a receiver still need a non-generic
receiving function for private-type inference.

Ordinary `values[index]` remains indexing when `values` is a collection, even if
it shadows a generic function. Constraints are checked when the function is
instantiated.

**Since v0.4.15.** A generic instance method can be stored as a callable after
its type arguments are fixed. Give the arguments directly or let a function
annotation supply them. A pointer receiver in the example shares the original
counter, so both callbacks update its total.

<<< ../snippets/bound-generic-method-values.km{ts}

The stored callbacks print `first 7 5`. The type-qualified expression
`(*Counter).add<int>` takes the counter pointer as its first argument.
The final call prints `8 6`.

## Constraints

`extends comparable` maps to Go's `comparable` constraint:

```ts
function equal<T extends comparable>(left: T, right: T): boolean {
  return left === right;
}
```

Slices, maps, and functions do not satisfy it. Source constraints can also name exact and underlying type sets, for example `constraint Integer = int | ~int64`. Generic constraints such as `constraint Slice<E> = ~E[]` support dependent bounds and inference. Constraint declarations are compile-time contracts, not runtime interface values.

### Source struct terms

::: info Available since v0.4.13
Source structs can be exact constraint terms, including generic instances,
aliases and forward references.
:::

<<< ../snippets/struct-constraints.km{ts}

This prints `7 9`: returning a struct copies its value. `Boxes<E>` also lets
inference recover `E`, preserving nullable and verified-text arguments. The
same bounds work on generic types and method-local type parameters.

A named term matches that type, not every struct with the same fields. Go's
`~` rule also applies: `~Box<int>` is invalid because a named struct does not
name its own underlying type. A different named struct fails the exact bound:

<<< ../snippets-invalid/struct-constraints.km{ts}

Field selection such as `value.value` on an abstract `T extends Boxes<E>` is
not available. Add a method contract when generic code needs to inspect the
value; a concrete `Box<int>` result supports ordinary field access as above.
**Since v0.4.21.** A method-free recursive `comparable` bound can retain built-in
scalars and fixed arrays, pointers, and channels formed from them. In a self-bound
`T extends Choice<T>`, the union `~[1]T | ~[2]int` reduces to `~[2]int`
because `[1]T` would store `T` by value. Unresolved cycles produce a
compile-time error.
[Runnable example](../book/functions-and-generics#constraints)

**Since v0.4.22.** The same reduction can keep a named type with concrete type
arguments, such as `Key<int>`, or an accessible Go type such as `time.Duration`.
An independent method requirement such as `fmt.Stringer` survives alongside the
remaining type terms. A method can also use the constrained type itself as an
argument or return type, as in `same(other: E): boolean` on `Peer<E>` when
`T extends Choice<T>` includes `Peer<T>`.
The same reduction keeps recursive pointer and channel terms such as `~*T`,
`~[2]*T`, and `~GoReceiveChannel<T>`. The referent or element can be a named
generic type, as in `~*Box<T>` or `~GoChannel<Frame<T>>`.
Fixed arrays can also contain elements with finite recursive layouts, such as
`~[2]Node<T>` when `Node<E>` has a field of type `*E`.

### Composing constraints

`constraint Narrow = A & B` restricts a type parameter to types shared by both
source type sets. Use named intermediate constraints to combine unions and
intersections; a single declaration cannot mix `|` and `&`.

Ordinary Go interfaces can add method requirements:
`constraint Printable = ~int & fmt.Stringer`. Generic code can then use both
integer operators and `value.String()`. `constraint Stream = io.Reader & io.Closer`
combines method contracts without restricting the underlying type.

When the intersection has no common type until the type arguments are known,
Kinmokusei can determine the overlap at the call site. Each operand can list
alternatives, and the value passed to the function helps select matching types.

<<< ../snippets/deferred-constraint-inference.km{ts}

This prints `1` and `4`. The first call infers two `int` element types.
The second selects the fixed-array alternative and keeps the type `[2]int`.
If the matching alternatives leave a type argument unresolved, provide it
explicitly. The compiler checks every operand after inference.

A generic function can forward its value under the same named intersection
and infer the forwarded type arguments. Method-free intersections can also
have different names if substitution gives them the same operands and their
source contracts agree. The order of operands and union alternatives can differ.
Here `relayCollection` supplies `E` to `keepCollection` and the compiler infers
`S` from the value.

Inside the generic body, indexing requires a bound that already establishes
a common collection shape. Bounds that have a known match alongside other
possible matches after substitution still require a concrete specialization.

Since v0.4.7, native classes, structs/pointers,
source interface values and distinct types can satisfy these Go method contracts
on source generic declarations. Only compatible public instance methods count;
pointer-only struct methods require a pointer. Generic owner substitution and
dependent method-based inference preserve text and nullability contracts. See
the [manual](../book/functions-and-generics#native-values-with-go-method-contracts)
for an executable example and the remaining boundaries.

### Source interface bounds

::: info Available since v0.4.7
Direct source interface bounds are released in v0.4.7.
:::

A runtime interface can also constrain a generic parameter:

<<< ../snippets/source-interface-constraints.km{ts}

This prints `gold`. The compiler infers `E` from the implementation's method
signature, preserving verified `string` rather than erasing it to `bstring`.
Compatible public instance methods satisfy the bound structurally; an explicit
`implements` declaration is not needed for this generic call. Ordinary class
assignment to a source interface still follows its explicit `implements` rules.

Inherited/generic interfaces, source aliases, generic owners and method-local
parameters retain source signatures. Generic code uses source method names
(`value.read()`), and accessors use property syntax. Native `Result`, multiple
results, variadics and nullable parameter/result contracts remain checked.
Private, static and generic methods do not count; pointer-only struct methods
require a pointer argument. A nullable receiver must be narrowed first.

See the [manual](../book/functions-and-generics#source-interface-bounds) for
the Go-interoperability boundary.

### Composed interface bounds

::: info Available since v0.4.13
Named and method-only anonymous source interfaces can be operands in
`constraint` declarations, alongside type sets, `comparable` and Go interfaces.
:::

<<< ../snippets/source-constraint-composition.km{ts}

This prints `gold 4 true`. `Readable<E>` requires both the source `read()`
contract and comparability. `Tagged<E>` reuses it and adds an anonymous method
contract. The compiler preserves verified text and nullable types while
inferring `E`; generic method bounds and getters/setters work too.

Use `&` for method contracts; a multi-term `|` union cannot contain them.
Repeated methods must agree on their source contracts, including Result
effects. Matching Go storage alone does not make conflicting contracts valid:

<<< ../snippets-invalid/source-constraint-composition.km{ts}

Go operands retain exported Go member names and their interop restrictions.
Source-only argument shapes in raw Go generic method contracts remain rejected,
including after specializing a generic method's owner.

### Anonymous interface bounds

::: info Available since v0.4.7
Source anonymous interface bounds are released in v0.4.7.
:::

Use a method-only anonymous interface when a contract is local to one generic
function, or put it in an alias when several declarations share it:

<<< ../snippets/anonymous-interface-constraints.km{ts}

This prints `gold`. The same structural matching rules apply to named and
anonymous bounds: public non-generic instance methods, exact value/pointer method
sets, invariant signatures, and dependent inference. Verified text, nullable
parameters/results, `Result`, multiple results and variadics remain checked.
Generic class/struct/defined-type parameters and generic method owners can use
these bounds too. Editor completion and argument hints retain source method
names; bound-method references support definition lookup and rename.

An imported Go method can satisfy the bound only if its source-visible signature
matches. For example, Go `String() string` matches `String(): bstring`, not
`String(): string`. v0.4.13 also support these anonymous interfaces
in [composed bounds](#composed-interface-bounds).
Anonymous getter/setter or embedded-interface entries are not part of this form.

## Generic named types

Classes, structs, interfaces, and distinct defined types may declare parameters and must be fully instantiated in type positions:

```ts
struct Box<T> {
  public value: T;
  public function get(): T { return this.value; }
}

const box: Box<int> = Box<int> { value: 42 };
```

Methods can use enclosing type parameters and declare their own. A method-local generic is emitted as a typed Go helper with an explicit receiver; it cannot be virtual, override, or final. Generic class inheritance, ordinary virtual/static members on generic classes, and generic aliases are supported. Use type parameter names distinct from the enclosing class or generic method receiver type.

## Multiple results

Source callables can declare and forward separate results:

<<< ../snippets/multiple-results.km{ts}

This prints `7 true 8`. The sole call argument to `describe` expands into its
two parameters and evaluates `pair` once. A result list is not a tuple or an
array, and cannot be stored as one value. The same signatures work in methods,
arrows, interfaces and function types.

Direct Go results use the same local binding and reassignment forms:

```ts
const [value, err] = strconv.Atoi(text);
let [next, nextErr] = strconv.Atoi(other);
[next, nextErr] = strconv.Atoi(replacement);
```

No result, including `error`, is silently discarded. Use `_` explicitly when a position is intentionally ignored.

## Runnable recipes

- [Generic functions and structs](../examples/generics)
- [Variadics and slice spread](../examples/variadics)
- [Parse input with Result](../examples/result-parsing)
- [Interface polymorphism](../examples/polymorphism)

---
title: Coming from Go
description: Map Go values, packages, errors, concurrency, and public APIs to Kinmokusei source.
---

# Coming from Go

Kinmokusei aims to preserve Go behavior where the two languages share a construct. The compiler adds higher-level source forms, but generated Go remains a first-class artifact and direct package interoperability stays explicit.

## Concept map

| Go | Kinmokusei |
| --- | --- |
| `bool` | `boolean` |
| Runtime Go `string` | Raw `bstring`; checked `string(raw)` gives `Result<string>` (since v0.4.6) |
| `[]T`, `[N]T`, `map[K]V` | `T[]`, `[N]T`, `Map<K, V>` |
| Named value type | `struct` or `type Name = distinct T` |
| Pointer-backed object pattern | `class` |
| `(T, error)` | direct Go multiple result or `Result<T>` return effect |
| Package import | `import go alias from "path"` or `import go { Name as LocalName } from "path"` |
| Goroutine statement | `go call();` |
| Managed result goroutine | `const task = go call()` plus `await` or `detach` |
| `go:generate`-style artifact | explicit `keika emit-go` |

## Values preserve Go rules

Fixed arrays and native structs copy on assignment, argument passing, and return. Slices alias backing storage; maps and channels are reference-bearing values; classes are pointer-backed references with identity. Named imported Go types keep package identity and do not collapse to their underlying scalar or collection.

For collections, a single `for-of` binding selects the value. Use `[index, _]` for the equivalent of Go's index-only array loop, including its constant-length evaluation rule.

```ts
for (const value of values) { consume(value); }
for (const [index, value] of values) { consumeAt(index, value); }
for (const [index, _] of values) { visit(index); }
```

## Go packages stay Go packages

```ts
import go http from "net/http";
import go time from "time";

const timeout: time.Duration = time.Second * 5;
let client: http.Client = http.Client { Timeout: timeout };
```

The compiler loads export data from the selected toolchain and preserves named types, aliases, fields, tags, pointers, interfaces, methods, multiple results, variadics, generics, channels, and constraints. It does not translate Go source into Kinmokusei syntax or wrap calls in reflection proxies.

Named imports with `as` supply file-local symbol names without copying Go
package variables or changing type identity. Manifest `[imports]` aliases only
shorten Kinmokusei source-package paths; they never rewrite `import go` paths.
See [local import aliases](../book/modules-and-imports#local-import-aliases).

Since v0.4.6, Kinmokusei intentionally distinguishes verified UTF-8 `string`
from Go-compatible arbitrary-byte `bstring`. Shared Go string collections and
callbacks use the raw type; explicit decoding validates text without replacing
invalid bytes. Both types keep Go storage, but text slicing checks UTF-8
boundaries. See [text at the Go boundary](../guide/go-interop#text-at-the-go-boundary)
and [migration notes](../project/releases#migrating-from-v045).

## Errors have explicit bridges

Raw Go multiple results remain available:

```ts
const [value, err] = strconv.Atoi(text);
```

Within a function returning `Result<int>`, postfix `?` explicitly checks and propagates the same Go error:

```ts
const value = strconv.Atoi(text)?;
return ok(value);
```

No implicit conversion turns an arbitrary `(T, error)` into a wrapper. Typed exceptions are a separate source-level mechanism with an explicit structural marker; ordinary panics continue unwinding after `finally`.

## Classes add explicit reference OOP

Classes provide constructors, visibility, interfaces, abstract members,
getter/setter properties, static methods/fields/constants, and optional single
inheritance with `virtual`, `override`, `final`, and `super`. Typed decorators
provide checked registration and construction/invocation adapters for external
libraries. Generated APIs use Go structs, methods, interfaces and package-level
helpers. Native `struct` remains available when Go value behavior is the desired
contract; see [classes and interfaces](../book/structs-classes-interfaces).

## Generated Go is part of the product

`keika emit-go` writes deterministic, `gofmt`-formatted source that builds without Kinmokusei or a compiler runtime. Public generated APIs are tested from ordinary external Go packages. For performance-sensitive or not-yet-expressible boundaries, handwritten Go can live beside generated packages.

## When ordinary Go is the better source language

Use Go directly when the code is primarily low-level runtime work, depends heavily on syntax Kinmokusei does not implement, or benefits more from Go's native tooling than from Kinmokusei's class/null/result abstractions. The boundary is designed to support that choice rather than hide it.

Continue with [Go interoperability](../guide/go-interop) and [Generated Go](../guide/generated-go).

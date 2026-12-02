---
title: Inspect a Go interface with a type switch
description: Match individual or grouped Go types and handle nil with case-local bindings.
---

# Inspect a Go interface with a type switch

Type switches dispatch on the dynamic type of a Go interface value. A case can
bind one specific type or share a body across several alternatives.

## Source

<<< ../snippets/type-switch.km{ts}

## Run

```sh
keika check type-switch.km
keika run type-switch.km
```

Expected output:

```text
string:5
buffer:6
nil
true
false
```

## Contract demonstrated

- The switch subject evaluates once.
- `case const name as Type` creates a case-local typed binding.
- `case const name as A, B, nil` shares a body while keeping the subject's interface type.
- A `nil` interface case is distinct from `default`.
- Types must be possible implementations of the subject interface.
- Duplicate types, duplicate `nil`, and duplicate `default` are rejected.
- Type switches never use `fallthrough`.

Use `let` instead of `const` when the narrowed binding itself must be reassigned, or `_` when only the dynamic-type match matters.

For one assertion outside a switch, use `const [reader, ok] = value as? *strings.Reader;`. Use `as!` only when assertion failure should panic.

See [Go interoperability](../guide/go-interop) and [Language syntax](../reference/language#control-flow).

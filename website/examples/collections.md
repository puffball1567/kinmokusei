---
title: Work with collections
description: Use slices, fixed arrays, shared array views, maps, range, allocation, copy, clear, minimum, and maximum.
---

# Work with collections

This recipe follows storage through a slice, an independent fixed-array copy, a pointer view, an allocated destination slice, and a map. It also exercises the collection built-ins that mutate or inspect those values.

## Append and copy byte literals

**Since v0.4.19.** A `byte[]` destination gives the source literal its
element type. Here `append` builds a three-byte packet. `copy` replaces
the first byte and returns the number of bytes written. Spreading `nil`
leaves the packet unchanged.

<<< ../snippets/slice-literal-inputs.km{ts}

The program prints `1 3 42 255`. You can also use `[]` when the source
has no elements. See [slice operations](../reference/built-ins#slice-operations)
for the rules on existing slices.

## Initialize named arrays and slices

**Since v0.4.19.** The return type of `header` gives `[0, 255]` its type,
`Packet`. The annotation on `bytes` makes `[1, 2]` a `Buffer`. The slice
passed to `append` determines the type of the new packet.

<<< ../snippets/named-collection-literals.km{ts}

The program prints `0 42 7 4`. Changing `copied` leaves the original array
intact. Changing `shared` updates the first byte of both slice views.
See [inference and expected types](../reference/types#inference-and-expected-types).

## Store classes and interfaces in named collections

**Since v0.4.19.** A `List<Reader>` can hold any class that implements
`Reader`. The generic function `first` infers `Reader` from the list.

<<< ../snippets/reference-collections.km{ts}

The program prints `visits 3`. The list still refers to the same counter
after its value changes. A class key uses instance identity, so the label
is still available. A new `Counter(3)` would be a different key.

## Initialize a map with entries

**Since v0.4.19.** An annotation such as `scores: Scores` makes `{alice: 10}`
a map literal. You can also write the type immediately before the braces,
as in `Map<string, int>{"early-bird": 5}`.

<<< ../snippets/map-literals.km{ts}

The program prints `30 36 5`. Each entry in `rounds` expects a `Scores`
map, so the second round needs no additional type annotation.

The brackets in `[player]` read the variable and use its value, `"alice"`,
as the key. Writing `player: 10` would create an entry for the string
`"player"`. A bracketed expression can also call a function or construct
a fixed array. For a `Map<[2]int, string>`, write `{[[4, 9]]: "start"}`.
See [map literals](../reference/types#map-literals) for key types and
duplicate checks.

## Use a coordinate as a map key

**Since v0.4.19.** A fixed array can group two coordinates into one key.
In `counts[[4, 9]]` the outer brackets select a map entry and the inner
brackets construct the `[2]byte` key. Each lookup compares both coordinates
by value.

<<< ../snippets/map-array-keys.km{ts}

The program prints `4 true 0`. The checked lookup saves the count and
presence flag before `delete` removes the entry.

## Generic indexing and slicing

Since v0.4.1, a common underlying collection shape
allows direct indexing and slicing inside generic functions. Returning a slice
of `S` retains `S`, including named slice types; writing through that slice
updates the original backing array. A full slice can restrict its capacity:

<<< ../snippets/generic-index-slice.km{ts}

The same rules cover fixed arrays, array pointers, strings, and map indexing
with an optional presence result. Arrays retain value-copy semantics; array
pointers share their array. Class/interface elements retain their source types
and required null checks. A map slot is writable but not addressable, and a
string byte cannot be assigned:

<<< ../snippets-invalid/generic-string-index-write.km{ts}

Indexing also accepts unions of arrays (including different lengths), slices,
and array pointers with identical element types. String/byte-slice unions
support read-only byte indexing and two-index slicing that retains the input
type. Array/slice unions cannot be sliced under the Go 1.23 baseline:

<<< ../snippets/mixed-generic-collections.km{ts}

A constraint containing strings cannot support writes or three-index slicing:

<<< ../snippets-invalid/mixed-text-full-slice.km{ts}

Dynamic index/slice bounds retain Go panics; constant bounds are checked against
every array alternative. Unrepresentable numeric map keys and mismatched nullable
element contracts are checked before emission. Specify generic arguments where
the mixed constraint cannot infer the element type.

## Project tree

```text
collections/
└── main.km
```

## Source

<<< ../snippets/collections.km{ts}

## Run

```sh
keika check main.km
keika run main.km
```

Expected output:

```text
5 5 4 40 3 40 0 34 true false 2 8
hello 5
```

## What happens

1. `values` is inferred as an `int[]` slice.
2. `append(values, suffix...)` expands one compatible slice and returns the result; it does not silently reassign `values`.
3. `copyArray[[3]int](values)` creates an independent fixed-array value.
4. `viewArray[[3]int](values)` creates a pointer view. Writing `(*viewed)[1]` therefore changes `values[1]`, while `fixed[1]` remains `4`.
5. `makeSlice[int](3, 5)` separates length from capacity. `copy` reports three copied elements.
6. `clear(destination)` zeroes its elements without changing its length or capacity.
7. `copy(encoded, "hello")` copies five raw string bytes into a `byte[]` and reports the copied count.
8. Range binds each slice value and evaluates the source once.
9. `[score, present]` exposes Go's comma-ok map lookup; `delete` makes the temporary key absent again.
10. `min` and `max` inspect compatible ordered values without changing their type.

Missing and nil maps return the value type's zero value plus `false`. Map iteration order is unspecified; this example never depends on it.

v0.4.12 builds preserve absence for non-null reference elements. A
`Map<int, User>` read has type `User | null`, while writing still requires a
`User`. Choose a fallback with `??` or check a snapshot against null. For an
unsafe struct/array or an unconstrained generic element, use `[value, ok]`:

<<< ../snippets/map-absence.km{ts}

This prints `guest`, `7`, and `fallback`. The checked generic helper returns
its fallback on a missing key, and only reads the payload after `ok` succeeds.
Safe-zero scalar/container values keep Go's ordinary zero behavior. When using
a constrained map, every alternative must agree on key/value types and source
nullability. See [zero values and absence](../reference/types#zero-values-and-absence).

Both array-conversion forms panic if the source is shorter than `N`. The view also carries ordinary pointer aliasing: keep it only while shared mutation is intentional and the backing storage remains valid.

## Generic clearing and deletion

Since v0.4.0, `clear` accepts a type parameter whose possible types
are all slices or maps. `delete` requires map types with the same key type, but
their value types may differ. Both are available in generic class methods too.

<<< ../snippets/generic-collection-mutation.km{ts}

Expected output:

```text
[1 0 0 4] 2 3
0 0
```

Clearing a slice changes its shared backing elements without changing length or
capacity; elements beyond its length remain untouched. Clearing a map removes
every entry, including NaN keys. Nil maps/slices are safe. Deletion checks the
key's type, source nullability and numeric constant range at compile time.

v0.4.12 builds require safe zero values for cleared slice elements, including
every slice alternative in a generic bound. Map alternatives can always be
cleared: removal does not create a zero payload. Clearing a non-null class slice
is rejected:

<<< ../snippets-invalid/clear-non-null-slice.km{ts}

## Non-null elements and initialization

Use nullable elements for initially empty slots, or append initialized values to
an empty reserved slice. This works with arbitrary generic element types:

<<< ../snippets/initialized-slices.km{ts}

This prints `2 Aki`, `3 true`, and `1 2`. `filled` copies its supplied value;
for a class, both slots refer to the same supplied instance. Construct inside
the loop when each slot needs a separate instance.

`makeSlice<User>(count)` with a nonzero or unknown length is rejected. A
nullable element or a finite bound containing only safe-zero types permits
zero initialization; the generic allocation example uses a numeric bound.
Reslicing a non-null element slice past its current length panics, even when
capacity is available. The same rule covers structs/arrays containing non-null
references and unconstrained generic elements. Ordinary bounds checks still use
Go's integer and panic behavior. Nullable-element slices can extend to capacity.

## Generic append and copy

Since v0.4.0, a slice constraint also supports `append` and `copy`.
`append` returns the destination's original type, including a named slice type.
`copy` returns the number of elements copied and preserves the destination's
length. Both work inside generic classes and methods.

<<< ../snippets/generic-slice-builtins.km{ts}

Expected output:

```text
1 3 [1 2 3]
2 [1 2]
12
```

Source and destination elements must match for copying or spread-append, including
their nullability and generic arguments. Adding one derived-class value to a
base-class slice is allowed and preserves virtual dispatch; copying a whole
derived-class slice into a base-class slice is not. A byte-slice constraint also
supports appending or copying bytes from a string-constrained source.

See [Types and data](../guide/types-and-data) and [Type-system reference](../reference/types).

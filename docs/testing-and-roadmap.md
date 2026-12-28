# Testing policy and roadmap

## Testing is part of the specification

Kinmokusei is developed with generated code and AI-assisted implementation, so automated tests are a required correctness boundary, not a final cleanup task. A feature is incomplete until its accepted behavior, rejected behavior, generated form, and runtime behavior are covered at the appropriate layers.

Every new feature should consider these axes:

| Axis | Examples |
|---|---|
| Normal | minimum case, ordinary case, feature combinations |
| Boundary | empty, zero, one, fixed-width limits, large input, nil |
| Failure | syntax, type, generated validation, runtime panic, external failure |
| State | initial, active, completed, cancelled, closed |
| Concurrency | isolated, simultaneous, reversed ordering, race, timeout |
| Public boundary | Kinmokusei API, generated Go, HTTP, C ABI |

Expected results must be explicit enough for a reviewer to validate independently. A generated test list is not itself a specification.

## Independent Go differential oracle

For every accepted feature that has a direct Go semantic equivalent, the
runtime oracle is an independently handwritten Go implementation. The expected
side must not call generated functions, construct generated classes, reuse
generated types, or derive expected values by inspecting generated output.
Generated-source assertions remain useful structural checks, but they are not
runtime oracles.

Compiler differential tests place the handwritten implementation in a separate
Go package and reject imports from the generated module. Each matrix compares
all relevant observable behavior: returned values and errors, mutation and
side-effect order/count, copy versus alias behavior, reference identity,
nil/null behavior, panic presence, and channel/concurrency results. When Go
semantics intentionally permit more than one result, such as a `select` with
multiple ready cases, compare the independently defined outcome set or
invariant instead of requiring two nondeterministic executions to make the same
choice.

Language-specific rejection diagnostics have no executable Go equivalent;
those remain explicit source/diagnostic matrices. Hard-coded constants may
supplement a differential test for readability, but do not replace the
independent Go oracle when an equivalent Go program exists.

The handwritten Go reference expresses the specified Kinmokusei semantics,
not merely the shortest visually similar Go syntax. If a Go compiler intrinsic
has toolchain-dependent operand evaluation, the reference must store operands
in the specified order before invoking it. This remains independent because it
is authored from the language rule and never copied from or linked to generated
output.

## Bounded test parallelism

Independent compiler differential fixtures opt into `t.Parallel()` at the start
of the top-level test, before compilation or temporary-file creation. Each owns
its files through `t.TempDir()` and creates its own compiler/type-checker state.
Tests that change process-wide environment variables with `t.Setenv()` remain
sequential; do not mark them or their parents parallel. Keep other shared-state
fixtures sequential until their isolation has been checked.

The compiler test binary caps its default parallel-test count at four (or the
Go test default when lower). An explicit `-parallel` flag takes precedence.
Nested differential `go test` commands default to `-p=2`, independently limiting
package builds inside each fixture; a fixture's explicit `-p` flag is preserved.
These limits are per compiler test binary, not a machine-wide process budget.
Other package test binaries can still run concurrently under `go test -p`.
Differential subprocesses inherit `GOCACHE`, falling back to Go's normal shared
build cache when it is unset, rather than creating a cold cache per fixture.
Generated sources and reference modules remain in each test's private directory.

Use uncached runs when comparing scheduling choices:

```sh
go test ./internal/compiler -count=1 -parallel=1
go test ./internal/compiler -count=1 -parallel=4
KINMOKUSEI_DIFFERENTIAL_RACE=1 go test -race ./internal/compiler -count=1 -shuffle=on
```

The race environment variable enables the detector in generated/reference
subprocesses as well as the outer compiler test binary's `-race` flag. Choose
parallelism based on measured CPU and memory use; nested toolchain processes
mean that a larger count is not necessarily faster.

## Go-equivalent contract coverage

The compiler maintains an explicit registry of every implemented, accepted
runtime contract that has a direct Go equivalent. Coverage is complete only
when each registered contract is connected to an isolated handwritten-Go
differential scenario. The current registry covers 118 of 118 contract groups
(100%), including core language behavior, collections, nullability, results,
control flow, concurrency, standard/external Go interop, locked targets, CGO,
unsafe operations, string conversion, native generic functions, classes, structs, and interfaces,
native defined types and aliases including distinct native-struct definitions, source-declared and standard/external Go type-set
constraints, stable generic struct/class JSON, integer, string and data enums, the HTTP/JSON
dogfood application, the bounded fetch adapter, integer and iterator ranges,
type-parameter conversions, and generic interface inheritance. This measures the implemented surface, not all Go or
OOP features. The [v0.5 implementation audit](language-remaining-work.md#go-compatibility-areas)
tracks implemented and remaining scope for each compatibility area.

An automated gate discovers every differential scenario in the compiler tests,
requires it to be classified in the registry, rejects a registered scenario
without a test, and rejects direct generated `go test` runners outside the
isolating harness. The harness requires the comparison test to import the
separate reference package and rejects any reference package import from the
generated module. Existing locked modules, build tags, target environments,
CGO, and offline module graphs use the same isolation rule.

This 100% figure is contract coverage for the implemented Go-equivalent runtime
surface, not line coverage and not a claim that all future Go or Kinmokusei
features exist. Language-specific rejection diagnostics, CLI/LSP behavior, C
ABI behavior, and other intentionally non-equivalent boundaries retain their
own matrices. Adding an accepted runtime feature requires adding its contract,
independent reference, normal/boundary/failure cases, and observable-behavior
comparisons in the same change; otherwise the feature is incomplete.

The race gate runs every race-capable differential module. A deliberately
locked `CGO_ENABLED=0` target cannot use Go's race runtime and therefore keeps
its ordinary differential execution while the outer compiler test remains
race-enabled. Likewise, the documented `unsafe.Slice(nil, nonzero)` and
`unsafe.String(nil, nonzero)` panic cases run in the normal and compatibility
toolchain matrices because race/checkptr converts them from recoverable panics
into unrecoverable process failures; the rest of the unsafe matrix remains
race-enabled.

## Test layers

### Go upstream regression cases

The [generics](../internal/compiler/upstream_go_generics_test.go),
[callback inference](../internal/compiler/upstream_go_callbacks_test.go),
[generic Task inputs](../internal/compiler/upstream_go_task_tuple_test.go),
[Task interface arguments](../internal/compiler/upstream_go_task_interface_test.go),
[built-ins](../internal/compiler/upstream_go_builtins_test.go),
[slice inputs](../internal/compiler/upstream_go_collection_inputs_test.go),
[map keys](../internal/compiler/upstream_go_map_keys_test.go),
[generic object fields](../internal/compiler/upstream_go_generic_records_test.go),
[generic collection shapes](../internal/compiler/upstream_go_generic_collection_shapes_test.go),
[generic literal inference](../internal/compiler/upstream_go_generic_literal_context_test.go),
[computed map keys](../internal/compiler/upstream_go_computed_map_keys_test.go),
[map literals](../internal/compiler/upstream_go_map_literals_test.go),
[named reference collections](../internal/compiler/upstream_go_reference_collections_test.go),
[named collection literals](../internal/compiler/upstream_go_named_literals_test.go),
[complex numbers](../internal/compiler/upstream_go_complex_test.go),
[conversions to type parameters](../internal/compiler/upstream_go_parameter_conversions_test.go),
[nonconstant conversions](../internal/compiler/upstream_go_conversion_requirements_test.go),
[tagged and unsafe Go conversions](../internal/compiler/upstream_go_conversion_imports_test.go),
[assignability requirements](../internal/compiler/upstream_go_assignability_requirements_test.go),
[integer enum constants](../internal/compiler/upstream_go_enum_constants_test.go),
[shifts](../internal/compiler/upstream_go_shifts_test.go),
[collections](../internal/compiler/upstream_go_collections_test.go),
[channels](../internal/compiler/upstream_go_channels_test.go),
[method sets](../internal/compiler/upstream_go_methodsets_test.go),
[equality](../internal/compiler/upstream_go_equality_test.go),
[comparison requirements](../internal/compiler/upstream_go_comparison_requirements_test.go),
[range](../internal/compiler/upstream_go_range_test.go),
[switches](../internal/compiler/upstream_go_switch_test.go),
[terminating statements](../internal/compiler/upstream_go_termination_test.go),
[labels and jumps](../internal/compiler/upstream_go_labels_test.go),
[type switches and scoped writes](../internal/compiler/upstream_go_type_switch_test.go), and
[assignments and calls](../internal/compiler/upstream_go_assignments_test.go) matrices exercise
selected Go 1.23.12 regressions in independently written Go and Kinmokusei
programs. Each pair must agree on acceptance or rejection. Accepted Kinmokusei
inputs also pass generated Go validation. Each rejection checks the marked
source line and the reason for the rejection in both implementations.

| Go upstream file | Cases | Kinmokusei behavior exercised |
|---|---:|---|
| [functions.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/examples/functions.go) | 34 | Channel direction in direct arguments and nested callback signatures, nil slices, defined slices, variadic inference and constant overflow |
| [issue59958.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/fixedbugs/issue59958.go) | 13 | Partial callback instantiation, type arguments inferred from results, unused type parameters, deferred and concurrent calls |
| [issue60747.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/fixedbugs/issue60747.go) | 6 | Consistent input and result types for assigned and returned generic function values, including defined types |
| [issue59956.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/fixedbugs/issue59956.go) | 7 | Independent callback instantiation, typed variadic arguments before and after generic callbacks, explicit empty calls, missing or conflicting type information |
| [issue50426.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/fixedbugs/issue50426.go) | 6 | Constraint inference before untyped constant defaulting, named slice identity, exact dependent result types, incompatible element types |
| [issue60562.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/fixedbugs/issue60562.go) | 2 | Transparent aliases and distinct types in inferred callback signatures |
| [typeinference.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/check/typeinference.go) | 90 | Explicit generic defined-type arity, dependent constraints and literal inference from arguments, collection entries and object fields |
| [comparable.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/spec/comparable.go) | 15 | Defined scalars, pointers to slices, noncomparable collections, explicit and inferred type arguments, and interface type arguments |
| [comparisons.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/spec/comparisons.go) | 75 | Equality and order, mixed type sets, typed and untyped operands, target range checks, nil comparison, nested structural fields, and untyped results in boolean destinations |
| [assignability.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/spec/assignability.go) | 68 | Named and unnamed types, bounded source and target types, channel direction and element identity, interface method bounds, nil eligibility, and constant representability |
| [conversions.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/spec/conversions.go) | 78 | Constant representability, named records and pointers, numeric type sets, text and slices, slice-to-array conversion, and opt-in unsafe pointer conversions |
| [builtins0.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/check/builtins0.go) | 163 | Contextual delete keys, nil spread, contextual slice literals including `append` and `copy` with private element types, complex construction and projection, typed and untyped components, built-in arity, named types, spread, multiple-result forwarding, constant and runtime lengths, collection mutation, capacity, and ordered operands |
| [const1.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/check/const1.go) | 22 | Typed Go constants compared with integer enum members, exact numeric expressions, explicit conversions, rounding and representability |
| [shifts.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/check/shifts.go) | 74 | Constant operands, signed shift counts, contextual types including private Go Task and defer parameters, width overflow, and rejection of floating runtime shifts |
| [expr3.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/check/expr3.go) | 382 | Computed keys, map literals with private Go types, duplicate keys, named class and interface collections, fixed-array arguments, assignments and map keys, ordinary and variadic slice arguments with nested private collections, interface arguments, generic Task and defer assignment conversions, multiple results and explicit type arguments, array and pointer indexing, raw string byte offsets, array addressability, slice type identity, indexed writes and static bounds |
| [stmt0.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/check/stmt0.go) | 386 | Type switch scopes and case identity, bound defaults, write-only headers, switch operands, duplicate constants, labeled fallthrough, array, pointer, slice and string range bindings, map-slot assignment, stores through map pointer payloads, direct and promoted field stores, addressability, typed keys and values, contextual comma-ok status, checked channel receives, direction checks, channel range, select cases and single or paired receive stores, multiple assignment to names, fields, indices and pointers, return and argument forwarding, and `go`/`defer` call and argument context rules |
| [stmt1.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/check/stmt1.go) | 64 | Final statements, conditional returns, loops, nested breaks, switch fallthrough, type switches and select |
| [gotos.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/check/gotos.go) | 18 | Forward, backward and outward jumps, block-end targets, skipped declarations and illegal block entry |
| [labels.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/check/labels.go) | 18 | Blank, missing and unused labels, stacked labels, enclosing targets for break and continue |
| [methodsets.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/check/methodsets.go) | 31 | Bound and explicit receivers, pointer method addressability, method promotion through value and pointer embeddings, and interface constraints |
| [range_int.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/spec/range_int.go) | 21 | Integer bounds, default and defined types, overflow and binding count |
| [range.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/spec/range.go) | 21 | Iterator signatures, named callbacks, zero to two yielded values and binding types |
| [expr2.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/check/expr2.go) | 34 | Array, record, pointer, interface, and channel comparison, named type identity, and nil-only comparison |
| [typeAliases1.8.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/spec/typeAliases1.8.go) | 12 | Ordinary alias identity, distinct types, collection keys, channel direction, composite literals, and aliases of concrete generic instances |
| [cycles5a.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/check/cycles5a.go) | 12 | Recursive declarations with aliases through pointers, arrays, slices, maps, channels, and functions, forward and reverse ordering, invalid map keys, and rejection of alias-only or by-value cycles |
| [typeAliases1.23b.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/spec/typeAliases1.23b.go) | 21 | Generic alias arity, bound implication, argument permutations, nested aliases, inference, and identity |
| [expr1.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/check/expr1.go) | 38 | Binary arithmetic and bitwise operand representability, defined numeric identity, generic bounds, constant zero diagnostics, and runtime divisors and shift counts |
| [issues1.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/check/issues1.go) | 17 | Pointer-constrained reads, writes and address-taking, dependent and exact bounds, and rejection of nonpointer or differing pointee alternatives |
| [expr0.go](https://github.com/golang/go/blob/go1.23.12/src/internal/types/testdata/check/expr0.go) | 5 | Invalid concrete dereferences, address-taking and pointer writes |

The matrices contain 1,733 pairs, with 1,018 accepted and 715 rejected.
Each pair checks one type-checking decision. The runtime comparisons below
count input combinations separately.

### Go deferred and concurrent call argument requirements

The [call matrix](../internal/compiler/upstream_go_call_capture_test.go)
checks boolean argument context in direct `go`, structured tasks, and
`defer`, including calls registered inside exception blocks. The
[runtime comparison](../internal/compiler/upstream_go_call_capture_runtime_test.go)
covers eager argument evaluation, deferred call order, variadic arguments,
contextual map keys, and defined boolean types private to a Go package.
The [private Go interface matrices and runtime comparison](../internal/compiler/upstream_go_task_private_interfaces_test.go)
check assignment and inline slice expansion in Tasks, ordinary calls,
`go` statements, and `defer`. The cases cover typed nil, empty and nil
slices, contextual callbacks, multiple results, and private types inferred
from fixed arguments.
The runtime comparison exercises 261 values each for Tasks and ordinary
calls, plus 80 evaluation order and panic cases across the four call forms.
Deferred calls are checked for reverse registration order and direct
`recover()`, including registrations inside `try/finally`.
The [private Go slice value matrix and runtime comparison](../internal/compiler/upstream_go_private_variadic_values_test.go)
cover numeric constants and shifts, pointers, named function values,
structs, aliases, and generic types inferred from a spread literal. Fixed
slice parameters also cover private named slices, pointer elements, generic
calls, and slice literals used with `append`. The runtime comparison exercises
1,044 value combinations and 220 evaluation order and panic cases, including
fixed arrays of slices and slices of fixed arrays.
The [generic defer interface matrix and runtime comparison](../internal/compiler/upstream_go_generic_defer_interfaces_test.go)
check concrete values assigned to named or anonymous Go interfaces, typed nil,
variadic arguments and spread, callback inference, and private integer shift
context. The runtime comparison exercises 44 combinations, including unwinding
after a negative shift during registration.
The [capture assignment comparison](../internal/compiler/upstream_go_capture_assignments_test.go)
checks 67 inputs across Task and defer execution. It compares array copies,
shared slice and map storage, channel direction, variadic slice arguments,
and single evaluation of a forwarded call.
The [private parameter matrix and runtime comparison](../internal/compiler/upstream_go_defer_parameter_context_test.go)
exercise 48 inputs in both plain defers and defers registered inside exception
blocks. Generic callbacks retain private integer context, variadic interface
inputs preserve typed nil, and a negative shift prevents registration.
The [private defer type-argument comparison](../internal/compiler/upstream_go_defer_private_inference_test.go)
covers inference when both a type argument and an interface parameter are
unexported. It checks 40 runtime inputs across argument capture, variadic
packing, callback invocation, and recovery from a panic during registration.
The [deferred shift comparison](../internal/compiler/upstream_go_defer_shift_captures_test.go)
checks 195 runtime cases across signed, unsigned, public-width and boxed
shifts. A private type can come from an earlier or later argument. An interface
receives the shifted value with Go's concrete type, including the default
`int` and `rune` types. The comparison checks single evaluation, left-to-right
evaluation order, and that a negative shift skips later arguments while
earlier defers still run.

### Go comma-ok status requirements

The [status type matrix](../internal/compiler/upstream_go_checked_status_test.go)
checks direct assignment to defined boolean types, defaults for inferred
bindings, and rejection of incompatible destinations. The
[runtime comparison](../internal/compiler/upstream_go_checked_status_runtime_test.go)
covers map hits and misses, open and closed channels, selected and default
cases, assertions including typed nil, setters, generic destinations, and
writes to an unexported defined boolean type through a public Go field.

### Go multiple assignment requirements

The [type-check matrix](../internal/compiler/upstream_go_multiple_targets_test.go)
covers writable fields, indices and dereferences, rejected destinations,
result arity, and typed map keys. The
[runtime comparison](../internal/compiler/upstream_go_multiple_targets_runtime_test.go)
checks target and producer evaluation, overwritten indices and slice
descriptors, left-to-right writes, bounds and nil panic timing, checked
receives and lookups, and constructor and setter behavior.

### Go select receive assignment requirements

The [channel matrix](../internal/compiler/upstream_go_channels_test.go)
checks single and paired receive assignment targets, including implicit and
explicit field selectors, indexed fields, array pointers and contextual map
keys. The [single receive comparison](../internal/compiler/upstream_go_single_select_store_runtime_test.go)
covers selection before target evaluation, closed channels, nested bounds and
nil panics, and a changed inner slice. The
[paired receive comparison](../internal/compiler/upstream_go_paired_select_store_runtime_test.go)
covers partial writes, retained array storage, setter calls, non-null
validation, and Go import aliases in targets and bodies.

### Go field assignment requirements

The [field assignment matrix](../internal/compiler/upstream_go_field_assignment_test.go)
covers addressability, defined field types, generic receivers and embedded Go
structs. The [runtime comparison](../internal/compiler/upstream_go_field_assignment_runtime_test.go)
observes receiver and RHS evaluation, updates through explicit or promoted
selectors, nil and bounds panic timing, and writes when the RHS replaces an
embedded pointer.

### Go indexed assignment requirements

The [indexed assignment matrix](../internal/compiler/upstream_go_indexed_assignment_test.go)
checks target addressability, static bounds, typed index contexts and map keys.
The [runtime matrix](../internal/compiler/upstream_go_indexed_assignment_runtime_test.go)
compares nested slices and arrays, array pointers, nil maps, generic bounds,
RHS failure priority, and source-ordered index evaluation with independent Go.

### Go pointer indirection requirements

The [pointer matrix](../internal/compiler/upstream_go_pointer_indirection_test.go)
checks plain and named pointers, aliases, pointee identity, and inferred
dependent bounds. The [runtime comparison](../internal/compiler/upstream_go_pointer_indirection_runtime_test.go)
checks shared mutation and copied values, an imported Go pointer constraint,
single evaluation, and the timing of nil-pointer panics. The
[source contract cases](../internal/sema/pointer_indirection_test.go) verify
nullable and verified text pointees and callback `Result` contracts.

### Go arithmetic requirements

The [arithmetic matrix](../internal/compiler/upstream_go_arithmetic_test.go)
checks constant operands on both sides, named numeric types, and
representability across constraint alternatives.
The [runtime comparison](../internal/compiler/upstream_go_arithmetic_runtime_test.go)
checks all 256 inputs for signed and unsigned 8-bit arithmetic, generic
instances at two widths, floating-point division by zero, and evaluation before
integer division and shift panics. The
[target-size tests](../internal/sema/target_numeric_test.go) compare machine-width
arithmetic and bitwise updates with Go on 32-bit and 64-bit targets.

### Go alias requirements

The [alias matrices](../internal/compiler/upstream_go_alias_requirements_test.go)
check alias identity and finite recursion. The generic alias matrix and the
[Go package interop fixture](../internal/compiler/imported_generic_alias_requirements_test.go)
use Go 1.24 or later, when Go generic aliases became stable. The interop
fixture also compares method calls and shared mutation with handwritten Go.
The [recursive alias fixture](../internal/compiler/recursive_alias_test.go)
runs on Go 1.23 and later. It compares pointer identity, shared slice mutation,
and function dispatch. Kinmokusei expands source generic aliases in emitted Go.

### Go comparison requirements

The [comparison rule matrix](../internal/compiler/upstream_go_comparison_requirements_test.go)
covers Go 1.23 equality, ordering, and satisfaction of `comparable` bounds.
The [runtime comparisons](../internal/compiler/upstream_go_comparison_requirements_runtime_test.go)
check values and recovered panics.

| Requirement | Source checks | Runtime comparisons |
|---|---|---|
| Ordered types | Integer, float, and string terms, mixed ordered bounds, and invalid boolean or complex ordering | All six comparison operators on integer, text, and floating-point values, including NaN and signed zero |
| Constant operands | Range and rounding on both sides of a comparison, representability across the entire bound, and boxing to an interface | Byte endpoints, shifted operands and negative-shift panics, float32 rounding, and wide unsigned constants |
| Composite types | Arrays, structural fields, and comparable pointers, including fields or elements that prevent value comparison | Field comparison order, single evaluation of operands, and early exit before an uncomparable dynamic field |
| Comparison results | The [result type matrix](../internal/compiler/upstream_go_comparison_results_test.go) covers defined boolean destinations, generic inference, and ordinary defaulting | The [result comparison](../internal/compiler/upstream_go_comparison_results_runtime_test.go) checks captured arguments, keys, fields, return values, short-circuiting, and floating-point edge cases |
| Nil and channel direction | Compatible channel directions, incompatible channel type sets, and nil comparisons with constrained pointers, slices and maps | The [existing equality comparisons](../internal/compiler/upstream_go_equality_runtime_test.go) cover nil interface and typed-nil cases |
| Comparable type arguments | Interface arguments, comparable parameter forwarding, and rejection of slices, maps, and unconstrained parameters | Generic equality over interface values, including conflicting dynamic types and panics for matching noncomparable dynamic types |

The [target-width tests](../internal/sema/target_numeric_test.go) also check
integer comparison diagnostics on 386, amd64, arm and arm64.

### Go assignment requirements

The [assignment rule matrix](../internal/compiler/upstream_go_assignability_requirements_test.go)
exercises Go's assignability rules through implicit return assignments.
The [runtime comparisons](../internal/compiler/upstream_go_assignability_requirements_runtime_test.go)
check the observable behavior of the transfers.

| Requirement | Source checks | Runtime comparisons |
|---|---|---|
| Identity and unnamed destinations | Nominal scalar identity, distinct named slices with equal storage, and bidirectional transfers between named and unnamed arrays, slices, maps, pointers and functions | Copied arrays, shared slices and maps, function calls and evaluation count |
| Directional channels | Bidirectional sources, named direction targets, incompatible directions and element identities, and heterogeneous constraints | Send and receive on the same queue, capacity and closed-channel state |
| Type parameters | Concrete-to-parameter and parameter-to-concrete transfers, exact terms, and independent parameters with the same constraint | Transfers into named collections and forwarding from an interface-constrained result |
| Interface method sets | Named bounds, declared ancestry and generic arguments, and rejection of assignment from an interface to an unknown implementation | Mutation through one view is observable by other views. A boxed typed nil retains its Go method set |
| Nil and untyped constants | All members of a constraint must accept nil or represent the constant, including signed and unsigned width boundaries | Native interface storage rejects a nil interface value after generic boxing, including when forwarding multiple results |

Transfers using runtime interface bounds retain the named source-interface
relationship and source method contracts. The
[semantic cases](../internal/sema/interface_bound_assignment_test.go)
exercise unrelated interfaces and mismatches in verified text and nullability.
Other assignment forms, including tuple reassignment and statement ordering,
have their own [type-check pairs](../internal/compiler/upstream_go_assignments_test.go)
and [runtime cases](../internal/compiler/upstream_go_assignment_defer_runtime_test.go).

The [type parameter conversion comparison](../internal/compiler/type_parameter_conversion_test.go)
also checks five constant conversion results. It covers the implicit
`uint8` maximum, integer and text results from one mixed constraint, and
the exact integer result and rounded floating-point bits when converting
the largest `uint64` value.

### Go conversion requirements

The conversion review uses the rules exercised by Go 1.23.12's
`spec/conversions.go`. Each row identifies the covered cases and the
observable results checked against handwritten Go.

| Requirement | Source checks | Runtime comparisons |
|---|---|---|
| Constants in a generic type set | Implicit assignment, explicit conversion, overflow, fractional and complex operands, default integer materialization, and rejection in constant-length contexts | Exact integer and text values, floating-point bits |
| Same underlying type | Record identity, alternatives on the source and target, differing tags, and incompatible field types | Value copies and destination JSON tags |
| Pointer base types | Compatible unnamed pointers, named pointer restrictions, and incompatible referents | Writes through the converted pointer |
| Integer, floating-point, and complex types | All nine signed, unsigned, and real-float type-set combinations, complex widths, and incompatible unions | Truncation, rounding, signed zero, and infinity |
| Integer, byte slice, or rune slice to text, and text to slices | Concrete and constrained operands, mixed type sets, and incompatible pointers | UTF-8 encoding, invalid code points, raw bytes, and decoding |
| Slice to array or array pointer | Dependent element type and matching element identity | Copy, shared writes, and short lengths including slices with sufficient capacity |
| Unsafe pointer and address types | Generic conversions with explicit unsafe permission, and rejection of incompatible integer types | Conversion to a named address type for a live pointer and nil |

[Native runtime comparisons](../internal/compiler/upstream_go_conversion_requirements_runtime_test.go)
and [imported runtime comparisons](../internal/compiler/upstream_go_conversion_imports_test.go)
exercise these paths. Assignment rules also have a separate
[pair matrix](../internal/compiler/upstream_go_assignments_test.go). The
[text contract tests](../internal/sema/text_contracts_test.go) check the source
rule requiring a `Result` when raw bytes may enter verified text. The unchecked
integer-address-to-pointer forms are covered at type-check time.

The [complex comparison](../internal/compiler/upstream_go_complex_runtime_test.go)
checks 1,152 outcomes across two precisions, 144 component pairs and four
execution paths per pair. It compares component bits, argument and deferred
call order, and panics. A separate check compares folded enum values against
typed Go constants, including imported constants and precision boundaries.

The [termination comparison](../internal/compiler/upstream_go_termination_runtime_test.go)
checks 60 normal paths and 381 injected panics. It compares six forms of
control flow against handwritten Go loops, including jumps from switches
and selects. Each run checks the result, callback order, deferred calls
and recovered panic value.

The [switch comparison](../internal/compiler/upstream_go_switch_runtime_test.go)
checks 13 normal paths and 103 interruptions per clause form. It compares
Go-style and TS-style switches with handwritten Go at each reachable call,
including deferred calls. Five more inputs check return values after labeled
fallthrough. Duplicate constant diagnostics in the type-check matrix also
verify the location of the previous Go case.

The [type switch comparison](../internal/compiler/upstream_go_type_switch_runtime_test.go)
checks 225 outcomes across five dispatch forms. It compares the subject
evaluation count, dynamic types, typed nils, captured values, and panics
during subject or body evaluation. Grouped callback cases keep the original
interface. The [reference read tests](../internal/compiler/reference_reads_test.go)
separately enforce the non-null check when reading a narrowed callback.
The [scoped assignment comparison](../internal/compiler/scoped_assignment_parity_test.go)
checks 45 paths with write-only inner bindings. It compares outer storage and
side effects in type switches, select receives, range loops and for clauses.

The [array range comparison](../internal/compiler/upstream_go_range_storage_test.go)
checks 28 combinations of source, binding and pointer state and 48 combinations
of mutation and early exit. It compares evaluations, reads through nil pointers,
panic timing, array copies and shared storage. The
[nested iterator comparison](../internal/compiler/upstream_go_range_control_test.go)
covers control transfers exercised by Go's
[rangefunc tests](https://github.com/golang/go/blob/go1.23.12/src/cmd/compile/internal/rangefunc/rangefunc_test.go).
It checks five normal completions and seven exits at each of 30 loop positions
against handwritten Go, including yield order, deferred calls and panic values.

The [channel callback comparison](../internal/compiler/upstream_go_callback_transport_runtime_test.go)
exercises 234 combinations of channel state, operation, call form and value.
Direct, deferred and awaited calls must agree with handwritten Go on evaluation
count, callbacks, panic timing and the remaining buffered values. The
[generic Task comparison](../internal/compiler/generic_task_capture_parity_test.go)
checks 432 combinations of signed 8-bit values, runtime shift counts, worker
outcomes and value or void Tasks. It distinguishes a negative shift before
launch from a panic delivered at `await` and checks writes before the panic.

The [private Task shift type matrix](../internal/compiler/upstream_go_private_task_shift_test.go)
checks assignment context and representability for unexported Go parameters.
The [runtime comparison](../internal/compiler/upstream_go_private_task_shift_runtime_test.go)
covers value and void Tasks, callee evaluation order, methods, variadic calls,
contextual callbacks, integer width, and panics before launch or at `await`.

The [private Task input comparison](../internal/compiler/generic_task_tuple_test.go)
checks 325 outcomes against handwritten Go. For each of 65 inputs it compares
a nine-result vector, receiver and argument evaluation order, detached
delivery, a producer panic and a worker panic. The vector covers different
private types, a partial type argument list and empty and nonempty variadic tails.

The [Task interface comparison](../internal/compiler/generic_task_interface_test.go)
checks 16 results and one evaluation trace for each of 65 inputs, for 1,105
comparisons with handwritten Go. It covers dynamic types, nil interfaces,
typed nil pointers, generic callbacks, mixed variadic arguments and named
and anonymous method interfaces.

The [slice input comparison](../internal/compiler/upstream_go_collection_inputs_runtime_test.go)
checks 304 combinations of length, spare capacity, operation and shift count,
plus 195 comparisons of interfaces, callbacks and virtual dispatch. It checks
nil preservation, storage sharing, truncation and panic timing. The handwritten
Go copy case sequences the shift before the next call explicitly to test
Kinmokusei's left-to-right evaluation rule.

The [private append comparison](../internal/compiler/upstream_go_private_append_test.go)
checks 448 combinations of destination storage, append mode, shift count,
and injected panic. It verifies named slice identity, nil and empty slices,
capacity, reuse of backing storage, and evaluation order. When append must
allocate, the comparison checks that the resulting capacity fits the values.

The [private copy comparison](../internal/compiler/upstream_go_private_copy_test.go)
checks 864 combinations across named and unnamed slices, nil and empty storage,
length and capacity, normal and deferred writes, `go` statement argument capture,
signed shifts, and injected panics. It checks the copy count, evaluation order,
backing array contents and the point at which deferred writes become visible.

The [private fixed-array comparison](../internal/compiler/upstream_go_private_fixed_arrays_test.go)
checks 525 combinations of argument, assignment and map-key forms, shift
counts, callback inputs, and injected panics. It checks value copying,
evaluation order, and deferred call registration, including `try/finally`.

The [private map comparison](../internal/compiler/upstream_go_private_map_literals_test.go)
checks 900 combinations of key and value types, shifts, repeated computed
keys, callback inputs and panics. It checks map contents, type context for
the first key and value, nil and interface boxing, evaluation order, deferred
argument capture, and panic timing for interface keys.

The [generic object comparison](../internal/compiler/upstream_go_generic_records_runtime_test.go)
checks 512 results against handwritten Go structs. It covers inference
across sibling fields, nested fixed arrays, maps, callback counts and
shallow copies that share slice storage.

The [generic collection comparison](../internal/compiler/upstream_go_generic_collection_shapes_runtime_test.go)
checks 512 results against explicit Go constructions. It exercises inferred
keys, nested slices, named fixed arrays, mutations, `maps.Clone` and
callback invocation counts.

The [generic literal comparison](../internal/compiler/upstream_go_generic_literal_context_runtime_test.go)
checks 512 outcomes against handwritten Go with explicit composite types.
It tests all 256 byte values across nested arrays, maps, callbacks and Go
library calls, plus 256 evaluation-order traces with a stateful counter.
The type-check matrix also covers overflow, duplicate keys, length errors
and incompatible stored slices.

The [computed key comparison](../internal/compiler/upstream_go_computed_map_keys_runtime_test.go)
runs 2,304 checks across 256 inputs. It covers imported calls, fixed-array
keys, class identity, evaluation order, repeated runtime keys and seven
shift counts including panic timing.

The [map literal comparison](../internal/compiler/upstream_go_map_literals_runtime_test.go)
runs 512 checks across named and nested maps, imported HTTP headers, byte-string
keys, callbacks, class values, shared storage and value evaluation order.

The [reference collection comparison](../internal/compiler/upstream_go_reference_collections_runtime_test.go)
uses 256 signed inputs across three checks. These 768 comparisons cover
virtual dispatch through interfaces, slice sharing, fixed-array copies,
class key identity, channel transfer and clearing nullable references.

The [named literal comparison](../internal/compiler/upstream_go_named_literals_runtime_test.go)
checks all 256 byte values for array copies, slice sharing, nil and empty
slices, recursive literals, callbacks, channels and generic constructors.
Nine shift counts per byte also check evaluation order, deferred arguments
and panic timing. These 2,816 comparisons are supplemented by
[256 interop cases](../internal/compiler/named_collection_inference_test.go)
with shadowed type names and private Go parameter types.

The [map key comparison](../internal/compiler/upstream_go_map_keys_runtime_test.go)
checks 784 combinations of key, shift count, initial map state and operation.
It compares presence, stored values, side effects and panic timing, including
deferred deletion and select receive targets. Another 256 cases use a named
array key and 65 check identity through a base class. The
[generic map comparison](../internal/compiler/generic_collection_mutation_test.go)
checks 256 keys across two map types with different payloads.

The [generic runtime comparison](../internal/compiler/upstream_go_generics_runtime_test.go)
exercises callback order, empty variadics, named slices, and inferred results.
The [built-ins runtime comparison](../internal/compiler/upstream_go_builtins_runtime_test.go)
checks 288 input combinations against independent Go. It compares bytes,
capacity and mutation, overlapping slices and bounds panics, evaluation of
array operands, shifts at integer width boundaries, and ordering of signed
zero, infinity and NaN.
The [storage runtime comparison](../internal/compiler/upstream_go_storage_runtime_test.go)
checks 85 slice bound and backing storage combinations and 15 map updates. It
compares evaluation order, capacity, aliasing, nil and zero values, and caller
state after successful operations or panics. The
[select runtime comparison](../internal/compiler/upstream_go_select_runtime_test.go)
checks 40 configurations covering readiness, buffered and closed channels,
and valid or invalid receive targets. If two cases are ready, each permitted
outcome comes from executing that case in handwritten Go.
The [receiver runtime comparison](../internal/compiler/upstream_go_methodsets_runtime_test.go)
checks 60 cases covering value snapshots, pointer capture when an embedded
pointer is replaced, deferred calls, and the phase in which a nil receiver
panics. The [equality runtime comparison](../internal/compiler/upstream_go_equality_runtime_test.go)
checks 193 cases covering dynamic type identity, typed nil, non-comparable
interface payloads, and early termination of array and record comparisons.
The [assignment and defer runtime comparison](../internal/compiler/upstream_go_assignment_defer_runtime_test.go)
checks 112 cases covering repeated and discarded targets, producer panics before
writes, deferred call registration and unwinding through `finally`, and selected
receive assignments. It compares operand evaluation, earlier writes, and panic
timing for invalid slice and array indexes, nil pointers, and nil map writes.
The [selected field write comparison](../internal/compiler/select_receive_fields_test.go)
checks 60 cases covering direct and promoted fields, native and imported
structs, pointer capture, and panic timing for nil outer or embedded pointers.
The [nested index comparison](../internal/compiler/select_receive_nested_indexes_test.go)
checks 128 cases across single and checked receives, fixed array grids, slices of
arrays, and slices of slices. It compares index evaluation, mutation, and panic
timing against handwritten Go.
The v0.5 [compatibility audit](language-remaining-work.md#go-compatibility-areas)
tracks other Go contracts that still need equivalent proof.

### Test suite structure

1. **Token/lexer**: every token, longest-match boundaries, Unicode positions, malformed input, EOF/span invariants, fuzzing.
2. **Parser/AST**: valid shapes, precedence, contextual ambiguity, recovery, missing delimiters/expressions/types, fuzzing.
3. **Semantic checking**: type identity, assignability, scope, mutability, addressability, constants, diagnostics and spans.
4. **Lowering/code generation**: deterministic Go AST, names, imports, direct constructs, `gofmt`, Go syntax/type validation.
5. **Compile-and-run**: independent handwritten-Go differential results for observable values, alias/copy behavior, evaluation count/order, panic behavior, and real Go APIs.
6. **Project integration**: modules, targets, locks, CGO, unsafe policy, CLI, LSP, C ABI, HTTP dogfood.
7. **Global gates**: full normal suite, full race suite, `go vet`, lexer fuzz, parser fuzz.
8. **Publishable artifact**: standalone external-package consumption,
   deterministic formatting, portable module metadata, no machine-local paths,
   ordinary Go tests/vet/builds, and public API shape checks.

Repository-wide Go statement coverage is measured separately with
`scripts/coverage.sh`. It instruments every project package, prints the exact
total, rejects repository-wide regressions below 87.0%, and requires every
implementation package to remain at or above 80.0%. The full-stack React
component has its own statement, branch, function, and line thresholds; none of
these percentages replaces the independent-Go runtime contract gate.

## Current regression matrix

| Area | Required normal coverage | Required boundary/failure coverage | Required integration |
|---|---|---|---|
| Source/token/AST | spans, all keywords/operators, every node category | empty/different paths, near-keywords, invalid characters | positions flow into parser and diagnostics |
| Lexer | identifiers, numbers, strings, comments, Unicode, all operators | longest-match groups such as `&`/`&&`/`&=`/`&^=`, shifts/assignments, escapes, unterminated input | arbitrary input never panics and returns valid EOF/spans |
| Parser | declarations, types, expressions, arrows, control, OOP, collections, interop | missing tokens, invalid targets, nested generic `>>`, statement-only updates, recovery | arbitrary input never panics and later declarations recover |
| Predictability | value/reference, copy/alias, mutation, evaluation order/count, failure path | hidden alias, duplicate evaluation, unsupported fallback | generated form and runtime result tested together |
| Types/operators | all built-ins including `uint`, `int8`/`int16`, `uint8`/`byte`, and `uint16`/`uint32`/`uint64`, native nominal `type Name = distinct T`, generic and finite recursive defined types, transparent generic and non-generic `alias Name<T> = T`, Go 1.23-compatible alias expansion, conversions, defined-type value/pointer receiver methods, arithmetic/comparison/logical/bitwise/shift, all compound updates, `++`/`--`, Go defined numbers | implicit nominal/signed/unsigned/width conversion, mixed types, infinite-size or alias declaration cycles, invalid underlyings/operands/targets, alias receiver rejection, generic arity/constraint failures, pointer-method addressability, conversion arity, const/nonaddressable mutation, fixed-width constant overflow, negative unsigned constant, zero divisor, negative/excessive shift | independent-Go exact results across scalars/slices/maps/fixed arrays/generic and recursive definitions/generic aliases/method values/nil receivers/Results/linked modules/external APIs, copy/alias behavior, machine/fixed-width overflow behavior, alias identity, target-once evaluation, Go flags/API, dynamic panic |
| Names/functions | globals/locals, inference, shadowing, forward references, parameters/results, top-level generic functions, generic class/struct methods, class, struct, interface, and defined-type parameters, explicit constraints, source-declared exact/underlying type sets, standard/external Go interface type-set constraints, inferred/explicit/partial generic calls, explicit generic named-type instantiation | duplicate/reserved/unscoped/uninferred type parameters, owner/method parameter collisions, inconsistent inference, overlapping/invalid/unsatisfied constraint terms and explicit types, runtime misuse of constraint-only interfaces, unrepresentable generic method values/virtual dispatch, unsupported operators across mixed type sets, uninstantiated/wrong-arity generic types and values, incompatible instantiations, const mutation, arity, missing return | top-level and linked-module source constraints plus constrained/unconstrained generic functions and methods, named/constructed/returned/indexed receivers with single evaluation, value/pointer receivers, inheritance, `super`, and generic class/struct/interface/defined-type external APIs compile and match independent Go |
| Control flow | conditionals, loops, all `for` clauses, range forms, value/type switches, branches, labels, labeled break/continue, forward/backward `goto` | nonboolean conditions, invalid range, incompatible/non-comparable/duplicate cases, scope/binding errors, duplicate/unused/undefined/non-enclosing/wrong-target labels, context-invalid branches | source-once range/switch, ordered case evaluation, value/reference comparison, index mutation, nil/empty, Unicode, named collections, independent-Go labeled control transfer |
| Functions/arrows | expression/block bodies, annotations, callbacks, function/method values, native rest parameters on functions/generic functions/methods/interfaces/arrows/constructors | void or malformed/non-final rest parameters, signature mismatch, variadic arity/element/spread mismatch, fallthrough, invalid call controls | Go function literals/callbacks and independent variadic functions, methods, constructors, interfaces, and virtual forwarding execute |
| Results/errors | `Result<T>`, `Result<void>`, `ok`, `fail`, postfix `?`, explicit split bindings, direct forwarding, raw Go error bridge | invalid placement/type/arity, forbidden storage/nesting, implicit raw conversion | generated `(T, error)`/`error`, success, zero-value failure, propagation |
| Exceptions | built-in `Exception`, typed ordered catches, `throw`, bare rethrow, `try`, `finally`, nesting, return-through-finally, publishable Go API | non-error throws/catches, unreachable catch order, invalid bare rethrow scope, outer-target break/continue, pending tasks | independent-Go typed dispatch/rethrow, external consumer API, return/finally ordering, Result returns, nil errors, terminal flow, concurrency, and ordinary panic preservation |
| Structured tasks | ordinary/void/`Result` calls, direct and bound tasks, nested-expression `await`, explicit `detach`, eager callee/argument evaluation, concurrent start | non-call start, raw Go multi-result, copy/reassignment/capture/escape, double/maybe/unconsumed paths, invalid await/detach, generated-name collision | independent-Go value/error/panic results, completion ordering, concurrency, detach completion, and race execution |
| Null safety | nil-backed `T | null`, `null`, assignment/equality, immutable/stable-mutable branch and guard narrowing, definite non-null field initialization | non-nilable bases, raw `nil` mixing, unsafe member/call/index/slice/channel use, mutation/address/capture/alias invalidation, branch joins, loop backedges, incomplete constructor paths and early return | generated nil representation, present/absent runtime paths, pre-write acceptance/post-write rejection, re-narrowing, Result composition, initialized class runtime paths |
| Collections | slices, fixed arrays, maps, strings, indexes/slices/range, `len`/`cap`/`append`/`copy`/`delete`/`clear`/`min`/`max`/make built-ins, object types; v0.4.12 supports constant-expression array type lengths | length/type/bounds/key/addressability errors, incompatible ordered operands, conversion length panic, literal field errors, runtime/fractional/negative array type lengths, selected-target overflow and declaration cycles | independent-Go values/evaluation/panic, real standard APIs, JSON tags/API dogfood, alias/reallocation/copy/nil behavior, folded array type identity and preserved Go package initialization |
| Classes/interfaces | constructors, fields, methods, visibility, static, explicit conformance, dispatch, generic class/interface declarations and explicit instantiations, generic static inference and explicit/partial calls, generic inheritance and virtual dispatch with concrete/remapped/multi-level bases | duplicates, privacy, generated static-name collisions, static/instance mismatch, missing/signature mismatch, implicit conformance rejection, missing/excess/uninferred/invalid generic arguments, constraint failures, incompatible instantiations, invalid overrides/final methods, incompatible hierarchy conversions, malformed JSON, and JSON type mismatches | generated generic structs/constructors/methods/interfaces/static functions and inherited base state, substituted fields/methods/interfaces, construction-phase-safe virtual dispatch, reference identity, descendant-aware typed upcasts/downcasts, method values, stable source-name JSON tags, private-state exclusion, constructed-instance decoding with retained identity, multiple instantiations, linked modules, and external-Go public/static/hierarchy API use without private visibility leakage |
| Native structs | nominal and unconstrained generic declarations, explicit instantiation, substituted fields/methods, complete named literals, fields, assignment/argument/return copy, explicit pointers, nested/fixed-array/recursive-indirection shapes, comparability, relative imports | duplicate/missing/extra/mistyped fields/type parameters, missing/excess/invalid type arguments, incompatible instantiations, nonaddressable writes, non-comparable equality/map keys, value recursion, `new`/nullable misuse | generated named/generic Go structs and independent-Go copy/alias/method-value/evaluation-order/runtime matrices, linked modules, and external Go consumers |
| Imports/modules | selective/transitive behavior, deterministic roots, aliases | missing files/names, cycles, duplicate binding, undeclared transitive access | root order/duplication independent generated output |
| Go interop | basic/named/alias/anonymous types, fields/tags, pointers, nil, methods, variables, multiple results, callbacks, interfaces, assertions, generics, channels | missing/unexported APIs, identity mismatch, constraint failure, direction mismatch, unsupported/unsafe signatures | real stdlib/external fixtures and public API audit |
| Targets/dependencies | locked graph, replace, target settings, `install --go-module`, lower-level dependency commands, license hashes | malformed/inexact install input, duplicate modules, stale/tampered locks, target/cgo mismatch, transactional rollback, unknown/missing licenses | offline install/import, reproducibility, cross-build, target-specific fixture |
| Unsafe policy | explicit allow, pointers/conversions/built-ins | default denial, nested/public exposure, invalid arity/types/overflow | generated Go and panic matrix |
| C ABI | all fixed-width scalars, normalized boolean, void, symbols, gateway/header/manifest/fingerprint | nonzero boolean inputs, normalized boolean outputs, invalid/reserved/duplicate symbols, unsupported types, null out, panic including nil-valued panic under Go compatibility settings, compatibility changes | build shared library and run a C caller in default and legacy nil-panic modes |
| Incoming C FFI | fixed/C-width scalars, bool, borrowed string/byte/typed-array inputs, released-and-copied owned C strings and byte/scalar/enum/POD arrays, enums, nested POD structs, normalized tagged unions, call-scoped and explicitly registered callbacks carrying scalar/enum/POD/tagged-union values, copied string/byte/typed-array inputs, transactional mutable byte/typed-array buffers, registered C-owned string/byte/scalar/enum/POD-array results with paired release, registration-owned retained strings/byte buffers, and multi-handle lifetime leases, status and status/out, opaque handles, target flags, thread-safe/serialized/OS-thread-affine/main-thread policies | malformed/injected manifests, embedded NUL/null result, owned null success, allocated empty string, C failure after allocation, empty/binary buffers, null/nonzero length, target-int byte/product overflow, unsupported array element, missing release, width mismatch, duplicate/recursive POD declarations, empty/duplicate/unsupported union declarations, invalid overlaid scalar variants, unknown union tags, invalid callback lifetime/signature/registration/combinations, call-scoped owned callback result, copied/inout null/length and C/Go element-layout byte-product violations, null owned-result length output, embedded NUL owned callback result, missing/unsupported/unexpected callback result element, owned callback array-size overflow, unsupported callback pointer types, duplicate/borrowed registration parameters, retained/copied/inout-type misuse, nil callback, callback panic including panic(nil) in default/legacy Go modes, registration capacity failure, unregister failure/retry, active-registration handle close, double/nil close, closed/nil/copied handles and registrations, wrong-thread rejection | generate cgo, compile real C fixtures and a Raylib-shaped context-free load/unload shim, count string/buffer/array releases on every path, execute external-tag scalar/enum payloads and SDL-shaped overlaid POD payloads, execute zero/one/many/concurrent C-thread callbacks with bool/void/enum and owned-string/byte/scalar/enum/POD-array results and scalar/enum/POD/tagged-union/copied/inout inputs including typed arrays through direct/status/status-out and thread-affine calls, prove callback input copies survive C-side mutation, prove typed-array snapshots survive native mutation/unregister and narrow-enum/POD layouts are normalized, prove inout copy-back on normal true/false/void completion and no copy-back on panic/input failure, exercise required/nullable strings, empty/binary/repeated buffers and oversized/null-invalid inputs, verify owned callback null/zero, embedded-NUL, and array-size failure, exact-once release, and delayed release after registration close, adapt `size_t *` plus context to `int *bytesRead` without context, multiple registered subscribers, unknown callback union tags, enum routing, POD-filter value copying, retained-input copy isolation/exact-pointer unregister/failure retry/empty values, same-type/cross-type/repeated-handle register/fire/unregister and retry, ordered reversed-handle concurrent calls, retained private ownership state, exact-once unique-resource leases, copied-wrapper and restored-snapshot rejection, panic/input-failure disabling, in-flight Close draining, post-close silence, direct Go and high-level Kinmokusei wrappers, compare C allocation/release/register thread identity, multiple callback slots and typed joined failures, user-recovered panic success and preserved affine-executor panics, concurrent/race calls |
| LSP | lifecycle, transactional incremental synchronization, overlays, asynchronous requests, cancellation, content-modified suppression, UTF-16/CRLF diagnostics, hover including compiler-provided exception declarations, native generic signatures, and native type declarations, semantic definition/references, value/type/type-parameter/class/member/interface-family rename, symbols, lexical/import/Go package and Go value completion, generic type-parameter and native type completion, substituted source class/struct/interface member completion, callable/constructor/built-in/Go package function/Go value method signature help | malformed protocol/request IDs/cancellation, invalid/surrogate-splitting ranges, mismatched lengths, stale versions/results, invalid names, shadowing/capture/collisions, comments/strings, closed scopes, external Go declarations, source-less built-ins, static/instance and private/protected boundaries, unselected imports, unexported/ambiguous Go members, fields used as methods, incomplete and nested calls | CLI diagnostic consistency, cross-file overlay rename/signature help, target-aware module fixtures, shutdown ordering, and race coverage |
| HTTP dogfood | direct `net/http` and `encoding/json`, object DTOs, `kinmokusei/http` App/Context routing | malformed JSON, method/path/status behavior, route conflicts, missing cookies, cancellation/timeout where relevant | compile/run/race against an in-process server, independent-Go method/path/query/header/cookie matrices, external Go handler use, and concurrent requests |

Registration-owned typed arrays additionally cover all four thread policies,
scalar/boolean/enum/nested-POD snapshots, packed enum layouts, independent native
and Go mutations, exact pointer/count reuse at unregister, nil/empty inputs,
callback panic, native registration failure, unregister failure/retry, and
allocation failure at each position in a mixed retained-input list. C allocation
and release counters verify rollback and exact-once cleanup. High-level
Kinmokusei wrappers exercise typed slices and `Result` propagation.

Library-owned enum and nested-POD array results are also tested with narrower
C layouts than their Go representations. Separate oversized C and Go byte
products must return `ErrOwnedArrayTooLarge` before slicing or allocating.
Release counters cover normal values, allocated/null empty results, null
nonempty results, oversized counts, and native failure status precedence,
through direct Go and Kinmokusei `Result` wrappers under all four policies.

## Go interop compatibility method

Compatibility is driven by actual Go type information, not package allowlists.

- Use small synthetic packages to cover type shapes and real packages to validate toolchain integration.
- Treat standard and external packages with the same model.
- Preserve identity across source aliases, root ordering, and checkout paths.
- Test Go version, OS, architecture, tags, and CGO as independent target axes.
- Separate network-enabled dependency resolution from offline reproducible builds.
- Detect mismatch between generated `go.mod`/`go.sum` and the canonical lock.
- Test single, multiple, unknown, missing, misleading, modified, symlinked, and oversized license files.
- Run generated output through ordinary `go test`, and use `-race`/`go vet` where applicable.

`keika interop audit --stdlib` is a repeatable coverage measurement for public API type connectivity. It must report safe-default, unsafe-enabled, unsupported, and package-load failures separately; an unreadable package is never counted as supported.

Real Go-package connectivity is a release property, not a collection of
allowlisted demos. Fixtures must exercise standard packages and external
modules through their actual exported types, generics, method sets, callbacks,
contexts, errors, target tags, CGO requirements, and module locks. A package
that loads but loses type identity or cannot cross a public generated API is not
counted as usable.

## Generated-Go publication gate

Generated output must remain useful outside a Kinmokusei checkout. Tests
should increasingly compile it from an external Go package, consume its public
API, run its own isolated Go tests, and scan generated module/source metadata
for machine-specific paths. Deterministic emission, `gofmt`, `go test`,
`go vet`, supported-target builds, and absence of an unnecessary runtime
dependency are mandatory properties.

Performance is tracked separately from semantic equality. Representative
benchmarks should compare allocations, startup, binary size, and throughput
against a handwritten Go implementation of the same behavior. Small explained
lowering costs may be accepted; accidental reflection, boxing, duplicate
evaluation, goroutine leaks, or allocation regressions are failures. Benchmarks
must never replace result/error/race differential tests.

The checked toolchain matrix tests source compatibility with Go 1.23, Go 1.26,
and Go 1.27. Release binaries are built with Go 1.27 and exercised against each
supported Go toolchain because direct package import uses versioned Go export
data. Go 1.27 runs the full suite on Linux, macOS, and Windows; Linux
additionally runs the race suite.
The generated-artifact matrix cross-builds a direct standard-library interop
program for Linux AMD64/ARM64, macOS ARM64, and Windows AMD64 with CGO disabled.
Build tags, target-specific external fixtures, locked CGO state, ambient-target
override rejection, and cross-run rejection remain separate tests.

## Release gates

Progress should be reported by evidence-backed gates, not one ambiguous percentage:

1. **Language gate**: practical application types, control flow, errors, and modules are expressible without escape Go.
2. **Interop gate**: locked standard/external packages check, build, and run for the selected target.
3. **IDE gate**: diagnostics, navigation, completion, and safe rename work immediately after installation.
4. **Operations gate**: HTTP lifecycle, shutdown, timeout, logging, configuration, race, and leak behavior are covered.
5. **Distribution gate**: multi-platform artifacts, installation/upgrade, compatibility, and release procedures are reproducible.

A gate completes only when normal, boundary, failure, generated-artifact, and runtime tests relevant to it pass.

## Roadmap

### Phase 0: executable specification

- Maintain representative syntax examples and expected Go forms.
- Resolve type/null/error/task questions with small executable cases.
- Keep a minimal complete web API as a design target.

Completion criterion: major syntax can be explained without guessing its output or failure path.

### Phase 1: minimal compiler

- Lexer, parser, AST, variables, functions, basic types, control flow.
- Name resolution, type checking, Go generation.
- `check`, `build`, `run`, and compile-and-run tests.

Core items are implemented and continuously extended.

### Phase 1.5: immediately usable LSP

Implemented: overlay frontend, same-binary `lsp --stdio`, lifecycle, transactional incremental document synchronization, monotonic version handling, multiple open documents, CLI-equivalent diagnostics, asynchronous semantic requests, explicit request cancellation, stale-result suppression, UTF-16/CRLF conversion, hover, semantic definition/references, scope-safe rename for values, types, classes, members, interface implementation families, and import aliases, symbols, local/import/Go completion, signature help for Kinmokusei and Go callables, and a thin official Visual Studio Code client with tested configuration, startup failure, retry, restart ordering, lifecycle behavior, real Extension Host coverage, and reproducible local VSIX generation.

### Phase 2: practical language and OOP foundation

- Classes, visibility, constructors, static members.
- Interfaces, composition, polymorphism.
- Kinmokusei module/package distribution.
- `Result<T>` and explicit error propagation. (implemented)
- Core nil-backed nullable references, assignment-sensitive local flow narrowing/joins, and definite constructor field initialization. (implemented)
- Object DTOs and public Go API generation.
- Nominal Go-style value structs, complete literals, copy/pointer/comparability semantics, nested and external value/pointer receiver methods, method values, module linking, and editor navigation. (implemented)
- Native nominal defined types and transparent generic and non-generic aliases with
  conversions, generic defined-type declarations, inferred map-key constraints,
  finite recursive slice/map/pointer/function/channel declarations,
  collection/operator semantics, module linking, independent-Go comparison,
  generic and non-generic value/pointer receiver methods, method values, module linking,
  Go 1.23-compatible generic-alias expansion, independent-Go comparison, and
  editor navigation. (implemented)
- Native generic structs with explicit instantiation, `extends comparable`, substituted
  nested/external value/pointer method behavior, relative linking, editor support, and
  independent-Go runtime comparison. (implemented)
- Native generic interfaces with explicit instantiation, `extends comparable`,
  substituted method contracts, explicit class conformance, relative linking,
  editor support, and independent-Go runtime comparison. (implemented)
- Native generic reference classes with explicit instantiation, `extends comparable`,
  substituted fields/constructors/instance methods and generic interface contracts,
  inferred/explicit/partial static calls, inheritance and virtual dispatch with
  concrete, remapped, and multi-level bases, descendant-aware typed hierarchy conversions,
  construction-phase safety, relative linking, editor support, public generated-Go
  APIs, and independent-Go runtime comparison. (implemented)
- Source-declared exact and underlying type-set constraints with `constraint`,
  declaration-order-independent generic use, relative imports, operator checking,
  editor navigation, generated Go APIs, and independent-Go runtime comparison. (implemented)
- Generic class/struct methods with inferred, explicit, partial, constrained,
  variadic, and `Result` calls; value/pointer receivers; inherited and `super`
  calls; editor support; public generated-Go helpers; relative linking; and
  independent-Go runtime comparison. (implemented)

Most class/interface/object foundations, explicit result propagation,
direct-assignment-sensitive local null narrowing and joins,
declaration-identity local address/capture invalidation, and
straight-line, conditional, switch, select, and statically guaranteed-iteration
constructor field initialization are implemented. Guaranteed forms include
conditionless loops; compile-time-true boolean, integer-comparison, and
string-comparison expressions; and range over nonempty array/constant-string
expressions, positive-length fixed arrays and pointers, provably nonempty
`append`, or positive-constant-length `makeSlice`. Stable member narrowing is
also implemented for direct class-field paths. Local, `for`-initializer,
same-file global, and explicitly imported `const` chains propagate these
boolean, integer, string, and cardinality proofs by declaration identity;
mutable or dynamic bindings do not. Direct `len(collection)` guards additionally
prove the first matching collection range nonempty on the appropriate branch;
terminating empty guard clauses carry that proof to the immediately following
range. Side-effect-free boolean combinations preserve only facts valid on every
path, including simultaneous facts for multiple collections. An immediately
nested side-effect-free condition carries outer facts into both branches and
combines them with its own length facts. Side-effect-free local `const` and
`let` initializers preserve these facts before ranges and nested guards,
including in length switches and after terminating empty guards. Declaration
identity prevents shadowed variables from inheriting the proof. Empty paths, ambiguous alternatives,
effectful compound or nested guards, different collections, nonterminal guards,
intervening assignments or effectful initializers, other intervening statements,
and channel ranges remain conservative. Length switches
prove grouped positive cases and the default
after an explicit zero case; mixed zero/positive cases and fallthrough bypasses
remain conservative. Effectful case expressions invalidate all cardinality
proofs for that switch. Broader relational cardinality flow and package
distribution remain.

The nullable-flow matrix now covers non-null/null direct assignments,
re-narrowing, early exits, exhaustive/non-exhaustive structured joins,
fixed-point loop backedges, program-point-sensitive address-taking, nested
mutable capture, shadowed declarations, branch-local escapes, and `const`
snapshot recovery. Generated runtime tests compare mutable-capture and
pointer-to-nullable-slot behavior directly with equivalent Go implementations
over present/absent and mutate/no-mutate matrices. Loop tests cover fixed-point
backedges for `while`, ordinary `for`, and range forms, including `continue`,
`break`, unreachable trailing writes, capture/address escape, and stable
rechecks on every iteration. The next milestone adds escaping/call-in-place
callbacks, goroutine-visible mutation, stable private fields, and unstable
mutable properties. Every accepted pre-write access remains paired with a rejected
reachable post-write access and generated/runtime coverage showing that
analysis does not alter evaluation or representation.

The stable-member matrix covers parameters, locals, `this`, nested class-field
paths, null guards, inverse comparisons, non-null assignments, exhaustive
`if`/`switch` joins, loops, aliases, and shadowed receivers. Direct or aliased
field writes, receiver reassignment, address-taking, mutating closures, and
unknown calls invalidate reachable facts. The generated program is compared
with a separately declared handwritten Go object model over present/absent,
branch, switch, and loop-boundary inputs.

### Phase 2.5: explicit single inheritance (in progress)

- Reference identity and nil behavior across implicit upcasts. (implemented)
- Single `extends`, base state/implementation reuse. (implemented)
- `virtual`, explicit `override`, and `super`. (implemented)
- Deterministic base-to-derived constructor order and construction-phase virtual dispatch. (implemented)
- Multi-level lowering, inherited interface conformance, and independent Go runtime comparison. (implemented)
- Checked/forced downcasts with nil, failure, identity, multi-level, and single-evaluation coverage. (implemented)
- Protected fields, constructor fields, instance/static methods, and virtual overrides. (implemented)
- Final classes and final overrides. (implemented)
- Public Go hierarchy conversions and external-package virtual dispatch. (implemented)

### Phase 3: concurrency and HTTP interoperability

- Higher-level `Task<T>`, expression `go`, `await`, and `detach`. (implemented)
- Explicit task context parameters. (implemented through ordinary Go interop)
- Automatic request-context inheritance and cancellation propagation.
- Bounded context-aware outbound `fetch` adapter. (implemented)
- Server-side `net/http` adapter, method router, and request context access. (implemented)
- Router race and concurrent behavior tests. (implemented)

Raw Go concurrency, structured task lifecycle/panic transport, direct JSON API
dogfood, and the thin outbound plus method-routing HTTP kernel are implemented.
Automatic task cancellation and context inheritance remain language/runtime
work.

### Phase 4: package productivity

- Reproducible dependency resolution and locks.
- Explicit `emit-go`.
- Outgoing C ABI 0 for fixed-width scalars.
- Go API documentation generation and Kinmokusei package test runner.
- External Go module license reports.
- Incoming C FFI generation with integers, bytes, handles, results, and release.

Dependency locking, `emit-go`, license inspection, outgoing C ABI 0, and the
manifest-driven incoming schema 1 scalar/string/enum/POD/tagged-union/
call-scoped-and-registered-callback/status/opaque-handle path are implemented.
Exact Go module installation is also exposed as transactional
`keika install --go-module`. Tagged Kinmokusei source-package acquisition,
public submodule resolution, local replacement, exact locks and restoration
are implemented through `keika deps`. Installation also registers short source
import paths automatically; package-local symbol aliases are separate from
these manifest path aliases. See the
[external package guide](../website/guide/external-packages.md).

### Phase 4.5: production C FFI

- Source-level typed FFI declarations over the implemented checked manifest IR.
- Ownership, lifetime, and thread-safety validation.
- ABI manifests/diffs, callbacks, goroutine behavior, and OS-specific integration tests.

### Phase 5: expand the language through real use

- Collect missing language and compiler features from real applications.
- Improve generation based on profiles.

### v0.2 and later: public language guide

- Publish a GitHub Pages site for first-time users rather than exposing design
  notes as the primary learning path.
- Cover installation, first program, syntax, types, functions, classes,
  structs, errors, nullability, concurrency, Go interop, FFI, projects, CLI,
  editor use, and complete applications in a progressive order.
- Compile every executable documentation example in CI and compare runtime
  examples with explicit expected output where applicable.
- Version documentation with the compiler so released syntax and the default
  guide cannot silently diverge.

The v0.2 track now includes the initial progressive VitePress guide, local
search, release navigation, and GitHub Pages deployment workflow. Executable
guide snippets are stored as ordinary `.km` sources, checked with the release
compiler, run against explicit output files, and rebuilt with the site in the
required compatibility and release workflows. Broader examples and archived
version snapshots remain ongoing documentation work.

## Verification commands and reporting

Development should normally end with:

- Full normal test suite.
- Full race-enabled test suite.
- `go vet`.
- Lexer fuzz target.
- Parser fuzz target.

Public change descriptions should include only user-relevant implementation changes and concise test results. They must not expose credentials, machine-specific paths, local operational details, or registry administration.

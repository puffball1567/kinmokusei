package compiler

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// implementedGoCompatibilityContracts is the accepted runtime surface that has
// a direct Go equivalent. A feature is not complete until at least one isolated
// handwritten-Go differential scenario covers its contract.
var implementedGoCompatibilityContracts = []string{
	"core values, arithmetic, control flow, scoped if initializers, globals, arrows, objects, slices, maps, and interfaces",
	"relative modules and arrow calls",
	"classes, constructors, visibility, static methods, and collection access",
	"interface polymorphism across relative imports",
	"duplicate private dependency declarations and link-name isolation",
	"collection built-ins and evaluation behavior",
	"clear, min, max, named ordered values, NaN, signed zero, and evaluation order",
	"compiler built-in name shadowing",
	"fixed arrays, constant-expression type lengths, literals, map keys, copy, comparison, and imported arrays",
	"two/three-index slicing, aliasing, strings, named collections, evaluation order, and panic",
	"slice-to-array copy/view conversion, explicit and constrained array-pointer targets, aliasing, zero length, and panic",
	"slice, array, map, string, channel, and pointer-to-array range",
	"bitwise operations, shifts, named types, signed behavior, and dynamic panic",
	"compound assignment, increment/decrement, target evaluation, named types, and division panic",
	"nullable values, narrowing, assignment, escape, capture, joins, and loop flow",
	"definite non-null constructor initialization across branches, switch, select, and guaranteed loops",
	"Result success, failure, forwarding, expression-bodied Result arrows, postfix propagation, explicit split binding, and interface dispatch",
	"ordinary and tagless value switches, scoped initializers, grouping, identity, comparison in either assignment direction, evaluation order, break, repeated nil cases, and nil comparisons on slices, maps and Go callbacks",
	"Go interface type switches, grouped labels, scoped initializers, nil, bindings, and evaluation order",
	"defer order, goroutine execution, capture, and panic behavior",
	"directional channels, send/receive, close, checked receive, and channel range",
	"select send/receive/default, evaluation count, and nondeterministic outcomes",
	"standard-library functions, constants, variadics, formatting, console output, paths, strings, and runtime calls",
	"Go callbacks, closures, package function values, bound method values including inferred private Go callback types, and explicit-receiver method expressions",
	"Go interface values and explicit class implementation",
	"generic Go function inference, explicit arguments, clone/copy behavior, and variadic expansion",
	"generic named Go types, methods, atomic pointers, and unique handles",
	"checked and unchecked Go interface assertions and panic behavior",
	"Go named types, pointers, structs, fields, methods, variables, assignments, and callbacks",
	"Go multiple results, blank bindings, reassignment, errors, and for initializers",
	"anonymous Go structs returned through fields and closures",
	"external Go modules through local replace, named values, methods, variadics, and narrow integers",
	"canonical Go import aliases across linked modules",
	"multiple-result assignment to a linked global",
	"canonical qualified Go types across linked modules",
	"locked project Go dependency execution",
	"locked target build-tag API selection",
	"locked cgo target loading and execution",
	"unsafe interop policy, nested signatures, fields, methods, and direct pointers",
	"unsafe built-ins, named pointers/slices, aliasing, layout, nil, identity, and panic",
	"HTTP/JSON application routing, encoding, status, Unicode, errors, and concurrent requests",
	"stable nullable class-member narrowing, assignments, nested paths, methods, aliases, joins, and loops",
	"unsigned fixed-width integers, conversions, arithmetic, bitwise operations, shifts, updates, ordering, overflow, and panic",
	"constructor definite initialization from boolean/integer/string constant expressions, append/makeSlice cardinality, side-effect-free compound and nested length guards, terminating empty guard clauses, length-switch branches, and intervening side-effect-free declarations",
	"constructor definite initialization through local, for-initializer, and global immutable constant bindings",
	"constructor definite initialization through explicitly imported immutable constant bindings",
	"nominal native structs, value copying, explicit pointer aliasing, shallow reference copying, comparability, recursive indirection and bounds, literal evaluation order, and empty-Go-interface use",
	"native struct value and pointer receiver methods, method values, nil receivers, selector behavior, evaluation order, and linked modules",
	"explicit-this external native struct receiver syntax, mixed declaration styles, value copying, pointer sharing, method values, chaining, and linked modules",
	"single class inheritance, base state and method reuse, explicit virtual override dispatch, super calls, constructor order, safe upcasts, nil, identity, multi-level classes, and inherited interfaces",
	"checked and forced class downcasts, nil and failure behavior, intermediate-base recovery, identity preservation, and single evaluation",
	"protected fields, constructor fields, instance/static methods, protected virtual dispatch, override, and derived-class access",
	"public cross-package class hierarchy construction, virtual calls, method values, nil and zero-value fallback, upcasts, checked/forced downcasts, and identity",
	"structured tasks with ordinary, void, and Result values, eager callee and argument evaluation, concurrent start, detach completion, await panic transport, and fatal detached panic",
	"Go-compatible byte-slice, rune-slice, named byte-slice, and integer-to-string conversions",
	"bounded context-aware HTTP fetch, status and header access, copied bodies, cancellation, close behavior, and concurrent tasks",
	"built-in and derived exceptions, ordered typed catches, bare rethrow, return-through-finally for ordinary and Result functions, nesting, nil errors, terminal flow, and runtime panic preservation",
	"public static class methods as idiomatic external Go functions with private static implementation isolation and Result signatures",
	"server-side HTTP routing with method patterns, path/query/header context, public Go handler use, conflict behavior, and concurrent requests",
	"native generic functions with inference, angle/bracket explicit and partial type arguments, collections, objects, callbacks, nullable values, value copying, pointer identity/dereference, evaluation order, panic behavior, Result propagation, linked modules, and external Go APIs",
	"nominal defined types and transparent aliases across strings, integers, slices, maps, fixed arrays, conversions, operators, map keys, mutation/aliasing, generics, Results, linked modules, and external Go APIs",
	"native generic structs with explicit instantiation, substituted fields and nested or external value/pointer receiver methods, method values, value copying, reference-bearing fields, nested and recursive pointers, class and defined-type arguments, map keys, Results, linked modules, and external Go APIs",
	"native generic interfaces with explicit instantiation, substituted method parameters and results, explicit class implementation, generic dispatch, reference identity, map keys, Results, multiple instantiations, linked modules, and external Go APIs",
	"native generic defined types with inferred comparable constraints, slices, maps, fixed arrays, nested and wrapped definitions, conversions, mutation and aliasing, map keys, generic functions, value/pointer receiver methods and method values, Results, multiple instantiations, linked modules, and external Go APIs",
	"non-generic defined type value and pointer receiver methods with mutation, automatic address-taking, method values, nil receivers, collection underlyings, Results, visibility, linked modules, Go method sets, and external Go APIs",
	"native variadic functions, generic functions, function types, arrows, constructors, interfaces, value receivers, defined types, individual arguments, spread calls, and virtual forwarding",
	"goto, forward and backward labels, labeled break and continue, labeled loops and switches, and control-transfer result behavior",
	"explicit comparable constraints on native generic functions, structs, interfaces, and defined types with inferred and explicit calls and constrained map keys",
	"checked map lookup declarations and reassignment across ordinary, generic, defined, and imported named Go maps, including nil, empty, present-zero, and missing cases with single evaluation",
	"explicit and implicit value-switch fallthrough chains, default placement, unconditional next-clause entry, return flow, and generated Go behavior",
	"signed narrow int8/int16 constants, conversions, arithmetic, overflow, division, bitwise operations, shifts, updates, ordering, collections, defined types, generics, Go API shape, and panic behavior",
	"machine-width uint plus uint8/byte alias identity across constants, conversions, arithmetic, overflow, division, bitwise operations, shifts, updates, collections, defined types, generics, Go API shape, and panic behavior",
	"native integer enums with automatic and explicit values, signed and unsigned fixed-width boundaries, namespace members, conversions, switches, map keys, generics, ordering, value and pointer receiver methods, linked modules, and Go API shape",
	"native generic reference classes with explicit instantiation, substituted fields and methods, comparable constraints, method values, reference identity, interface implementation and dispatch, nested and reference-bearing values, linked modules, and external Go APIs",
	"recursive native defined types through slice, map, pointer, function, and channel indirection, including generic and mutually recursive declarations, receiver methods, named-function calls, linked modules, external Go APIs, and finite-size cycle rejection",
	"generic class static methods with inferred, explicit, partial, and constrained type arguments, private helpers, Result propagation, linked modules, and external Go APIs",
	"generic class inheritance with substituted base state, constructors, inherited methods and interfaces, concrete and remapped multi-level bases, descendant-aware typed upcasts and downcasts, identity, panic, and external Go APIs",
	"generic class virtual dispatch and explicit override across substituted, concrete, remapped, and multi-level bases, including construction phases, super calls, interfaces, method values, linked modules, and external Go APIs",
	"transparent generic aliases expanded for Go 1.23 across identity, slices, maps, fixed arrays, pointers, functions, interfaces, classes, nested aliases, conversions, mutation, Results, linked modules, and external Go APIs",
	"standard and external Go interface type-set constraints across ordered and integer operators, inference, explicit instantiation, defined types, generic declarations, map keys, erased aliases, and external Go APIs",
	"stable JSON field names for native structs and classes, generic encoding, inherited public state, private-state exclusion, decoding into constructed class references with preserved virtual dispatch and hierarchy identity, malformed input, and external Go APIs",
	"distinct definitions over native structs with explicit bidirectional conversion, field access, literals, generic instantiation, value and pointer receiver methods, method values, JSON encoding, and external Go APIs",
	"source-declared exact and underlying type-set constraints across functions, structs, classes, defined types, operators, narrow overflow, strings, and generated Go APIs",
	"generic class and struct methods with inferred, explicit, partial, and constrained type arguments, named, constructed, returned, and indexed receivers, single receiver evaluation, value and pointer receivers, static and inherited calls, super forwarding, mutation, and generated Go APIs",
	"integer range with default and named integer types, single-underlying-type constraints, empty bounds, fresh iteration bindings, mutation, closures, control flow, single evaluation, and constructor initialization",
	"source interface inheritance with multiple and diamond bases, forward and linked declarations, substituted generic contracts and inference, class implementation, virtual dispatch, method values, Result and variadic methods, nullable upcasts, and reference identity",
	"type-parameter conversions with type-set checking, constant bounds, nonconstant floating rounding, numeric and collection conversions, generic constructors and methods, scope identity, linked declarations, single evaluation, and panic behavior",
	"function iterator range with zero, one, and two yielded values, Go iterators, generic class methods and virtual dispatch, fresh bindings, single evaluation, break/continue/return/goto/defer, nil and yield-protocol panics, and nullable flow invalidation",
	"class field initializers with per-instance evaluation, source order, checked reads of earlier and inherited fields, base-before-derived phases, generic types and upcasts, module lexical scope, independent reference state, constructor guarantees, exceptions, and public Go construction",
	"range over source and imported type-set constraints with slices, arrays, pointers to arrays, maps, strings, channel directions, function iterators, intersections, native class elements and dispatch, constructor proofs, single evaluation, and fresh bindings",
	"dependent generic bounds with forward references, simultaneous constraint substitution, constraint-based inference, linked functions, classes and method-owner specialization, structs, interfaces, aliases, named collections, iterator ranges, and class identity",
	"source generic type-set constraints with checked parameters, forward and nested bounds, linked declaration identities, inference, collection and iterator ranges, classes and method specialization, aliases, and public Go constraint APIs",
	"source interfaces extending Go contracts with generic and diamond bases, exported-name matching, Result and variadic methods, class dispatch, method values, linked imports, nullable metadata, and parent-interface upcasts",
	"anonymous runtime interfaces with complete method sets, inferred values, method values, multiple results, variadics, collections, callbacks, generic identity, named-interface assignment, and embedded source method and property contracts",
	"complex64 and complex128 with construction, projections, arithmetic, width conversions, typed constants and rounding, generic operators and classes, maps, linked modules, evaluation order, NaN, infinities, and signed zero",
	"Go numeric literals with binary, octal, hexadecimal and decimal integers, separators, decimal and hexadecimal floating exponents, imaginary literals, untyped constant precision, narrow assignments, generic storage, array lengths, indices, slicing, and switches",
	"numeric constant contexts with integral untyped floating and complex constants, slice/array/pointer/string indices, slicing, collection and channel sizes, linked constants, generic class access, constant precision and rounding, runtime aliases, single evaluation, and runtime bounds",
	"generic numeric arguments with exact constant values, typed-argument-first inference, numeric constant kind promotion, explicit and partial type arguments, variadics, imported Go generics and constants, named types, linked modules, generic class methods, rounding, and single evaluation",
	"abstract classes and methods with explicit concrete implementation, dependency injection, generic and multi-level inheritance, re-abstraction, interface dispatch, Result and variadic method values, hierarchy identity, linked export aliases, and construction-phase failure",
	"string and boolean constant aliases with linked exports and Go constants, named scalar operations, typed-argument-first generic inference, constant-string byte lengths and bounds, lexical captures, named boolean control, and runtime storage and evaluation",
	"instance and static properties with getter/setter visibility, virtual and abstract instance contracts, final and partial overrides, generic class and diamond interface inheritance, DI, construction phases, source nullability, single-evaluation updates, ordered effects, shared values, public Go APIs, and failure behavior",
	"static class fields and constants with explicit initialization, shared generic and inherited storage, visibility, addressability, package dependency order, module lexical scope, linked aliases, collection and callable values, narrow updates, typed constant evaluation and rounding, instance serialization isolation, and public Go variables/constants",
	"typed class, member, accessor, constructor and parameter decorator registration with deterministic factory/application order, external modules, target and nominal type identities, class hierarchy ownership, repeatable Go initialization, opaque scalar values, checked extraction, fixed or variadic class construction, and checked instance/static method and accessor invocation with Result, per-slot result lists and virtual dispatch",
	"named results with zero initialization, bare and explicit returns, closures, deferred mutations, nested cleanup, blank results, nullable values, generics, and linked functions",
	"native struct embedding and promotion across value and pointer receivers, linked generic aliases, method sets, nested selectors, closure capture, and shared storage",
	"native struct values and pointers implementing Go runtime interfaces with promoted methods, assignment, conversion, multi-result forwarding, checked assertions, type switches, and explicit or inferred Go generic calls with native type identity",
	"embedding imported Go structs, defined value and callable types, and pointers in native structs with nested promotion, value and pointer aliases, instantiated generic receivers, Go interface satisfaction and inference, method expressions, and shared mutation",
	"embedding named source and Go interfaces in native structs with dynamic delegation, shadowing, method values and expressions, generic constraints, source Result and text contracts, package-private Go method identity, and nil dispatch",
	"native struct values and pointers in Go generic calls with method constraints, concrete identity, dependent type inference, type terms, comparable, and package-private promoted methods",
	"embedded native distinct types with nominal field identity, aliases, value and pointer methods, generic receiver contracts, underlying struct fields, and nested promotion",
	"checked regular expressions and match expressions with capture groups, replacement, single evaluation, arm guards, record and sequence destructuring, shallow rest copies, checked type patterns, literal, slice length, record and array product, nullable, enum coverage in direct and nested patterns, Result coverage and returns, and linked bindings",
	"zero-value and initialized allocation with distinct pointers, evaluation order, copy and aliasing, fixed arrays, native and imported struct fields, nullable and raw Go references, linked types, and generic functions and methods",
	"WebAssembly host imports with fixed-width numeric arguments, results, and side effects",
	"WebAssembly host callbacks, boolean values, and text and binary string import arguments",
	"WebAssembly host writes to guest byte buffers and fixed arrays of host-layout structs with checked lengths and UTF-8 decoding",
	"string enums with constant expressions, empty values, aliases, UTF-8 text and exhaustive matching",
	"data enums with positional constructors, guarded payloads, generic inference and nested exhaustive matches",
	"target-selected browser imports and repeated requestAnimationFrame waits with timestamp propagation",
}

var differentialGoCompatibilityScenarios = map[string][]string{
	"wasm-import.test":                    {implementedGoCompatibilityContracts[112]},
	"wasm-host.test":                      {implementedGoCompatibilityContracts[113]},
	"wasm-memory.test":                    {implementedGoCompatibilityContracts[114]},
	"data-enum.test":                      {implementedGoCompatibilityContracts[115], implementedGoCompatibilityContracts[116]},
	"browser-frames.test":                 {implementedGoCompatibilityContracts[117]},
	"new-value.test":                      {implementedGoCompatibilityContracts[111]},
	"regex-match.test":                    {implementedGoCompatibilityContracts[110]},
	"enum-match.test":                     {implementedGoCompatibilityContracts[72], implementedGoCompatibilityContracts[110]},
	"result-match.test":                   {implementedGoCompatibilityContracts[16], implementedGoCompatibilityContracts[110]},
	"match-return.test":                   {implementedGoCompatibilityContracts[16], implementedGoCompatibilityContracts[56], implementedGoCompatibilityContracts[110]},
	"sequence-rest.test":                  {implementedGoCompatibilityContracts[110]},
	"product-match.test":                  {implementedGoCompatibilityContracts[110]},
	"typed-match.test":                    {implementedGoCompatibilityContracts[27], implementedGoCompatibilityContracts[50], implementedGoCompatibilityContracts[110]},
	"distinct-type-embedding.test":        {implementedGoCompatibilityContracts[109]},
	"source-interface-embedding.test":     {implementedGoCompatibilityContracts[107]},
	"go-interface-embedding.test":         {implementedGoCompatibilityContracts[107]},
	"imported-struct-embedding.test":      {implementedGoCompatibilityContracts[106]},
	"struct-go-interfaces.test":           {implementedGoCompatibilityContracts[105], implementedGoCompatibilityContracts[108]},
	"struct-embedding.test":               {implementedGoCompatibilityContracts[104]},
	"named-results.test":                  {implementedGoCompatibilityContracts[103]},
	"reference-reads.test":                {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[27], implementedGoCompatibilityContracts[31]},
	"mixed-non-null.test":                 {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[27], implementedGoCompatibilityContracts[29]},
	"optional-chaining.test":              {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[1]},
	"checked-storage.test":                {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[16], implementedGoCompatibilityContracts[20], implementedGoCompatibilityContracts[21], implementedGoCompatibilityContracts[27]},
	"split-storage.test":                  {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[16], implementedGoCompatibilityContracts[20], implementedGoCompatibilityContracts[21], implementedGoCompatibilityContracts[27]},
	"inferred-tuples.test":                {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[29], implementedGoCompatibilityContracts[31]},
	"result-boundaries.test":              {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[27], implementedGoCompatibilityContracts[29], implementedGoCompatibilityContracts[56]},
	"result-presence.test":                {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[12], implementedGoCompatibilityContracts[15]},
	"multiple-storage.test":               {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[29], implementedGoCompatibilityContracts[31], implementedGoCompatibilityContracts[56]},
	"storage-boundaries.test":             {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[31]},
	"parameter-boundaries.test":           {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[31]},
	"channel-absence-private.test":        {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[31]},
	"channel-absence.test":                {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[20], implementedGoCompatibilityContracts[21]},
	"assertion-non-null.test":             {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[27]},
	"conversion-non-null.test":            {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[31]},
	"presence-guards.test":                {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[17], implementedGoCompatibilityContracts[20]},
	"map-absence-private.test":            {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[31]},
	"map-absence.test":                    {implementedGoCompatibilityContracts[14]},
	"coalesce-private.test":               {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[31]},
	"private-optional.test":               {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[31]},
	"private-optional-arguments.test":     {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[31]},
	"dependent-constraint.test":           {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[31]},
	"dependent-forward.test":              {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[31]},
	"dependent-union.test":                {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[31]},
	"go-empty-collections.test":           {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[6], implementedGoCompatibilityContracts[31]},
	"coalesce.test":                       {implementedGoCompatibilityContracts[14]},
	"absence-fallback.test":               {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[20]},
	"absence-fallback-private.test":       {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[31]},
	"initialized-private.test":            {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[31]},
	"initialized-slices.test":             {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[13]},
	"source-order-private.test":           {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[31]},
	"source-order.test":                   {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[13]},
	"indexed-assignment.test":             {implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[13], implementedGoCompatibilityContracts[68]},
	"field-assignment.test":               {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[13], implementedGoCompatibilityContracts[68]},
	"multiple-store-targets.test":         {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[13], implementedGoCompatibilityContracts[21]},
	"defer-private.test":                  {implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[31]},
	"contextual-captures.test":            {implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[31], implementedGoCompatibilityContracts[53]},
	"defer-interfaces.test":               {implementedGoCompatibilityContracts[12], implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[31]},
	"defer-parameter-context.test":        {implementedGoCompatibilityContracts[12], implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[24], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[31]},
	"defer-private-inference.test":        {implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[24], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[31]},
	"defer-shift-captures.test":           {implementedGoCompatibilityContracts[12], implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[31]},
	"capture-assignments.test":            {implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[20], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[29], implementedGoCompatibilityContracts[31], implementedGoCompatibilityContracts[53]},
	"defer-unwind.test":                   {implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[56]},
	"defer-exception-scope.test":          {implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[56]},
	"nested-loops.test":                   {implementedGoCompatibilityContracts[14]},
	"input-adapters.test":                 {implementedGoCompatibilityContracts[0]},
	"console.test":                        {implementedGoCompatibilityContracts[22], implementedGoCompatibilityContracts[65]},
	"native-box-contracts.test":           {implementedGoCompatibilityContracts[0]},
	"decorator-methods.test":              {implementedGoCompatibilityContracts[102]},
	"decorator-static-methods.test":       {implementedGoCompatibilityContracts[102]},
	"decorator-adapters.test":             {implementedGoCompatibilityContracts[102]},
	"decorator-accessors.test":            {implementedGoCompatibilityContracts[102]},
	"decorator-multiple-results.test":     {implementedGoCompatibilityContracts[102]},
	"decorator-virtual-dispatch.test":     {implementedGoCompatibilityContracts[102]},
	"decorator-type-identities.test":      {implementedGoCompatibilityContracts[102]},
	"decorator-contracts.test":            {implementedGoCompatibilityContracts[102]},
	"decorator-values.test":               {implementedGoCompatibilityContracts[102]},
	"decorator-packages.test":             {implementedGoCompatibilityContracts[102]},
	"decorator-runtime.test":              {implementedGoCompatibilityContracts[102]},
	"virtual-properties.test":             {implementedGoCompatibilityContracts[100], implementedGoCompatibilityContracts[98]},
	"interface-properties.test":           {implementedGoCompatibilityContracts[100], implementedGoCompatibilityContracts[3]},
	"static-properties.test":              {implementedGoCompatibilityContracts[100], implementedGoCompatibilityContracts[57]},
	"static-fields.test":                  {implementedGoCompatibilityContracts[101]},
	"class-constants.test":                {implementedGoCompatibilityContracts[101]},
	"class-properties.test":               {implementedGoCompatibilityContracts[100]},
	"generic-channel-close.test":          {implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[20]},
	"generic-channel-operations.test":     {implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[20], implementedGoCompatibilityContracts[21]},
	"generic-array-conversion.test":       {implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[9], implementedGoCompatibilityContracts[10], implementedGoCompatibilityContracts[96]},
	"generic-array-target.test":           {implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[9], implementedGoCompatibilityContracts[10], implementedGoCompatibilityContracts[96]},
	"collection-make.test":                {implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[9], implementedGoCompatibilityContracts[10]},
	"shift-context.test":                  {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[5], implementedGoCompatibilityContracts[12]},
	"generic-index-slice.test":            {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[9], implementedGoCompatibilityContracts[13], implementedGoCompatibilityContracts[14]},
	"mixed-generic-collections.test":      {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[9], implementedGoCompatibilityContracts[13], implementedGoCompatibilityContracts[14]},
	"external-source-packages.test":       {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[2]},
	"generic-slice-builtins.test":         {implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[5], implementedGoCompatibilityContracts[9]},
	"generic-collection-mutation.test":    {implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[5], implementedGoCompatibilityContracts[6]},
	"ordered-constants.test":              {implementedGoCompatibilityContracts[6], implementedGoCompatibilityContracts[96], implementedGoCompatibilityContracts[97], implementedGoCompatibilityContracts[99]},
	"array-length-constants.test":         {implementedGoCompatibilityContracts[5], implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[10], implementedGoCompatibilityContracts[96]},
	"nullable-array-constants.test":       {implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[5], implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[96]},
	"scalar-constants.test":               {implementedGoCompatibilityContracts[99]},
	"text.test":                           {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[13], implementedGoCompatibilityContracts[14]},
	"text-arrows.test":                    {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[9], implementedGoCompatibilityContracts[13]},
	"text-interfaces.test":                {implementedGoCompatibilityContracts[3], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[85], implementedGoCompatibilityContracts[93]},
	"constant-aliases.test":               {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[96], implementedGoCompatibilityContracts[97]},
	"abstract-classes.test":               {implementedGoCompatibilityContracts[98]},
	"result-discard.test":                 {implementedGoCompatibilityContracts[16], implementedGoCompatibilityContracts[28]},
	"source-results.test":                 {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[16], implementedGoCompatibilityContracts[29], implementedGoCompatibilityContracts[56]},
	"collection-results.test":             {implementedGoCompatibilityContracts[5], implementedGoCompatibilityContracts[6], implementedGoCompatibilityContracts[94]},
	"task-results.test":                   {implementedGoCompatibilityContracts[53]},
	"conversion-discard.test":             {implementedGoCompatibilityContracts[0]},
	"assignment-upcast.test":              {implementedGoCompatibilityContracts[49], implementedGoCompatibilityContracts[76]},
	"callback-results.test":               {implementedGoCompatibilityContracts[29]},
	"named-collection-inference.test":     {implementedGoCompatibilityContracts[29]},
	"arrow-bindings.test":                 {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[2]},
	"forward-arrows.test":                 {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[2]},
	"local-arrow-bindings.test":           {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[2]},
	"local-arrow-groups.test":             {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[2]},
	"local-arrow-inference.test":          {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[2]},
	"recursive-loop-arrows.test":          {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[2]},
	"result-function-values.test":         {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[16]},
	"generic-callbacks.test":              {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[2]},
	"generic-literal-context.test":        {implementedGoCompatibilityContracts[0]},
	"generic-callback-return.test":        {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[2]},
	"source-exports.test":                 {implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[4]},
	"module-main.test":                    {implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[4]},
	"named-reexports.test":                {implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[4]},
	"export-aliases.test":                 {implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[4]},
	"optional-terminators.test":           {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[2]},
	"named-go-imports.test":               {implementedGoCompatibilityContracts[22], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[28]},
	"import-aliases.test":                 {implementedGoCompatibilityContracts[22], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[28]},
	"import-unsafe-alias.test":            {implementedGoCompatibilityContracts[39]},
	"import-hygiene.test":                 {implementedGoCompatibilityContracts[4]},
	"go-import-hygiene.test":              {implementedGoCompatibilityContracts[32]},
	"emitted-name-hygiene.test":           {implementedGoCompatibilityContracts[4], implementedGoCompatibilityContracts[32]},
	"target-constants.test":               {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[12]},
	"behavior.test":                       {implementedGoCompatibilityContracts[0]},
	"objectorder":                         {implementedGoCompatibilityContracts[0]},
	"text-unions.test":                    {implementedGoCompatibilityContracts[0]},
	"nullable-interfaces.test":            {implementedGoCompatibilityContracts[0]},
	"readonly-comparison.test":            {implementedGoCompatibilityContracts[0]},
	"scalar-observations.test":            {implementedGoCompatibilityContracts[0]},
	"safe-rendering.test":                 {implementedGoCompatibilityContracts[0]},
	"safe-json-snapshot.test":             {implementedGoCompatibilityContracts[0]},
	"error-extraction-adapter.test":       {implementedGoCompatibilityContracts[0]},
	"generated.test":                      {implementedGoCompatibilityContracts[1]},
	"generated.class.test":                {implementedGoCompatibilityContracts[2]},
	"generated.interface.test":            {implementedGoCompatibilityContracts[3]},
	"linked.test":                         {implementedGoCompatibilityContracts[4]},
	"collections.test":                    {implementedGoCompatibilityContracts[5]},
	"ordered-clear.test":                  {implementedGoCompatibilityContracts[6]},
	"shadow.test":                         {implementedGoCompatibilityContracts[7]},
	"fixedarray.test":                     {implementedGoCompatibilityContracts[8]},
	"array-type-lengths.test":             {implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[96], implementedGoCompatibilityContracts[101]},
	"slicing.test":                        {implementedGoCompatibilityContracts[9]},
	"arrayconversion.test":                {implementedGoCompatibilityContracts[10]},
	"rangematrix.test":                    {implementedGoCompatibilityContracts[11]},
	"bitwise.test":                        {implementedGoCompatibilityContracts[12]},
	"updates.test":                        {implementedGoCompatibilityContracts[13]},
	"nullable.test":                       {implementedGoCompatibilityContracts[14]},
	"nullable-conditions.test":            {implementedGoCompatibilityContracts[14]},
	"nullable-go.test":                    {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[28]},
	"non-null.test":                       {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[28]},
	"nullable-parameters.test":            {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[91]},
	"lexical-context.test":                {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[53]},
	"field-initialization.test":           {implementedGoCompatibilityContracts[15]},
	"result.test":                         {implementedGoCompatibilityContracts[16]},
	"valueswitch.test":                    {implementedGoCompatibilityContracts[17], implementedGoCompatibilityContracts[69]},
	"upstream-go-switch.test":             {implementedGoCompatibilityContracts[17], implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[66], implementedGoCompatibilityContracts[69]},
	"upstream-go-termination.test":        {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[17], implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[66]},
	"switch-flow.test":                    {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[17], implementedGoCompatibilityContracts[53], implementedGoCompatibilityContracts[69]},
	"switch-constants.test":               {implementedGoCompatibilityContracts[17], implementedGoCompatibilityContracts[69]},
	"switch-comparison.test":              {implementedGoCompatibilityContracts[17]},
	"switch-initializers.test":            {implementedGoCompatibilityContracts[17], implementedGoCompatibilityContracts[18]},
	"if-initializers.test":                {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[16]},
	"scoped-assignment.test":              {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[11], implementedGoCompatibilityContracts[18], implementedGoCompatibilityContracts[21]},
	"upstream-go-type-switch.test":        {implementedGoCompatibilityContracts[18], implementedGoCompatibilityContracts[23]},
	"typeswitch.test":                     {implementedGoCompatibilityContracts[18]},
	"execution.test":                      {implementedGoCompatibilityContracts[19]},
	"channels.test":                       {implementedGoCompatibilityContracts[20]},
	"selection.test":                      {implementedGoCompatibilityContracts[21]},
	"select-flow.test":                    {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[21], implementedGoCompatibilityContracts[53]},
	"interop.test":                        {implementedGoCompatibilityContracts[22]},
	"callbacks.test":                      {implementedGoCompatibilityContracts[23]},
	"go-method-expressions.test":          {implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[28]},
	"native-method-expressions.test":      {implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[47], implementedGoCompatibilityContracts[61], implementedGoCompatibilityContracts[62], implementedGoCompatibilityContracts[63], implementedGoCompatibilityContracts[64], implementedGoCompatibilityContracts[72]},
	"class-method-expressions.test":       {implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[16], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[47]},
	"generic-function-values.test":        {implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[47]},
	"contextual-functions.test":           {implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[47]},
	"dynamic-method-callbacks.test":       {implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[47], implementedGoCompatibilityContracts[53], implementedGoCompatibilityContracts[83]},
	"private-task-results.test":           {implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[53]},
	"generic-task-capture.test":           {implementedGoCompatibilityContracts[12], implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[53]},
	"private-task-shift.test":             {implementedGoCompatibilityContracts[12], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[31], implementedGoCompatibilityContracts[53]},
	"generic-private-callbacks.test":      {implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[53]},
	"task-interfaces.test":                {implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[24], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[53]},
	"private-task-interfaces.test":        {implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[24], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[53]},
	"private-variadic-values.test":        {implementedGoCompatibilityContracts[12], implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[28], implementedGoCompatibilityContracts[53]},
	"task-tuples.test":                    {implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[53]},
	"generic-private-tasks.test":          {implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[53]},
	"callback-contracts.test":             {implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[50], implementedGoCompatibilityContracts[53], implementedGoCompatibilityContracts[59], implementedGoCompatibilityContracts[83], implementedGoCompatibilityContracts[104]},
	"contextual-go-private.test":          {implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[53], implementedGoCompatibilityContracts[82]},
	"upstream-go-callback-transport.test": {implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[20], implementedGoCompatibilityContracts[21], implementedGoCompatibilityContracts[53], implementedGoCompatibilityContracts[59]},
	"upstream-go-generics.test":           {implementedGoCompatibilityContracts[59], implementedGoCompatibilityContracts[65], implementedGoCompatibilityContracts[90]},
	"generic-records.test":                {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[59], implementedGoCompatibilityContracts[63]},
	"generic-collection-shapes.test":      {implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[59], implementedGoCompatibilityContracts[63]},
	"generic-literal-order.test":          {implementedGoCompatibilityContracts[5], implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[59], implementedGoCompatibilityContracts[63]},
	"computed-map-keys.test":              {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[1], implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[12], implementedGoCompatibilityContracts[59], implementedGoCompatibilityContracts[63]},
	"map-literals.test":                   {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[5], implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[59], implementedGoCompatibilityContracts[63]},
	"reference-collections.test":          {implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[5], implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[59], implementedGoCompatibilityContracts[63]},
	"named-literals.test":                 {implementedGoCompatibilityContracts[5], implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[12], implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[28], implementedGoCompatibilityContracts[59], implementedGoCompatibilityContracts[60], implementedGoCompatibilityContracts[63]},
	"map-keys.test":                       {implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[5], implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[12], implementedGoCompatibilityContracts[13], implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[21]},
	"collection-inputs.test":              {implementedGoCompatibilityContracts[5], implementedGoCompatibilityContracts[12], implementedGoCompatibilityContracts[23]},
	"private-append-literal.test":         {implementedGoCompatibilityContracts[5], implementedGoCompatibilityContracts[12], implementedGoCompatibilityContracts[28]},
	"private-copy-literal.test":           {implementedGoCompatibilityContracts[5], implementedGoCompatibilityContracts[12], implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[28]},
	"private-fixed-array.test":            {implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[12], implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[28]},
	"private-map-literal.test":            {implementedGoCompatibilityContracts[5], implementedGoCompatibilityContracts[12], implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[28], implementedGoCompatibilityContracts[59]},
	"upstream-go-builtins.test":           {implementedGoCompatibilityContracts[5], implementedGoCompatibilityContracts[6], implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[12]},
	"upstream-go-range-storage.test":      {implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[11], implementedGoCompatibilityContracts[89]},
	"upstream-go-range-control.test":      {implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[87]},
	"upstream-go-storage.test":            {implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[9], implementedGoCompatibilityContracts[68]},
	"upstream-go-select.test":             {implementedGoCompatibilityContracts[20], implementedGoCompatibilityContracts[21]},
	"single-select-store.test":            {implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[21]},
	"paired-select-store.test":            {implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[13], implementedGoCompatibilityContracts[21]},
	"checked-status.test":                 {implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[13], implementedGoCompatibilityContracts[20], implementedGoCompatibilityContracts[21], implementedGoCompatibilityContracts[27]},
	"upstream-go-receivers.test":          {implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[47], implementedGoCompatibilityContracts[104]},
	"upstream-go-equality.test":           {implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[24], implementedGoCompatibilityContracts[46]},
	"comparison-requirements.test":        {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[24], implementedGoCompatibilityContracts[67], implementedGoCompatibilityContracts[70]},
	"comparison-results.test":             {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[12], implementedGoCompatibilityContracts[59]},
	"arithmetic-requirements.test":        {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[12], implementedGoCompatibilityContracts[13], implementedGoCompatibilityContracts[67], implementedGoCompatibilityContracts[70]},
	"upstream-go-control.test":            {implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[21], implementedGoCompatibilityContracts[29]},
	"select-receive-fields.test":          {implementedGoCompatibilityContracts[21], implementedGoCompatibilityContracts[46], implementedGoCompatibilityContracts[104]},
	"select-receive-nested-indexes.test":  {implementedGoCompatibilityContracts[8], implementedGoCompatibilityContracts[21]},
	"struct-constraints.test":             {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[25], implementedGoCompatibilityContracts[26], implementedGoCompatibilityContracts[47]},
	"recursive-comparable-bounds.test":    {implementedGoCompatibilityContracts[47]},
	"recursive-closed-constraints.test":   {implementedGoCompatibilityContracts[47]},
	"recursive-indirect-constraints.test": {implementedGoCompatibilityContracts[47]},
	"recursive-constraint-methods.test":   {implementedGoCompatibilityContracts[47]},
	"recursive-named-constraints.test":    {implementedGoCompatibilityContracts[47]},
	"recursive-array-struct.test":         {implementedGoCompatibilityContracts[47]},
	"recursive-scalar-bounds.test":        {implementedGoCompatibilityContracts[47]},
	"source-interface-constraints.test":   {implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[47], implementedGoCompatibilityContracts[64], implementedGoCompatibilityContracts[72]},
	"source-constraint-composition.test":  {implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[47], implementedGoCompatibilityContracts[64], implementedGoCompatibilityContracts[72], implementedGoCompatibilityContracts[93]},
	"anonymous-bounds.test":               {implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[47], implementedGoCompatibilityContracts[64], implementedGoCompatibilityContracts[72], implementedGoCompatibilityContracts[93]},
	"anonymous-source-bases.test":         {implementedGoCompatibilityContracts[93]},
	"typed-for.test":                      {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[28]},
	"recursive-storage.test":              {implementedGoCompatibilityContracts[0], implementedGoCompatibilityContracts[47]},
	"interfaces.test":                     {implementedGoCompatibilityContracts[24]},
	"generics.test":                       {implementedGoCompatibilityContracts[25]},
	"generictypes.test":                   {implementedGoCompatibilityContracts[26]},
	"assertions.test":                     {implementedGoCompatibilityContracts[27]},
	"levelone.test":                       {implementedGoCompatibilityContracts[28]},
	"leveltwo.test":                       {implementedGoCompatibilityContracts[29]},
	"anonymousstruct.test":                {implementedGoCompatibilityContracts[30]},
	"externalmodule.test":                 {implementedGoCompatibilityContracts[31]},
	"aliases.test":                        {implementedGoCompatibilityContracts[32]},
	"multilink.test":                      {implementedGoCompatibilityContracts[33]},
	"qualifiedaliases.test":               {implementedGoCompatibilityContracts[34]},
	"example.com/application":             {implementedGoCompatibilityContracts[35]},
	"example.com/tagged-application":      {implementedGoCompatibilityContracts[36]},
	"example.com/cgo-application":         {implementedGoCompatibilityContracts[37]},
	"example.com/unsafe-application":      {implementedGoCompatibilityContracts[38]},
	"example.com/unsafe-builtins":         {implementedGoCompatibilityContracts[39]},
	"unsafe-collections.test":             {implementedGoCompatibilityContracts[39]},
	"unsafe-results.test":                 {implementedGoCompatibilityContracts[39]},
	"unsafe-layout-constants.test":        {implementedGoCompatibilityContracts[39]},
	"source-offset-constants.test":        {implementedGoCompatibilityContracts[39]},
	"jsonapi.test":                        {implementedGoCompatibilityContracts[40]},
	"nullable-members.test":               {implementedGoCompatibilityContracts[41]},
	"unsigned.test":                       {implementedGoCompatibilityContracts[42], implementedGoCompatibilityContracts[71]},
	"constructor-constants.test":          {implementedGoCompatibilityContracts[43]},
	"constructor-length-switch.test":      {implementedGoCompatibilityContracts[43]},
	"constructor-nested-guard.test":       {implementedGoCompatibilityContracts[43]},
	"constructor-declarations.test":       {implementedGoCompatibilityContracts[43]},
	"constructor-arrow.test":              {implementedGoCompatibilityContracts[2], implementedGoCompatibilityContracts[0]},
	"constructor-names.test":              {implementedGoCompatibilityContracts[2]},
	"constructor-bound-constants.test":    {implementedGoCompatibilityContracts[44]},
	"constructor-imported-constants.test": {implementedGoCompatibilityContracts[45]},
	"native-struct.test":                  {implementedGoCompatibilityContracts[46]},
	"nativecollections":                   {implementedGoCompatibilityContracts[46], implementedGoCompatibilityContracts[61]},
	"sourcemapruntime":                    {implementedGoCompatibilityContracts[0]},
	"native-struct-method.test":           {implementedGoCompatibilityContracts[47]},
	"external-native-receiver.test":       {implementedGoCompatibilityContracts[48]},
	"inheritance.test":                    {implementedGoCompatibilityContracts[49], implementedGoCompatibilityContracts[50], implementedGoCompatibilityContracts[51]},
	"example.com/hierarchy":               {implementedGoCompatibilityContracts[52]},
	"task.test":                           {implementedGoCompatibilityContracts[53]},
	"finallytask.test":                    {implementedGoCompatibilityContracts[16], implementedGoCompatibilityContracts[53], implementedGoCompatibilityContracts[56]},
	"task-goto.test":                      {implementedGoCompatibilityContracts[53], implementedGoCompatibilityContracts[66]},
	"task-boundaries.test":                {implementedGoCompatibilityContracts[53]},
	"stringconversion.test":               {implementedGoCompatibilityContracts[54]},
	"fetch.test":                          {implementedGoCompatibilityContracts[55]},
	"exception.test":                      {implementedGoCompatibilityContracts[56]},
	"exceptionformatfixture":              {implementedGoCompatibilityContracts[56]},
	"exception-flow.test":                 {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[56]},
	"example.com/exceptions":              {implementedGoCompatibilityContracts[56]},
	"example.com/staticapi":               {implementedGoCompatibilityContracts[57]},
	"http-router.test":                    {implementedGoCompatibilityContracts[58]},
	"nativegenerics.test":                 {implementedGoCompatibilityContracts[59]},
	"pointer-indirection.test":            {implementedGoCompatibilityContracts[13], implementedGoCompatibilityContracts[59], implementedGoCompatibilityContracts[60]},
	"nativegenerics-linked.test":          {implementedGoCompatibilityContracts[59]},
	"nativegenerics-public.test":          {implementedGoCompatibilityContracts[59]},
	"definedtypes.test":                   {implementedGoCompatibilityContracts[60]},
	"definedtypes-linked.test":            {implementedGoCompatibilityContracts[60]},
	"genericstruct.test":                  {implementedGoCompatibilityContracts[61]},
	"genericstruct-linked.test":           {implementedGoCompatibilityContracts[61]},
	"genericinterface.test":               {implementedGoCompatibilityContracts[62]},
	"genericinterface-linked.test":        {implementedGoCompatibilityContracts[62]},
	"genericdefined.test":                 {implementedGoCompatibilityContracts[63]},
	"conversion-contracts.test":           {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[16], implementedGoCompatibilityContracts[63]},
	"assignment-contracts.test":           {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[3], implementedGoCompatibilityContracts[63]},
	"assignability-requirements.test":     {implementedGoCompatibilityContracts[3], implementedGoCompatibilityContracts[20], implementedGoCompatibilityContracts[63]},
	"named-collection-contracts.test":     {implementedGoCompatibilityContracts[11], implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[20], implementedGoCompatibilityContracts[21]},
	"genericdefined-linked.test":          {implementedGoCompatibilityContracts[63]},
	"definedtypemethod.test":              {implementedGoCompatibilityContracts[64]},
	"definedtypemethod-linked.test":       {implementedGoCompatibilityContracts[64]},
	"variadic.test":                       {implementedGoCompatibilityContracts[65]},
	"labels.test":                         {implementedGoCompatibilityContracts[66]},
	"branch-flow.test":                    {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[53], implementedGoCompatibilityContracts[66]},
	"for-post-flow.test":                  {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[53], implementedGoCompatibilityContracts[66]},
	"genericconstraint.test":              {implementedGoCompatibilityContracts[67]},
	"checkedmap.test":                     {implementedGoCompatibilityContracts[68]},
	"signednarrow.test":                   {implementedGoCompatibilityContracts[70]},
	"enum.test":                           {implementedGoCompatibilityContracts[72]},
	"genericclass.test":                   {implementedGoCompatibilityContracts[73]},
	"genericclass-linked.test":            {implementedGoCompatibilityContracts[73], implementedGoCompatibilityContracts[75]},
	"recursivedefined.test":               {implementedGoCompatibilityContracts[74]},
	"recursive-alias.test":                {implementedGoCompatibilityContracts[74], implementedGoCompatibilityContracts[78]},
	"recursivedefined-linked.test":        {implementedGoCompatibilityContracts[74]},
	"genericclassstatic.test":             {implementedGoCompatibilityContracts[75]},
	"genericinheritance.test":             {implementedGoCompatibilityContracts[76]},
	"genericinheritance-linked.test":      {implementedGoCompatibilityContracts[76]},
	"genericvirtual.test":                 {implementedGoCompatibilityContracts[77]},
	"genericvirtual-linked.test":          {implementedGoCompatibilityContracts[77]},
	"genericalias.test":                   {implementedGoCompatibilityContracts[78]},
	"generic-alias-interop.test":          {implementedGoCompatibilityContracts[78]},
	"genericalias-linked.test":            {implementedGoCompatibilityContracts[78]},
	"gotypesetconstraint.test":            {implementedGoCompatibilityContracts[79]},
	"customconstraint.test":               {implementedGoCompatibilityContracts[79]},
	"genericjson.test":                    {implementedGoCompatibilityContracts[80]},
	"definedstruct.test":                  {implementedGoCompatibilityContracts[81]},
	"sourcetypeset.test":                  {implementedGoCompatibilityContracts[82]},
	"sourcetypeset-linked.test":           {implementedGoCompatibilityContracts[82]},
	"genericmethod.test":                  {implementedGoCompatibilityContracts[83]},
	"bound-generic-methods.test":          {implementedGoCompatibilityContracts[83]},
	"genericmethod-linked.test":           {implementedGoCompatibilityContracts[83]},
	"genericmethod-scopes.test":           {implementedGoCompatibilityContracts[83]},
	"native-generic-inference.test":       {implementedGoCompatibilityContracts[59], implementedGoCompatibilityContracts[83]},
	"integer-range.test":                  {implementedGoCompatibilityContracts[84]},
	"interface-inheritance-linked.test":   {implementedGoCompatibilityContracts[85]},
	"type-parameter-conversion.test":      {implementedGoCompatibilityContracts[86]},
	"conversion-requirements.test":        {implementedGoCompatibilityContracts[86]},
	"conversion-imports.test":             {implementedGoCompatibilityContracts[86]},
	"iterator-range.test":                 {implementedGoCompatibilityContracts[87]},
	"iterator-exception-control.test":     {implementedGoCompatibilityContracts[56], implementedGoCompatibilityContracts[87]},
	"class-field-initializer.test":        {implementedGoCompatibilityContracts[88]},
	"ordered-fields.test":                 {implementedGoCompatibilityContracts[88]},
	"inherited-fields.test":               {implementedGoCompatibilityContracts[88]},
	"constrained-range.test":              {implementedGoCompatibilityContracts[89]},
	"dependent-bounds.test":               {implementedGoCompatibilityContracts[90]},
	"source-generic-bounds.test":          {implementedGoCompatibilityContracts[91]},
	"constraint-intersections.test":       {implementedGoCompatibilityContracts[82], implementedGoCompatibilityContracts[91]},
	"parameter-intersections.test":        {implementedGoCompatibilityContracts[82], implementedGoCompatibilityContracts[91]},
	"constrained-callback-calls.test":     {implementedGoCompatibilityContracts[14], implementedGoCompatibilityContracts[16], implementedGoCompatibilityContracts[19], implementedGoCompatibilityContracts[23], implementedGoCompatibilityContracts[47]},
	"constraint-methods.test":             {implementedGoCompatibilityContracts[79], implementedGoCompatibilityContracts[91]},
	"native-constraint-methods.test":      {implementedGoCompatibilityContracts[79], implementedGoCompatibilityContracts[91], implementedGoCompatibilityContracts[101]},
	"imported-constraints.test":           {implementedGoCompatibilityContracts[82], implementedGoCompatibilityContracts[91]},
	"method-contracts.test":               {implementedGoCompatibilityContracts[85], implementedGoCompatibilityContracts[92]},
	"go-interface-inheritance.test":       {implementedGoCompatibilityContracts[92]},
	"anonymous-go-interface.test":         {implementedGoCompatibilityContracts[93]},
	"complex-numbers.test":                {implementedGoCompatibilityContracts[94]},
	"upstream-go-complex.test":            {implementedGoCompatibilityContracts[72], implementedGoCompatibilityContracts[94]},
	"numeric-literals.test":               {implementedGoCompatibilityContracts[95]},
	"numeric-contexts.test":               {implementedGoCompatibilityContracts[96]},
	"generic-numeric.test":                {implementedGoCompatibilityContracts[97]},
	"generic-closers.test":                {implementedGoCompatibilityContracts[11], implementedGoCompatibilityContracts[91]},
}

func TestImplementedGoCompatibilityCoverageIsComplete(t *testing.T) {
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate compiler test directory")
	}
	directory := filepath.Dir(currentFile)
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}

	helperNames := map[string]bool{
		"runGeneratedGoDifferentialTest":                 true,
		"runGeneratedGoDifferentialTestWithModule":       true,
		"runGeneratedGoDifferentialTestInExistingModule": true,
	}
	observed := map[string]string{}
	fileset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, "_test.go") || name == "differential_test.go" || name == filepath.Base(currentFile) {
			continue
		}
		path := filepath.Join(directory, name)
		contents, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if strings.Contains(string(contents), "\"generated_test.go\"") {
			t.Errorf("%s writes a generated runtime test directly; use the isolated differential harness", name)
		}
		file, parseErr := parser.ParseFile(fileset, path, contents, 0)
		if parseErr != nil {
			t.Fatalf("parse %s: %v", name, parseErr)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, isCall := node.(*ast.CallExpr)
			if !isCall {
				return true
			}
			if selector, selected := call.Fun.(*ast.SelectorExpr); selected && selector.Sel.Name == "Command" {
				if identifier, identified := selector.X.(*ast.Ident); identified && identifier.Name == "exec" && len(call.Args) >= 2 && stringLiteral(call.Args[0]) == "go" {
					operation := stringLiteral(call.Args[1])
					if operation == "test" || operation == "run" {
						t.Errorf("%s invokes go %s directly; use the isolated differential harness", name, operation)
					}
				}
			}
			identifier, identified := call.Fun.(*ast.Ident)
			if !identified || !helperNames[identifier.Name] || len(call.Args) < 3 {
				return true
			}
			scenario := stringLiteral(call.Args[2])
			if scenario == "" {
				t.Errorf("%s differential scenario must use a literal module identifier", name)
				return true
			}
			if previous, duplicate := observed[scenario]; duplicate {
				t.Errorf("differential scenario %q is duplicated in %s and %s", scenario, previous, name)
			} else {
				observed[scenario] = name
			}
			return true
		})
	}

	for scenario := range differentialGoCompatibilityScenarios {
		if _, exists := observed[scenario]; !exists {
			t.Errorf("registered Go compatibility scenario %q has no differential test", scenario)
		}
	}
	for scenario, file := range observed {
		if _, registered := differentialGoCompatibilityScenarios[scenario]; !registered {
			t.Errorf("differential scenario %q in %s is not classified in the implemented compatibility registry", scenario, file)
		}
	}

	coveredContracts := map[string][]string{}
	for scenario, contracts := range differentialGoCompatibilityScenarios {
		for _, contract := range contracts {
			coveredContracts[contract] = append(coveredContracts[contract], scenario)
		}
	}
	implemented := map[string]bool{}
	for _, contract := range implementedGoCompatibilityContracts {
		if implemented[contract] {
			t.Errorf("implemented Go compatibility contract is duplicated: %q", contract)
		}
		implemented[contract] = true
		if len(coveredContracts[contract]) == 0 {
			t.Errorf("implemented Go compatibility contract has no independent differential scenario: %q", contract)
		}
	}
	for contract, scenarios := range coveredContracts {
		if !implemented[contract] {
			t.Errorf("scenarios %v claim unknown Go compatibility contract %q", scenarios, contract)
		}
	}
}

func stringLiteral(expression ast.Expr) string {
	literal, ok := expression.(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return ""
	}
	value, err := strconv.Unquote(literal.Value)
	if err != nil {
		return ""
	}
	return value
}

---
title: Compatibility reference
description: Supported Go toolchains and platforms, direct Go type connectivity, generated-Go guarantees, and C boundary matrices.
---

# Compatibility reference

## Toolchains and platforms

| Area | v0.4 contract |
| --- | --- |
| Go source compatibility | Go 1.23 through Go 1.27 |
| Release compiler | Built with Go 1.27 |
| Full CI platforms | Linux, macOS, Windows on the current toolchain matrix |
| Release archives | Linux amd64/arm64, macOS amd64/arm64, Windows amd64 |
| Generated cross-builds | Linux amd64/arm64, macOS arm64, Windows amd64 with CGO disabled |

Direct package import reads versioned Go export data. Support for a newer Go minor release may require a matching Kinmokusei release.

**Since v0.4.19.** Keika honors `GOTOOLCHAIN` from the environment or
`go env -w`. For example, `GOTOOLCHAIN=go1.26.10 keika build` uses the
installed Go 1.26.10 even if the `go` launcher bundles an older version.
If the requested toolchain is unavailable locally, the command fails
without downloading Go. `local` selects the bundled version.

In `auto` and `path` modes, the `go.mod` enclosing the launch directory can
raise the minimum version. Keika ignores `go.work` and pins the selection
for the process. The `path` and `+path` modes exclude cached distributions.
Check the build's `-licenses/INDEX.json` for the selected toolchain.

## Go interop connectivity

<span class="status-label status-implemented">Implemented</span>

Constants, functions, variables, all Go basic types, named/alias/anonymous types, structs/fields/tags, pointers, nil, methods, multiple results, raw errors, conversions, variadics, callbacks, interfaces/assertions/type switches, generics, named collections, channels/select/goroutines/defer, target-aware loading, CGO loading, and explicit supported unsafe operations.

Package import success and symbol support are separate. Unused unsupported exports do not reject a package; used reachable shapes do. `interop audit` reports safe, unsafe-required, unsupported, and load-failure categories separately.

## Generated Go

<span class="status-label status-implemented">Implemented</span>

Generated source is deterministic, formatted, standalone, buildable, and free of machine-specific paths or an unnecessary compiler runtime. Where a source type has a stable representation, public packages expose ordinary Go APIs usable from an external Go module.

Exact generated helper names are compiler-owned except where the docs explicitly state a public API. Pre-1.0 source and generated API compatibility can change with migration notes; v0.4.6 intentionally changes text contracts despite its patch version.

## Outgoing C ABI

| Supported | Rejected from stable boundary |
| --- | --- |
| `boolean`, fixed-width integers, `byte`/`uint8`, floats, fixed-width native enums, `void` | machine-width `int`/`uint`, strings, collections, objects/classes/interfaces, pointers, channels, errors |

Gateways use status/out conventions, panic containment, explicit ASCII symbols, canonical manifests, fingerprints, and compatibility checks.

v0.4.12 rejects names that conflict with C/C++ keywords,
Go predeclared names, known standard/cgo declarations or compiler metadata
before file output. Source names such as `outResult` and `arg0` remain usable;
see [Export a C ABI](../guide/c-ffi#export-a-c-abi) for naming restrictions.

v0.4.12 uses outgoing manifest schema 2 to compare semantic
types and enum member values. Enum renumbering/removal and same-transport
semantic changes are breaking; preserving existing values while adding members
is compatible. Legacy schema 1 baselines require regeneration from their
original sources. See [Detect ABI breaks](../guide/c-ffi#detect-abi-breaks).

## Incoming C FFI schema 1

The published v0.4.4 surface includes fixed/C-width scalars, borrowed/copying
strings and byte buffers, released owned strings/bytes/typed arrays,
enum/POD/tagged-union values, call-scoped and registered callbacks, retained
registration string/byte inputs, opaque handles, status/out errors, target link
flags and thread-safe/serialized/thread-affine policies.

v0.4.6 adds typed borrowed/retained arrays, typed callback array inputs,
multiple handles/call-scoped callbacks and `mainThread`. These extensions
require a [matching compiler](../project/releases#v046-highlights).
Unsupported or ambiguous pointer/ownership shapes are rejected before cgo
generation; the checked JSON manifest is the supported input. See the
[manifest reference](./c-ffi-manifest) for exact combinations and lifetimes.

## Behavioral compatibility evidence

The runtime contract registry contains 118 implemented Go-equivalent groups. Each group has an independent Go comparison.

See [Quality promise](../project/quality) for the oracle and generated-artifact gates.

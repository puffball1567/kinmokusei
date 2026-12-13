---
title: Project-file reference
description: Exact kinmokusei.toml sections, canonical kinmokusei.lock contents, target resolution, and dependency rules.
---

# Project-file reference

Projects use strict `kinmokusei.toml` input and a compiler-written canonical JSON `kinmokusei.lock`. Unknown/duplicate sections and keys are rejected.

The manifest accepts the sections and quoted string values documented here,
not every TOML feature. For example, write `cgo = "enabled"`, not a Boolean,
and write build tags as one comma-separated string, not a TOML array.

v0.4.12 preserves manifest comments and existing layout when
`install`, `deps add`, `deps update`, or `deps remove` changes dependencies.
Only affected values/entries are edited; unrelated table/key order, spacing,
string spelling, and LF/CRLF line endings remain intact. New entries use a
stable order, and missing tables are appended. An inline comment on a removed
entry becomes a standalone comment; empty tables and their comments remain.
An unchanged manifest stays byte-identical. Adding a line after a final line
without a newline necessarily inserts a line break.

The resulting manifest and lock are committed together; dependency-resolution
failure restores the original files, including their comments and formatting.

## Complete example

```toml
[project]
name = "example"
version = "0.1.0"
go-module = "example.com/example"
go-version = "1.23"

[target]
goos = "linux"
goarch = "amd64"
cgo = "disabled"
tags = "production"

[go.interop]
unsafe = "deny"

[go.dependencies]
"github.com/google/uuid" = "v1.6.0"
"example.com/local/api" = "v0.1.0"

[go.replacements]
"example.com/local/api" = "./local-api"
```

## `[project]`

| Key | Required | Meaning |
| --- | --- | --- |
| `name` | Yes | Project identity |
| `version` | Yes | Project version |
| `go-module` | Yes | Generated Go module path |
| `go-version` | Yes | Go language/toolchain version in `1.N` or `1.N.P` form |

All four keys are required. Source inputs are resolved below the project root; `source` is not a supported key.

v0.4.12 validates `version` as a complete semantic version
without `v`: for example `1.0.0-rc-1` or `1.0.0-rc-1+build-1`. Prerelease and
build identifiers may contain ASCII letters, digits and hyphens, separated by
dots. Empty identifiers and leading zeros in core numbers or numeric prerelease
identifiers are rejected. Build identifiers may contain leading zeros.

## `[target]`

| Key | Values |
| --- | --- |
| `goos` | Go target OS |
| `goarch` | Go target architecture |
| `cgo` | `auto`, `enabled`, or `disabled` |
| `tags` | Canonicalized unique build tags |

Omitted GOOS/GOARCH resolve to compiler-host values, not ambient process overrides. Cross-target `auto` CGO becomes disabled. The lock controls package loading, checking, building, and execution.

**Since v0.4.16.** To build a WebAssembly application for the browser, set the target in the project manifest.

```toml
[target]
goos = "js"
goarch = "wasm"
cgo = "disabled"
```

Refresh the lock with `keika deps lock` after changing the target. Run
`keika build -o app.wasm` to produce the module and its `app.wasm-licenses`
directory. Use the `wasm_exec.js` that matches the Go toolchain used for the
build. The browser host also supplies the imports declared by any
`//go:wasmimport` directives in Go dependencies. Since v0.4.17, you can also
[declare host functions in Kinmokusei](./go-interop#webassembly-host-functions).
For [host callbacks and string arguments](./go-interop#calling-kinmokusei-from-the-host)
(since v0.4.18), set `[project].go-version` to at least `"1.24"` before locking.
For WASI Preview 1, use `goos = "wasip1"` with the same architecture and
CGO settings. See [running Wasm](./cli#running-webassembly) and
[building a reusable reactor](./cli#building-a-wasi-reactor).

### Target branches in source

**Since v0.4.18.** Use a directive on its own line to select imports,
re-exports or declarations in a `.km` module. Both implementations can
provide the same name.

```ts
//km:if js && wasm
//go:wasmimport screen width
export function width(): int32
//km:else
export function width(): int32 { return 800 }
//km:endif
```

Conditions accept tag names, `!`, `&&`, `||` and parentheses. Tags match the
exact GOOS, GOARCH, enabled `cgo`, or explicit `[target].tags` values. Use
`js && wasm` for browser builds and `wasip1 && wasm` for WASI. Avoid using
platform names as custom tags. Branches can nest. Each `//km:if` needs a
matching `//km:endif` and allows one optional `//km:else`.

The compiler lexes the whole file and parses only the selected tokens.
The lock probe, compiler and editor use the consumer's target when reading
dependencies. A standalone file outside a project uses the compiler host.
After changing the manifest target, run `keika deps lock` again.

Manifest dependencies and package-level requirements still apply. A library
supporting both desktop cgo and Web should omit a global `cgo = "enabled"`
requirement and select the native import inside the appropriate branch.

## `[go.interop]`

`unsafe` is `deny` by default and may be set to `allow` project-wide. Allowing it permits use of supported unsafe boundary shapes; it does not add memory-safety guarantees.

## Dependencies and replacements

`[dependencies]` records exact external `.km` package versions; `[replace]`
declares consumer-owned local overrides, including sibling paths and overrides
of transitive source dependencies. These are separate from the Go dependency
and replacement sections. See [external source packages](../guide/external-packages)
for the acquisition, automatic alias and local-development workflows.

Go dependencies require complete versions, including complete pseudo-versions;
source dependencies require complete tags matching their package manifests.

v0.4.12 accepts hyphens inside prerelease identifiers, such
as `v1.0.0-rc-1`, through add/update, direct/transitive source imports, Go
dependencies and offline lock/cache verification. Dependencies use complete
**canonical Go module versions** with a `v` prefix. Queries/shorthands such as
`latest`, `v1` or `v1.2` and arbitrary build metadata such as
`v1.0.0+build-1` are rejected instead of silently rewritten. The special
`+incompatible` suffix is preserved according to Go's module rules. Module path
major suffixes must match, for example `example.com/lib/v2@v2.0.0-rc-1`.
See [Go module versions](https://go.dev/ref/mod#versions).

Project metadata can use full SemVer build identifiers, but a distributed
source package's version must exactly match its requested canonical module
identity. Publish `1.0.0-rc-1` as `v1.0.0-rc-1`; do not depend on
`v1.0.0+build-1` as a distinct downloadable release.

Go replacements are project-relative local paths inside the project root and
must correspond to declared Go dependencies. Source `[replace]` entries can
point to sibling projects; these distinct policies are not interchangeable.

Only explicit dependency commands may resolve or mutate the graph. Normal compilation validates the lock and uses the graph read-only/offline.

## `[package]` and `[exports]`

Applications need no `[package]` section. A distributable source library uses:

```toml
[package]
entry = "index.km"
min-kinmokusei = "0.4.4"
backend = "go"
license = "MIT"

[exports]
"format" = "src/format.km"
```

| Package key | Required | Meaning |
| --- | --- | --- |
| `entry` | Yes | Canonical relative `.km` file selected by the package module path |
| `min-kinmokusei` | Yes | Complete minimum compiler version, without leading `v` |
| `backend` | Yes | Currently `go` |
| `license` | Yes | Nonempty author-provided identifier; no license text is generated |

The library's `[project].go-module` is its canonical source module identity.
`[project].version` must match the requested tag without its leading `v`, and
the accompanying `go.mod` uses the same module path. Its `[project].go-version`
is also a minimum requirement on the consumer's selected Go version.

An `[exports]` key names a public submodule, and its value names the source
file. Paths are canonical slash-separated paths without a leading `./`, parent
traversal, or backslashes; source targets end in `.km` and stay inside the
library root, including after symlink resolution. Internal `.git` and
`.kinmokusei` paths cannot supply package source. A file-level `export` then
chooses the available declarations within that file. An undeclared submodule
is not public merely because its source file contains exports.

In a library, `[target].goos`/`goarch` constrain the consumer to the written
target; omitted values impose no corresponding source-package requirement.
`cgo = "enabled"` requires CGO, and every declared tag must be active. These
requirements are validated, not merged into or enabled on the consumer's target.
A library whose Go dependency provides both a native cgo implementation and
a `js/wasm` implementation can leave `cgo` unset or set it to `"auto"`.
Go build constraints then select the implementation for the consumer's target.
Only the consuming project supplies local overrides. Since v0.4.15,
the library's `[go.replacements]` entries are ignored during dependency
resolution, and its `[go.dependencies]` still contribute version requirements.
Building the library as the root project uses its own replacements.

## `[imports]`

Available since v0.4.3. Each quoted key is a source import prefix; its
quoted value must exactly match a direct `[dependencies]` module:

```toml
[dependencies]
"example.com/command" = "v0.1.0"

[imports]
"cli" = "example.com/command"
```

`cli` resolves to the package entry; `cli/flags` resolves to the canonical
`example.com/command/flags` export. The same rules apply to `export ... from`.

`keika deps add` automatically writes an alias from the module's last path
component, skipping a trailing semantic major-version component such as `/v2`.
Use `--alias <name>` to override that choice. Automatic registration rejects
overlapping existing aliases without overwriting them, and participates in the
dependency/lock transaction. Updates preserve the choice; removal deletes the
corresponding aliases. Transitive dependencies do not acquire consumer aliases.

- Prefixes are canonical, slash-separated, non-relative paths. Characters are
  ASCII letters, digits, `_`, `@`, `.`, `-` and `/`; the first character must be
  a letter, digit, `_` or `@`. Empty paths, dot segments, trailing/repeated
  slashes, backslashes, drive paths and whitespace are rejected.
- `kinmokusei` and its subpaths are reserved. Aliases cannot equal, contain, or
  be a parent prefix of a declared canonical dependency path or the project's
  own module path.
- Matching uses slash boundaries and the longest alias prefix. Expansion
  happens once: alias chains, submodule targets, local filesystem targets,
  undeclared/transitive-only targets and Go-only dependencies are rejected.
- Resolution uses the importing package's own `[imports]`. Consumer aliases
  do not override dependency manifests. `import go` never expands these aliases.
- Aliases do not create dependencies or alter package/type identity. The lock
  keeps canonical module paths and hashes; changing `[imports]` requires an
  explicit `keika deps lock`, like other manifest changes. Normal compilation
  and editor operations do not rewrite the manifest or lock.

## Lock contents

The canonical lock records:

- manifest hash and selected Go version;
- resolved GOOS, GOARCH, tags, and CGO state;
- module graph and checksums;
- project-relative replacements;
- generated `go.mod` and `go.sum` hashes;
- recognized root license-file paths and hashes.

It contains no machine-specific absolute paths. Modified or missing generated module/lock/license files are validation errors.

Schema 4 additionally records source-package edges, hashes and license identifiers,
and includes the Go module file contents needed by `deps fetch`. Existing Go-only
schema 3 locks remain readable. Fetch verifies and restores the locked graph;
it does not re-resolve versions or modify the lock.

## License inventory

Recognized root files use `LICENSE`, `LICENCE`, and `COPYING` families. `NOTICE` alone is not classified as a license. The compiler reports paths and SHA-256 hashes; it does not infer SPDX identifiers from prose or claim legal compliance.

---
title: Standard modules
description: Public API reference for compiler-managed Kinmokusei console, HTTP, Wasm and checked input modules.
---

# Standard modules

`kinmokusei/*` is reserved for compiler-managed source modules. The implemented
modules are the exact paths `kinmokusei/console`, `kinmokusei/http` (since
v0.2.0), `kinmokusei/input` (since v0.4.10), `kinmokusei/wasm` and `kinmokusei/browser` (since v0.4.18). Unknown,
differently cased, traversal-like, or otherwise noncanonical reserved paths are
rejected.

## Waiting for a browser frame

**Since v0.4.18.** On `js/wasm`, `nextFrame(): float64` waits for one
`requestAnimationFrame` callback. It returns the browser timestamp in
milliseconds. Each call registers a fresh callback and releases it after use.

```ts
import { nextFrame } from "kinmokusei/browser"
import { console } from "kinmokusei/console"

function main(): void {
  for (let i = 0; i < 3; i++) {
    const time = nextFrame()
    console.log(time)
  }
}
```

Call this from the application's main loop or a separate goroutine.
The waiting goroutine yields so the browser can deliver the frame. A
synchronous JavaScript-to-Go callback must return before the next frame can
run. Calling `nextFrame()` directly inside that callback can deadlock.
Background tabs may pause delivery. A host such as Node.js must supply
`requestAnimationFrame` itself. Use [target branches](./project-files#target-branches-in-source)
to isolate the browser import.

## Reading Wasm host data

**Since v0.4.18.** The `kinmokusei/wasm` helpers accept a nonempty `byte[]`
and a synchronous callback of type `(dst: *byte, capacity: uint32) => uint32`.
With a Go 1.24+ Wasm target, the callback can be a host import.

```ts
import { readHostText } from "kinmokusei/wasm"

//go:wasmimport clipboard read
function readClipboard(dst: *byte, capacity: uint32): uint32

function paste(): Result<string> {
  return readHostText(makeSlice[byte](4096), readClipboard)
}
```

The host writes at most `capacity` bytes and returns the number written.
Both helpers reject an empty or oversized buffer before calling the host
and return an error if the reported count exceeds the supplied length.
The host may return zero for empty data.

- `readHostBytes` returns a `Result<bstring>` snapshot of the used bytes,
  including any NUL or non-UTF-8 bytes.
- `readHostText` returns `Result<string>` and rejects malformed UTF-8.

These checks validate the returned count and data. The host still has
direct access to guest memory and must respect the
[memory contract](./go-interop#sharing-buffers-and-structures).

## `kinmokusei/console` API

<<< ../snippets/console.km{ts}

Run the example with `keika run console.km` to see this output.

<<< ../snippets/console.stdout{text}

`console.log` writes to standard output. `console.warn` and `console.error`
write to standard error. All three use the same formatting and add a newline.
For example, `console.warn("retry %d", 2)` writes `retry 2` to standard error.

When the first argument is text and at least one more argument is present,
these methods interpret the following placeholders.

| Placeholder | Output |
| --- | --- |
| `%s` | Default text representation of a value |
| `%d` | Number, including conversion of numeric text and booleans |
| `%i` | Signed decimal integer prefix |
| `%f` | Floating-point number prefix |
| `%j` | Compact JSON using the value's JSON field names and tags |
| `%O` | Inspect a value to depth 2 |
| `%o` | Inspect a value to depth 4 |
| `%c` | Consumes a style argument with no output |
| `%%` | A single percent sign without consuming an argument |

A missing argument leaves its placeholder in the text. Unrecognized
placeholders stay literal. Extra values are appended with spaces. When
numeric conversion fails, the method prints `NaN`. Numbers and collections
use Kinmokusei's native value representations.

`%j` follows the [JSON snapshot rules](./built-ins#json-snapshots). A detected
cycle produces `[Circular]`. Other encoding failures, such as attempting to
serialize a function, produce `[Unserializable]`.

`%O` and `%o` quote strings and show array elements, exported Go struct field
names, and map entries. Map entries are sorted by their rendered text.
A reference back to a value being inspected appears as `[Circular]`. At the
depth limit, nested values appear as labels such as `[Array]` or `[Object]`.
The root is at depth zero, and following a pointer uses one level. A typed
nil value such as a nil pointer or slice appears as `null`.

`println` prints its arguments separated by spaces and adds a newline.
`print` prints without a trailing newline and inserts a space between adjacent
non-string values. Both treat percent sequences as literal text. All five
entry points take zero or more arguments, return `void`, and discard write errors.

Direct calls can read verified-text collections and records for formatting.
`console.log("labels", labels)` shows the `string[]` as one argument.
`console.log(values...)` expands the elements of an `interface{}[]` as separate
arguments. Imports with aliases and re-exports retain the direct-call behavior.
A stored function, such as `const log = console.log`, uses the ordinary
`interface{}` argument checks.

## `kinmokusei/input` API

```ts
import { decodeInput, bindInput } from "kinmokusei/input";
```

```text
function decodeInput<Raw, Value>(
  read: () => Result<Raw>,
  construct: (raw: Raw) => Result<Value>,
): Result<Value>;

function bindInput<Raw, Value>(
  read: () => Result<Raw>,
  construct: (raw: Raw) => Result<Value>,
  publish: (value: Value) => void,
): Result<void>;
```

`decodeInput` calls `read` once and, only on success, calls `construct` once.
`bindInput` additionally invokes `publish` once after construction succeeds.
Errors stop later stages and are returned unchanged. Panics propagate; callback
side effects are not rolled back. `Result<void>` is handled as one error, not a
value/error pair: use `const [err] = bindInput(...)` for explicit handling,
or `bindInput(...)?` to propagate it from a Result-returning function.

Supply a concrete, fresh raw DTO reader and a checked native constructor.
Neither function exposes an unconstrained writable destination to Go or
automatically validates, deep-copies or decodes a type. Struct, class, nullable
and collection results keep their ordinary checked construction and assignment
semantics. No extra runtime is required: these functions ship as embedded
Kinmokusei source.

The [input adapter guide](../guide/input-adapters) gives the complete boundary,
aliasing and framework-policy contract and an executable example.

## `kinmokusei/http` API

### Import

```ts
import { App, Context, Response, fetch, fetchLimited } from "kinmokusei/http";
```

The module is embedded in the compiler and compiled as Kinmokusei source with the application. It uses ordinary `net/http`, `context`, `errors`, and `io` packages and adds no separate runtime.

### `Response`

```text
struct Response {
  public status: int;
  public headers: http.Header;

  public function ok(): boolean;
  public function header(name: bstring): bstring;
  public function text(): Result<string>;
  public function rawText(): bstring;
  public function bytes(): byte[];
}
```

`ok()` reports a status from 200 through 299. `header` returns raw Go header
bytes. `text()` validates UTF-8 and returns an error on invalid input;
`rawText()` returns the unvalidated body as immutable bytes. `bytes()` returns
a new mutable slice copy so callers cannot mutate the stored response body.

### Fetch functions

```text
function fetch(ctx: context.Context, url: string): Result<Response>;
function fetchLimited(ctx: context.Context, url: string, maxResponseBytes: int64): Result<Response>;
function send(request: *http.Request, maxResponseBytes: int64): Result<Response>;
function sendWith(client: *http.Client, request: *http.Request, maxResponseBytes: int64): Result<Response>;
```

`fetch` uses a 4 MiB default limit. `fetchLimited` builds a GET request with the supplied context. `send` uses `http.DefaultClient`; `sendWith` accepts an explicit client.

The implementation rejects nil clients/requests and negative limits, closes every received response body, reads at most limit plus one byte, reports an oversized response, and clones headers before returning. Context cancellation is the original Go `context.Context` contract.

The [bounded HTTP fetch recipe](../examples/bounded-http-fetch) exercises the exact-limit success and oversize failure paths against a local test server.

### `Context`

```text
class Context {
  constructor(public writer: http.ResponseWriter, public request: *http.Request);

  public function path(name: bstring): bstring;
  public function query(name: bstring): bstring;
  public function header(name: bstring): bstring;
  public function context(): context.Context;
  public function cookie(name: bstring): Result<*http.Cookie>;
  public function setCookie(cookie: *http.Cookie): void;
}
```

The class preserves direct access to the original writer and request. Path values use `Request.PathValue`; query/header/cookie behavior delegates to the corresponding Go APIs.

### `App`

```text
class App implements http.Handler {
  constructor();

  public function handle(method: bstring, pattern: bstring, handler: (ctx: Context) => void): void;
  public function get(pattern: bstring, handler: (ctx: Context) => void): void;
  public function post(pattern: bstring, handler: (ctx: Context) => void): void;
  public function put(pattern: bstring, handler: (ctx: Context) => void): void;
  public function patch(pattern: bstring, handler: (ctx: Context) => void): void;
  public function delete(pattern: bstring, handler: (ctx: Context) => void): void;
  public function handler(): http.Handler;
  public function serveHTTP(writer: http.ResponseWriter, request: *http.Request): void;
}
```

Routes delegate `METHOD pattern` matching and path variables to Go 1.23's `http.ServeMux`. `handler()` returns the app as the original Go interface. There is no hidden server lifecycle; serve, timeout, shutdown, TLS, and listener policy remain ordinary Go application choices.

### Concurrency

The module composes with `Task<Result<Response>>`, but it does not automatically inherit request contexts. Pass `ctx.context()` explicitly when starting request-scoped work.

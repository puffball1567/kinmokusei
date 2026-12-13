# Browser frames and Wasm memory

Use a build of keika with target branches and `kinmokusei/browser`, and Go
1.24 or newer. Run these commands in this directory.

```sh
keika deps fetch --offline
keika build -o app.wasm
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" .
python3 -m http.server 8000 --bind 127.0.0.1
```

Open <http://127.0.0.1:8000/> in a visible browser tab. Each of three
frames should show 金木犀, a timestamp in milliseconds and the coordinates
`1.5, -2.25, 3, 4.5`. Use the Go runtime script from the build toolchain.
Include the appropriate Go license when distributing it.

The host copies each string and point array into a separate
`WebAssembly.Memory`, simulating an independent library module.
The demo owns the destination ranges at offsets 0 and 64.

## Using an Emscripten module

Allocate storage through the receiving library. Here `library` is the
initialized Emscripten module and `memory` is the Go instance's
`exports.mem`. Inside the synchronous host import, use the actual byte
length and the two points from the example.

```js
const size = length + 1
const dst = library._malloc(size + 16)
if (!dst) throw new Error("Wasm allocation failed")
try {
  const heap = library.HEAPU8
  const base = dst >>> 0
  copyFromGuest(memory, points, 16, heap.subarray(base, base + 16))
  copyFromGuest(memory, ptr, length, heap.subarray(base + 16, base + 16 + size), { cString: true })
  // Call the library synchronously with points at dst and the label at dst + 16.
} finally {
  library._free(dst)
}
```

This assumes wasm32, exported allocation functions, and two consecutive
pairs of little-endian float32 values. Verify element sizes, padding, and
ownership against the library ABI. A library that retains a pointer needs
its own lifetime management. For frequent draws, reuse a destination
allocation and take a fresh heap view after any call that can grow memory.
Never pass a guest offset directly to a different memory.

To try the native branch, remove the target table in a copy of the example,
run `keika deps lock --offline`, then `keika run`.

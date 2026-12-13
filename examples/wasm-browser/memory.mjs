// Supply a view of an allocation in the receiving module, acquired after
// any call that might grow its memory. Never retain the source view.
export function copyFromGuest(memory, offset, byteLength, destination, { cString = false } = {}) {
  if (!Number.isInteger(byteLength) || byteLength < 0 || byteLength > 0xffffffff ||
      !Number.isInteger(offset) || offset < -0x80000000 || offset > 0xffffffff) {
    throw new RangeError("Invalid wasm32 range")
  }
  if (!(destination instanceof Uint8Array) || byteLength + (cString ? 1 : 0) > destination.byteLength) {
    throw new RangeError("Destination allocation too small")
  }
  const bytes = new Uint8Array(memory.buffer, offset >>> 0, byteLength)
  if (cString && bytes.includes(0)) throw new TypeError("Embedded NUL in C string")
  destination.set(bytes)
  if (cString) destination[byteLength] = 0
}

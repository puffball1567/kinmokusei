package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123BuiltinRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "builtins.km")
	const km = `
type Buffer = distinct byte[];
struct ArrayField { public items: [3]int; }

export function Transfer(dst: byte[], raw: bstring): (byte[], int) {
  const copied = copy(dst, raw);
  const result = append(Buffer(dst), raw...);
  return result, copied;
}

export function Overlap(values: int[], lo: int, hi: int): int {
  const to = values[:hi];
  const source = values[lo:];
  const copied = copy(to, source);
  clear(values[hi:]);
  return copied;
}

export function ArrayLengths(): (int, int, int) {
  const p: *ArrayField = nil;
  const unevaluated = cap(p.items);
  let calls = 0;
  const evaluate = (): *[3]int => {
    calls++;
    return nil;
  };
  const evaluated = cap(evaluate());
  return unevaluated, evaluated, calls;
}

export function ShiftResults(value: int64, count: int): (int32, uint64, int64) {
  const small: int32 = 3.0 << count;
  return small, uint64(3 << count), value >> count;
}

export function Ordered(left: float64, right: float64): (float64, float64) {
  return min(left, right), max(left, right);
}
`
	if err := os.WriteFile(path, []byte(km), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "builtins")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}

	const goReference = `package reference

type buffer []byte

func Transfer(dest []byte, text string) ([]byte, int) {
	n := copy(dest, text)
	return append(buffer(dest), text...), n
}

func Overlap(data []int, sourceStart, targetEnd int) int {
	n := copy(data[:targetEnd], data[sourceStart:])
	clear(data[targetEnd:])
	return n
}

func ArrayLengths() (int, int, int) {
	var p *struct{ field [3]int }
	const first = cap(p.field)
	calls := 0
	read := func() *[3]int { calls++; return nil }
	second := cap(read())
	return first, second, calls
}

func ShiftResults(number int64, n int) (int32, uint64, int64) {
	var short int32 = 3.0 << n
	large := uint64(3 << n)
	return short, large, number >> n
}

func Ordered(a, b float64) (float64, float64) {
	low, high := min(a, b), max(a, b)
	return low, high
}
`
	const comparison = `package builtins_test

import (
	"math"
	"reflect"
	"slices"
	"testing"

	g "upstream-go-builtins.test"
	r "upstream-go-builtins.test/reference"
)

func cloneWithSpace(seed []byte, spare int) []byte {
	if seed == nil && spare == 0 { return nil }
	copyOfSeed := make([]byte, len(seed), len(seed)+spare)
	copy(copyOfSeed, seed)
	return copyOfSeed
}

func observe[T any](f func() T) (value T, panicked bool) {
	defer func() { panicked = recover() != nil }()
	value = f()
	return
}

func TestTransfer(t *testing.T) {
	for _, seed := range [][]byte{nil, {}, {0}, {7, 8, 9, 10}, {0xff, 0x80}} {
		for _, spare := range []int{0, 1, 8} {
			for _, raw := range []string{"", "a", "金木犀", "\x00\xff", "longer text"} {
				actualInput, expectedInput := cloneWithSpace(seed, spare), cloneWithSpace(seed, spare)
				got, n := g.Transfer(actualInput, raw)
				want, m := r.Transfer(expectedInput, raw)
				if n != m || !reflect.DeepEqual(got, want) || cap(got) != cap(want) ||
					!reflect.DeepEqual(actualInput, expectedInput) {
					t.Fatalf("Transfer(%v, cap=%d, %q) = %v (%d), want %v (%d)", seed, len(seed)+spare, raw, got, n, want, m)
				}
			}
		}
	}
}

func TestOverlap(t *testing.T) {
	for _, seed := range [][]int{nil, {}, {7}, {1, 2, 3, 4, 5}} {
		for lo := -1; lo <= len(seed)+1; lo++ {
			for hi := -1; hi <= len(seed)+1; hi++ {
				got, want := slices.Clone(seed), slices.Clone(seed)
				n, failed := observe(func() int { return g.Overlap(got, lo, hi) })
				m, expectedFailure := observe(func() int { return r.Overlap(want, lo, hi) })
				if failed != expectedFailure || n != m || !reflect.DeepEqual(got, want) {
					t.Fatalf("Overlap(%v, %d, %d) = %v, %d, %t; want %v, %d, %t", seed, lo, hi, got, n, failed, want, m, expectedFailure)
				}
			}
		}
	}
}

func TestArrayLengths(t *testing.T) {
	a, b, c := g.ArrayLengths()
	x, y, z := r.ArrayLengths()
	if a != x || b != y || c != z {
		t.Fatalf("array lengths and call count = (%d, %d, %d), want (%d, %d, %d)", a, b, c, x, y, z)
	}
}

func TestShifts(t *testing.T) {
	type result struct { short int32; large uint64; signed int64 }
	for _, value := range []int64{math.MinInt64, -7, 0, 11, math.MaxInt64} {
		for _, count := range []int{-3, -1, 0, 1, 7, 8, 31, 32, 33, 63, 64, 65, 128} {
			got, failed := observe(func() result {
				a, b, c := g.ShiftResults(value, count)
				return result{a, b, c}
			})
			want, expectedFailure := observe(func() result {
				a, b, c := r.ShiftResults(value, count)
				return result{a, b, c}
			})
			if got != want || failed != expectedFailure {
				t.Fatalf("ShiftResults(%d, %d) = %v, %t; want %v, %t", value, count, got, failed, want, expectedFailure)
			}
		}
	}
}

func TestOrdering(t *testing.T) {
	equal := func(a, b float64) bool {
		return math.Float64bits(a) == math.Float64bits(b) || math.IsNaN(a) && math.IsNaN(b)
	}
	values := []float64{math.Inf(-1), -1.5, math.Copysign(0, -1), 0, 2.5, math.Inf(1), math.NaN()}
	for _, left := range values {
		for _, right := range values {
			low, high := g.Ordered(left, right)
			wantedLow, wantedHigh := r.Ordered(left, right)
			if !equal(low, wantedLow) || !equal(high, wantedHigh) {
				t.Fatalf("Ordered(%v, %v) = (%v, %v), want (%v, %v)", left, right, low, high, wantedLow, wantedHigh)
			}
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "upstream-go-builtins.test", generated, goReference, comparison)
}

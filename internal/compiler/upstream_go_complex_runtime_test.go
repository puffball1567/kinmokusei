package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Use bit comparisons for both components. Equality alone misses signed
// zeros, and always reports unequal for NaN.
func TestUpstreamGo123ComplexRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "signal.km")
	const input = `import go limits from "math";
import go { Size } from "crypto/sha256";
import go bits from "math/bits";

enum Code: uint8 {
  Low = real(complex(1, 0.5)),
  Next,
  Scaled = max(2, imag(8i)),
  Digest = Code(Size),
  Rounded = Code(real(complex64(16777217+1i)) - 16777216),
  Exact = real(huge - complex(1<<110, 0)),
  Utf8 = Code(len("花")),
  Limit = limits.MaxUint8,
  Word = Code(bits.UintSize),
}
const huge = complex((1<<110) + 17, 2);
export function Codes(): uint8[] {
  return [uint8(Code.Low), uint8(Code.Next), uint8(Code.Scaled), uint8(Code.Digest),
    uint8(Code.Rounded), uint8(Code.Exact), uint8(Code.Utf8), uint8(Code.Limit),
    uint8(Code.Word), uint8(bits.OnesCount(7))];
}
function pair(x: float32, y: float32, note: (id: int) => void): (float32, float32) {
  note(1);
  return x, y;
}
export function Pack(x: float32, y: float32, note: (id: int) => void): complex64 {
  defer note(3);
  const z = complex(pair(x, y, note));
  note(2);
  return complex(real(z), imag(z));
}
type Level = distinct float;
function read(x: float, id: int, note: (id: int) => void): Level {
  note(id);
  return Level(x);
}
export function Wide(x: float, y: float, note: (id: int) => void): complex128 {
  defer note(3);
  return complex(read(x, 1, note), read(y, 2, note));
}
`
	if err := os.WriteFile(path, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{path}, "signal")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	for _, path := range []string{"crypto/sha256", "math"} {
		if !strings.Contains(string(generated), `_ "`+path+`"`) {
			t.Fatalf("missing initialization import for %s", path)
		}
	}
	const reference = `package reference

import (
	"crypto/sha256"
	"math"
	"math/bits"
)

type Code uint8

const (
	low     Code = real(1 + 0.5i)
	next         = low + 1
	scaled  Code = max(2, imag(8i))
	digest  Code = sha256.Size
	rounded Code = Code(real(complex64(16777217+1i)) - 16777216)
	exact   Code = real(((1 << 110) + 17 + 2i) - (1 << 110))
	utf8    Code = Code(len("花"))
	limit   Code = math.MaxUint8
	word    Code = bits.UintSize
)

func Codes() []uint8 {
	return []uint8{uint8(low), uint8(next), uint8(scaled), uint8(digest), uint8(rounded), uint8(exact), uint8(utf8), uint8(limit), uint8(word), uint8(bits.OnesCount(7))}
}

func Pack(x, y float32, note func(int)) complex64 {
	defer note(3)
	parts := func() (float32, float32) { note(1); return x, y }
	z := complex(parts())
	note(2)
	return z
}

func Wide(x, y float64, note func(int)) complex128 {
	defer note(3)
	note(1)
	note(2)
	return complex(x, y)
}
`
	const tests = `package signal_test

import (
	"math"
	"reflect"
	"testing"

	g "upstream-go-complex.test"
	r "upstream-go-complex.test/reference"
)

type outcome struct {
	bits    [2]uint64
	trace   []int
	failure any
}

func capture(stop int, run func(func(int)) [2]uint64) (o outcome) {
	defer func() { o.failure = recover() }()
	o.bits = run(func(id int) {
		o.trace = append(o.trace, id)
		if id == stop {
			panic(id)
		}
	})
	return
}
func TestNumbers(t *testing.T) {
	if got, want := g.Codes(), r.Codes(); !reflect.DeepEqual(got, want) {
		t.Fatalf("codes %v want %v", got, want)
	}
	values := []float64{0, math.Copysign(0, -1), 3.25, -0.5, 16777217, math.SmallestNonzeroFloat32, math.MaxFloat32, math.SmallestNonzeroFloat64, math.MaxFloat64, math.Inf(1), math.Inf(-1), math.NaN()}
	for _, x := range values {
		for _, y := range values {
			for stop := 0; stop <= 3; stop++ {
				narrow := func(fn func(float32, float32, func(int)) complex64) outcome {
					return capture(stop, func(note func(int)) [2]uint64 {
						z := fn(float32(x), float32(y), note)
						return [2]uint64{uint64(math.Float32bits(real(z))), uint64(math.Float32bits(imag(z)))}
					})
				}
				wide := func(fn func(float64, float64, func(int)) complex128) outcome {
					return capture(stop, func(note func(int)) [2]uint64 {
						z := fn(x, y, note)
						return [2]uint64{math.Float64bits(real(z)), math.Float64bits(imag(z))}
					})
				}
				if got, want := narrow(g.Pack), narrow(r.Pack); !reflect.DeepEqual(got, want) {
					t.Fatalf("narrow %g %g stop=%d got %+v want %+v", x, y, stop, got, want)
				}
				if got, want := wide(g.Wide), wide(r.Wide); !reflect.DeepEqual(got, want) {
					t.Fatalf("wide %g %g stop=%d got %+v want %+v", x, y, stop, got, want)
				}
			}
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "upstream-go-complex.test", generated, reference, tests)
}

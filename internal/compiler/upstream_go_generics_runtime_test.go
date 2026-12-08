package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123GenericRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "inference.km")
	const source = `
alias Scorer<T> = (value: T) => int;

function constant<T>(value: T): int { return 2; }
function numeric(value: int): int { return value; }
function text(value: bstring): int { return len(value); }

function fold<T>(...scores: Scorer<T>[]): (value: T) => int {
  return (value: T) => {
    let result = 0;
    for (const score of scores) {
      result = result * 100 + score(value);
    }
    return result;
  };
}

export function Orders(n: int, value: bstring): int[] {
  const first = fold(numeric, constant);
  const last = fold(constant, text);
  const empty = fold<int>();
  return [first(n), last(value), empty(n)];
}

export type Samples = distinct float64[];
constraint Vector<E> = ~E[];
constraint ExactVector<E> = E[];

function extend<S extends Vector<E>, E>(items: S, value: E): S {
  return append(items, value);
}

function singleton<E, S extends ExactVector<E>>(value: E): S {
  const items: E[] = [value];
  return S(items);
}

export function Extend(items: Samples): Samples {
  return extend<Samples>(items, 2);
}

export function Singleton(): (int[], float64[]) {
  return singleton(7), singleton(float64(7));
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "inference")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	const reference = `package reference

func fixed[T any](T) int { return 2 }
func identity(v int) int { return v }
func width(v string) int { return len(v) }

func collect[T any](fns ...func(T) int) func(T) int {
	return func(input T) int {
		total := 0
		for _, fn := range fns {
			total = 100*total + fn(input)
		}
		return total
	}
}

func Orders(n int, word string) []int {
	a := collect(identity, fixed)
	b := collect(fixed, width)
	return []int{a(n), b(word), collect[int]()(n)}
}

type Samples []float64

func push[S ~[]E, E any](items S, value E) S { return append(items, value) }
func one[E any, S []E](value E) S { return S{value} }

func Extend(input Samples) Samples { return push[Samples](input, 2) }
func Singleton() ([]int, []float64) { return one(7), one(float64(7)) }
`
	const comparison = `package inference_test

import (
	"slices"
	"testing"

	inference "upstream-go-generics.test"
	"upstream-go-generics.test/reference"
)

func TestCallbackAnchors(t *testing.T) {
	for _, test := range []struct {
		number int
		word string
	}{{-4, ""}, {0, "abc"}, {23, "金木犀"}} {
		got := inference.Orders(test.number, test.word)
		want := reference.Orders(test.number, test.word)
		if !slices.Equal(got, want) {
			t.Errorf("Orders(%d, %q) = %v, want %v", test.number, test.word, got, want)
		}
	}
}

func TestDependentBounds(t *testing.T) {
	for _, values := range [][]float64{nil, {}, {-0.5, 10.25}} {
		got := inference.Extend(inference.Samples(slices.Clone(values)))
		want := reference.Extend(reference.Samples(slices.Clone(values)))
		if !slices.Equal([]float64(got), []float64(want)) {
			t.Errorf("Extend(%v) = %v, want %v", values, got, want)
		}
	}
	gotInts, gotFloats := inference.Singleton()
	wantInts, wantFloats := reference.Singleton()
	if !slices.Equal(gotInts, wantInts) || !slices.Equal(gotFloats, wantFloats) {
		t.Errorf("Singleton() = (%v, %v), want (%v, %v)", gotInts, gotFloats, wantInts, wantFloats)
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "upstream-go-generics.test", generated, reference, comparison)
}

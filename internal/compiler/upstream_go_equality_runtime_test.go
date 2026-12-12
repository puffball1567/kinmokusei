package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123EqualityRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "equality.km")
	const source = `
struct Key {
  public head: int;
  public value: interface{};
  public tail: int;
}

export function Equal(a: interface{}, b: interface{}): boolean {
  return a === b;
}

export function KeyEqual(first: int, left: interface{}, last: int, head: int, right: interface{}, tail: int): boolean {
  return Key{head: first, value: left, tail: last} === Key{head: head, value: right, tail: tail};
}

export function ArrayEqual(first: int, left: interface{}, head: int, right: interface{}): boolean {
  const a: [2]interface{} = [first, left];
  const b: [2]interface{} = [head, right];
  return a === b;
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "upstreamequality")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("compile equality comparison: %v %v", err, diagnostics)
	}

	const reference = `package reference

type key struct {
	begin int
	item any
	end int
}

func Equal(a, b any) bool { return a == b }

func KeyEqual(first int, left any, last int, head int, right any, tail int) bool {
	a := key{first, left, last}
	b := key{head, right, tail}
	return a == b
}

func ArrayEqual(first int, left any, head int, right any) bool {
	return [2]any{first, left} == [2]any{head, right}
}
`

	const comparison = `package upstreamequality_test

import (
	"fmt"
	"math"
	"testing"

	g "upstream-go-equality.test"
	r "upstream-go-equality.test/reference"
)

type tag int
type slice []int

type outcome struct {
	equal, panicked bool
}

func observe(check func() bool) (result outcome) {
	defer func() { result.panicked = recover() != nil }()
	result.equal = check()
	return
}

func TestDynamicEquality(t *testing.T) {
	p, q := 5, 5
	values := []struct {
		name string
		value any
	}{
		{"nil interface", nil},
		{"typed nil pointer", (*int)(nil)},
		{"typed nil slice", []int(nil)},
		{"slice", []int{4}},
		{"different slice type", slice{4}},
		{"map", map[int]int{4: 2}},
		{"callback", func() {}},
		{"integer", 2},
		{"named integer", tag(2)},
		{"pointer", &p},
		{"different pointer", &q},
		{"NaN", math.NaN()},
		{"array", [1]int{4}},
	}
	for _, left := range values {
		for _, right := range values {
			t.Run(left.name+"/"+right.name, func(t *testing.T) {
				got := observe(func() bool { return g.Equal(left.value, right.value) })
				want := observe(func() bool { return r.Equal(left.value, right.value) })
				if got != want {
					t.Fatalf("comparison = %+v, want %+v", got, want)
				}
			})
		}
	}
}

func TestCompositeEqualityOrder(t *testing.T) {
	pairs := []struct {
		name string
		left, right any
	}{
		{"both equal", 6, 6},
		{"same dynamic type cannot compare", []int{6}, []int{6}},
		{"distinct dynamic types", []int{6}, slice{6}},
		{"typed nil versus nil interface", (*int)(nil), nil},
	}
	for _, p := range pairs {
		for _, head := range []int{6, 7} {
			for _, tail := range []int{8, 9} {
				t.Run(fmt.Sprintf("%s/record head %d tail %d", p.name, head, tail), func(t *testing.T) {
					got := observe(func() bool { return g.KeyEqual(6, p.left, 8, head, p.right, tail) })
					want := observe(func() bool { return r.KeyEqual(6, p.left, 8, head, p.right, tail) })
					if got != want {
						t.Fatalf("comparison = %+v, want %+v", got, want)
					}
				})
			}
			t.Run(fmt.Sprintf("%s/array head %d", p.name, head), func(t *testing.T) {
				got := observe(func() bool { return g.ArrayEqual(6, p.left, head, p.right) })
				want := observe(func() bool { return r.ArrayEqual(6, p.left, head, p.right) })
				if got != want {
					t.Fatalf("comparison = %+v, want %+v", got, want)
				}
			})
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "upstream-go-equality.test", generated, reference, comparison)
}

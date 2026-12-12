package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSelectReceiveNestedIndexesMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "nested.km")
	const source = `
alias Row = [2]boolean;

export function SingleIndex(input: GoReceiveChannel<boolean>, grid: *[2]Row, row: int, col: int, note: (step: int) => void): void {
  const index = (step: int, offset: int): int => { note(step); return offset; };
  select {
    case grid[index(2, row)][index(3, col)] = <-input { note(4); }
    default { note(5); }
  }
}

export function ArrayGrid(input: GoReceiveChannel<int>, first: *int, grid: *[2]Row, row: int, col: int, note: (step: int) => void): void {
  const destination = (): *int => { note(1); return first; };
  const index = (step: int, offset: int): int => { note(step); return offset; };
  select {
    case [*destination(), grid[index(2, row)][index(3, col)]] = <-input { note(4); }
    default { note(5); }
  }
}

export function ArrayRows(input: GoReceiveChannel<int>, first: *int, grid: Row[], row: int, col: int, note: (step: int) => void): void {
  const destination = (): *int => { note(1); return first; };
  const index = (step: int, offset: int): int => { note(step); return offset; };
  select {
    case [*destination(), grid[index(2, row)][index(3, col)]] = <-input { note(4); }
    default { note(5); }
  }
}

export function SliceRows(input: GoReceiveChannel<int>, first: *int, grid: boolean[][], row: int, col: int, note: (step: int) => void): void {
  const destination = (): *int => { note(1); return first; };
  const index = (step: int, offset: int): int => { note(step); return offset; };
  select {
    case [*destination(), grid[index(2, row)][index(3, col)]] = <-input { note(4); }
    default { note(5); }
  }
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "selectnested")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("compile nested receive targets: %v %v", err, diagnostics)
	}

	const reference = `package reference

func SingleIndex(input <-chan bool, grid *[2][2]bool, row, col int, visit func(int)) {
	outer := func() int { visit(2); return row }
	inner := func() int { visit(3); return col }
	select {
	case grid[outer()][inner()] = <-input:
		visit(4)
	default:
		visit(5)
	}
}

func ArrayGrid(input <-chan int, first *int, grid *[2][2]bool, row, col int, visit func(int)) {
	destination := func() *int { visit(1); return first }
	outer := func() int { visit(2); return row }
	inner := func() int { visit(3); return col }
	select {
	case *destination(), grid[outer()][inner()] = <-input:
		visit(4)
	default:
		visit(5)
	}
}

func ArrayRows(input <-chan int, first *int, grid [][2]bool, row, col int, visit func(int)) {
	destination := func() *int { visit(1); return first }
	outer := func() int { visit(2); return row }
	inner := func() int { visit(3); return col }
	select {
	case *destination(), grid[outer()][inner()] = <-input:
		visit(4)
	default:
		visit(5)
	}
}

func SliceRows(input <-chan int, first *int, grid [][]bool, row, col int, visit func(int)) {
	destination := func() *int { visit(1); return first }
	outer := func() int { visit(2); return row }
	inner := func() int { visit(3); return col }
	select {
	case value, open := <-input:
		// A slice row is read before evaluating the next index in Kinmokusei.
		target := destination()
		selected := grid[outer()]
		*target, selected[inner()] = value, open
		visit(4)
	default:
		visit(5)
	}
}
`

	const comparison = `package selectnested_test

import (
	"reflect"
	"testing"

	g "select-receive-nested-indexes.test"
	r "select-receive-nested-indexes.test/reference"
)

type outcome struct {
	trace []int
	flags [2][2]bool
	value, unread int
	panicked bool
}

type writeGrid func(<-chan int, *int, *[2][2]bool, int, int, func(int))

func observeSingle(run func(<-chan bool, *[2][2]bool, int, int, func(int)), ready bool, row, col int) (result outcome) {
	input := make(chan bool, 1)
	if ready { input <- true }
	defer func() {
		result.panicked = recover() != nil
		result.unread = len(input)
	}()
	run(input, &result.flags, row, col, func(step int) {
		result.trace = append(result.trace, step)
	})
	return
}

func withArrayRows(run func(<-chan int, *int, [][2]bool, int, int, func(int))) writeGrid {
	return func(input <-chan int, first *int, grid *[2][2]bool, row, col int, visit func(int)) {
		run(input, first, grid[:], row, col, visit)
	}
}

func withSliceRows(run func(<-chan int, *int, [][]bool, int, int, func(int))) writeGrid {
	return func(input <-chan int, first *int, grid *[2][2]bool, row, col int, visit func(int)) {
		run(input, first, [][]bool{grid[0][:], grid[1][:]}, row, col, visit)
	}
}

func observe(run writeGrid, ready bool, row, col int) (result outcome) {
	input := make(chan int, 1)
	if ready { input <- 47 }
	result.value = -1
	defer func() {
		result.panicked = recover() != nil
		result.unread = len(input)
	}()
	run(input, &result.value, &result.flags, row, col, func(step int) {
		result.trace = append(result.trace, step)
	})
	return
}

func TestNestedIndexes(t *testing.T) {
	for _, ready := range []bool{false, true} {
		for _, row := range []int{-1, 0, 1, 2} {
			for _, col := range []int{-1, 0, 1, 2} {
				got := []outcome{
					observeSingle(g.SingleIndex, ready, row, col),
					observe(g.ArrayGrid, ready, row, col),
					observe(withArrayRows(g.ArrayRows), ready, row, col),
					observe(withSliceRows(g.SliceRows), ready, row, col),
				}
				want := []outcome{
					observeSingle(r.SingleIndex, ready, row, col),
					observe(r.ArrayGrid, ready, row, col),
					observe(withArrayRows(r.ArrayRows), ready, row, col),
					observe(withSliceRows(r.SliceRows), ready, row, col),
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("ready %t row %d col %d: results (single receive, fixed grid, array rows, slice rows) %+v, want %+v", ready, row, col, got, want)
				}
			}
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "select-receive-nested-indexes.test", generated, reference, comparison)
}

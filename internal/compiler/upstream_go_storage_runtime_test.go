package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123StorageRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "storage.km")
	const source = `
function mark(trace: *int, digit: int): void {
  *trace = *trace * 10 + digit;
}

export function SliceProbe(values: int[], low: int, high: int, limit: int, full: boolean, trace: *int): (int[], int, boolean) {
  const base = (): int[] => { mark(trace, 1); return values; };
  const bound = (digit: int, index: int): int => { mark(trace, digit); return index; };
  let view: int[] = nil;
  if (full) {
    view = base()[bound(2, low):bound(3, high):bound(4, limit)];
  } else {
    view = base()[bound(2, low):bound(3, high)];
  }
  if (len(view) > 0) {
    view[0] += 10;
  }
  return append(view, 42), cap(view), view === nil;
}

export function MapProbe(values: Map<[2]int, int>, key: [2]int, replacement: int, write: boolean, trace: *int): (int, boolean, int, boolean, int) {
  const mapValue = (): Map<[2]int, int> => { mark(trace, 1); return values; };
  const index = (): [2]int => { mark(trace, 2); return key; };
  const rhs = (): int => { mark(trace, 3); return replacement; };
  const [before, existed] = values[key];
  if (write) {
    mapValue()[index()] = rhs();
  } else {
    delete(mapValue(), index());
  }
  const [after, present] = values[key];
  return before, existed, after, present, len(values);
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "upstreamstorage")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("compile storage comparison: %v %v", err, diagnostics)
	}

	const reference = `package reference

func SliceProbe(data []int, low, high, end int, full bool, trace *int) ([]int, int, bool) {
	record := func(digit, value int) int {
		*trace = 10 * *trace + digit
		return value
	}
	receiver := func() []int {
		record(1, 0)
		return data
	}
	var window []int
	if full {
		window = receiver()[record(2, low):record(3, high):record(4, end)]
	} else {
		window = receiver()[record(2, low):record(3, high)]
	}
	if len(window) != 0 {
		window[0] += 10
	}
	return append(window, 42), cap(window), window == nil
}

func MapProbe(data map[[2]int]int, key [2]int, replacement int, write bool, trace *int) (int, bool, int, bool, int) {
	record := func(digit int) { *trace = 10 * *trace + digit }
	getMap := func() map[[2]int]int { record(1); return data }
	getKey := func() [2]int { record(2); return key }
	getValue := func() int { record(3); return replacement }
	old, ok := data[key]
	if write {
		getMap()[getKey()] = getValue()
	} else {
		delete(getMap(), getKey())
	}
	current, found := data[key]
	return old, ok, current, found, len(data)
}
`

	const comparison = `package upstreamstorage_test

import (
	"maps"
	"reflect"
	"testing"

	g "upstream-go-storage.test"
	r "upstream-go-storage.test/reference"
)

type sliceResult struct {
	values []int
	capacity int
	nilView bool
}

func observe[T any](run func() T) (result T, panicked bool) {
	defer func() { panicked = recover() != nil }()
	result = run()
	return
}

func TestSlicing(t *testing.T) {
	cases := []struct {
		name string
		full bool
		low, high, limit int
	}{
		{"empty", false, 0, 0, 0},
		{"first", false, 0, 1, 0},
		{"from index one", false, 1, 3, 0},
		{"extend into spare capacity", false, 0, 4, 0},
		{"high exceeds capacity", false, 0, 5, 0},
		{"negative low", false, -1, 1, 0},
		{"negative high", false, 0, -1, 0},
		{"inverted bounds", false, 2, 1, 0},
		{"empty cap zero", true, 0, 0, 0},
		{"empty cap one", true, 0, 0, 1},
		{"clip capacity before append", true, 0, 1, 1},
		{"retain capacity for append", true, 1, 2, 4},
		{"suffix at capacity", true, 4, 4, 4},
		{"low exceeds high with valid max", true, 3, 2, 4},
		{"high exceeds max", true, 0, 3, 2},
		{"max exceeds capacity", true, 1, 2, 5},
		{"negative max", true, 0, 0, -1},
	}
	backings := []struct {
		name string
		new func() []int
	}{
		{"nil", func() []int { return nil }},
		{"non-nil empty", func() []int { return make([]int, 0) }},
		{"length two capacity two", func() []int { return []int{1, 2} }},
		{"length two capacity four", func() []int { return []int{1, 2, 3, 4}[:2] }},
		{"length four capacity four", func() []int { return []int{1, 2, 3, 4} }},
	}
	for _, backing := range backings {
		for _, c := range cases {
			t.Run(backing.name+"/"+c.name, func(t *testing.T) {
				gotData, wantData := backing.new(), backing.new()
				gotTrace, wantTrace := 0, 0
				got, panicked := observe(func() sliceResult {
					return sliceResultFrom(g.SliceProbe(gotData, c.low, c.high, c.limit, c.full, &gotTrace))
				})
				want, wantPanic := observe(func() sliceResult {
					return sliceResultFrom(r.SliceProbe(wantData, c.low, c.high, c.limit, c.full, &wantTrace))
				})
				gotBacking, wantBacking := gotData[:cap(gotData)], wantData[:cap(wantData)]
				if panicked != wantPanic || gotTrace != wantTrace || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(gotBacking, wantBacking) {
					t.Fatalf("result %+v, panic %t, trace %d, backing %v; want %+v, %t, %d, %v", got, panicked, gotTrace, gotBacking, want, wantPanic, wantTrace, wantBacking)
				}
			})
		}
	}
}

func sliceResultFrom(values []int, capacity int, nilView bool) sliceResult {
	return sliceResult{values, capacity, nilView}
}

type mapResult struct {
	before int
	existed bool
	after int
	present bool
	size int
}

func mapResultFrom(before int, existed bool, after int, present bool, size int) mapResult {
	return mapResult{before, existed, after, present, size}
}

func TestMapUpdates(t *testing.T) {
	key, other := [2]int{2, 3}, [2]int{3, 2}
	seeds := []map[[2]int]int{nil, {}, {key: 0}, {key: 8, other: 7}, {other: 8}}
	operations := []struct {
		write bool
		value int
	}{
		{false, 0},
		{true, 0},
		{true, -9},
	}
	for _, seed := range seeds {
		for _, op := range operations {
			gotData, wantData := maps.Clone(seed), maps.Clone(seed)
			gotTrace, wantTrace := 0, 0
			got, panicked := observe(func() mapResult {
				return mapResultFrom(g.MapProbe(gotData, key, op.value, op.write, &gotTrace))
			})
			want, wantPanic := observe(func() mapResult {
				return mapResultFrom(r.MapProbe(wantData, key, op.value, op.write, &wantTrace))
			})
			if got != want || panicked != wantPanic || gotTrace != wantTrace || !reflect.DeepEqual(gotData, wantData) {
				t.Fatalf("map %v, operation %+v: result %+v, panic %t, trace %d, map %v; want %+v, %t, %d, %v", seed, op, got, panicked, gotTrace, gotData, want, wantPanic, wantTrace, wantData)
			}
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "upstream-go-storage.test", generated, reference, comparison)
}

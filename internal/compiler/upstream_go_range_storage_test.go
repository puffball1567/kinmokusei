package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

// Go may omit an array source with constant length if only the index is
// requested. A named value is still a read, even if the body ignores it.
func TestUpstreamGo123RangeStorage(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "storage.km")
	const source = `
constraint BlockPointer = *[3]int;
function generic<P extends BlockPointer>(p: P, out: int[]): void {
  for (const [i, unused] of p) { out[1] += i + 1; }
}
export function Probe(p: *[3]int, form: int, out: int[]): void {
  const source = (): *[3]int => { out[0]++; return p; };
  switch (form) {
    case 0 { for (const _ of p) { out[1]++; } }
    case 1 { for (const [i, _] of p) { out[1] += i + 1; } }
    case 2 { for (const unused of p) { out[1]++; } }
    case 3 { for (const [i, unused] of p) { out[1] += i + 1; } }
    case 4 { for (const [_, v] of p) { out[1]++; out[2] += v; } }
    case 5 { for (const [i, _] of *p) { out[1] += i + 1; } }
    case 6 { for (const unused of *p) { out[1]++; } }
    case 7 { for (const _ of source()) { out[1]++; } }
    case 8 { for (const unused of source()) { out[1]++; } }
    case 9 { for (const [i, unused] of source()) { out[1] += i + 1; } }
    case 10 { for (const _ of *source()) { out[1]++; } }
    case 11 { generic(p, out); }
    case 12 { for (let v of p) { v = 9; out[1]++; } }
    case 13 { for (const [_, _] of *p) { out[1]++; } }
  }
}
export function Update(p: *[3]int, form: int, stop: int, trace: int[]): void {
  const record = (i: int, v: int): boolean => {
    trace[i] = v;
    if (i < 2) { p[i + 1] += v; }
    return i === stop;
  };
  if (form === 0) {
    for (const [i, v] of *p) { if (record(i, v)) { break; } }
  } else if (form === 1) {
    for (const [i, v] of p) { if (record(i, v)) { break; } }
  } else {
    for (const [i, v] of p[:]) { if (record(i, v)) { break; } }
  }
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{path}, "storage")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	const reference = `package reference

func visit[P *[3]int](p P, log []int) {
	for i, v := range p {
		_ = v
		log[1] += 1 + i
	}
}
func Probe(p *[3]int, form int, log []int) {
	get := func() *[3]int { log[0]++; return p }
	switch form {
	case 0:
		for range p {
			log[1]++
		}
	case 1:
		for i := range p {
			log[1] += 1 + i
		}
	case 2:
		for _, v := range p {
			_ = v
			log[1]++
		}
	case 3:
		for i, v := range p {
			_ = v
			log[1] += 1 + i
		}
	case 4:
		for _, v := range p {
			log[1]++
			log[2] += v
		}
	case 5:
		for i := range *p {
			log[1] += 1 + i
		}
	case 6:
		for _, v := range *p {
			_ = v
			log[1]++
		}
	case 7:
		for range get() {
			log[1]++
		}
	case 8:
		for _, v := range get() {
			_ = v
			log[1]++
		}
	case 9:
		for i, v := range get() {
			_ = v
			log[1] += 1 + i
		}
	case 10:
		for range *get() {
			log[1]++
		}
	case 11:
		visit(p, log)
	case 12:
		for _, v := range p {
			v = 9
			_ = v
			log[1]++
		}
	case 13:
		for range *p {
			log[1]++
		}
	}
}
func Update(p *[3]int, form, stop int, trace []int) {
	record := func(i, x int) bool {
		trace[i] = x
		if i+1 < len(p) {
			p[i+1] += x
		}
		return i == stop
	}
	switch form {
	case 0:
		for i, v := range *p {
			if record(i, v) {
				return
			}
		}
	case 1:
		for i, v := range p {
			if record(i, v) {
				return
			}
		}
	default:
		for i, v := range p[:] {
			if record(i, v) {
				return
			}
		}
	}
}
`
	const comparison = `package storage_test

import (
	"fmt"
	"testing"
	g "upstream-go-range-storage.test"
	r "upstream-go-range-storage.test/reference"
)

type result struct {
	trace   [3]int
	data    [3]int
	failure string
}

func observe(probe func(*[3]int, int, []int), missing bool, form int) (o result) {
	o.data = [3]int{1, 2, 3}
	p := &o.data
	if missing {
		p = nil
	}
	defer func() {
		if v := recover(); v != nil {
			o.failure = fmt.Sprintf("%T: %v", v, v)
		}
	}()
	probe(p, form, o.trace[:])
	return
}
func TestReads(t *testing.T) {
	for _, missing := range []bool{true, false} {
		for form := 0; form < 14; form++ {
			got, want := observe(g.Probe, missing, form), observe(r.Probe, missing, form)
			if got != want {
				t.Errorf("nil=%v form=%d got %+v want %+v", missing, form, got, want)
			}
		}
	}
}
func TestStorage(t *testing.T) {
	for _, input := range [][3]int{{1, 2, 3}, {-7, 0, 2}, {1 << 30, 1 << 30, -1}, {0, 0, 0}} {
		for form := 0; form < 3; form++ {
			for stop := -1; stop < 3; stop++ {
				got, want := result{data: input}, result{data: input}
				g.Update(&got.data, form, stop, got.trace[:])
				r.Update(&want.data, form, stop, want.trace[:])
				if got != want {
					t.Fatalf("input=%v form=%d stop=%d got %+v want %+v", input, form, stop, got, want)
				}
			}
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "upstream-go-range-storage.test", generated, reference, comparison)
}

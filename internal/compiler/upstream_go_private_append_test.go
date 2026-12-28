package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const privateAppendAPI = `
type digit int8
type digits []digit
type item struct{ value int }

func New(length, capacity int) digits {
	if capacity < 0 { return nil }
	result := make(digits, length, capacity)
	for i := range result { result[i] = digit(i+1) }
	return result
}
func Seed(n int) digit { return digit(n) }
func Packed(values ...digit) []digit { return values }
func Keep(values digits, _ int) digits { return values }
func Item(n int) *item { return &item{n} }
func Pointers(values ...*item) []*item { return values }
func Measure[T any](values T) []int {
	named, ok := any(values).(digits)
	if !ok { return []int{-2} }
	if named == nil { return []int{-1} }
	result := []int{len(named), cap(named)}
	for _, v := range named { result = append(result, int(v)) }
	return result
}
func PointValues(values []*item) []int {
	result := make([]int, 0, len(values))
	for _, v := range values {
		if v == nil { result = append(result, -1) } else { result = append(result, v.value) }
	}
	return result
}
`

func preparePrivateAppendModule(t *testing.T, root string) {
	t.Helper()
	preparePrivateSliceModule(t, root, "private-append-literal.test")
}

func preparePrivateSliceModule(t *testing.T, root, module string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(root, "ops"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":     "module " + module + "\n\ngo 1.23\n\nrequire example.com/private-append v0.0.0\nreplace example.com/private-append => ./ops\n",
		"ops/go.mod": "module example.com/private-append\n\ngo 1.23\n",
		"ops/api.go": "package ops\n" + privateAppendAPI,
	}
	for path, source := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUpstreamGo123PrivateAppendLiterals(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream:  "check/builtins0.go",
		topic:     "append literals with private Go element types",
		goSetup:   privateAppendAPI + "\nvar n int",
		kmSetup:   "import go ops from \"example.com/private-append\";\nlet n=0;",
		prepareKM: preparePrivateAppendModule,
		cases: []upstreamGoTypeCase{
			{"empty private named slice", `_=append(New(0,-1),[]digit{}...)`, `_=append(ops.New(0,-1),[]...);`, "", ""},
			{"private named slice and untyped numbers", `_=append(New(0,2),[]digit{-128,127,127<<n}...)`, `_=append(ops.New(0,2),[-128,127,127<<n]...);`, "", ""},
			{"unnamed private pointer slice", `_=append(Pointers(),[]*item{nil,Item(n)}...)`, `_=append(ops.Pointers(),[nil,ops.Item(n)]...);`, "", ""},
			{"typed private values", `_=append(New(0,1),[]digit{Seed(n),Seed(2)}...)`, `_=append(ops.New(0,1),[ops.Seed(n),ops.Seed(2)]...);`, "", ""},
			{"deduced generic input retains named slice identity", `_ = Measure(append(New(0,2), []digit{1}...))`, `_=ops.Measure(append(ops.New(0,2),[1]...));`, "", ""},
			{"overflow in private element", `_=append(New(0,1),[]digit{128}...) // want-error`, `_=append(ops.New(0,1),[128]...); // want-error`, "overflows", "cannot be represented"},
			{"typed int cannot narrow", `_=append(New(0,1),[]digit{n}...) // want-error`, `_=append(ops.New(0,1),[n]...); // want-error`, "cannot use", "cannot use"},
			{"inferred stored slice cannot narrow", `values:=[]int{1}; _=append(New(0,1),values...) // want-error`, `const values=[1]; _=append(ops.New(0,1),values...); // want-error`, "cannot use", "does not match destination element"},
		},
	}})
}

func TestPrivateAppendLiteralsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	preparePrivateAppendModule(t, root)
	entry := filepath.Join(root, "entry.km")
	const source = `import go ops from "example.com/private-append";
export function Run(size:int, capacity:int, mode:int, bits:int, visit:(v:int)=>int):int[] {
  const original=ops.New(size,capacity);
  let target=original;
  const change=(v:int):int=>{target=ops.New(0,0);return visit(v);};
  if(mode===0){return ops.Measure(append(ops.Keep(target,visit(0)),[]...));}
  if(mode===1){
    const a=append(ops.Keep(target,visit(0)),[127<<bits,ops.Seed(change(1)),ops.Seed(visit(2))]...);
    return append(ops.Measure(a),ops.Measure(original[:cap(original)])...);
  }
  if(mode===2){
    const a=append(target,[ops.Seed(change(1))]...);
    return append(ops.Measure(a),ops.Measure(original[:cap(original)])...);
  }
  return ops.PointValues(append(ops.Pointers(ops.Item(visit(0))),[nil,ops.Item(visit(1))]...));
}
`
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{entry}, "generated")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap([]string{entry}, "generated")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("source-mapped emit: %v %v", err, ds)
	}
	const reference = `package reference
import ops "example.com/private-append"

func Run(size, capacity, mode, bits int, visit func(int)int) []int {
	original := ops.New(size, capacity)
	target := original
	change := func(v int) int { target = ops.New(0, 0); return visit(v) }
	switch mode {
	case 0:
		return ops.Measure(append(ops.Keep(target, visit(0)), ops.Packed()...))
	case 1:
		destination := ops.Keep(target, visit(0))
		shifted := ops.Seed(0)
		shifted = 127 << bits
		source := ops.Packed(shifted, ops.Seed(change(1)), ops.Seed(visit(2)))
		return append(ops.Measure(append(destination, source...)), ops.Measure(original[:cap(original)])...)
	case 2:
		destination := target
		source := ops.Packed(ops.Seed(change(1)))
		return append(ops.Measure(append(destination, source...)), ops.Measure(original[:cap(original)])...)
	default:
		destination := ops.Pointers(ops.Item(visit(0)))
		return ops.PointValues(append(destination, ops.Pointers(nil, ops.Item(visit(1)))...))
	}
}
`
	const comparison = `package generated_test
import (
	"fmt"
	"reflect"
	"testing"
	g "private-append-literal.test"
	r "private-append-literal.test/reference"
)

type outcome struct { values []int; events []int; panicText string }
func observe(run func(int,int,int,int,func(int)int) []int, size, capacity, mode, bits, failAt int) (out outcome) {
	defer func() { if failure := recover(); failure != nil { out.panicText = fmt.Sprint(failure) } }()
	out.values = run(size, capacity, mode, bits, func(v int)int {
		out.events = append(out.events, v)
		if v == failAt { panic(v) }
		return v+6
	})
	return out
}
func checkGrowth(t *testing.T, out outcome, length int) {
	t.Helper()
	if out.panicText != "" { return }
	if len(out.values)<2 || out.values[0]!=length || out.values[1]<length {
		t.Fatalf("append must produce length %d with at least that capacity: %+v",length,out)
	}
	// Go guarantees room for the values. The new capacity is implementation-dependent.
	out.values[1] = length
}
func TestAppend(t *testing.T) {
	for _, storage := range [][2]int{{0,-1},{0,0},{0,4},{1,1},{1,8},{2,2},{2,3}} {
		for mode:=0; mode<4; mode++ {
			for _, bits := range []int{-1,0,1,8} {
				for failAt:=-1; failAt<=2; failAt++ {
					got := observe(g.Run, storage[0], storage[1], mode, bits, failAt)
					want := observe(r.Run, storage[0], storage[1], mode, bits, failAt)
					newLength := storage[0]
					switch mode {
					case 1: newLength += 3
					case 2: newLength++
					}
					if (mode==1 || mode==2) && newLength>storage[1] {
						checkGrowth(t,got,newLength)
						checkGrowth(t,want,newLength)
					}
					if !reflect.DeepEqual(got,want) { t.Fatalf("storage %v mode %d bits %d fail at %d: %+v want %+v",storage,mode,bits,failAt,got,want) }
				}
			}
		}
	}
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "private-append-literal.test", generated, reference, comparison, nil, nil)
}

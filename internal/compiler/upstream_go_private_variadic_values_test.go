package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const privateVariadicValuesAPI = `
type digit int8
type octet uint8
type flag bool
type item struct{ value int }
type reader func() int
type batch []digit
type PublicDigit = digit
type small = uint16

func Seed(n int) digit { return digit(n) }
func Number(d digit) int { return int(d) }
func Digits(n int) []digit { return []digit{digit(n), 2} }
func Item(n int) *item { return &item{n} }
func Value(n int) item { return item{n} }
func Reader(n int) reader { return func() int { return n } }

func Sum(vs ...digit) int {
	if vs == nil { return -1 }
	n := cap(vs)
	for _, v := range vs { n = 3*n + int(v) }
	return n
}
func Bytes(vs ...octet) int {
	n := 0
	for _, v := range vs { n += int(v) }
	return n
}
func Flags(vs ...flag) int {
	n := 0
	for _, v := range vs { if v { n++ } }
	return n
}
func Values(vs ...item) int {
	n := 0
	for _, v := range vs { n += v.value }
	return n
}
func Readers(vs ...reader) int {
	n := 0
	for _, v := range vs { if v != nil { n += v() } }
	return n
}
func Pointers(vs ...*item) int {
	if vs == nil { return -1 }
	n := cap(vs)
	for _, v := range vs {
		if v != nil { n = 3*n + v.value } else { n = 3*n - 7 }
	}
	return n
}
func Fold[T ~int8](x T, vs ...T) T {
	for _, v := range vs { x = 3*x + v }
	return x
}
func Partial[A ~int,B ~int8](x A, y B, vs ...B) int {
	return int(x) + int(Fold(y,vs...))
}
func Send(dst chan<- int, vs ...digit) { dst <- Sum(vs...) }
func Record(note func(int)int, vs ...digit) { note(Sum(vs...)+1000) }
func Packed(vs ...digit) []digit { return vs }
func PackedPointers(vs ...*item) []*item { return vs }
func Batch(vs []digit) int { return Sum(vs...) }
func NamedBatch(vs batch) int { return Sum(vs...) }
func PointerBatch(vs []*item) int { return Pointers(vs...) }
func BatchWith[T ~int8](first T, vs []T) int { return int(first) + int(Total(vs...)) }
func RecordBatch(note func(int)int, vs []digit) { note(Sum(vs...)+1000) }
func Pair(first, second digit) [2]digit { return [2]digit{first, second} }
func Rows(values ...[2]digit) [][2]digit { return values }
func BatchRows(values [][2]digit) int {
	result := cap(values)
	for _, pair := range values { result = 3*result+int(pair[0])*2+int(pair[1]) }
	return result
}
func SpreadRows(values ...[2]digit) int { return BatchRows(values) }
func BatchPair(values [2][]digit) int { return 3*Batch(values[0])+Batch(values[1]) }
func EmptyDigits() []digit { return []digit{} }
func EmptyPointers() []*item { return []*item{} }
func Total[T ~int8](vs ...T) T { return Fold(0, vs...) }
func First[T any](vs ...T) T { return vs[0] }
func Capacity[T any](vs ...T) int { return 10*len(vs)+cap(vs) }
func CapacityWith[A, B any](_ A, vs ...B) int { return Capacity(vs...) }
func ApplyTotal[T ~int8](f func(T) T, vs ...T) T { return f(Total(vs...)) }
func Double[T ~int8](v T) T { return v*2 }
func SendTotal[T ~int8](dst chan<- int, vs ...T) { dst <- int(Total(vs...)) }
func RecordTotal[T ~int8](note func(int)int, vs ...T) { note(int(Total(vs...))+1000) }
func AliasSum(vs ...small) int {
	n := 0
	for _, v := range vs { n += int(v) }
	return n
}
`

func preparePrivateVariadicValuesModule(t *testing.T, root string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(root, "ops"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":     "module private-variadic-values.test\n\ngo 1.23\n\nrequire example.com/variadic-values v0.0.0\nreplace example.com/variadic-values => ./ops\n",
		"ops/go.mod": "module example.com/variadic-values\n\ngo 1.23\n",
		"ops/api.go": "package ops\n" + privateVariadicValuesAPI,
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUpstreamGo123PrivateVariadicValueLiterals(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream:  "check/expr3.go",
		topic:     "variadic literals with private Go value types",
		goSetup:   privateVariadicValuesAPI + "\nvar n int; func note(n int) int {return n}",
		kmSetup:   "import go ops from \"example.com/variadic-values\";\nlet n=0;function note(v:int):int{return v;}",
		prepareKM: preparePrivateVariadicValuesModule,
		cases: []upstreamGoTypeCase{
			{"named numeric elements", `_=Sum([]digit{-128,127.0,Seed(2)}...)`, `_=ops.Sum([-128,127.0,ops.Seed(2)]...);`, "", ""},
			{"unsigned boundary", `_=Bytes([]octet{0,255}...)`, `_=ops.Bytes([0,255]...);`, "", ""},
			{"shift adopts private width", `_=Sum([]digit{127<<n,1.0<<n}...)`, `_=ops.Sum([127<<n,1.0<<n]...);`, "", ""},
			{"boolean comparison adopts private type", `_=Flags([]flag{n>0,true}...)`, `_=ops.Flags([n>0,true]...);`, "", ""},
			{"struct values", `_=Values([]item{Value(n)}...)`, `_=ops.Values([ops.Value(n)]...);`, "", ""},
			{"function values and nil", `_=Readers([]reader{Reader(n),nil}...)`, `_=ops.Readers([ops.Reader(n),nil]...);`, "", ""},
			{"pointers and nil", `_=Pointers([]*item{Item(n),nil}...)`, `_=ops.Pointers([ops.Item(n),nil]...);`, "", ""},
			{"empty pointer literal", `_=Pointers([]*item{}...)`, `_=ops.Pointers([]...);`, "", ""},
			{"stored private slice", `_=Sum(Digits(n)...)`, `_=ops.Sum(ops.Digits(n)...);`, "", ""},
			{"generic rest contextualized by fixed input", `_=Fold(Seed(1),[]digit{1,127<<n}...)`, `_=ops.Fold(ops.Seed(1),[1,127<<n]...);`, "", ""},
			{"partially instantiated generic", `_=Partial[int](1,Seed(2),[]digit{3}...)`, `_=ops.Partial<int>(1,ops.Seed(2),[3]...);`, "", ""},
			{"exported alias supplies a generic variadic type", `_=Number(Total([]PublicDigit{4}...))`, `_=ops.Number(ops.Total([ops.PublicDigit(4)]...));`, "", ""},
			{"private type inferred only from spread literal", `_=Number(Total([]digit{Seed(4),2}...))`, `_=ops.Number(ops.Total([ops.Seed(4),2]...));`, "", ""},
			{"private type and runtime shift in spread literal", `_=Number(Total([]digit{Seed(4),127<<n}...))`, `_=ops.Number(ops.Total([ops.Seed(4),127<<n]...));`, "", ""},
			{"pointer element inferred before nil", `_=First([]*item{Item(4),nil}...)`, `_=ops.First([ops.Item(4),nil]...);`, "", ""},
			{"function element inferred before nil", `_=First([]reader{Reader(4),nil}...)`, `_=ops.First([ops.Reader(4),nil]...);`, "", ""},
			{"private slice from a standalone array", `v:=[]digit{Seed(4),2};_=Number(Total(v...))`, `const v=[ops.Seed(4),2];_=ops.Number(ops.Total(v...));`, "", ""},
			{"nested standalone array", `v:=[][]digit{{Seed(4),2}};_=Number(Total(v[0]...))`, `const v=[[ops.Seed(4),2]];_=ops.Number(ops.Total(v[0]...));`, "", ""},
			{"partial instantiation with literal providing the rest", `_=CapacityWith[int](0,[]digit{Seed(4)}...)`, `_=ops.CapacityWith<int>(0,[ops.Seed(4)]...);`, "", ""},
			{"spread literal supplies the callback type", `_=ApplyTotal(Double,[]digit{Seed(4),2}...)`, `_=ops.ApplyTotal(ops.Double,[ops.Seed(4),2]...);`, "", ""},
			{"Task private result inferred from spread literal", `go Total([]digit{Seed(4),2}...)`, `_=ops.Number(await go ops.Total([ops.Seed(4),2]...));`, "", ""},
			{"Task public result inferred from spread literal", `go Capacity([]*item{Item(4),nil}...)`, `_=await go ops.Capacity([ops.Item(4),nil]...);`, "", ""},
			{"go statement infers from spread literal", `go SendTotal(make(chan int),[]digit{Seed(4),127<<n}...)`, `go ops.SendTotal(goChannel<int>(0),[ops.Seed(4),127<<n]...);`, "", ""},
			{"defer infers from spread literal", `defer RecordTotal(note,[]digit{Seed(4),127<<n}...)`, `defer ops.RecordTotal(note,[ops.Seed(4),127<<n]...);`, "", ""},
			{"framed defer infers from spread literal", `defer RecordTotal(note,[]digit{Seed(4),127<<n}...)`, `try{defer ops.RecordTotal(note,[ops.Seed(4),127<<n]...);}finally{}`, "", ""},
			{"inferred literal rejects overflow", `_=Total([]digit{Seed(4),128}...) // want-error`, `_=ops.Total([ops.Seed(4),128]...); // want-error`, "overflows", "cannot be represented"},
			{"inferred literal rejects a mismatched typed value", `_=Total([]digit{Seed(4),n}...) // want-error`, `_=ops.Total([ops.Seed(4),n]...); // want-error`, "cannot use", "cannot use"},
			{"fixed argument with private slice elements", `_=Batch([]digit{Seed(4),127<<n})`, `_=ops.Batch([ops.Seed(4),127<<n]);`, "", ""},
			{"fixed argument with a private named slice", `_=NamedBatch(batch{Seed(4),2})`, `_=ops.NamedBatch([ops.Seed(4),2]);`, "", ""},
			{"empty fixed argument with a private element", `_=Batch([]digit{})`, `_=ops.Batch([]);`, "", ""},
			{"empty fixed argument with a private named slice", `_=NamedBatch(batch{})`, `_=ops.NamedBatch([]);`, "", ""},
			{"empty fixed argument with a private pointer element", `_=PointerBatch([]*item{})`, `_=ops.PointerBatch([]);`, "", ""},
			{"fixed argument with private pointer elements", `_=PointerBatch([]*item{Item(4),nil})`, `_=ops.PointerBatch([ops.Item(4),nil]);`, "", ""},
			{"generic fixed argument with private slice elements", `_=BatchWith(Seed(4),[]digit{Seed(5),127<<n})`, `_=ops.BatchWith(ops.Seed(4),[ops.Seed(5),127<<n]);`, "", ""},
			{"append of a private slice literal", `_=append(Digits(n),[]digit{Seed(4),127<<n}...)`, `_=append(ops.Digits(n),[ops.Seed(4),127<<n]...);`, "", ""},
			{"ordinary slice of private fixed arrays", `_=BatchRows([][2]digit{{Seed(4),127<<n},{Seed(5),2}})`, `_=ops.BatchRows([[ops.Seed(4),127<<n],[ops.Seed(5),2]]);`, "", ""},
			{"fixed array of private slices", `_=BatchPair([2][]digit{{Seed(4),127<<n},{Seed(5),2}})`, `_=ops.BatchPair([[ops.Seed(4),127<<n],[ops.Seed(5),2]]);`, "", ""},
			{"spread slice of private fixed arrays", `_=SpreadRows([][2]digit{{Seed(4),127<<n},{Seed(5),2}}...)`, `_=ops.SpreadRows([[ops.Seed(4),127<<n],[ops.Seed(5),2]]...);`, "", ""},
			{"fixed argument rejects overflow", `_=Batch([]digit{Seed(4),128}) // want-error`, `_=ops.Batch([ops.Seed(4),128]); // want-error`, "overflows", "cannot be represented"},
			{"fixed argument rejects mismatched storage", `_=Batch([]digit{Seed(4),n}) // want-error`, `_=ops.Batch([ops.Seed(4),n]); // want-error`, "cannot use", "cannot use"},
			{"unexported alias can infer a literal shape", `_=AliasSum([]small{4,65535}...)`, `_=ops.AliasSum([4,65535]...);`, "", ""},
			{"Task captures private numeric results", `go Fold(Seed(2),[]digit{1,2}...)`, `_=ops.Number(await go ops.Fold(ops.Seed(2),[1,2]...));`, "", ""},
			{"Task with empty pointer tail", `go Pointers([]*item{}...)`, `_=await go ops.Pointers([]...);`, "", ""},
			{"go statement with a private shift", `go Send(make(chan int),[]digit{127<<n}...)`, `go ops.Send(goChannel<int>(0),[127<<n]...);`, "", ""},
			{"defer with numeric literal", `defer Record(note,[]digit{127<<n}...)`, `defer ops.Record(note,[127<<n]...);`, "", ""},
			{"defer in an exception frame", `defer Record(note,[]digit{}...)`, `try{defer ops.Record(note,[]...);}finally{}`, "", ""},
			{"wrong typed number", `_=Sum([]digit{n}...) // want-error`, `_=ops.Sum([n]...); // want-error`, "cannot use", "cannot use"},
			{"signed overflow", `_=Sum([]digit{128}...) // want-error`, `_=ops.Sum([128]...); // want-error`, "overflows", "cannot be represented"},
			{"negative unsigned value", `_=Bytes([]octet{-1}...) // want-error`, `_=ops.Bytes([-1]...); // want-error`, "overflows", "cannot be represented"},
			{"shift left operand overflows", `_=Sum([]digit{128<<n}...) // want-error`, `_=ops.Sum([128<<n]...); // want-error`, "overflows", "overflows"},
			{"nonpointer element", `_=Pointers([]*item{Value(1)}...) // want-error`, `_=ops.Pointers([ops.Value(1)]...); // want-error`, "cannot use", "cannot use"},
		},
	}})
}

func TestCheckRejectsPrivateFixedSliceWithoutTypedFirstElement(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	preparePrivateVariadicValuesModule(t, root)
	path := filepath.Join(root, "entry.km")
	const source = `import go ops from "example.com/variadic-values";
function probe(): void {
  _ = ops.Batch([1, ops.Seed(2)]);
  _ = ops.PointerBatch([nil, ops.Item(2)]);
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := CheckFiles([]string{path})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"must already have the private Go element type", "must already have the private Go element type"}
	if len(result.Diagnostics) != len(want) {
		t.Fatalf("check diagnostics: %v", result.Diagnostics)
	}
	for i, diagnostic := range result.Diagnostics {
		if diagnostic.Span.Start.Line != i+3 || !strings.Contains(diagnostic.Message, want[i]) {
			t.Errorf("check diagnostic %d: %v; want %q", i, diagnostic, want[i])
		}
	}
}

func TestPrivateVariadicValuesMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	preparePrivateVariadicValuesModule(t, root)
	const source = `import go ops from "example.com/variadic-values";
export function Run(n:int,bits:int):int[] {
  const seed=ops.Seed(n);
  const dst=goChannel<int>(1);
  go ops.Send(dst,[seed,127<<bits]...);
  const first=<-dst;
  await go ops.Send(dst,[]...);
  const nested=[[seed,1]];
  return [first,<-dst,
    ops.Sum([-128,127.0,127<<bits,seed]...),
    ops.Sum([]...),
    ops.Sum(),
    ops.Sum(ops.Digits(n)...),
    ops.Bytes([0,255]...),
    ops.Flags([n>0,n===0,true]...),
    ops.Values([ops.Value(n),ops.Value(2)]...),
    ops.Readers([ops.Reader(n),nil]...),
    ops.Pointers([ops.Item(n),nil,ops.Item(2)]...),
    await go ops.Pointers([]...),
    ops.Pointers(),
    ops.Number(await go ops.Fold(seed,[1,127<<bits]...)),
    ops.Partial<int>(n,seed,[1,127<<bits]...),
    ops.Number(ops.Total([ops.PublicDigit(n)]...)),
    ops.AliasSum([4,65535]...),
    ops.Number(ops.Total([seed,127<<bits,1]...)),
    ops.Number(await go ops.Total([seed,127<<bits]...)),
    await go ops.Capacity([ops.Item(n),nil,ops.Item(2)]...),
    ops.CapacityWith<int>(n,[seed]...),
    ops.Number(ops.ApplyTotal(ops.Double,[seed,2]...)),
    ops.Number(ops.Total(nested[0]...)),
    ops.Batch([seed,127<<bits,1]),
    ops.NamedBatch([seed]),
    ops.BatchWith(seed,[seed,127<<bits]),
    ops.Batch(append(ops.Digits(n),[seed,127<<bits]...)),
    await go ops.PointerBatch([ops.Item(n),nil,ops.Item(2)]),
    ops.BatchRows([[seed,127<<bits],[ops.Seed(n+1),2]]),
    ops.BatchPair([[seed,127<<bits],[ops.Seed(n+1),2]]),
    ops.SpreadRows([[seed,127<<bits],[ops.Seed(n+1),2]]...)
  ];
}
export function Order(mode:int,bits:int,visit:(step:int)=>int):int {
  if (mode===0) {
    return ops.Sum([ops.Seed(visit(1)),127<<bits,ops.Seed(visit(2))]...);
  }
  if (mode===1) {
    return await go ops.Sum([ops.Seed(visit(1)),127<<bits,ops.Seed(visit(2))]...);
  }
  if (mode===2) {
    const dst=goChannel<int>(1);
    go ops.Send(dst,[ops.Seed(visit(1)),127<<bits,ops.Seed(visit(2))]...);
    return visit(3)+<-dst;
  }
  if (mode===3) {
    defer ops.Record(visit,[ops.Seed(visit(1)),127<<bits,ops.Seed(visit(2))]...);
    return visit(3);
  }
  if (mode===4) {
    return ops.Number(ops.Total([ops.Seed(visit(1)),127<<bits,ops.Seed(visit(2))]...));
  }
  if (mode===5) {
    return ops.Number(await go ops.Total([ops.Seed(visit(1)),127<<bits,ops.Seed(visit(2))]...));
  }
  if (mode===6) {
    const dst=goChannel<int>(1);
    go ops.SendTotal(dst,[ops.Seed(visit(1)),127<<bits,ops.Seed(visit(2))]...);
    return visit(3)+<-dst;
  }
  if (mode===8) {
    return ops.Batch([ops.Seed(visit(1)),127<<bits,ops.Seed(visit(2))]);
  }
  if (mode===9) {
    defer ops.RecordBatch(visit,[ops.Seed(visit(1)),127<<bits,ops.Seed(visit(2))]);
    return visit(3);
  }
  if (mode===10) {
    return ops.BatchRows([[ops.Seed(visit(1)),127<<bits],[ops.Seed(visit(2)),2]]);
  }
  try {
    defer ops.RecordTotal(visit,[ops.Seed(visit(1)),127<<bits,ops.Seed(visit(2))]...);
  } finally {visit(3);}
  return visit(4);
}
`
	entry := filepath.Join(root, "entry.km")
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{entry}, "variadics")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap([]string{entry}, "variadics")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("source-mapped emit: %v %v", err, ds)
	}
	for _, private := range []string{"ops.digit", "ops.octet", "ops.flag", "ops.item", "ops.reader", "ops.batch"} {
		if bytes.Contains(generated, []byte(private)) {
			t.Fatalf("generated code names private type %s", private)
		}
	}
	const reference = `package reference

import ops "example.com/variadic-values"

func Run(n, bits int) []int {
	seed := ops.Seed(n)
	dst := make(chan int, 1)
	go ops.Send(dst, ops.Packed(seed, 127<<bits)...)
	first := <-dst
	go ops.Send(dst, ops.EmptyDigits()...)
	return []int{first, <-dst,
		ops.Sum(ops.Packed(-128, 127.0, 127<<bits, seed)...),
		ops.Sum(ops.EmptyDigits()...),
		ops.Sum(),
		ops.Sum(ops.Digits(n)...),
		ops.Bytes(0, 255),
		ops.Flags(n>0, n==0, true),
		ops.Values(ops.Value(n), ops.Value(2)),
		ops.Readers(ops.Reader(n), nil),
		ops.Pointers(ops.PackedPointers(ops.Item(n), nil, ops.Item(2))...),
		ops.Pointers(ops.EmptyPointers()...),
		ops.Pointers(),
		ops.Number(ops.Fold(seed, 1, 127<<bits)),
		ops.Partial[int](n, seed, 1, 127<<bits),
		ops.Number(ops.Total([]ops.PublicDigit{ops.PublicDigit(n)}...)),
		ops.AliasSum(4, 65535),
		ops.Number(ops.Total(ops.Packed(seed, 127<<bits, 1)...)),
		ops.Number(ops.Total(ops.Packed(seed, 127<<bits)...)),
		ops.Capacity(ops.PackedPointers(ops.Item(n), nil, ops.Item(2))...),
		ops.CapacityWith[int](n, ops.Packed(seed)...),
		ops.Number(ops.ApplyTotal(ops.Double, ops.Packed(seed, 2)...)),
		ops.Number(ops.Total(ops.Packed(seed, 1)...)),
		ops.Batch(ops.Packed(seed, 127<<bits, 1)),
		ops.NamedBatch(ops.Packed(seed)),
		ops.BatchWith(seed, ops.Packed(seed, 127<<bits)),
		ops.Batch(append(ops.Digits(n), ops.Packed(seed, 127<<bits)...)),
		ops.PointerBatch(ops.PackedPointers(ops.Item(n), nil, ops.Item(2))),
		ops.BatchRows(ops.Rows(ops.Pair(seed, 127<<bits), ops.Pair(ops.Seed(n+1), 2))),
		ops.BatchPair([2][]ops.PublicDigit{ops.Packed(seed, 127<<bits), ops.Packed(ops.Seed(n+1), 2)}),
		ops.SpreadRows(ops.Pair(seed, 127<<bits), ops.Pair(ops.Seed(n+1), 2)),
	}
}
func Order(mode, bits int, visit func(int) int) int {
	if mode==10 {
		first := ops.Seed(visit(1))
		shifted := first
		shifted = 127 << bits
		return ops.BatchRows(ops.Rows(ops.Pair(first,shifted),ops.Pair(ops.Seed(visit(2)),2)))
	}
	values := ops.EmptyDigits()
	func() {
		completed := false
		defer func() {
			if mode == 7 && !completed { visit(3) }
		}()
		first := ops.Seed(visit(1))
		// Materialize the shift in its destination type before the last
		// element, so a negative count stops evaluation at this point.
		shifted := first
		shifted = 127 << bits
		values = ops.Packed(first, shifted, ops.Seed(visit(2)))
		completed = true
	}()
	switch mode {
	case 0:
		return ops.Sum(values...)
	case 1:
		result := make(chan int, 1)
		go ops.Send(result, values...)
		return <-result
	case 2:
		result := make(chan int, 1)
		go ops.Send(result, values...)
		return visit(3) + <-result
	case 3:
		defer ops.Record(visit, values...)
		return visit(3)
	case 4:
		return ops.Number(ops.Total(values...))
	case 5:
		result := make(chan int, 1)
		go ops.SendTotal(result, values...)
		return <-result
	case 6:
		result := make(chan int, 1)
		go ops.SendTotal(result, values...)
		return visit(3) + <-result
	case 8:
		return ops.Batch(values)
	case 9:
		defer ops.RecordBatch(visit, values)
		return visit(3)
	default:
		defer ops.RecordTotal(visit, values...)
		visit(3)
		return visit(4)
	}
}
`
	const comparison = `package variadics_test

import (
	"fmt"
	"reflect"
	"testing"

	g "private-variadic-values.test"
	r "private-variadic-values.test/reference"
)

type outcome struct {
	value int
	events []int
	panicText string
}

func observe(run func(int,int,func(int)int) int, mode, bits, failAt int) (result outcome) {
	defer func() {
		if failure := recover(); failure != nil {
			result.panicText = fmt.Sprint(failure)
		}
	}()
	result.value = run(mode, bits, func(step int) int {
		result.events = append(result.events, step)
		if step == failAt { panic(step) }
		return step
	})
	return result
}

func TestValues(t *testing.T) {
	for n := -130; n <= 130; n++ {
		for _, bits := range []int{0, 1, 7, 8} {
			if got, want := g.Run(n,bits), r.Run(n,bits); !reflect.DeepEqual(got,want) {
				t.Fatalf("n=%d bits=%d: %v want %v",n,bits,got,want)
			}
		}
	}
	for mode := 0; mode <= 10; mode++ {
		for _, bits := range []int{-1,0,1,8} {
			for failAt := 0; failAt <= 4; failAt++ {
				if got, want := observe(g.Order,mode,bits,failAt), observe(r.Order,mode,bits,failAt); !reflect.DeepEqual(got,want) {
					t.Fatalf("mode=%d bits=%d failAt=%d: %+v want %+v",mode,bits,failAt,got,want)
				}
			}
		}
	}
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "private-variadic-values.test", generated, reference, comparison, nil, nil)
}

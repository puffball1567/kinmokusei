package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func prepareInferredInvocation(t *testing.T, root, module, native, entry string) []string {
	t.Helper()
	if err := os.Mkdir(filepath.Join(root, "native"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":           "module " + module + "\n\ngo 1.23\nrequire example.com/native v0.0.0\nreplace example.com/native => ./native\n",
		"native/go.mod":    "module example.com/native\n\ngo 1.23\n",
		"native/native.go": "package native\n" + native,
		"entry.km":         "import go native from \"example.com/native\";\n" + entry,
	}
	for name, input := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(input), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return []string{filepath.Join(root, "entry.km")}
}

func TestPrivateGoOptionalMethodArgumentsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	paths := prepareInferredInvocation(t, root, "private-optional-arguments.test", `
type amount int8
type reader interface{ Read() int }
type payload struct{ n int }
func(p *payload) Read() int { if p == nil { return -7 }; return p.n }
type Base struct{ N int }
type Holder struct{ *Base }
var Trace int
func Load(mode int) *Holder {
	Trace = Trace*10 + 1
	switch mode {
	case 0: return nil
	case 1: return &Holder{}
	default: return &Holder{&Base{mode}}
	}
}
func Mutate(h *Holder) int {
	Trace = Trace*10 + 2
	h.Base.N = 100
	return 3
}
func(b Base) Score(value amount, extra int) amount {
	Trace = Trace*10 + 3
	return amount(b.N + int(value) + extra)
}
func Shifted(shift int) amount { return 127 << shift }
func ReadScore(n amount) int { return int(n) }
func(h *Holder) Lookup(mode int) reader {
	Trace = Trace*10 + 4
	switch mode {
	case 1: return nil
	case 2: return (*payload)(nil)
	default: return &payload{mode}
	}
}
`, `
export function Score(mode:int, shift:int):int {
	native.Trace=0;
	const h=native.Load(mode);
	const [score,present]=h?.Score(127 << shift,native.Mutate(h));
	if(!present){return -1;}
	return native.ReadScore(score);
}
export function Lookup(mode:int):int {
	native.Trace=0;
	const value=native.Load(mode)?.Lookup(mode);
	if(value===null){return -1;}
	return value.Read();
}
`)
	generated, ds, err := EmitGo(paths, "inferredoptional")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	if bytes.Contains(generated, []byte("native.amount")) || bytes.Contains(generated, []byte("native.reader")) {
		t.Fatalf("generated source names a private Go type:\n%s", generated)
	}
	mapped, ds, err := EmitGoWithSourceMap(paths, "inferredoptional")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) || len(mapped.SourceMap.Mappings) == 0 {
		t.Fatalf("mapped emit: %v %v", err, ds)
	}
	reference := `package reference
import "example.com/native"
func Score(mode,shift int) int {
	native.Trace=0
	h:=native.Load(mode)
	if h==nil {return -1}
	score:=h.Score
	value:=native.Shifted(shift)
	return native.ReadScore(score(value,native.Mutate(h)))
}
func Lookup(mode int) int {
	native.Trace=0
	h:=native.Load(mode)
	if h==nil {return -1}
	value:=h.Lookup(mode)
	if value==nil {return -1}
	return value.Read()
}
`
	comparison := `package inferredoptional_test
import(
	"testing"
	"example.com/native"
	g "private-optional-arguments.test"
	r "private-optional-arguments.test/reference"
)
type observation struct { Value, Trace int; Panicked bool }
func observe(f func() int) (result observation) {
	defer func(){result.Panicked=recover()!=nil;result.Trace=native.Trace}()
	result.Value=f()
	return
}
func TestMethodArguments(t *testing.T){
	for _,mode:=range []int{0,1,2,124}{
		for _,shift:=range []int{-1,0,1,7,8}{
			got:=observe(func()int{return g.Score(mode,shift)})
			want:=observe(func()int{return r.Score(mode,shift)})
			if got!=want {t.Fatalf("Score(%d,%d): got %+v, want %+v", mode,shift,got,want)}
		}
		got:=observe(func()int{return g.Lookup(mode)})
		want:=observe(func()int{return r.Lookup(mode)})
		if got!=want {t.Fatalf("Lookup(%d): got %+v, want %+v",mode,got,want)}
	}
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "private-optional-arguments.test", generated, reference, comparison, nil, nil)
}

func TestInferredEmptyGoCollectionsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	paths := prepareInferredInvocation(t, root, "go-empty-collections.test", `
type digit int8
type table map[digit]digit
type values []digit
var Trace int
func EmptyTable() table { return table{} }
func EmptyValues() values { return values{} }
func Mark(d int) int { Trace=Trace*10+d; return d }
func Inspect(before int, m table, s values, extra ...int) (int,int) {
	Mark(3)
	if m==nil || s==nil || len(m)!=0 || len(s)!=0 || cap(s)!=0 { return -1,-1 }
	m[1] = 7
	return before+int(m[1]),len(extra)
}
func Size(s []digit) int { if s==nil {return -1};return len(s)*10+cap(s) }
func Report(ch chan int, s []digit) { ch <- Size(s) }
func Recover(m table, last int) {
	Mark(last)
	if recover()!=nil && m!=nil { Mark(9) }
}
func Fail() { panic("boom") }
`, `
import go {Size as size} from "example.com/native";
export function Run():int[]{
	native.Trace=0;
	const [a,b]=native.Inspect(native.Mark(1),{},[],native.Mark(2));
	const [c,d]=native.Inspect(native.Mark(4),{},[]);
	const ch=goChannel[int](1);
	go native.Report(ch,[]);
	const task=go size([]);
	return [a,b,c,d,size([]),await task,<-ch,native.Trace];
}
export function Deferred():void{
	native.Trace=0;
	try {
		defer native.Recover({},native.Mark(4));
		native.Fail();
	} finally {
		native.Mark(5);
	}
}
`)
	generated, ds, err := EmitGo(paths, "emptycollections")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap(paths, "emptycollections")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) || len(mapped.SourceMap.Mappings) == 0 {
		t.Fatalf("mapped emit: %v %v", err, ds)
	}
	reference := `package reference
import "example.com/native"
func Run() []int {
	native.Trace=0
	a,b:=native.Inspect(native.Mark(1),native.EmptyTable(),native.EmptyValues(),native.Mark(2))
	c,d:=native.Inspect(native.Mark(4),native.EmptyTable(),native.EmptyValues())
	ch:=make(chan int,1)
	go native.Report(ch,native.EmptyValues())
	task:=make(chan int,1)
	go native.Report(task,native.EmptyValues())
	return []int{a,b,c,d,native.Size(native.EmptyValues()),<-task,<-ch,native.Trace}
}
func Deferred(){
	native.Trace=0
	defer native.Recover(native.EmptyTable(),native.Mark(4))
	defer native.Mark(5)
	native.Fail()
}
`
	comparison := `package emptycollections_test
import(
	"reflect"
	"testing"
	"example.com/native"
	g "go-empty-collections.test"
	r "go-empty-collections.test/reference"
)
func observeDefer(run func()) (trace int, panicked bool) {
	defer func(){panicked=recover()!=nil;trace=native.Trace}()
	run()
	return
}
func TestEmptyCollections(t *testing.T) {
	got,want:=g.Run(),r.Run()
	if !reflect.DeepEqual(got,want){t.Fatalf("Run got %v, want %v",got,want)}
	gotTrace,gotPanic:=observeDefer(g.Deferred)
	wantTrace,wantPanic:=observeDefer(r.Deferred)
	if gotTrace!=wantTrace || gotPanic!=wantPanic {t.Fatalf("Deferred got %d,%v, want %d,%v",gotTrace,gotPanic,wantTrace,wantPanic)}
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "go-empty-collections.test", generated, reference, comparison, nil, nil)
}

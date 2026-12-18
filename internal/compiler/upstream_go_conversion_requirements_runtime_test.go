package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123ConversionRequirementsRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "convert.km")
	const source = `
constraint Numbers = ~int8 | ~int64 | ~uint8 | ~uint64 | ~float32 | ~float64;
constraint Complex = ~complex64 | ~complex128;
constraint RuneSlice = ~int32[];
constraint Raw = ~bstring;
constraint Text = ~string;
constraint TextSource = ~int32 | ~byte[] | ~int32[];
constraint TextOutput = ~byte[] | ~int32[];
constraint Slice<E> = ~E[];
constraint Array<E> = ~[2]E;
constraint ArrayPointer<E> = ~*[2]E;
function convert<S extends Numbers,D extends Numbers>(x:S):D { return D(x); }
function complexCast<S extends Complex,D extends Complex>(x:S):D { return D(x); }
function runeText<S extends RuneSlice,D extends Text>(x:S):D { return D(x); }
function rawText<S extends TextSource,D extends Raw>(x:S):D { return D(x); }
function textSlice<S extends Text,D extends TextOutput>(x:S):D { return D(x); }
function toArray<E,S extends Slice<E>,D extends Array<E>>(x:S):D { return D(x); }
function toArrayPointer<E,S extends Slice<E>,D extends ArrayPointer<E>>(x:S):D { return D(x); }

struct Original { public value: int; }
struct Converted { public value: int; }
constraint OriginalTerm = Original;
constraint ConvertedTerm = Converted;
constraint OriginalPtr = ~*Original;
constraint ConvertedPtr = ~*Converted;
function valueCast<S extends OriginalTerm,D extends ConvertedTerm>(x:S):D { return D(x); }
function pointerCast<S extends OriginalPtr,D extends ConvertedPtr>(x:S):D { return D(x); }

export function IntegerResults(s:int64,u:uint64,f:float64):int64[] {
  return [
    int64(convert<int64,int8>(s)),
    int64(convert<uint64,int8>(u)),
    int64(convert<float64,int8>(f)),
    int64(convert<int64,uint8>(s)),
    int64(convert<uint64,uint8>(u)),
    int64(convert<float64,uint8>(f)),
  ];
}

export function FloatResults(s:int64,u:uint64,f:float64):float32[] {
  return [
    convert<int64,float32>(s),
    convert<uint64,float32>(u),
    convert<float64,float32>(f),
  ];
}

export function ComplexResults(x:complex128):(complex64,complex128) {
  const narrowed = complexCast<complex128,complex64>(x);
  return narrowed, complexCast<complex64,complex128>(narrowed);
}

export function Storage(n:int):int[] {
  let source = Original{value:n};
  let copy = valueCast<Original,Converted>(source);
  copy.value = n + 1;
  const afterCopy = source.value;
  const view = pointerCast<*Original,*Converted>(&source);
  (*view).value = n + 2;
  return [afterCopy,source.value,copy.value,(*view).value];
}

export function Encodings(runes:int32[],bytes:byte[],code:int32):(string,bstring,bstring,bstring) {
  return runeText<int32[],string>(runes), rawText<byte[],bstring>(bytes),
    rawText<int32[],bstring>(runes), rawText<int32,bstring>(code);
}

export function Decode(text:string):(byte[],int32[]) {
  return textSlice<string,byte[]>(text), textSlice<string,int32[]>(text);
}

export function ArrayCopy(values:int[]):[2]int {
  return toArray<int,int[],[2]int>(values);
}

export function ArrayView(values:int[]):*[2]int {
  return toArrayPointer<int,int[],*[2]int>(values);
}
`
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{entry}, "conversionrequirements")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	const reference = `package reference

type number interface{ ~int8 | ~int64 | ~uint8 | ~uint64 | ~float32 | ~float64 }

func numberCast[S number,D number](x S) D { return D(x) }

func IntegerResults(s int64,u uint64,f float64) []int64 {
 return []int64{
  int64(numberCast[int64,int8](s)), int64(numberCast[uint64,int8](u)), int64(numberCast[float64,int8](f)),
  int64(numberCast[int64,uint8](s)), int64(numberCast[uint64,uint8](u)), int64(numberCast[float64,uint8](f)),
 }
}

func FloatResults(s int64,u uint64,f float64) []float32 {
 return []float32{numberCast[int64,float32](s),numberCast[uint64,float32](u),numberCast[float64,float32](f)}
}

func ComplexResults(x complex128) (complex64,complex128) {
 narrowed := complex64(x)
 return narrowed,complex128(narrowed)
}

type original struct{ value int }
type converted struct{ value int }
type pointerToOriginal interface{ ~*original }
type pointerToConverted interface{ ~*converted }
func castPtr[S pointerToOriginal,D pointerToConverted](value S) D { return D(value) }

func Storage(n int) []int {
 before := original{value:n}
 copy := converted(before)
 copy.value++
 afterCopy := before.value
 view := castPtr[*original,*converted](&before)
 view.value += 2
 return []int{afterCopy,before.value,copy.value,view.value}
}

func Encodings(runes []rune,bytes []byte,code rune) (string,string,string,string) {
 return string(runes),string(bytes),string(runes),string(code)
}

func Decode(text string) ([]byte,[]rune) {
 return []byte(text),[]rune(text)
}

func ArrayCopy(values []int) [2]int { return [2]int(values) }
func ArrayView(values []int) *[2]int { return (*[2]int)(values) }
`
	const comparison = `package conversionrequirements_test

import (
 "math"
 "slices"
 "testing"

 g "conversion-requirements.test"
 r "conversion-requirements.test/reference"
)

func TestNumericConversions(t *testing.T) {
 for _, tc := range []struct{ s int64; u uint64; f float64 }{
  {-129, 255, 127.75},
  {128, 256, 128.875},
  {-1, math.MaxUint64, 255.5},
  {0, 0, math.Copysign(0,-1)},
  {16777217, 16777219, 1.0000000596046448},
  {math.MinInt64, 1<<63, 0.75},
 } {
  if got,want := g.IntegerResults(tc.s,tc.u,tc.f),r.IntegerResults(tc.s,tc.u,tc.f); !slices.Equal(got,want) {
   t.Errorf("integer conversions for %+v: got %v, want %v",tc,got,want)
  }
  got,want := g.FloatResults(tc.s,tc.u,tc.f),r.FloatResults(tc.s,tc.u,tc.f)
  if !slices.EqualFunc(got,want,func(a,b float32) bool { return math.Float32bits(a)==math.Float32bits(b) }) {
   t.Errorf("float conversions for %+v: got %v, want %v",tc,got,want)
  }
 }
}

func TestComplexConversions(t *testing.T) {
 for _, input := range []complex128{
  complex(1.0000000596046448,-16777217),
  complex(math.Copysign(0,-1),math.SmallestNonzeroFloat64),
  complex(math.Inf(1),math.Inf(-1)),
 } {
  gn,gw := g.ComplexResults(input)
  rn,rw := r.ComplexResults(input)
  if math.Float32bits(real(gn)) != math.Float32bits(real(rn)) ||
   math.Float32bits(imag(gn)) != math.Float32bits(imag(rn)) ||
   math.Float64bits(real(gw)) != math.Float64bits(real(rw)) ||
   math.Float64bits(imag(gw)) != math.Float64bits(imag(rw)) {
   t.Errorf("%v converted to (%v,%v), want (%v,%v)",input,gn,gw,rn,rw)
  }
 }
}

func TestRecordStorage(t *testing.T) {
 for _, n := range []int{-1,0,7} {
  if got,want := g.Storage(n),r.Storage(n); !slices.Equal(got,want) {
   t.Errorf("storage for %d: got %v, want %v",n,got,want)
  }
 }
}

func TestTextConversions(t *testing.T) {
 for _, tc := range []struct{ runes []rune; bytes []byte; code rune }{
  {nil,nil,0},
  {[]rune{},[]byte{},-1},
  {[]rune{'花',0,'🌱'},[]byte("花\x00"),'🌱'},
  {[]rune{0xd800,0x10ffff,0x110000},[]byte{0xff,0xc0,0},0xd800},
 } {
  a,b,c,d := g.Encodings(tc.runes,tc.bytes,tc.code)
  w,x,y,z := r.Encodings(tc.runes,tc.bytes,tc.code)
  if a!=w || b!=x || c!=y || d!=z {
   t.Errorf("encodings for %+v: got (%q,%q,%q,%q), want (%q,%q,%q,%q)",tc,a,b,c,d,w,x,y,z)
  }
 }
 for _, text := range []string{"","A\x00B","花🌱","e\u0301"} {
  gb,gr := g.Decode(text)
  rb,rr := r.Decode(text)
  if !slices.Equal(gb,rb) || !slices.Equal(gr,rr) || (gb==nil)!=(rb==nil) || (gr==nil)!=(rr==nil) {
   t.Errorf("decode %q: got (%v,%v), want (%v,%v)",text,gb,gr,rb,rr)
  }
 }
}

type arrayObservation struct {
 copy, view [2]int
 sourceAfterCopy, sourceAfterView int
}

func observeArrayConversions(copyArray func([]int)[2]int, viewArray func([]int)*[2]int, values []int) arrayObservation {
 copy := copyArray(values)
 view := viewArray(values)
 copy[0] = 31
 afterCopy := values[0]
 view[1] = 73
 return arrayObservation{copy,*view,afterCopy,values[1]}
}

func arrayConversionPanics(convert func(), wantPanic bool) (matched bool) {
 defer func() { matched = (recover()!=nil) == wantPanic }()
 convert()
 return
}

func TestSliceToArrayConversions(t *testing.T) {
 for _, input := range [][]int{{1,2},{3,4,5}} {
  got := observeArrayConversions(g.ArrayCopy,g.ArrayView,slices.Clone(input))
  want := observeArrayConversions(r.ArrayCopy,r.ArrayView,slices.Clone(input))
  if got!=want { t.Errorf("input %v: got %+v, want %+v",input,got,want) }
 }
 for _, input := range [][]int{nil,make([]int,0,2),make([]int,1,2),{1,2}} {
  wantPanic := len(input)<2
  for _, conversion := range []struct{ name string; run func() }{
   {"generated copy",func(){g.ArrayCopy(input)}},
   {"reference copy",func(){r.ArrayCopy(input)}},
   {"generated view",func(){g.ArrayView(input)}},
   {"reference view",func(){r.ArrayView(input)}},
  } {
   if !arrayConversionPanics(conversion.run,wantPanic) {
    t.Errorf("%s: input length %d capacity %d, want panic %v",conversion.name,len(input),cap(input),wantPanic)
   }
  }
 }
}
`
	runGeneratedGoDifferentialTest(t, root, "conversion-requirements.test", generated, reference, comparison)
}

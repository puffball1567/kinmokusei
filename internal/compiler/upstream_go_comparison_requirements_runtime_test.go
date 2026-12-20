package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123ComparisonRequirementsRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "compare.km")
	const source = `
constraint Ordered = ~int16 | ~float64 | ~string;

export function Equal<T extends comparable>(left:T,right:T):boolean {
  return left === right;
}

export function Order<T extends Ordered>(left:T,right:T):boolean[] {
  return [left < right, left <= right, left === right, left !== right, left >= right, left > right];
}

export function ByteWindow(value:byte,bits:int):boolean[] {
  return [0 === value, value <= 254, 255 === value, value === 1<<bits];
}

export function RoundBoundary(value:float32):boolean {
  return value === (1<<24)+1;
}

export function Wide(value:uint64):boolean {
  return (1<<63) <= value;
}

export function Composite(head:int,left:interface{},right:interface{},tail:int):boolean {
  const a = {head: head, item: left};
  const b = {head: tail, item: right};
  return a === b;
}

export function OperandOrder(mark:(n:int)=>int):boolean {
  return {code:mark(1), row:{value:mark(2)}} !== {row:{value:mark(3)}, code:mark(4)};
}
`
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{entry}, "comparisonrequirements")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}

	const reference = `package reference

func Equal[T comparable](left,right T) bool { return left == right }

type ordered interface{ ~int16 | ~float64 | ~string }
func Order[T ordered](left,right T) []bool {
 return []bool{left < right,left <= right,left == right,left != right,left >= right,left > right}
}

func ByteWindow(n byte,bits int) []bool {
 return []bool{n == 0,n < 255,n == 255,n == 1<<bits}
}

func RoundBoundary(value float32) bool { return value == 16777217 }

func Wide(n uint64) bool { return n >= 0x8000000000000000 }

func Composite(head int,left,right any,tail int) bool {
 a := struct{ Head int; Item any }{head,left}
 b := struct{ Head int; Item any }{tail,right}
 return a == b
}

func OperandOrder(mark func(int)int) bool {
 type row struct { Value int }
 type item struct { Code int; Row row }
 a := item{Code:mark(1),Row:row{mark(2)}}
 b := item{Row:row{mark(3)},Code:mark(4)}
 return a != b
}
`
	const comparison = `package comparisonrequirements_test

import (
 "math"
 "slices"
 "testing"

 g "comparison-requirements.test"
 r "comparison-requirements.test/reference"
)

func TestOrder(t *testing.T) {
 for _, operands := range [][2]int16{{-32768,32767},{0,0},{7,-3}} {
  if got,want:=g.Order(operands[0],operands[1]),r.Order(operands[0],operands[1]); !slices.Equal(got,want) {
   t.Errorf("%v: got %v, want %v", operands,got,want)
  }
 }
 for _, operands := range [][2]float64{{math.NaN(),1},{1,math.NaN()},{math.Copysign(0,-1),0},{math.Inf(-1),math.Inf(1)}} {
  if got,want:=g.Order(operands[0],operands[1]),r.Order(operands[0],operands[1]); !slices.Equal(got,want) {
   t.Errorf("%v: got %v, want %v", operands,got,want)
  }
 }
 for _, operands := range [][2]string{{"a","aa"},{"é","e\u0301"},{"花","🌸"},{"",""}} {
  if got,want:=g.Order(operands[0],operands[1]),r.Order(operands[0],operands[1]); !slices.Equal(got,want) {
   t.Errorf("%q: got %v, want %v", operands,got,want)
  }
 }
}

type observation struct {
 equal, panicked bool
}

func observe(run func()bool) (value observation) {
 defer func(){value.panicked=recover()!=nil}()
 value.equal=run()
 return
}

func TestComparableInterface(t *testing.T) {
 type slice []int
 type word int
 cases := []struct{ name string; left,right any }{
  {"two nil interfaces",nil,nil},
  {"typed nil versus nil",(*int)(nil),nil},
  {"typed nil pointers",(*int)(nil),(*int)(nil)},
  {"same slice type",[]int{1},[]int{1}},
  {"distinct slice types",[]int{1},slice{1}},
  {"typed nil slices",[]int(nil),[]int(nil)},
  {"same comparable value",42,42},
  {"distinct integer types",42,word(42)},
  {"same dynamic array with uncomparable slot",[1]any{[]int{1}},[1]any{[]int{1}}},
 }
 for _, tc:=range cases {
  got:=observe(func()bool{return g.Equal[any](tc.left,tc.right)})
  want:=observe(func()bool{return r.Equal[any](tc.left,tc.right)})
  if got!=want { t.Errorf("%s: got %+v, want %+v",tc.name,got,want) }
  for _, other:=range []int{1,2} {
   got:=observe(func()bool{return g.Composite(1,tc.left,tc.right,other)})
   want:=observe(func()bool{return r.Composite(1,tc.left,tc.right,other)})
   if got!=want { t.Errorf("%s with last head %d: got %+v, want %+v",tc.name,other,got,want) }
  }
 }
}

func observeWindow(run func()[]bool) (result []bool,panicked bool) {
 defer func(){panicked=recover()!=nil}()
 return run(),false
}

func TestConstantContext(t *testing.T) {
 for _, value:=range []byte{0,1,128,254,255} {
  for _, shift:=range []int{-1,0,7,8,64} {
   got,gp:=observeWindow(func()[]bool{return g.ByteWindow(value,shift)})
   want,wp:=observeWindow(func()[]bool{return r.ByteWindow(value,shift)})
   if gp!=wp || !slices.Equal(got,want) {
    t.Errorf("window(%d,%d): got (%v,%v), want (%v,%v)",value,shift,got,gp,want,wp)
   }
  }
 }
 for _, value:=range []float32{16777214,16777216,16777218} {
  if got,want:=g.RoundBoundary(value),r.RoundBoundary(value);got!=want {t.Errorf("rounding at %g: got %v, want %v",value,got,want)}
 }
 for _, value:=range []uint64{0,(1<<63)-1,1<<63,math.MaxUint64} {
  if got,want:=g.Wide(value),r.Wide(value);got!=want {t.Errorf("wide comparison at %d: got %v, want %v",value,got,want)}
 }
}

func TestOperandEvaluation(t *testing.T) {
 var actual,reference []int
 got:=g.OperandOrder(func(n int) int {actual=append(actual,n); return n})
 want:=r.OperandOrder(func(n int) int {reference=append(reference,n); return n})
 if got!=want || !slices.Equal(actual,reference) {
  t.Errorf("result and evaluation order: got (%v,%v), want (%v,%v)",got,actual,want,reference)
 }
}
`
	runGeneratedGoDifferentialTest(t, root, "comparison-requirements.test", generated, reference, comparison)
}

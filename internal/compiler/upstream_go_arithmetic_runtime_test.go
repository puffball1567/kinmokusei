package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123ArithmeticRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "arithmetic.km")
	const source = `
export type Octet = distinct uint8;
export type Step = distinct int8;
export constraint Width = ~uint8 | ~uint16;

export function Unsigned(x:Octet):Octet[] {
  return [255+x, x+255, 255-x, 3*x, 100/x, 100%x, 127&^x, x|128, x+2.0];
}

export function Signed(x:Step):Step[] {
  return [x/-1, x%-1, -x, x+127, -128-x, ^x];
}

export function Generic<T extends Width>(x:T):T[] {
  let updated=x;
  updated+=255;
  updated&^=2;
  return [255+x, x&^3, updated, x];
}

export function DivideFloat(value:float32):float32 {
  return value/0;
}

function record(value:int, slot:int, trace:int[]):int {
  trace[slot]+=1;
  return value;
}

export function IterationOperand(value:int, mode:int, trace:int[]):int {
  for (const zero=0; mode>=0; ) {
    const divisor=zero;
    if (mode===0) { return record(value,0,trace)/divisor; }
    if (mode===1) {
      let result=record(value,0,trace);
      result%=divisor;
      return result;
    }
    const negative=zero-1;
    return record(value,0,trace)<<record(negative,1,trace);
  }
  return value;
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "arithmetic")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit arithmetic package: %v %v", err, diagnostics)
	}

	const reference = `package reference

type Octet uint8
type Step int8
type Width interface{ ~uint8|~uint16 }

func Unsigned(x Octet) []Octet {
  return []Octet{255+x,x+255,255-x,3*x,100/x,100%x,127&^x,x|128,x+2.0}
}

func Signed(x Step) []Step {
  return []Step{x/-1,x%-1,-x,x+127,-128-x,^x}
}

func Generic[T Width](x T) []T {
  updated := x
  updated += 255
  updated &^= 2
  return []T{255+x,x&^3,updated,x}
}

func DivideFloat(value float32) float32 {
  return value / 0
}

func record(value, slot int, trace []int) int {
  trace[slot]++
  return value
}

func IterationOperand(value, mode int, trace []int) int {
  for zero := 0; mode >= 0; {
    switch mode {
    case 0:
      return record(value, 0, trace) / zero
    case 1:
      result := record(value, 0, trace)
      result %= zero
      return result
    default:
      return record(value, 0, trace) << record(zero-1, 1, trace)
    }
  }
  return value
}
`

	const comparison = `package arithmetic_test

import (
  "fmt"
  "math"
  "slices"
  "testing"

  g "arithmetic-requirements.test"
  r "arithmetic-requirements.test/reference"
)

func captureUnsigned[T ~uint8](eval func() []T) (values []uint8, failure string) {
  defer func() {
    if p:=recover(); p!=nil { failure=fmt.Sprint(p) }
  }()
  for _, v := range eval() { values=append(values,uint8(v)) }
  return
}

func ints[T ~int8](values []T) []int8 {
  result:=make([]int8,len(values))
  for i,v:=range values { result[i]=int8(v) }
  return result
}

func TestFixedWidths(t *testing.T) {
  for n:=0; n<=255; n++ {
    got, failure:=captureUnsigned(func() []g.Octet { return g.Unsigned(g.Octet(n)) })
    want, panicText:=captureUnsigned(func() []r.Octet { return r.Unsigned(r.Octet(n)) })
    if !slices.Equal(got,want) || failure!=panicText {
      t.Errorf("unsigned %d: got %v %q, want %v %q", n,got,failure,want,panicText)
    }
    if (n==0)!=(failure!="") {
      t.Errorf("unsigned %d: unexpected panic status %q",n,failure)
    }
    if got,want:=ints(g.Signed(g.Step(n-128))),ints(r.Signed(r.Step(n-128))); !slices.Equal(got,want) {
      t.Errorf("signed %d: got %v, want %v",n-128,got,want)
    }
    if got,want:=g.Generic(uint8(n)),r.Generic(uint8(n)); !slices.Equal(got,want) {
      t.Errorf("generic byte %d: got %v, want %v",n,got,want)
    }
  }
  for _, n := range []uint16{0,1,255,256,65280,65535} {
    if got,want:=g.Generic(n),r.Generic(n); !slices.Equal(got,want) {
      t.Errorf("generic uint16 %d: got %v, want %v",n,got,want)
    }
  }
}

func TestDivisionFloat(t *testing.T) {
  for _, n:=range []float32{-2,0,2,float32(math.Copysign(0,-1)),float32(math.Inf(1))} {
    got,want:=g.DivideFloat(n),r.DivideFloat(n)
    if math.IsNaN(float64(want)) {
      if !math.IsNaN(float64(got)) { t.Errorf("%v/0: got %v, want NaN",n,got) }
    } else if math.Float32bits(got)!=math.Float32bits(want) {
      t.Errorf("%v/0: got %v, want %v",n,got,want)
    }
  }
}

type outcome struct {
  result int
  trace [2]int
  failure string
}

func observe(operation func(int,int,[]int)int, value,mode int) (o outcome) {
  defer func() {
    if p:=recover(); p!=nil { o.failure=fmt.Sprint(p) }
  }()
  o.result=operation(value,mode,o.trace[:])
  return
}

func TestRuntimeOperand(t *testing.T) {
  for _, mode:=range []int{-1,0,1,2} {
    for _, value:=range []int{-7,0,7} {
      got,want:=observe(g.IterationOperand,value,mode),observe(r.IterationOperand,value,mode)
      if got!=want || ((mode>=0)!=(got.failure!="")) {
        t.Errorf("iteration operand (%d,%d): got %+v, want %+v",value,mode,got,want)
      }
    }
  }
}
`
	runGeneratedGoDifferentialTest(t, root, "arithmetic-requirements.test", generated, reference, comparison)
}

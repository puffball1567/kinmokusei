package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecursiveScalarBoundsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "entry.km")
	input := `
constraint ArrayAlternatives<E> = ~[0]E | ~[1]E | ~int | ~int8;
constraint Scalar<E> = comparable & ArrayAlternatives<E>;
constraint ScalarAlias<E> = Scalar<E>;
struct Holder<E> { public value:E; }
constraint RecordAlternatives<E> = Holder<E> | boolean;
constraint RecordOrBool<E> = comparable & RecordAlternatives<E>;
export function Twice<T extends ScalarAlias<T>>(value:T):T { return value+value; }
export function EqualFlag<T extends RecordOrBool<T>>(a:T,b:T):boolean { return a===b; }
export function Echo<bool,T extends RecordOrBool<T>>(ignored:bool,value:T):T { return value; }
export struct Box<T extends Scalar<T>> {
  public value:T;
  public function equal(other:T):boolean { return this.value===other; }
  public function double<U extends ScalarAlias<U>>(value:U):U { return Twice(value); }
}
public function external<U>(this:Box<U>):U { return this.value; }
export function Local(value:int):int { return Twice(value); }
export function Compare<T extends Scalar<T>>(box:Box<T>,other:T):boolean {
  const equal=box.equal;
  return equal(other);
}
export function Method<T extends Scalar<T>>(box:Box<T>,value:T):T { return box.double(value); }
export function Read<T extends Scalar<T>>(box:Box<T>):T { return box.external(); }
`
	if err := os.WriteFile(path, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "recursivescalars")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	reference := `package reference
type Number interface { ~int | ~int8 }
func Twice[T Number](value T) T { return value+value }
func EqualFlag[T interface{ bool }](a,b T) bool { return a==b }
func Echo[Ignored any,T interface{ bool }](_ Ignored,value T) T { return value }
type Box[T Number] struct { Value T }
func (box Box[T]) Equal(other T) bool { return box.Value==other }
func (box Box[T]) External() T { return box.Value }
func Local(value int) int { return Twice(value) }
func Compare[T Number](box Box[T], other T) bool { equal:=box.Equal; return equal(other) }
func Method[T Number](_ Box[T], value T) T { return Twice(value) }
func Read[T Number](box Box[T]) T { return box.External() }
`
	comparison := `package recursivescalars_test
import (
	"testing"
	g "recursive-scalar-bounds.test"
	r "recursive-scalar-bounds.test/reference"
)
type Score int8
func TestExternalGoCaller(t *testing.T) {
	for _, value := range []Score{-128,-1,0,1,127} {
		if got,want:=g.Twice(value),r.Twice(value);got!=want {
			t.Fatalf("Twice(%d): got %d, want %d",value,got,want)
		}
		generated:=g.Box[Score]{Value:value}
		reference:=r.Box[Score]{Value:value}
		for _, other:=range []Score{value,value+1} {
			if got,want:=generated.Equal(other),reference.Equal(other);got!=want {
				t.Fatalf("Box(%d).Equal(%d): got %v, want %v",value,other,got,want)
			}
			if got,want:=g.Compare(generated,other),r.Compare(reference,other);got!=want {
				t.Fatalf("Compare(%d,%d): got %v, want %v",value,other,got,want)
			}
		}
		if got,want:=g.Method(generated,value),r.Method(reference,value);got!=want {
			t.Fatalf("Method(%d): got %d, want %d",value,got,want)
		}
		if got,want:=generated.External(),reference.External();got!=want {
			t.Fatalf("Box(%d).External(): got %d, want %d",value,got,want)
		}
		if got,want:=g.Read(generated),r.Read(reference);got!=want {
			t.Fatalf("Read(%d): got %d, want %d",value,got,want)
		}
		if got,want:=g.Local(int(value)),r.Local(int(value));got!=want {
			t.Fatalf("Local(%d): got %d, want %d",value,got,want)
		}
	}
	for _, a:=range []bool{false,true} {
		if got,want:=g.Echo(12,a),r.Echo(12,a);got!=want {
			t.Fatalf("Echo(12,%v): got %v, want %v",a,got,want)
		}
		for _, b:=range []bool{false,true} {
			if got,want:=g.EqualFlag(a,b),r.EqualFlag(a,b);got!=want {
				t.Fatalf("EqualFlag(%v,%v): got %v, want %v",a,b,got,want)
			}
		}
	}
}
`
	runGeneratedGoDifferentialTest(t, root, "recursive-scalar-bounds.test", generated, reference, comparison)
}

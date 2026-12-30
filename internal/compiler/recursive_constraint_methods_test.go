package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecursiveConstraintMethodsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]string{
		"bounds.km": `
import go fmt from "fmt";
import go clock from "time";
interface Reader<E> { function read(start:E, ...extra:int[]):Result<int>; }
constraint Number<E> = ~[1]E | ~int;
export constraint Printable<E> = comparable & Number<E> & fmt.Stringer;
export constraint Readable<E> = Reader<clock.Duration> & Number<E> & comparable;
`,
		"entry.km": `
import { Printable, Readable } from "./bounds";
export function Render<T extends Printable<T>>(value:T):bstring {
  return (value+value).String();
}
export function Read<T extends Readable<T>>(value:T):Result<int> {
  const call=value.read;
  return call(0,1,2);
}
export struct Box<T extends Readable<T>> {
  public value:T;
  public function read():Result<int> { return Read(this.value); }
}
`,
	}
	for name, source := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	paths := []string{filepath.Join(root, "entry.km")}
	generated, diagnostics, err := EmitGo(paths, "recursivemethods")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	mapped, diagnostics, err := EmitGoWithSourceMap(paths, "recursivemethods")
	if err != nil || len(diagnostics) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("source-mapped emit: %v %v", err, diagnostics)
	}

	reference := `package reference
import (
  "fmt"
  "time"
)
type Printable interface { ~int; fmt.Stringer }
type Readable interface { ~int; Read(time.Duration, ...int) (int, error) }
func Render[T Printable](value T) string { return (value+value).String() }
func Read[T Readable](value T) (int,error) { call := value.Read; return call(0,1,2) }
type Box[T Readable] struct { Value T }
func (box Box[T]) Read() (int,error) { return Read(box.Value) }
`
	comparison := `package recursivemethods_test
import (
  "errors"
  "strconv"
  "testing"
  "time"
  g "recursive-constraint-methods.test"
  r "recursive-constraint-methods.test/reference"
)
type Score int
func (value Score) String() string { return strconv.Itoa(int(value)) }
func (value Score) Read(start time.Duration, extra ...int) (int, error) {
  if value < 0 { return 0, errors.New("negative score") }
  total := int(value) + int(start)
  for _, n := range extra { total += n }
  return total, nil
}

func errorText(err error) string {
  if err == nil { return "" }
  return err.Error()
}

func TestExternalGoCaller(t *testing.T) {
  for _, value := range []Score{-3, 0, 17} {
    if got, want := g.Render(value), r.Render(value); got != want {
      t.Fatalf("Render(%d) = %q, want %q", value, got, want)
    }
    got, gotErr := g.Read(value)
    want, wantErr := r.Read(value)
    if got != want || errorText(gotErr) != errorText(wantErr) {
      t.Fatalf("Read(%d) = (%d, %v), want (%d, %v)", value, got, gotErr, want, wantErr)
    }
    got, gotErr = g.Box[Score]{Value: value}.Read()
    want, wantErr = r.Box[Score]{Value: value}.Read()
    if got != want || errorText(gotErr) != errorText(wantErr) {
      t.Fatalf("Box(%d).Read() = (%d, %v), want (%d, %v)", value, got, gotErr, want, wantErr)
    }
  }
}
`
	runGeneratedGoDifferentialTest(t, root, "recursive-constraint-methods.test", generated, reference, comparison)
}

func TestRecursiveConstraintRejectsInaccessibleGoMethods(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "contracts"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod": "module recursive-method-visibility.test\n\ngo 1.23\n",
		"contracts/contracts.go": `package contracts
type secret int
type PrivateResult interface { Read() secret }
type PrivateMethod interface { seal() }
`,
		"entry.km": `
import go api from "recursive-method-visibility.test/contracts";
constraint Number<E> = ~[1]E | ~int;
constraint Sealed<E> = comparable & Number<E> & api.PrivateMethod;
constraint HiddenResult<E> = comparable & Number<E> & api.PrivateResult;
function useSealed<T extends Sealed<T>>(value:T):T { return value; }
function useHidden<T extends HiddenResult<T>>(value:T):T { return value; }
`,
	}
	for name, source := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, diagnostics, err := EmitGo([]string{filepath.Join(root, "entry.km")}, "visibility")
	if err != nil || len(diagnostics) != 2 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	for _, diagnostic := range diagnostics {
		if !strings.Contains(diagnostic.Message, "recursive comparable type-set bound cannot be resolved") {
			t.Fatal(diagnostic)
		}
	}
}

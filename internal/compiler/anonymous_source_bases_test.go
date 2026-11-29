package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnonymousSourceBasesMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "entry.km")
	input := `import go fmt from "fmt"
import go errors from "errors"

export alias View<T> = interface { Contract<T>; }
export struct Store { public view: View<string>; }
struct Bound<T extends interface { Contract<string>; }> { public view: T; }
interface Detailed extends View<string> { function size(): int; }
export interface Contract<T> extends fmt.Stringer {
  function read(fallback: T): Result<T>
  get value(): T
  set value(next: T)
}
export class Text implements Detailed {
  constructor(private text: string) {}
  public function read(fallback: string): Result<string> {
    if (this.text === "fail") { return fail(errors.New("read failed")); }
    if (len(this.text) === 0) { return ok(fallback); }
    return ok(this.text)
  }
  public function String(): bstring { return b"Text"; }
  public function size(): int { return len(this.text); }
  public get value(): string { return this.text; }
  public set value(next: string) { this.text = next; }
}
function read<T extends interface { Contract<string>; }>(v: T): Result<string> {
  const store = Bound<T>{view: v}
  return store.view.read("fallback")
}
export function Run(initial: string, updated: string): (string[], bstring) {
  const text = new Text(initial)
  const store = Store{view: text}
  const before = store.view.value
  const [current, err] = read(store.view)
  if (err != nil) { return [], b"unexpected error"; }
  store.view.value = updated
  const method = store.view.read
  const [next, failure] = method("fallback")
  if (failure != nil) { return [], b"unexpected error"; }
  return [before, current, next, text.value], store.view.String()
}
`
	if err := os.WriteFile(entry, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{entry}, "anonymousbases")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	reference := `package reference

import (
  "errors"
  "fmt"
)

type contract[T any] interface {
  fmt.Stringer
  Read(T) (T, error)
  GetValue() T
  SetValue(T)
}
type text struct { value string }
func (t *text) String() string { return "Text" }
func (t *text) GetValue() string { return t.value }
func (t *text) SetValue(next string) { t.value = next }
func (t *text) Read(fallback string) (string, error) {
  if t.value == "fail" { return "", errors.New("read failed") }
  if t.value == "" { return fallback, nil }
  return t.value, nil
}

func Run(initial, updated string) ([]string, string) {
  text := &text{initial}
  var view interface{ contract[string] } = text
  before := view.GetValue()
  current, err := view.Read("fallback")
  if err != nil { return []string{}, "unexpected error" }
  view.SetValue(updated)
  method := view.Read
  next, err := method("fallback")
  if err != nil { return []string{}, "unexpected error" }
  return []string{before, current, next, text.GetValue()}, view.String()
}
`
	comparison := `package anonymousbases_test

import (
  "slices"
  "testing"
  g "anonymous-source-bases.test"
  r "anonymous-source-bases.test/reference"
)

func TestContract(t *testing.T) {
  for _, values := range [][2]string{{"雪", "春"}, {"", "春"}, {"雪", ""}, {"fail", "春"}, {"雪", "fail"}} {
    actual, actualLabel := g.Run(values[0], values[1])
    expected, expectedLabel := r.Run(values[0], values[1])
    if !slices.Equal(actual, expected) || actualLabel != expectedLabel {
      t.Fatalf("%q: got %q %q, want %q %q", values, actual, actualLabel, expected, expectedLabel)
    }
  }
  var view interface{ g.Contract[string] } = g.Store{View:g.NewText("Go")}.View
  if value, err := view.Read("fallback"); value != "Go" || err != nil { t.Fatal(value, err) }
}
`
	runGeneratedGoDifferentialTest(t, root, "anonymous-source-bases.test", generated, reference, comparison)
}

func TestAnonymousSourceBaseDiagnostics(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, input, want string }{
		{"direct embedding cycle", `interface Loop extends interface{Loop;}{}`, "interface inheritance cycle involving Loop"},
		{"indirect embedding cycle", `interface One extends interface{Two;}{} interface Two extends One{}`, "interface inheritance cycle involving One"},
		{"method contract conflict", `interface Left{function read():string;} interface Right{function read():bstring;} export alias Bad=interface{Left;Right;};`, "conflicting Go method name"},
		{"accessor contract conflict", `interface Read{get value():string;} interface Write{set value(v:bstring);} export alias Bad=interface{Read;Write;};`, "getter and setter for \"value\" must have identical types"},
		{"open generic interface", `interface Reader<T>{function read():T;} export alias Bad=interface{Reader;};`, "expects 1 type arguments"},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "test.km")
			result, err := CheckFilesWithOverlay([]string{path}, map[string]string{path: test.input})
			if err != nil {
				t.Fatal(err)
			}
			for _, diagnostic := range result.Diagnostics {
				if strings.Contains(diagnostic.Message, test.want) {
					return
				}
			}
			t.Fatalf("expected %q, got %v", test.want, result.Diagnostics)
		})
	}
}

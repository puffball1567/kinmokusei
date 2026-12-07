package compiler

import (
	goast "go/ast"
	goparser "go/parser"
	gotoken "go/token"
	gotypes "go/types"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The cases are independently written counterparts to cases in the Go 1.23.12
// source tree under src/internal/types/testdata. Each rejection marks the line
// that must fail in both languages.
func TestUpstreamGo123GenericTypeChecks(t *testing.T) {
	t.Parallel()

	type scenario struct {
		name, goBody, kmBody string
		goError, kmError     string
	}
	groups := []struct {
		upstream, goSetup, kmSetup string
		cases                      []scenario
	}{
		{
			upstream: "fixedbugs/issue59956.go",
			goSetup: `
func Accept(a func(int) bool, b func(string) bool) {}
func Positive[T any](value T) bool { return true }
func IntKey(value int) bool { return value > 0 }
func TextKey(value string) bool { return len(value) > 0 }
func Gather[T any](checks ...func(T) bool) {}
`,
			kmSetup: `
function Accept(a:(v:int)=>boolean,b:(v:bstring)=>boolean):void{}
function Positive<T>(value:T):boolean{return true;}
function IntKey(value:int):boolean{return value>0;}
function TextKey(value:bstring):boolean{return len(value)>0;}
alias Predicate<T> = (v:T)=>boolean;
function Gather<T>(...checks:Predicate<T>[]):void{}
`,
			cases: []scenario{
				{"independent callback instances", "Accept(Positive, Positive)", "Accept(Positive, Positive);", "", ""},
				{"variadic typed anchor first", "Gather(IntKey, Positive, Positive)", "Gather(IntKey, Positive, Positive);", "", ""},
				{"variadic typed anchor last", "Gather(Positive, Positive, TextKey)", "Gather(Positive, Positive, TextKey);", "", ""},
				{"empty variadic with explicit type", "Gather[int]()", "Gather<int>();", "", ""},
				{"empty variadic lacks an anchor", "Gather() // want-error", "Gather(); // want-error", "cannot infer", "cannot infer"},
				{"all variadic callbacks lack an anchor", "Gather(Positive, Positive) // want-error", "Gather(Positive, Positive); // want-error", "cannot infer", "cannot infer"},
				{"conflicting variadic anchors", "Gather(IntKey, TextKey) // want-error", "Gather(IntKey, TextKey); // want-error", "does not match", "cannot use"},
			},
		},
		{
			upstream: "fixedbugs/issue50426.go",
			goSetup: `
type Samples []float64
func Keep[S ~[]E,E any](samples S, fallback E) S { return samples }
func FromItem[E any,S []E](v E) S { return S{v} }
`,
			kmSetup: `
type Samples=distinct float64[];
constraint Vector<E>=~E[];
constraint ExactVector<E>=E[];
function Keep<S extends Vector<E>,E>(samples:S,fallback:E):S{return samples;}
function FromItem<E,S extends ExactVector<E>>(v:E):S{const items:E[]=[v];return S(items);}
`,
			cases: []scenario{
				{"bound determines type before integer literal default", "var result Samples = Keep[Samples](Samples{2}, 0); _ = result", "const result:Samples=Keep<Samples>(Samples([2.0]),0);", "", ""},
				{"inference preserves a defined slice", "var result Samples = Keep(Samples{2}, 0); _ = result", "const result:Samples=Keep(Samples([2.0]),0);", "", ""},
				{"untyped input supplies a dependent result type", "var result []int = FromItem(7); _ = result", "const result:int[]=FromItem(7);", "", ""},
				{"typed input supplies a dependent result type", "var result []float64 = FromItem(float64(7)); _ = result", "const result:float64[]=FromItem(float64(7));", "", ""},
				{"typed scalar conflicts with inferred element", "Keep[Samples](Samples{2}, int(0)) // want-error", "Keep<Samples>(Samples([2.0]),int(0)); // want-error", "does not satisfy", "does not satisfy"},
				{"explicit element must satisfy the dependent slice bound", "Keep[Samples,int](Samples{2}, 0) // want-error", "Keep<Samples,int>(Samples([2.0]),0); // want-error", "does not satisfy", "does not satisfy"},
			},
		},
		{
			upstream: "fixedbugs/issue60562.go",
			goSetup: `
type Key int
type IntAlias = int
func Pick[T any](value T, fallback int) T { return value }
`,
			kmSetup: `
type Key=distinct int;
alias IntAlias=int;
function Pick<T>(value:T,fallback:int):T{return value;}
`,
			cases: []scenario{
				{"transparent alias matches a callback argument", "var callback func(int, IntAlias) int = Pick; _ = callback", "const callback:(v:int,fallback:IntAlias)=>int=Pick;", "", ""},
				{"defined type keeps its identity inside a callback", "var callback func(int, Key) int = Pick; _ = callback // want-error", "const callback:(v:int,fallback:Key)=>int=Pick; // want-error", "does not match", "cannot use"},
			},
		},
		{
			upstream: "check/typeinference.go",
			goSetup:  "type Batch[E any,S ~[]E] []S\n",
			kmSetup:  "constraint Vector<E>=~E[];type Batch<E,S extends Vector<E>>=distinct S[];\n",
			cases: []scenario{
				{"type accepts a complete dependent application", "var result Batch[int, []int]; _ = result", "const result:Batch<int,int[]>=Batch<int,int[]>([[1]]);", "", ""},
				{"defined type requires all arguments", "var result Batch[int]; _ = result // want-error", "const result:Batch<int>=[[1]]; // want-error", "not enough type arguments", "expects 2 type arguments"},
				{"defined type rejects conflicting dependent arguments", "var result Batch[int, []string]; _ = result // want-error", "const result:Batch<int,bstring[]>=[[\"wrong\"]]; // want-error", "does not satisfy", "does not satisfy"},
			},
		},
		{
			upstream: "spec/comparable.go",
			goSetup: `
type Count int
func Ordered[T comparable](value T) T { return value }
`,
			kmSetup: `
type Count=distinct int;
function Ordered<T extends comparable>(value:T):T{return value;}
`,
			cases: []scenario{
				{"defined scalar satisfies comparable", "var result Count = Ordered(Count(4)); _ = result", "const result:Count=Ordered(Count(4));", "", ""},
				{"pointer to slice satisfies comparable", "var p *[]int; _ = Ordered[*[]int](p)", "let xs:int[]=[1];const p:*int[]=&xs;Ordered<*int[]>(p);", "", ""},
				{"slice fails comparable", "Ordered[[]int]([]int{4}) // want-error", "Ordered<int[]>([4]); // want-error", "does not satisfy comparable", "does not satisfy T type parameter constraint"},
				{"array with slice elements fails comparable", "var value [1][]int; Ordered[[1][]int](value) // want-error", "const value:[1]int[]=[[4]];Ordered<[1]int[]>(value); // want-error", "does not satisfy comparable", "does not satisfy T type parameter constraint"},
			},
		},
	}
	for _, group := range groups {
		t.Run(group.upstream, func(t *testing.T) {
			for _, test := range group.cases {
				t.Run(test.name, func(t *testing.T) {
					goSource := "package baseline\n" + group.goSetup + "\nfunc probe() {\n" + test.goBody + "\n}\n"
					kmSource := group.kmSetup + "\nfunction probe():void{\n" + test.kmBody + "\n}\n"
					checkUpstreamGoGenericCase(t, goSource, kmSource, test.goError, test.kmError)
				})
			}
		})
	}
}

func checkUpstreamGoGenericCase(t *testing.T, goSource, kmSource, goError, kmError string) {
	t.Helper()
	set := gotoken.NewFileSet()
	file, err := goparser.ParseFile(set, "baseline.go", goSource, 0)
	if err != nil {
		t.Fatalf("parse handwritten Go: %v", err)
	}
	var goMessages []string
	config := gotypes.Config{
		GoVersion: "go1.23",
		Error: func(err error) {
			goMessages = append(goMessages, err.Error())
		},
	}
	_, _ = config.Check("baseline", set, []*goast.File{file}, nil)
	if goError == "" {
		if len(goMessages) != 0 {
			t.Fatalf("Go rejected a valid case: %v", goMessages)
		}
	} else {
		line := markedGenericErrorLine(t, goSource)
		prefix := "baseline.go:" + strconv.Itoa(line) + ":"
		if len(goMessages) != 1 || !strings.HasPrefix(goMessages[0], prefix) || !strings.Contains(goMessages[0], goError) {
			t.Fatalf("Go errors = %v, want %q on line %d", goMessages, goError, line)
		}
	}

	path := filepath.Join(t.TempDir(), "baseline.km")
	if err := os.WriteFile(path, []byte(kmSource), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := CheckFiles([]string{path})
	if err != nil {
		t.Fatal(err)
	}
	if kmError == "" {
		if len(result.Diagnostics) != 0 {
			t.Fatalf("Kinmokusei rejected a valid case: %v", result.Diagnostics)
		}
		return
	}

	line := markedGenericErrorLine(t, kmSource)
	matched := false
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Span.Start.Line != line {
			t.Fatalf("Kinmokusei diagnostic outside the marked line %d: %v", line, diagnostic)
		}
		matched = matched || strings.Contains(diagnostic.Message, kmError)
	}
	if !matched {
		t.Fatalf("Kinmokusei diagnostics = %v, want %q on line %d", result.Diagnostics, kmError, line)
	}
}

func markedGenericErrorLine(t *testing.T, source string) int {
	t.Helper()
	const marker = "// want-error"
	if strings.Count(source, marker) != 1 {
		t.Fatalf("expected one error marker in %s", source)
	}
	return strings.Count(source[:strings.Index(source, marker)], "\n") + 1
}

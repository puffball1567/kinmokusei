package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateGoOptionalMethodsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "native"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":        "module private-optional.test\n\ngo 1.23\nrequire example.com/native v0.0.0\nreplace example.com/native => ./native\n",
		"native/go.mod": "module example.com/native\n\ngo 1.23\n",
		"native/native.go": `package native
type hidden int8
type payload struct{ N int }
type Holder struct{ Mode int }
type Embedded struct{ Holder }
var Trace int
func Load(mode int) *Embedded {
	Trace = Trace*10 + 1
	if mode == 0 { return nil }
	return &Embedded{Holder{mode}}
}
func (h Holder) Score() hidden {
	Trace = Trace*10 + 2
	return hidden(h.Mode - 1)
}
func (h *Holder) Payload() *payload {
	Trace = Trace*10 + 3
	if h.Mode == 1 { return nil }
	return &payload{h.Mode}
}
func (h *Holder) Items() []hidden {
	Trace = Trace*10 + 6
	switch h.Mode {
	case 1: return nil
	case 2: return []hidden{}
	default: return []hidden{hidden(h.Mode), 1}
	}
}
func (h *Holder) WithArg(n int) hidden { return hidden(n) }
func (h *Holder) Field() func() hidden { return func() hidden { return 0 } }
func ReadScore(score hidden) int {
	Trace = Trace*10 + 4
	return int(score)
}
func ReadPayload(value *payload) int {
	Trace = Trace*10 + 5
	return value.N
}
func SumItems(values []hidden) int {
	total := 0
	for _, value := range values { total += int(value) }
	return total
}
`,
		"entry.km": `import go native from "example.com/native";
import go __kinmokuseiOptionalGoMethod from "math/bits";
export function Score(mode:int):int[]{
	native.Trace=0;
	const [value, present] = native.Load(mode)?.Score();
	if(!present){return [-1,native.Trace];}
	const score = native.ReadScore(value);
	return [score,native.Trace];
}
export function Payload(mode:int):int[]{
	native.Trace=0;
	const value = native.Load(mode)?.Payload();
	if(value===null){return [-1,native.Trace];}
	const n = native.ReadPayload(value);
	return [n,native.Trace];
}
export function Items(mode:int):int[]{
	native.Trace=0;
	const values = native.Load(mode)?.Items();
	if(values===null){return [-1,native.Trace];}
	return [len(values),native.SumItems(values),native.Trace,__kinmokuseiOptionalGoMethod.OnesCount8(byte(mode))];
}
`,
	}
	for name, input := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(input), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	entry := filepath.Join(root, "entry.km")
	paths := []string{entry}
	generated, diagnostics, err := EmitGo(paths, "privateoptional")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	for _, name := range []string{"native.hidden", "native.payload"} {
		if bytes.Contains(generated, []byte(name)) {
			t.Fatalf("emitted inaccessible type %s:\n%s", name, generated)
		}
	}
	mapped, diagnostics, err := EmitGoWithSourceMap(paths, "privateoptional")
	if err != nil || len(diagnostics) != 0 || !bytes.Equal(generated, mapped.GoSource) || len(mapped.SourceMap.Mappings) == 0 {
		t.Fatalf("mapped emit: %v %v", err, diagnostics)
	}
	reference := `package reference
import ("example.com/native"; "math/bits")
func Score(mode int) []int {
	native.Trace = 0
	h := native.Load(mode)
	if h == nil { return []int{-1, native.Trace} }
	score := native.ReadScore(h.Score())
	return []int{score, native.Trace}
}
func Payload(mode int) []int {
	native.Trace = 0
	h := native.Load(mode)
	if h == nil { return []int{-1, native.Trace} }
	value := h.Payload()
	if value == nil { return []int{-1, native.Trace} }
	n := native.ReadPayload(value)
	return []int{n, native.Trace}
}
func Items(mode int) []int {
	native.Trace = 0
	h := native.Load(mode)
	if h == nil { return []int{-1, native.Trace} }
	values := h.Items()
	if values == nil { return []int{-1, native.Trace} }
	return []int{len(values), native.SumItems(values), native.Trace, bits.OnesCount8(byte(mode))}
}
`
	comparison := `package privateoptional_test
import ("reflect"; "testing"; g "private-optional.test"; r "private-optional.test/reference")
func TestPrivateOptionalMethods(t *testing.T) {
	for _, mode := range []int{0, 1, 2, 128, 129} {
		if got, want := g.Score(mode), r.Score(mode); !reflect.DeepEqual(got, want) {
			t.Fatalf("Score(%d) = %v, want %v", mode, got, want)
		}
		if got, want := g.Payload(mode), r.Payload(mode); !reflect.DeepEqual(got, want) {
			t.Fatalf("Payload(%d) = %v, want %v", mode, got, want)
		}
		if got, want := g.Items(mode), r.Items(mode); !reflect.DeepEqual(got, want) {
			t.Fatalf("Items(%d) = %v, want %v", mode, got, want)
		}
	}
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "private-optional.test", generated, reference, comparison, nil, nil)

	for _, test := range []struct{ name, body, diagnostic string }{
		{"arguments", "const [value, present]=native.Load(1)?.WithArg(1);", "private Go type"},
		{"indirect call", "const [value, present]=native.Load(1)?.Field()();", "private Go type"},
		{"checked assertion", "const value=native.Load(1)?.Score()!;", "postfix ! requires an accessible Go type"},
		{"nullable assertion", "const value=native.Load(1)?.Payload();const checked=value!;", "postfix ! requires an accessible Go type"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := `import go native from "example.com/native";
function test():void{` + test.body + `}`
			result, err := CheckFilesWithOverlay(paths, map[string]string{entry: source})
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range result.Diagnostics {
				if bytes.Contains([]byte(d.Message), []byte(test.diagnostic)) {
					return
				}
			}
			t.Fatalf("expected diagnostic %q: %v", test.diagnostic, result.Diagnostics)
		})
	}
}

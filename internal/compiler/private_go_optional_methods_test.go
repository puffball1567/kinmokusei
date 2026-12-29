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
	if err := os.MkdirAll(filepath.Join(root, "native", "bridge"), 0o755); err != nil {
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
type Scorer interface {
	Score() hidden
	Payload() *payload
}
type scorer struct{ n int }
type Scores []int
type ScoreMap map[int]int
type ScoreFunc func() hidden
type ScoreChan chan int
type ScoreCollection interface {
	~[]int | ~map[int]int
	Score() hidden
}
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
func (h *Holder) WithArgs(n ...int) hidden { return hidden(len(n)) }
func (h *Holder) Field() func() hidden { return func() hidden { return 0 } }
func (s *scorer) Score() hidden {
	Trace = Trace*10 + 2
	if s == nil { return -7 }
	return hidden(s.n)
}
func (s *scorer) Payload() *payload {
	Trace = Trace*10 + 3
	if s == nil { return &payload{7} }
	if s.n == 0 { return nil }
	return &payload{s.n}
}
func (s Scores) Score() hidden {
	Trace = Trace*10 + 3
	return hidden(len(s))
}
func (s ScoreMap) Score() hidden {
	Trace = Trace*10 + 4
	return hidden(s[0])
}
func (s ScoreFunc) Score() hidden {
	Trace = Trace*10 + 5
	return s()
}
func (s ScoreChan) Score() hidden {
	Trace = Trace*10 + 6
	return hidden(<-s)
}
func LoadScorer(mode int) Scorer {
	Trace = Trace*10 + 1
	switch mode {
	case 0: return nil
	case 1: return (*scorer)(nil)
	default: return &scorer{mode - 2}
	}
}
func LoadScores(mode int) Scores {
	Trace = Trace*10 + 1
	switch mode {
	case 0: return nil
	case 1: return Scores{}
	default: return make(Scores, mode)
	}
}
func LoadScoreMap(mode int) ScoreMap {
	if mode == 0 { return nil }
	return ScoreMap{0: mode - 1}
}
func LoadScoreFunc(mode int) ScoreFunc {
	if mode == 0 { return nil }
	return func() hidden { return hidden(mode - 1) }
}
func LoadScoreChan(mode int) ScoreChan {
	if mode == 0 { return nil }
	value := make(ScoreChan, 1)
	value <- mode - 1
	close(value)
	return value
}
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
		"native/bridge/bridge.go": `package bridge
import "example.com/native"
func LoadScoreFunc(mode int) native.ScoreFunc { return native.LoadScoreFunc(mode) }
`,
		"entry.km": `import go native from "example.com/native";
import go bridge from "example.com/native/bridge";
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
	const bool = -1;
	const value = native.Load(mode)?.Payload();
	if(value===null){return [bool,native.Trace];}
	const n = native.ReadPayload(value);
	return [n,native.Trace];
}
export function Items(mode:int):int[]{
	native.Trace=0;
	const values = native.Load(mode)?.Items();
	if(values===null){return [-1,native.Trace];}
	return [len(values),native.SumItems(values),native.Trace,__kinmokuseiOptionalGoMethod.OnesCount8(byte(mode))];
}
export function InterfaceScore(mode:int):int[]{
	native.Trace=0;
	const [score,present]=native.LoadScorer(mode)?.Score();
	if(!present){return [-1,native.Trace];}
	const value=native.ReadScore(score);
	return [value,native.Trace];
}
export function InterfacePayload(mode:int):int[]{
	native.Trace=0;
	const payload=native.LoadScorer(mode)?.Payload();
	if(payload===null){return [-1,native.Trace];}
	const value=native.ReadPayload(payload);
	return [value,native.Trace];
}
function scoreCollection<T extends native.ScoreCollection>(s:T):int{
	const [score,present]=s?.Score();
	if(!present){return -1;}
	return native.ReadScore(score);
}
export function OtherReceivers(mode:int):int[]{
	native.Trace=0;
	const scores=[-1,-1,-1,-1];
	const [sliceScore,haveSlice]=native.LoadScores(mode)?.Score();
	if(haveSlice){scores[0]=native.ReadScore(sliceScore);}
	const [mapScore,haveMap]=native.LoadScoreMap(mode)?.Score();
	if(haveMap){scores[1]=native.ReadScore(mapScore);}
	const [funcScore,haveFunc]=bridge.LoadScoreFunc(mode)?.Score();
	if(haveFunc){scores[2]=native.ReadScore(funcScore);}
	const [chanScore,haveChan]=native.LoadScoreChan(mode)?.Score();
	if(haveChan){scores[3]=native.ReadScore(chanScore);}
	const slice=scoreCollection(native.LoadScores(mode));
	const mapping=scoreCollection(native.LoadScoreMap(mode));
	return append(scores,slice,mapping,native.Trace);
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
import ("example.com/native"; "example.com/native/bridge"; "math/bits")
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
func InterfaceScore(mode int) []int {
	native.Trace = 0
	s := native.LoadScorer(mode)
	if s == nil { return []int{-1, native.Trace} }
	value := native.ReadScore(s.Score())
	return []int{value, native.Trace}
}
func InterfacePayload(mode int) []int {
	native.Trace = 0
	s := native.LoadScorer(mode)
	if s == nil { return []int{-1, native.Trace} }
	payload := s.Payload()
	if payload == nil { return []int{-1, native.Trace} }
	value := native.ReadPayload(payload)
	return []int{value, native.Trace}
}
func scoreCollection[T native.ScoreCollection](s T) int {
	if s == nil { return -1 }
	return native.ReadScore(s.Score())
}
func OtherReceivers(mode int) []int {
	native.Trace = 0
	scores := []int{-1, -1, -1, -1}
	if s := native.LoadScores(mode); s != nil { scores[0] = native.ReadScore(s.Score()) }
	if m := native.LoadScoreMap(mode); m != nil { scores[1] = native.ReadScore(m.Score()) }
	if f := bridge.LoadScoreFunc(mode); f != nil { scores[2] = native.ReadScore(f.Score()) }
	if c := native.LoadScoreChan(mode); c != nil { scores[3] = native.ReadScore(c.Score()) }
	slice := scoreCollection(native.LoadScores(mode))
	mapping := scoreCollection(native.LoadScoreMap(mode))
	return append(scores, slice, mapping, native.Trace)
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
		if got, want := g.InterfaceScore(mode), r.InterfaceScore(mode); !reflect.DeepEqual(got, want) {
			t.Fatalf("InterfaceScore(%d) = %v, want %v", mode, got, want)
		}
		if got, want := g.InterfacePayload(mode), r.InterfacePayload(mode); !reflect.DeepEqual(got, want) {
			t.Fatalf("InterfacePayload(%d) = %v, want %v", mode, got, want)
		}
		if got, want := g.OtherReceivers(mode), r.OtherReceivers(mode); !reflect.DeepEqual(got, want) {
			t.Fatalf("OtherReceivers(%d) = %v, want %v", mode, got, want)
		}
	}
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "private-optional.test", generated, reference, comparison, nil, nil)

	t.Run("package-level bool binding", func(t *testing.T) {
		path := filepath.Join(root, "shadow.km")
		source := `import go native from "example.com/native";
const bool=-1;
export function Value(mode:int):int{
	const value=native.Load(mode)?.Payload();
	if(value===null){return bool;}
	return native.ReadPayload(value);
}`
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, diagnostics, err := EmitGo([]string{path}, "privateoptional"); err != nil || len(diagnostics) != 0 {
			t.Fatalf("emit: %v %v", err, diagnostics)
		}
	})

	for _, test := range []struct{ name, body, diagnostic string }{
		{"variadic arguments", "const [value, present]=native.Load(1)?.WithArgs(1);", "private Go type"},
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

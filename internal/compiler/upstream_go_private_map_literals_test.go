package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const privateMapAPI = `
type board map[digit]digit
type PublicKey uint8
type PublicDigit = digit
type reportedError struct{ code int }
func (reportedError) Error() string { return "reported" }

func Board(values board) int {
	result := len(values)
	for k, v := range values { result += (int(k)+131)*(int(v)+137) }
	return result
}
func Labels(values map[string]digit) int { return len(values)*11+int(values["a"])*3+int(values["b"]) }
func Indices(values map[int]digit) int { return len(values)*11+int(values[1])*3+int(values[2]) }
func PointerMap(values map[digit]*item) int {
	if values[1] == nil || values[2] != nil { return -1 }
	return len(values)+values[1].value
}
func KeyArray(first, second digit) [2]digit { return [2]digit{first,second} }
func ArrayKeys(values map[[2]digit]digit) int { return len(values)+int(values[[2]digit{1,2}]) }
func AnyKey(v int) any { if v<0 { return []int{v} }; return v }
func AnyValues(values map[any]digit) int { return len(values)*11+int(values[1])+3*int(values[2]) }
func ByteKeys(values map[byte]digit) int {
	result := len(values)
	for key, value := range values { result+=(int(key)+1)*(int(value)+130) }
	return result
}
func PublicKeys(values map[PublicKey]digit) int { return len(values)+int(values[255]) }
func AliasedValues(values map[digit]PublicDigit) int { return Board(values) }
func ByteValues(values map[digit]byte) int {
	result := len(values)
	for key, value := range values { result+=(int(key)+130)*(int(value)+1) }
	return result
}
func NullableKey(values map[*int]digit) int { return len(values)+int(values[nil]) }
func ErrorValues(values map[digit]error) int {
	result := len(values)
	for key, value := range values {
		if typed, ok := value.(reportedError); ok { result+=(int(key)+130)*typed.code }
	}
	return result
}
func MakeError(code int) error { return reportedError{code} }
func RecordBoard(visit func(int)int, values board) { visit(Board(values)+1000) }
func NewBoard() map[digit]digit { return make(map[digit]digit) }
func NewLabels() map[string]digit { return make(map[string]digit) }
func NewIndices() map[int]digit { return make(map[int]digit) }
func NewPointers() map[digit]*item { return make(map[digit]*item) }
func NewArrayKeys() map[[2]digit]digit { return make(map[[2]digit]digit) }
func NewAny() map[any]digit { return make(map[any]digit) }
func NewByteKeys() map[byte]digit { return make(map[byte]digit) }
func NewByteValues() map[digit]byte { return make(map[digit]byte) }
func NewErrors() map[digit]error { return make(map[digit]error) }
func NewNullableKey() map[*int]digit { return make(map[*int]digit) }
`

func preparePrivateMapModule(t *testing.T, root string) {
	t.Helper()
	preparePrivateSliceModule(t, root, "private-map-literal.test")
	if err := os.WriteFile(filepath.Join(root, "ops", "maps.go"), []byte("package ops\n"+privateMapAPI), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestUpstreamGo123PrivateMapLiterals(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/expr3.go", topic: "map literals with private Go key and value types",
		goSetup:   privateAppendAPI + privateMapAPI + "\nvar n int; func note(n int)int{return n}",
		kmSetup:   "import go ops from \"example.com/private-append\";\nlet n=0; function note(v:int):int{return v;}",
		prepareKM: preparePrivateMapModule,
		cases: []upstreamGoTypeCase{
			{"private named map and two private types", `_=Board(board{Seed(1):Seed(2),2:127<<n})`, `_=ops.Board({[ops.Seed(1)]:ops.Seed(2),2:127<<n});`, "", ""},
			{"empty private named map", `_=Board(board{})`, `_=ops.Board({});`, "", ""},
			{"empty map with a private array key", `_=ArrayKeys(map[[2]digit]digit{})`, `_=ops.ArrayKeys({});`, "", ""},
			{"string shorthand supplies public key", `_=Labels(map[string]digit{"a":Seed(n),"b":127})`, `_=ops.Labels({a:ops.Seed(n),b:127});`, "", ""},
			{"untyped integer supplies public key", `_=Indices(map[int]digit{1:Seed(n),2:127})`, `_=ops.Indices({1:ops.Seed(n),2:127});`, "", ""},
			{"pointer value and contextual nil", `_=PointerMap(map[digit]*item{Seed(1):Item(n),2:nil})`, `_=ops.PointerMap({[ops.Seed(1)]:ops.Item(n),2:nil});`, "", ""},
			{"nested private fixed array key", `_=ArrayKeys(map[[2]digit]digit{{Seed(1),2}:Seed(4)})`, `_=ops.ArrayKeys({[[ops.Seed(1),2]]:ops.Seed(4)});`, "", ""},
			{"typed interface key", `_=AnyValues(map[any]digit{AnyKey(n):Seed(n),2:7})`, `_=ops.AnyValues({[ops.AnyKey(n)]:ops.Seed(n),2:7});`, "", ""},
			{"deferred map literal", `defer RecordBoard(note,board{Seed(1):Seed(2),2:127<<n})`, `defer ops.RecordBoard(note,{[ops.Seed(1)]:ops.Seed(2),2:127<<n});`, "", ""},
			{"key cannot narrow", `_=Board(board{Seed(1):Seed(2),n:4}) // want-error`, `_=ops.Board({[ops.Seed(1)]:ops.Seed(2),[n]:4}); // want-error`, "cannot use", "cannot use"},
			{"value overflow", `_=Board(board{Seed(1):Seed(2),2:128}) // want-error`, `_=ops.Board({[ops.Seed(1)]:ops.Seed(2),2:128}); // want-error`, "overflows", "cannot be represented"},
			{"duplicate constant keys", `_=Board(board{Seed(1):Seed(2),2:3,2:4}) // want-error`, `_=ops.Board({[ops.Seed(1)]:ops.Seed(2),2:3,2:4}); // want-error`, "duplicate key", "duplicate map key"},
			{"public byte key gets shift context", `_=ByteKeys(map[byte]digit{127<<n:Seed(n)})`, `_=ops.ByteKeys({[127<<n]:ops.Seed(n)});`, "", ""},
			{"public named key from literal", `_=PublicKeys(map[PublicKey]digit{255:Seed(n)})`, `_=ops.PublicKeys({255:ops.Seed(n)});`, "", ""},
			{"concrete key is boxed into public interface", `_=AnyValues(map[any]digit{n:Seed(n)})`, `_=ops.AnyValues({[n]:ops.Seed(n)});`, "", ""},
			{"nil supplies public pointer key", `_=NullableKey(map[*int]digit{nil:Seed(n)})`, `_=ops.NullableKey({[nil]:ops.Seed(n)});`, "", ""},
			{"public byte value gets shift context", `_=ByteValues(map[digit]byte{Seed(1):127<<n})`, `_=ops.ByteValues({[ops.Seed(1)]:127<<n});`, "", ""},
			{"nil supplies public interface value", `_=ErrorValues(map[digit]error{Seed(1):nil})`, `_=ops.ErrorValues({[ops.Seed(1)]:nil});`, "", ""},
			{"exported alias names otherwise private value type", `_=AliasedValues(map[digit]PublicDigit{Seed(1):2})`, `_=ops.AliasedValues({[ops.Seed(1)]:2});`, "", ""},
			{"typed int cannot narrow to byte key", `_=ByteKeys(map[byte]digit{n:Seed(n)}) // want-error`, `_=ops.ByteKeys({[n]:ops.Seed(n)}); // want-error`, "cannot use", "cannot use"},
			{"out-of-range public byte value", `_=ByteValues(map[digit]byte{Seed(n):256}) // want-error`, `_=ops.ByteValues({[ops.Seed(n)]:256}); // want-error`, "overflows", "cannot be represented"},
		},
	}})
}

func TestPrivateMapLiteralsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	preparePrivateMapModule(t, root)
	entry := filepath.Join(root, "entry.km")
	const source = `import go ops from "example.com/private-append";
export function Run(mode:int,bits:int,visit:(step:int)=>int):int {
  if(mode===0){
    let key=ops.Seed(1);
    const change=(step:int):int=>{key=ops.Seed(2);return visit(step);};
    return ops.Board({[key]:ops.Seed(change(1)),[ops.Seed(visit(2))]:127<<bits,[ops.Seed(visit(3))]:key});
  }
  if(mode===1){return ops.Labels({a:ops.Seed(visit(1)),b:127<<bits});}
  if(mode===2){return ops.Indices({1:ops.Seed(visit(1)),2:127<<bits});}
  if(mode===3){return ops.PointerMap({[ops.Seed(1)]:ops.Item(visit(1)),2:nil});}
  if(mode===4){return ops.ArrayKeys({[[ops.Seed(visit(1)),2]]:ops.Seed(visit(2))});}
  if(mode===6){return ops.AnyValues({[ops.AnyKey(visit(1))]:ops.Seed(visit(2)),[ops.AnyKey(visit(3))]:ops.Seed(visit(4))});}
  if(mode===7){return ops.ByteKeys({[127<<bits]:ops.Seed(visit(1)),1:ops.Seed(visit(2))});}
  if(mode===8){return ops.ByteValues({[ops.Seed(visit(1))]:127<<bits,[ops.Seed(2)]:255});}
  if(mode===9){return ops.ErrorValues({[ops.Seed(visit(1))]:nil,2:ops.MakeError(visit(2))});}
  if(mode===10){return ops.AnyValues({[visit(1)]:ops.Seed(visit(2)),[ops.AnyKey(visit(3))]:ops.Seed(visit(4))});}
  if(mode===11){return ops.NullableKey({[nil]:ops.Seed(visit(1))});}
  try{defer ops.RecordBoard(visit,{[ops.Seed(visit(1))]:ops.Seed(visit(2)),2:127<<bits});}finally{visit(3);}
  return visit(4);
}
`
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGo([]string{entry}, "generated")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	mapped, ds, err := EmitGoWithSourceMap([]string{entry}, "generated")
	if err != nil || len(ds) != 0 || !bytes.Equal(generated, mapped.GoSource) {
		t.Fatalf("source-mapped emit: %v %v", err, ds)
	}
	const reference = `package reference
import ops "example.com/private-append"
func Run(mode,bits int,visit func(int)int) int {
	switch mode {
	case 0:
		values := ops.NewBoard()
		key := ops.Seed(1)
		saved := key
		key = ops.Seed(2)
		values[saved] = ops.Seed(visit(1))
		values[ops.Seed(visit(2))] = 127 << bits
		values[ops.Seed(visit(3))] = key
		return ops.Board(values)
	case 1:
		values := ops.NewLabels()
		values["a"] = ops.Seed(visit(1))
		values["b"] = 127 << bits
		return ops.Labels(values)
	case 2:
		values := ops.NewIndices()
		values[1] = ops.Seed(visit(1))
		values[2] = 127 << bits
		return ops.Indices(values)
	case 3:
		values := ops.NewPointers()
		values[1] = ops.Item(visit(1))
		values[2] = nil
		return ops.PointerMap(values)
	case 4:
		values := ops.NewArrayKeys()
		values[ops.KeyArray(ops.Seed(visit(1)),2)] = ops.Seed(visit(2))
		return ops.ArrayKeys(values)
	case 6:
		values := ops.NewAny()
		values[ops.AnyKey(visit(1))] = ops.Seed(visit(2))
		values[ops.AnyKey(visit(3))] = ops.Seed(visit(4))
		return ops.AnyValues(values)
	case 7:
		values := ops.NewByteKeys()
		var key byte = 127 << bits
		values[key] = ops.Seed(visit(1))
		values[1] = ops.Seed(visit(2))
		return ops.ByteKeys(values)
	case 8:
		values := ops.NewByteValues()
		values[ops.Seed(visit(1))] = 127 << bits
		values[ops.Seed(2)] = 255
		return ops.ByteValues(values)
	case 9:
		values := ops.NewErrors()
		values[ops.Seed(visit(1))] = nil
		values[2] = ops.MakeError(visit(2))
		return ops.ErrorValues(values)
	case 10:
		values := ops.NewAny()
		values[visit(1)] = ops.Seed(visit(2))
		values[ops.AnyKey(visit(3))] = ops.Seed(visit(4))
		return ops.AnyValues(values)
	case 11:
		values := ops.NewNullableKey()
		values[nil] = ops.Seed(visit(1))
		return ops.NullableKey(values)
	default:
		registered := false
		defer func(){if !registered {visit(3)}}()
		values := ops.NewBoard()
		values[ops.Seed(visit(1))] = ops.Seed(visit(2))
		values[2] = 127 << bits
		defer ops.RecordBoard(visit,values)
		registered=true
		visit(3)
		return visit(4)
	}
}
`
	const comparison = `package generated_test
import (
	"fmt"
	"reflect"
	"testing"
	g "private-map-literal.test"
	r "private-map-literal.test/reference"
)
type outcome struct {value int; trace []int; panicText string}
func observe(run func(int,int,func(int)int)int,mode,bits,failAt,offset int)(out outcome){
	defer func(){if failure:=recover();failure!=nil {out.panicText=fmt.Sprint(failure)}}()
	out.value=run(mode,bits,func(step int)int{
		out.trace=append(out.trace,step)
		if step==failAt {panic(step)}
		if offset==0 {return 1}
		return step+offset
	})
	return out
}
func TestMaps(t *testing.T){
	for mode:=0;mode<=11;mode++{
		for _,bits:=range []int{-1,0,1,7,8}{
			for failAt:=0;failAt<=4;failAt++{
				for _,offset:=range []int{-130,0,127}{
					got,want:=observe(g.Run,mode,bits,failAt,offset),observe(r.Run,mode,bits,failAt,offset)
					if !reflect.DeepEqual(got,want){t.Fatalf("mode=%d bits=%d failAt=%d offset=%d: %+v want %+v",mode,bits,failAt,offset,got,want)}
				}
			}
		}
	}
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "private-map-literal.test", generated, reference, comparison, nil, nil)
}

func TestCheckRejectsPrivateMapWithoutTypedFirstEntry(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	preparePrivateMapModule(t, root)
	path := filepath.Join(root, "probe.km")
	const source = `import go ops from "example.com/private-append";
function probe():void {
  _=ops.Board({});
  _=ops.Board({1:ops.Seed(2)});
  _=ops.Labels({a:2});
}`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := CheckFiles([]string{path})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"requires a first entry", "first key must supply", "first value must supply"}
	if len(result.Diagnostics) != len(want) {
		t.Fatalf("check diagnostics: %v", result.Diagnostics)
	}
	for i, diagnostic := range result.Diagnostics {
		if diagnostic.Span.Start.Line != i+3 || !strings.Contains(diagnostic.Message, want[i]) {
			t.Errorf("check diagnostic %d: %v; want %q", i, diagnostic, want[i])
		}
	}
}

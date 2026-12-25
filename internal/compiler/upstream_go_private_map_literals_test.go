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
func RecordBoard(visit func(int)int, values board) { visit(Board(values)+1000) }
func NewBoard() map[digit]digit { return make(map[digit]digit) }
func NewLabels() map[string]digit { return make(map[string]digit) }
func NewIndices() map[int]digit { return make(map[int]digit) }
func NewPointers() map[digit]*item { return make(map[digit]*item) }
func NewArrayKeys() map[[2]digit]digit { return make(map[[2]digit]digit) }
func NewAny() map[any]digit { return make(map[any]digit) }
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
			{"string shorthand supplies public key", `_=Labels(map[string]digit{"a":Seed(n),"b":127})`, `_=ops.Labels({a:ops.Seed(n),b:127});`, "", ""},
			{"untyped integer supplies public key", `_=Indices(map[int]digit{1:Seed(n),2:127})`, `_=ops.Indices({1:ops.Seed(n),2:127});`, "", ""},
			{"pointer value and contextual nil", `_=PointerMap(map[digit]*item{Seed(1):Item(n),2:nil})`, `_=ops.PointerMap({[ops.Seed(1)]:ops.Item(n),2:nil});`, "", ""},
			{"nested private fixed array key", `_=ArrayKeys(map[[2]digit]digit{{Seed(1),2}:Seed(4)})`, `_=ops.ArrayKeys({[[ops.Seed(1),2]]:ops.Seed(4)});`, "", ""},
			{"typed interface key", `_=AnyValues(map[any]digit{AnyKey(n):Seed(n),2:7})`, `_=ops.AnyValues({[ops.AnyKey(n)]:ops.Seed(n),2:7});`, "", ""},
			{"deferred map literal", `defer RecordBoard(note,board{Seed(1):Seed(2),2:127<<n})`, `defer ops.RecordBoard(note,{[ops.Seed(1)]:ops.Seed(2),2:127<<n});`, "", ""},
			{"key cannot narrow", `_=Board(board{Seed(1):Seed(2),n:4}) // want-error`, `_=ops.Board({[ops.Seed(1)]:ops.Seed(2),[n]:4}); // want-error`, "cannot use", "cannot use"},
			{"value overflow", `_=Board(board{Seed(1):Seed(2),2:128}) // want-error`, `_=ops.Board({[ops.Seed(1)]:ops.Seed(2),2:128}); // want-error`, "overflows", "cannot be represented"},
			{"duplicate constant keys", `_=Board(board{Seed(1):Seed(2),2:3,2:4}) // want-error`, `_=ops.Board({[ops.Seed(1)]:ops.Seed(2),2:3,2:4}); // want-error`, "duplicate key", "duplicate map key"},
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
	for mode:=0;mode<=6;mode++{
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

package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const privateFixedArrayAPI = `
type triple [3]digit
type PublicTriple [3]digit
func Score(v [3]digit) int { return int(v[0])*10000 + int(v[1])*100 + int(v[2]) }
func NamedScore(v triple) int { return Score(v) }
func PublicScore(v PublicTriple) int { return Score(v) }
func Mutate(v [3]digit) int { v[0]++; return Score(v) }
func PointerScore(v [2]*item) int {
	if v[0] == nil || v[1] != nil { return -1 }
	return v[0].value
}
func RecordArray(visit func(int)int, v [3]digit) { visit(Score(v)) }
func ArrayValues(first digit, rest ...digit) [3]digit { return [3]digit{first,rest[0],rest[1]} }
func PointerValues(first *item) [2]*item { return [2]*item{first,nil} }
func ArrayMap() map[[3]digit]int { return map[[3]digit]int{{1,2,3}:19} }
`

func preparePrivateFixedArrayModule(t *testing.T, root string) {
	t.Helper()
	preparePrivateAppendModule(t, root)
	goModule := "module private-fixed-array.test\n\ngo 1.23\n\nrequire example.com/private-append v0.0.0\nreplace example.com/private-append => ./ops\n"
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(goModule), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ops", "arrays.go"), []byte("package ops\n"+privateFixedArrayAPI), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestUpstreamGo123PrivateFixedArrayLiterals(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/expr3.go", topic: "fixed array literals with private Go element types",
		goSetup:   privateAppendAPI + privateFixedArrayAPI + "\nvar n int",
		kmSetup:   "import go ops from \"example.com/private-append\";\nlet n=0;",
		prepareKM: preparePrivateFixedArrayModule,
		cases: []upstreamGoTypeCase{
			{"unnamed array", `_=Score([3]digit{Seed(1),127<<n,2})`, `_=ops.Score([ops.Seed(1),127<<n,2]);`, "", ""},
			{"private named array", `_=NamedScore(triple{Seed(1),2,3})`, `_=ops.NamedScore([ops.Seed(1),2,3]);`, "", ""},
			{"public name still supplies full context", `_=PublicScore(PublicTriple{1,2,3})`, `_=ops.PublicScore([1,2,3]);`, "", ""},
			{"pointer array", `_=PointerScore([2]*item{Item(n),nil})`, `_=ops.PointerScore([ops.Item(n),nil]);`, "", ""},
			{"array map key", `_,_=ArrayMap()[[3]digit{Seed(1),2,3}]`, `const [value,ok]=ops.ArrayMap()[[ops.Seed(1),2,3]]; if(ok){_=value;}`, "", ""},
			{"assignment to inferred array variable", `v:=ArrayValues(Seed(1),2,3);v=[3]digit{Seed(4),5,6};_=Score(v)`, `let v=ops.ArrayValues(ops.Seed(1),2,3);v=[ops.Seed(4),5,6];_=ops.Score(v);`, "", ""},
			{"typed int cannot narrow", `_=Score([3]digit{n,2,3}) // want-error`, `_=ops.Score([n,2,3]); // want-error`, "cannot use", "cannot use"},
			{"overflow", `_=Score([3]digit{Seed(1),128,3}) // want-error`, `_=ops.Score([ops.Seed(1),128,3]); // want-error`, "overflows", "cannot be represented"},
			{"too many elements", `_=Score([3]digit{Seed(1),2,3,4}) // want-error`, `_=ops.Score([ops.Seed(1),2,3,4]); // want-error`, "out of bounds", "expected 3"},
		},
	}})
}

func TestPrivateFixedArrayLiteralsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	preparePrivateFixedArrayModule(t, root)
	entry := filepath.Join(root, "entry.km")
	const source = `import go ops from "example.com/private-append";
export function Run(mode:int,bits:int,visit:(v:int)=>int):int {
  if(mode===0){return ops.NamedScore([ops.Seed(visit(1)),127<<bits,ops.Seed(visit(2))]);}
  if(mode===1){defer ops.RecordArray(visit,[ops.Seed(visit(1)),127<<bits,ops.Seed(visit(2))]);return visit(3);}
  if(mode===2){
    try{defer ops.RecordArray(visit,[ops.Seed(visit(1)),127<<bits,ops.Seed(visit(2))]);}finally{visit(3);}
    return visit(4);
  }
  if(mode===3){return ops.PublicScore([1,127<<bits,ops.Seed(visit(2))]);}
  if(mode===4){return ops.PointerScore([ops.Item(visit(1)),nil]);}
  if(mode===6){
    let array=ops.ArrayValues(ops.Seed(0),0,0);
    array=[ops.Seed(visit(1)),127<<bits,ops.Seed(visit(2))];
    return ops.Mutate(array)-ops.Score(array);
  }
  const [value,ok]=ops.ArrayMap()[[ops.Seed(visit(1)),2,3]];
  if(ok){return value;}
  return -1;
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
	case 3:
		shifted := ops.Seed(0)
		shifted = 127 << bits
		return ops.PublicScore(ops.PublicTriple{1,shifted,ops.Seed(visit(2))})
	case 4:
		return ops.PointerScore(ops.PointerValues(ops.Item(visit(1))))
	case 5:
		values := ops.ArrayMap()
		if value,ok := values[ops.ArrayValues(ops.Seed(visit(1)),2,3)]; ok { return value }
		return -1
	case 6:
		first := ops.Seed(visit(1))
		shifted := first
		shifted = 127 << bits
		array := ops.ArrayValues(first,shifted,ops.Seed(visit(2)))
		return ops.Mutate(array)-ops.Score(array)
	}
	registered := false
	if mode==2 { defer func(){if !registered {visit(3)}}() }
	first := ops.Seed(visit(1))
	shifted := first
	shifted = 127 << bits
	values := ops.ArrayValues(first,shifted,ops.Seed(visit(2)))
	if mode==0 { return ops.NamedScore(values) }
	defer ops.RecordArray(visit,values)
	registered=true
	if mode==2 {visit(3);return visit(4)}
	return visit(3)
}
`
	const comparison = `package generated_test
import (
	"fmt"
	"reflect"
	"testing"
	g "private-fixed-array.test"
	r "private-fixed-array.test/reference"
)
type outcome struct {value int; trace []int; panicText string}
func observe(run func(int,int,func(int)int)int,mode,bits,failAt,offset int)(out outcome){
	defer func(){if failure:=recover();failure!=nil {out.panicText=fmt.Sprint(failure)}}()
	out.value=run(mode,bits,func(step int)int{
		out.trace=append(out.trace,step)
		if step==failAt {panic(step)}
		return step+offset
	})
	return out
}
func TestArrays(t *testing.T){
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
	runGeneratedGoDifferentialTestInExistingModule(t, root, "private-fixed-array.test", generated, reference, comparison, nil, nil)
}

func TestCheckRejectsPrivateArrayWithUntypedFirstElement(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	preparePrivateFixedArrayModule(t, root)
	path := filepath.Join(root, "probe.km")
	if err := os.WriteFile(path, []byte(`import go ops from "example.com/private-append";
function probe():void { _=ops.Score([1,2,3]); }`), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := CheckFiles([]string{path})
	if err != nil || len(result.Diagnostics) != 1 || !strings.Contains(result.Diagnostics[0].Message, "first element must already have the array's private Go element type") {
		t.Fatalf("check: %v %v", err, result.Diagnostics)
	}
}

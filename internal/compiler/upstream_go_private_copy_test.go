package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func preparePrivateCopyModule(t *testing.T, root string) {
	t.Helper()
	preparePrivateSliceModule(t, root, "private-copy-literal.test")
}

func TestUpstreamGo123PrivateCopyLiterals(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream:  "check/builtins0.go",
		topic:     "copy literals with private Go element types",
		goSetup:   privateAppendAPI + "\nvar n int",
		kmSetup:   "import go ops from \"example.com/private-append\";\nlet n=0;",
		prepareKM: preparePrivateCopyModule,
		cases: []upstreamGoTypeCase{
			{"empty private named slice", `_=copy(New(0,-1),[]digit{})`, `_=copy(ops.New(0,-1),[]);`, "", ""},
			{"private named slice and untyped numbers", `_=copy(New(2,3),[]digit{-128,127,127<<n})`, `_=copy(ops.New(2,3),[-128,127,127<<n]);`, "", ""},
			{"unnamed private pointer slice", `_=copy(Pointers(Item(0)),[]*item{nil,Item(n)})`, `_=copy(ops.Pointers(ops.Item(0)),[nil,ops.Item(n)]);`, "", ""},
			{"deferred copy", `defer copy(New(2,3),[]digit{127<<n,Seed(n)})`, `defer copy(ops.New(2,3),[127<<n,ops.Seed(n)]);`, "", ""},
			{"concurrent copy", `go copy(New(2,3),[]digit{127<<n,Seed(n)})`, `go copy(ops.New(2,3),[127<<n,ops.Seed(n)]);`, "", ""},
			{"overflow in private element", `_=copy(New(2,3),[]digit{128}) // want-error`, `_=copy(ops.New(2,3),[128]); // want-error`, "overflows", "cannot be represented"},
			{"typed int cannot narrow", `_=copy(New(2,3),[]digit{n}) // want-error`, `_=copy(ops.New(2,3),[n]); // want-error`, "cannot use", "cannot use"},
			{"inferred stored slice cannot narrow", `values:=[]int{1}; _=copy(New(2,3),values) // want-error`, `const values=[1]; _=copy(ops.New(2,3),values); // want-error`, "different element types", "does not match destination element"},
		},
	}})
}

func TestPrivateCopyLiteralsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	preparePrivateCopyModule(t, root)
	entry := filepath.Join(root, "entry.km")
	const source = `import go ops from "example.com/private-append";
export function Run(size:int, capacity:int, mode:int, bits:int, visit:(v:int)=>int):int[] {
  const original=ops.New(size,capacity);
  let target=original;
  const change=(v:int):int=>{target=ops.New(0,0);return visit(v);};
  const beforeCopy=(step:int):void=>{visit(step);if(len(original)>0){visit(10+int(original[0]));}};
  if(mode===0){
    const count=copy(ops.Keep(target,visit(0)),[]);
    return append([count],ops.Measure(original[:cap(original)])...);
  }
  if(mode===1){
    const count=copy(target,[127<<bits,ops.Seed(change(1)),ops.Seed(visit(2))]);
    return append([count],ops.Measure(original[:cap(original)])...);
  }
  if(mode===2){
    const run=():void=>{defer copy(target,[127<<bits,ops.Seed(change(1))]);beforeCopy(3);};
    run();
    return ops.Measure(original[:cap(original)]);
  }
  if(mode===3){
    const run=():void=>{
      try{defer copy(target,[127<<bits,ops.Seed(change(1))]);}finally{beforeCopy(3);}
      beforeCopy(4);
    };
    run();
    return ops.Measure(original[:cap(original)]);
  }
  if(mode===4){
    const pointers=ops.Pointers(ops.Item(visit(0)),ops.Item(0));
    const count=copy(pointers,[nil,ops.Item(visit(1))]);
    return append([count],ops.PointValues(pointers)...);
  }
  go copy(ops.Keep(target,visit(0)),[127<<bits,ops.Seed(change(1))]);
  return [visit(3)];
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

func Run(size, capacity, mode, bits int, visit func(int)int) []int {
	original := ops.New(size, capacity)
	target := original
	change := func(v int) int { target = ops.New(0, 0); return visit(v) }
	beforeCopy := func(step int) {
		visit(step)
		if len(original) > 0 { visit(10 + int(original[0])) }
	}
	switch mode {
	case 0:
		count := copy(ops.Keep(target, visit(0)), ops.Packed())
		return append([]int{count}, ops.Measure(original[:cap(original)])...)
	case 1:
		destination := target
		shifted := ops.Seed(0)
		shifted = 127 << bits
		source := ops.Packed(shifted, ops.Seed(change(1)), ops.Seed(visit(2)))
		count := copy(destination, source)
		return append([]int{count}, ops.Measure(original[:cap(original)])...)
	case 2, 3:
		func() {
			registered := false
			if mode == 3 {
				defer func() { if !registered { beforeCopy(3) } }()
			}
			destination := target
			shifted := ops.Seed(0)
			shifted = 127 << bits
			defer copy(destination, ops.Packed(shifted, ops.Seed(change(1))))
			registered = true
			beforeCopy(3)
			if mode == 3 { beforeCopy(4) }
		}()
		return ops.Measure(original[:cap(original)])
	case 4:
		pointers := ops.Pointers(ops.Item(visit(0)), ops.Item(0))
		count := copy(pointers, ops.Pointers(nil, ops.Item(visit(1))))
		return append([]int{count}, ops.PointValues(pointers)...)
	default:
		destination := ops.Keep(target, visit(0))
		shifted := ops.Seed(0)
		shifted = 127 << bits
		go copy(destination, ops.Packed(shifted, ops.Seed(change(1))))
		return []int{visit(3)}
	}
}
`
	const comparison = `package generated_test
import (
	"fmt"
	"reflect"
	"testing"
	g "private-copy-literal.test"
	r "private-copy-literal.test/reference"
)

type outcome struct { values []int; events []int; panicText string }
func observe(run func(int,int,int,int,func(int)int) []int, size, capacity, mode, bits, failAt int) (out outcome) {
	defer func() { if failure := recover(); failure != nil { out.panicText = fmt.Sprint(failure) } }()
	out.values = run(size, capacity, mode, bits, func(v int)int {
		out.events = append(out.events, v)
		if v == failAt { panic(v) }
		return v+6
	})
	return out
}
func TestCopy(t *testing.T) {
	for _, storage := range [][2]int{{0,-1},{0,0},{1,4},{2,2},{3,5},{4,4}} {
		for mode:=0; mode<6; mode++ {
			for _, bits := range []int{-1,0,1,8} {
				for failAt:=-1; failAt<=4; failAt++ {
					got := observe(g.Run, storage[0], storage[1], mode, bits, failAt)
					want := observe(r.Run, storage[0], storage[1], mode, bits, failAt)
					if !reflect.DeepEqual(got,want) { t.Fatalf("storage %v mode %d bits %d fail at %d: %+v want %+v",storage,mode,bits,failAt,got,want) }
				}
			}
		}
	}
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "private-copy-literal.test", generated, reference, comparison, nil, nil)
}

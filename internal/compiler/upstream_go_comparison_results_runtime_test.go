package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamGo123ComparisonResultsRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := filepath.Join(root, "comparisons.km")
	const input = `
export type Flag=distinct boolean;
constraint Flags=~boolean;
struct Record{public ready:Flag;public n:int;}
function first<T extends Flags>(left:T,right:T):T{return left;}
function mark(status:Flag,n:int):int{if(status){return 100+n;}return n;}

export function Snapshot(seed:int,pivot:int,shift:uint,visit:(n:int)=>void):[9]int {
  let current=seed;
  const flip=():int=>{visit(1);current=-current;return current+7;};
  const typed=():Flag=>{visit(2);current=-current;return true;};

  const argument=mark(current<pivot,flip());
  current=seed;
  const record=Record{ready:!(current<pivot),n:flip()};
  current=seed;
  const table:Map<Flag,int>={[current<pivot]:flip()};
  current=seed;
  const slice:Flag[]=[!(current<pivot)||(current===pivot),typed()];
  current=seed;
  const peer:Flag=(current<pivot)===typed();
  current=seed;
  const logical:Flag=(current<pivot)&&typed();
  current=seed;
  const inferred=first(current<pivot,typed());
  current=seed;
  const pair=():(Flag,int)=>{return current<pivot,flip();};
  const [ready,count]=pair();
  current=seed;
  const shifted=mark((1 << shift)===uint64(1),flip());
  return [argument,mark(record.ready,record.n),table[Flag(true)],mark(slice[0],0),mark(peer,0),mark(logical,0),mark(inferred,0),mark(ready,count),shifted];
}

export function Values(x:float64,y:float64,p:*int,agree:boolean):[6]Flag {
  return [x<y,x===y,x!==y,!(x<=y),p!==nil,(x>y)||(agree===false)];
}
`
	if err := os.WriteFile(entry, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{entry}, "comparisonresults")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit comparison results: %v %v", err, diagnostics)
	}

	const reference = `package reference

type Flag bool
type record struct { ready Flag; n int }
func first[T ~bool](left,right T) T { return left }
func mark(status Flag,n int) int { if status{return 100+n};return n }

func Snapshot(seed,pivot int,shift uint,visit func(int)) [9]int {
  current:=seed
  flip:=func()int{visit(1);current=-current;return current+7}
  typed:=func()Flag{visit(2);current=-current;return true}

  // Capture pure reads before a later call mutates their storage.
  before:=Flag(current<pivot)
  argument:=mark(before,flip())
  current=seed
  readyField:=Flag(!(current<pivot))
  row:=record{readyField,flip()}
  current=seed
  key:=Flag(current<pivot)
  table:=map[Flag]int{key:flip()}
  current=seed
  head:=Flag(!(current<pivot)||(current==pivot))
  slice:=[]Flag{head,typed()}
  current=seed
  before=current<pivot
  peer:=Flag(before==typed())
  current=seed
  logical:=Flag(current<pivot)&&typed()
  current=seed
  before=current<pivot
  inferred:=first(before,typed())
  current=seed
  pair:=func()(Flag,int){
    ready:=Flag(current<pivot)
    return ready,flip()
  }
  ready,count:=pair()
  current=seed
  shifted:=mark((1<<shift)==uint64(1),flip())
  return [9]int{argument,mark(row.ready,row.n),table[true],mark(slice[0],0),mark(peer,0),mark(logical,0),mark(inferred,0),mark(ready,count),shifted}
}

func Values(x,y float64,p *int,agree bool) [6]Flag {
  return [6]Flag{x<y,x==y,x!=y,!(x<=y),p!=nil,(x>y)||(agree==false)}
}
`
	const comparison = `package comparisonresults_test
import (
  "math"
  "reflect"
  "testing"
  g "comparison-results.test"
  r "comparison-results.test/reference"
)

func TestSnapshots(t *testing.T){
  for _,seed:=range []int{-5,0,5}{
    for _,pivot:=range []int{-1,0,8}{
      for _,shift:=range []uint{0,1,63,64}{
        var gt,rt []int
        got:=g.Snapshot(seed,pivot,shift,func(n int){gt=append(gt,n)})
        want:=r.Snapshot(seed,pivot,shift,func(n int){rt=append(rt,n)})
        if got!=want||!reflect.DeepEqual(gt,rt){
          t.Errorf("seed %d pivot %d shift %d: %v %v != %v %v",seed,pivot,shift,got,gt,want,rt)
        }
      }
    }
  }
}

func TestValues(t *testing.T){
  cases:=[]float64{math.NaN(),math.Inf(-1),-1,math.Copysign(0,-1),0,1,math.Inf(1)}
  value:=7
  for _,x:=range cases{
    for _,y:=range cases{
      for _,p:=range []*int{nil,&value}{
        for _,agree:=range []bool{false,true}{
          got,want:=g.Values(x,y,p,agree),r.Values(x,y,p,agree)
          for i:=range got{
            if bool(got[i])!=bool(want[i]){t.Errorf("x %v y %v pointer %t agree %t slot %d: %t != %t",x,y,p!=nil,agree,i,got[i],want[i])}
          }
        }
      }
    }
  }
}
`
	runGeneratedGoDifferentialTest(t, root, "comparison-results.test", generated, reference, comparison)
}

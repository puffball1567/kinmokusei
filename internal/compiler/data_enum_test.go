package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDataEnumMatchesIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for file, src := range map[string]string{
		"model.km": `export enum Status: string { Blank="", Ready="rea"+"dy", Alias="ready", Done="完了" }
export enum Message { Quit, Move(x: int, y: int), Text(value: string) }
export enum Option<T> { None, Some(value: T) }`,
		"main.km": `import { Status, Message, Option } from "./model"
export function Label(n: int): string {
 let s=Status.Blank
 if(n<0){s=Status.Alias}
 if(n>0){s=Status.Done}
 return match(s) {
  case Status.Blank => "empty"
  case Status.Ready => string(s)
  case Status.Done => string(s)
 }
}
function score(m: Message): int {
 return match(m) {
  case Message.Quit => 0
  case Message.Move(x,y) if (x < 0) => y-x
  case Message.Move(x,y) => x+y
  case Message.Text(value) => len(value)
 }
}
function unwrap<T>(o: Option<T>, fallback: T): T {
 return match(o) {
  case Option.Some(const v) => v
  case Option.None => fallback
 }
}
export function Score(n: int): int {
 let m=Message.Quit
 if(n<0){m=Message.Text("あ")}
 if(n>0){m=Message.Move(n,2)}
 const x=unwrap(Option.Some(m), Message.Quit)
 return score(x)+score(Message.Move(n,3))+unwrap(Option.None<int>(),7)
}
export function Nested(n: int): int {
 let value=Option.None<Option<boolean>>()
 if(n!=0){value=Option.Some(Option.Some(n>0))}
 if(n==2){value=Option.Some(Option.None<boolean>())}
 return match(value){
  case Option.None => 0
  case Option.Some(Option.None) => 1
  case Option.Some(Option.Some(true)) => 2
  case Option.Some(Option.Some(false)) => 3
 }
}`,
	} {
		if err := os.WriteFile(filepath.Join(root, file), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	generated, ds, err := EmitGo([]string{filepath.Join(root, "main.km")}, "probe")
	if err != nil || len(ds) > 0 {
		t.Fatalf("EmitGo: %v %v", err, ds)
	}
	const reference = `package reference
type Status string
const (Blank Status=""; Ready Status="ready"; Done Status="完了")
func Label(n int) string {
 var s Status
 if n<0 {s=Ready} else if n>0 {s=Done}
 if s==Blank {return "empty"}
 return string(s)
}
type move struct{x,y int}
type text string
func score(m any) int {
 switch v:=m.(type) {
 case move: if v.x<0 {return v.y-v.x}; return v.x+v.y
 case text: return len(v)
 default:return 0
 }
}
type option[T any] struct{value T;ok bool}
func (o option[T]) or(other T) T {if o.ok{return o.value};return other}
func Score(n int) int {
 var x any
 if n<0{x=text("あ")} else if n>0{x=move{n,2}}
 return score(option[any]{x,true}.or(nil))+score(move{n,3})+option[int]{}.or(7)
}
func Nested(n int) int {
 o:=option[option[bool]]{option[bool]{n>0,n!=2},n!=0}
 if !o.ok{return 0}
 if !o.value.ok{return 1}
 if o.value.value{return 2}
 return 3
}`
	const comparison = `package probe_test
import (
 "testing"
 g "data-enum.test"
 r "data-enum.test/reference"
)
func TestVariants(t *testing.T) {
 for _,n:=range []int{-100,-1,0,1,2,100} {
  if got,want:=g.Label(n),r.Label(n);got!=want{t.Errorf("Label(%d)=%q want %q",n,got,want)}
  if got,want:=g.Score(n),r.Score(n);got!=want{t.Errorf("Score(%d)=%d want %d",n,got,want)}
  if got,want:=g.Nested(n),r.Nested(n);got!=want{t.Errorf("Nested(%d)=%d want %d",n,got,want)}
 }
}`
	runGeneratedGoDifferentialTest(t, root, "data-enum.test", generated, reference, comparison)
}

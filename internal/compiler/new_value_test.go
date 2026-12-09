package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewValueMatchesIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]string{
		"go.mod": "module new-value.test\n\ngo 1.23\n",
		"native/out.go": `package native
type Values struct{ Count int; Next *int }
func Put(target *int, value int){*target=value}
`,
		"model.km": `export struct Record<T>{public count:T;}
export class Item{constructor(public value:int){}}
export type Number=distinct int;
export constraint Zero=~int|~bstring;
export function Allocate<T extends Zero>():*T{return new<T>();}
`,
		"main.km": `import {Record,Item,Number,Zero,Allocate} from "./model";
import go native from "new-value.test/native";
alias CountRecord=Record<Number>;
alias Maybe=Item|null;
class Allocator { public function create<T extends Zero>():*T{return new[T]();} }
const global=new<int>();
export function Check(n:int):int[]{
 const a=new<int>();
 const alias=a;
 const b=new[int]();
 const record=new<CountRecord>();
 const array=new<[2]int>();
 const fromGo=new<native.Values>();
 const rawPointer=new<*int>();
 const maybe=new<Maybe>();
 const ranges=new<int[]>();
 let nullableSlot:*int|null=new<int>();
 native.Put(nullableSlot,n+1);
 const zeroes=[*a,*b,int(record.count),array[0],fromGo.Count,len(*ranges)];
 if(fromGo.Next!==nil || *rawPointer!==nil || *maybe!==null){return [-1];}
 native.Put(a,n);
 record.count=Number(n+2);
 array[1]=n+3;
 *maybe=new Item(n+4);
 const item=*maybe;
 const generic=Allocate<Number>();
 const method=new Allocator().create<bstring>();
 *global=n+5;
 if(item===null || a===b){return [-2];}
 return append(zeroes,*alias,*b,int(record.count),array[1],item.value,int(*generic),len(*method),*global,*nullableSlot);
}
`,
	}
	for name, input := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(input), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	generated, diagnostics, err := EmitGo([]string{filepath.Join(root, "main.km")}, "allocation")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	if !strings.Contains(string(generated), "new([2]int)") {
		t.Fatalf("missing Go new intrinsic:\n%s", generated)
	}
	reference := `package reference
type nativeValues struct{count int; next *int}
func put(target *int,value int){*target=value}
type number int
type record[T any] struct{count T}
type item struct{value int}
func allocate[T ~int|~string]()*T{return new(T)}
var global=new(int)
func Check(n int)[]int{
 a:=new(int)
 alias:=a
 b:=new(int)
 record:=new(record[number])
 array:=new([2]int)
 fromGo:=new(nativeValues)
 rawPointer:=new(*int)
 maybe:=new(*item)
 ranges:=new([]int)
 nullableSlot:=new(int)
 put(nullableSlot,n+1)
 zeroes:=[]int{*a,*b,int(record.count),array[0],fromGo.count,len(*ranges)}
 if fromGo.next!=nil || *rawPointer!=nil || *maybe!=nil{return []int{-1}}
 put(a,n)
 record.count=number(n+2)
 array[1]=n+3
 *maybe=&item{n+4}
 generic:=allocate[number]()
 method:=allocate[string]()
 *global=n+5
 if *maybe==nil || a==b{return []int{-2}}
 return append(zeroes,*alias,*b,int(record.count),array[1],(*maybe).value,int(*generic),len(*method),*global,*nullableSlot)
}
`
	comparison := `package allocation_test
import("testing";"reflect";g "new-value.test";r "new-value.test/reference")
func TestAllocation(t *testing.T){
 for _,n:=range []int{-7,0,11}{if got,want:=g.Check(n),r.Check(n);!reflect.DeepEqual(got,want){t.Fatalf("%d: got %v want %v",n,got,want)}}
}
`
	runGeneratedGoDifferentialTest(t, root, "new-value.test", generated, reference, comparison)
}

func TestNewValueDiagnostics(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, input, message string
	}{
		{"class", `class Item{} const p=new<Item>();`, "cannot initialize Item with its zero value"},
		{"interface", `interface View{function read():int;} const p=new<View>();`, "cannot initialize View with its zero value"},
		{"callable", `alias Callback=()=>int; const p=new<Callback>();`, "with its zero value"},
		{"record field", `class Item{} struct Box<T>{public value:T;} const p=new<Box<Item>>();`, "with its zero value"},
		{"array element", `class Item{} const p=new<[1]Item>();`, "with its zero value"},
		{"open bound", `function bad<T>():void{const p=new<T>();}`, "cannot initialize T with its zero value"},
		{"mixed bound", `class Item{} constraint Mixed=~int|Item;function bad<T extends Mixed>():void{const p=new<T>();}`, "cannot initialize T with its zero value"},
		{"void", `const p=new<void>();`, "cannot be allocated with new"},
		{"effect", `const p=new<Result<int>>();`, "cannot be allocated with new"},
		{"extra type", `const p=new<int,int>();`, "new expects 1 type arguments"},
		{"value argument", `const p=new<int>(1);`, "new expects 0 arguments"},
		{"unused result", `function bad():void{new<int>();}`, "new result must be used"},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "bad.km")
			if err := os.WriteFile(path, []byte(test.input), 0o644); err != nil {
				t.Fatal(err)
			}
			result, err := CheckFiles([]string{path})
			if err != nil {
				t.Fatal(err)
			}
			for _, diagnostic := range result.Diagnostics {
				if strings.Contains(diagnostic.Message, test.message) {
					return
				}
			}
			t.Fatalf("want %q, got %v", test.message, result.Diagnostics)
		})
	}
}

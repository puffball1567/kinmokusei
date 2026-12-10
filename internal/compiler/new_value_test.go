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
type hidden int
func Hidden(value int) hidden{return hidden(value)}
func Read(value *hidden)int{return int(*value)}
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
import go json from "encoding/json";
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
function initialized<T>(value:T):*T{return new(value);}
export function Initialized(n:int):int[]{
 let calls=0;
 const next=():int=>{calls++;return n+calls;};
 const a=new(next());
 const b=new<int>(next());
 const original=new Item(n);
 const item=new<Item>(original);
 original.value+=1;
 const absent=new<Maybe>(null);
 let record=Record<Number>{count:Number(n)};
 const copy=new(record);
 record.count=Number(n+9);
 const fixed=new<[2]int>([n,n+1]);
 const hidden=new(native.Hidden(n+3));
 const generic=initialized(n+4);
 const slot=new[byte](1<<n);
 const input=[n];
 const shared=new(input);
 input[0]+=5;
 const result=[calls,*a,*b,(*item).value,int(copy.count),int(record.count),fixed[1],native.Read(hidden),*generic,int(*slot),(*shared)[0]];
 if(*absent===null && a!==b && *item===original){return result;}
 return [-1];
}
export function JSON(n:int):bstring{
 const value:{age:*int}={age:new(n)};
 const [data,err]=json.Marshal(value);
 if(err!==nil){return b"error";}
 return bstring(data);
}
export function Callback(make:()=>Item):Item{const pointer=new<Item>(make());return *pointer;}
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
import "encoding/json"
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
func initialized[T any](value T)*T{return &value}
func Initialized(n int)[]int{
 calls:=0
 next:=func()int{calls++;return n+calls}
 a:=initialized(next())
 v:=next()
 b:=&v
 original:=&item{n}
 saved:=original
 p:=&saved
 original.value++
 var absent *item
 rec:=record[number]{number(n)}
 copy:=initialized(rec)
 rec.count=number(n+9)
 fixed:=&[2]int{n,n+1}
 type hidden int
 h:=hidden(n+3)
 hiddenPointer:=&h
 generic:=initialized(n+4)
 var slot byte=1<<n
 input:=[]int{n}
 shared:=initialized(input)
 input[0]+=5
 if absent!=nil || a==b || *p!=original{return []int{-1}}
 return []int{calls,*a,*b,(*p).value,int(copy.count),int(rec.count),fixed[1],int(*hiddenPointer),*generic,int(slot),(*shared)[0]}
}
func JSON(n int) string{
 v:=struct{Age *int ` + "`json:\"age\"`" + `}{Age:&n}
 b,err:=json.Marshal(v)
 if err!=nil{return "error"}
 return string(b)
}
type Item = item
func Callback(make func()*Item)*Item{
 value:=make()
 if value==nil{panic("non-null initializer")}
 pointer:=&value
 return *pointer
}
`
	comparison := `package allocation_test
import("testing";"reflect";g "new-value.test";r "new-value.test/reference")
func TestAllocation(t *testing.T){
 for _,n:=range []int{-7,0,11}{if got,want:=g.Check(n),r.Check(n);!reflect.DeepEqual(got,want){t.Fatalf("%d: got %v want %v",n,got,want)}}
 for _,n:=range []int{0,1,7,8,64}{if got,want:=g.Initialized(n),r.Initialized(n);!reflect.DeepEqual(got,want){t.Fatalf("%d: got %v want %v",n,got,want)};if got,want:=g.JSON(n),r.JSON(n);got!=want{t.Fatalf("JSON(%d) = %q want %q",n,got,want)}}
}
func panics(f func())(yes bool){defer func(){yes=recover()!=nil}();f();return false}
func TestCallback(t *testing.T){
 calls:=0
 value:=g.NewItem(3)
 initialized:=g.Callback(func()*g.Item{calls++;return value})
 if initialized!=value || calls!=1{t.Fatal("initializer was evaluated more than once or changed identity")}
 actual:=panics(func(){g.Callback(func()*g.Item{return nil})})
 expected:=panics(func(){r.Callback(func()*r.Item{return nil})})
 if !actual || actual!=expected{t.Fatal("missing null check",actual,expected)}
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
		{"extra type", `const p=new<int,int>();`, "at most one type argument"},
		{"extra initializer", `const p=new<int>(1,2);`, "at most one initializer"},
		{"no type or initializer", `const p=new();`, "new requires a type argument or an initializer"},
		{"untyped null", `const p=new(null);`, "cannot infer a variable type from nil or null"},
		{"value type", `const p=new<int>("text");`, "cannot use string as int"},
		{"null contract", `class Item{}const p=new<Item>(null);`, "cannot use null as Item"},
		{"narrow overflow", `const p=new<byte>(256);`, "cannot be represented as byte"},
		{"spread", `const xs=[1];const p=new(xs...);`, "new does not accept spread arguments"},
		{"multiple results", `function values():(int,int){return 1,2;}const p=new(values());`, "require destructuring"},
		{"Result initializer", `function value():Result<int>{return ok(1);}const p=new(value());`, "Result"},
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

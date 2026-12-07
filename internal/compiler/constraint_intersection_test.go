package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConstraintIntersectionsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]string{
		"bounds.km": `
export { Narrow as Integer, Exact, Slice, Score, Leaf, Maybe, Dependent, Shared };
constraint Narrow = Number & Scalar;
constraint Number = ~int | ~int8;
constraint Scalar = ~int | ~string;
type Score = distinct int;
constraint Exact = Narrow & Score;
constraint Storage<E> = ~E[];
constraint Slice<E> = Storage<E> & ~E[];
constraint Options<E> = ~E[] | int;
constraint IntOptions = ~int[] | int;
constraint Dependent<E> = Options<E> & IntOptions;
constraint Shared<E,F> = Storage<E> & ~F[];
class Leaf { constructor(public value:int){} }
alias Maybe = Leaf | null;
`,
		"bridge.km": `export { Integer as Both, Exact, Slice, Score, Leaf, Maybe, Dependent, Shared } from "./bounds";`,
		"entry.km": `
import { Both, Exact, Slice, Score, Leaf, Maybe, Dependent, Shared } from "./bridge";
constraint Public = Both & ~int;
constraint Reused = Exact | ~int8;
constraint NativeObjects<E> = Slice<E> & ~Maybe[];
constraint Integers = Dependent<int> & ~int[];
constraint Same<E> = Shared<E,E> & ~E[];
constraint Alternatives<E> = ~E[] | int;
constraint Stable<E,F> = Alternatives<E> & Alternatives<F>;
constraint RepeatedField<E> = ~{A:E,B:E} | int;
constraint MixedFields = ~{A:int,B:bstring} | int;
constraint SharedFields<E> = RepeatedField<E> & MixedFields;
constraint Integral = ~int | ~int64;
constraint ScalarText = ~bstring;
type LeftCode = distinct int;
type RightCode = distinct int;
constraint LeftCodes = LeftCode;
constraint RightCodes = RightCode;
constraint Two = ~[2]int;
constraint Three = ~[3]int;
constraint ArrayPair<T> = ~[2]T;
constraint ArrayTriple<T> = ~[3]T;
constraint IntPair<T> = ArrayPair<T> & ~[2]int;
constraint TwoOrThree<T> = ~[2]T | ~[3]T;
constraint ThreeOrFour<T> = ~[3]T | ~[4]T;
constraint TwoOrFour<T> = ~[2]T | ~[4]T;
constraint ThreeFields<E,F,G> = ~{A:E,B:F,C:G} | int;
constraint SameFieldType<E,F,G,H> = ThreeFields<E,F,G> & ThreeFields<H,H,H>;
constraint NestedIntOptions = ~int[][] | int;
constraint ComparableElement<E> = Alternatives<E> & NestedIntOptions;
constraint ReferenceShape<A,B> = ~{Value:A,Ref:*B};
constraint ArrayFields<A,B,C> = ~{A:A,B:B,C:C};
constraint CallbackShape<A,B> = ~(value:A)=>B;
function twice<T extends Public>(x:T):T{return x*2;}
function keep<T extends Reused>(x:T):T{return x;}
function exact<T extends Exact>(x:T):T{return x+1;}
function copy<S extends Slice<E>,E>(xs:S):E[]{let result:E[]=[];for(const x of xs){result=append(result,x);}return result;}
class Box<T extends Public>{constructor(public value:T){} public function doubled():T{return twice(this.value);}}
struct Pair<T extends Public>{public a:T;public b:T;public function total():T{return this.a+this.b;}}
function IntValue(x:int):int{return new Box<int>(x).doubled()+Pair<int>{a:x,b:x}.total();}
function ScoreValue(x:int):int{return int(exact(keep(Score(x))));}
function Int8Value(x:int8):int8{return keep(x);}
function Copy(xs:int[]):int[]{return copy(xs);}
function count<S extends Integers>(xs:S):int{let sum=0;for(const x of xs){sum+=x;}return sum;}
function DependentSum(xs:int[]):int{return count(xs);}
function Translate<S extends Dependent<boolean>>(x:S):S{return x+1;}
function First<E,S extends Same<E>>(xs:S):E{return xs[0];}
function DoubleStable<E,S extends Stable<[2]E,E[]>>(x:S):S{return x*2;}
function DoubleWithoutRecursiveItem<E,S extends Stable<E,E[]>>(x:S):S{return x*2;}
function DoubleSharedFields<E,S extends SharedFields<E>>(x:S):S{return x*2;}
function DoubleByBounds<E extends Integral,F extends ScalarText,S extends Stable<E,F>>(x:S):S{return x*2;}
function DoubleByExactTypes<E extends LeftCodes,F extends RightCodes,S extends Stable<E,F>>(x:S):S{return x*2;}
function DoubleByArrayLengths<E extends Two,F extends Three,S extends Stable<E,F>>(x:S):S{return x*2;}
function DoubleBySpecializedArrays<E extends IntPair<int>,F extends ArrayPair<bstring>,S extends Stable<E,F>>(x:S):S{return x*2;}
function DoubleBySymbolicArrays<T,U,E extends ArrayPair<T>,F extends ArrayTriple<U>,S extends Stable<E,F>>(x:S):S{return x*2;}
function DoubleByThreeBounds<T,E extends TwoOrThree<T>,F extends ThreeOrFour<T>,G extends TwoOrFour<T>,H,S extends SameFieldType<E,F,G,H>>(x:S):S{return x*2;}
function DoubleByComparable<E extends comparable,S extends ComparableElement<E>>(x:S):S{return x*2;}
function DoubleByMatchedComparable<T,U,E extends ReferenceShape<T,T>,F extends ReferenceShape<U,int[]>,H extends comparable,S extends SameFieldType<E,F,H,H>>(x:S):S{return x*2;}
function DoubleByNestedInteger<T extends Integral,E extends ReferenceShape<T,T>,F extends ReferenceShape<bstring,bstring>,S extends Stable<E,F>>(x:S):S{return x*2;}
function DoubleByDependentNested<T,A extends ArrayPair<T>,E extends ReferenceShape<T,A>,F extends ReferenceShape<int,[2]bstring>,S extends Stable<E,F>>(x:S):S{return x*2;}
function DoubleByJointNested<T,A extends TwoOrThree<T>,B extends ThreeOrFour<T>,C extends TwoOrFour<T>,D,E extends ArrayFields<A,B,C>,F extends ArrayFields<D,D,D>,S extends Stable<E,F>>(x:S):S{return x*2;}
function DoubleBySharedArgument<T,A extends ArrayPair<T>,B extends ArrayPair<T>,E extends ReferenceShape<A,B>,F extends ReferenceShape<[2]int,[2]bstring>,S extends Stable<E,F>>(x:S):S{return x*2;}
function DoubleByLinkedFields<T,A extends ArrayPair<T>,B extends ArrayPair<T>,C extends ArrayPair<bstring>,D,E extends ArrayFields<A,B,C>,F extends ArrayFields<[2]int,D,D>,S extends Stable<E,F>>(x:S):S{return x*2;}
function DoubleByMergedBounds<T,U,V,A extends CallbackShape<T,U>,B extends Integral,C extends ScalarText,E extends ArrayFields<A,B,C>,F extends ArrayFields<(value:V)=>V,T,U>,S extends Stable<E,F>>(x:S):S{return x*2;}
function DoubleWithFixedBounds(x:int):int{return DoubleByExactTypes<LeftCode,RightCode,int>(x)+DoubleByArrayLengths<[2]int,[3]int,int>(x);}
function Text(xs:string[]):string[]{return copy(xs);}
function total<S extends NativeObjects<Maybe>>(xs:S):int{let result=0;for(const x of xs){if(x!==null){result+=x.value;}}return result;}
function Objects(x:int):int{const leaf=new Leaf(x);const xs:Maybe[]=[null,leaf];const result=copy(xs);let identity=0;if(First(result)===null&&result[1]===leaf){identity=1;}return total(result)+identity;}
`,
	}
	for name, source := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	generated, diagnostics, err := EmitGo([]string{filepath.Join(root, "entry.km")}, "intersections")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("err=%v diagnostics=%v", err, diagnostics)
	}
	if !strings.Contains(string(generated), "type Public interface {\n\tNarrow\n\t~int\n}") {
		t.Fatalf("intersection must retain linked embedded operands:\n%s", generated)
	}
	reference := `package reference
type Number interface{~int|~int8}
type Scalar interface{~int|~string}
type Public interface{Number;Scalar;~int}
type Score int
type Exact interface{Public;Score}
type Reused interface{Exact|~int8}
type Storage[E any] interface{~[]E}
type Slice[E any] interface{Storage[E];~[]E}
type Options[E any] interface{~[]E|int}
type IntOptions interface{~[]int|int}
type Dependent[E any] interface{Options[E];IntOptions}
type Shared[E,F any] interface{Storage[E];~[]F}
type Same[E any] interface{Shared[E,E];~[]E}
type Alternatives[E any] interface{~[]E|int}
type Stable[E,F any] interface{Alternatives[E];Alternatives[F]}
type RepeatedField[E any] interface{~struct{A,B E}|int}
type MixedFields interface{~struct{A int;B string}|int}
type SharedFields[E any] interface{RepeatedField[E];MixedFields}
type Integral interface{~int|~int64}
type ScalarText interface{~string}
type LeftCode int
type RightCode int
type LeftCodes interface{LeftCode}
type RightCodes interface{RightCode}
type Two interface{~[2]int}
type Three interface{~[3]int}
type ArrayPair[T any] interface{~[2]T}
type ArrayTriple[T any] interface{~[3]T}
type IntPair[T any] interface{ArrayPair[T];~[2]int}
type TwoOrThree[T any] interface{~[2]T|~[3]T}
type ThreeOrFour[T any] interface{~[3]T|~[4]T}
type TwoOrFour[T any] interface{~[2]T|~[4]T}
type ThreeFields[E,F,G any] interface{~struct{A E;B F;C G}|int}
type SameFieldType[E,F,G,H any] interface{ThreeFields[E,F,G];ThreeFields[H,H,H]}
type NestedIntOptions interface{~[][]int|int}
type ComparableElement[E any] interface{Alternatives[E];NestedIntOptions}
type ReferenceShape[A,B any] interface{~struct{Ref *B ` + "`json:\"Ref\"`" + `;Value A ` + "`json:\"Value\"`" + `}}
type ArrayFields[A,B,C any] interface{~struct{A A ` + "`json:\"A\"`" + `;B B ` + "`json:\"B\"`" + `;C C ` + "`json:\"C\"`" + `}}
type CallbackShape[A,B any] interface{~func(A) B}
type Integers interface{Dependent[int];~[]int}
type Leaf struct{value int}
type NativeObjects[E any] interface{Slice[E];~[]*Leaf}
func twice[T Public](x T)T{return x*2}
func keep[T Reused](x T)T{return x}
func exact[T Exact](x T)T{return x+1}
func copy[S Slice[E],E any](xs S)[]E{result:=[]E{};for _,x:=range xs{result=append(result,x)};return result}
type Box[T Public]struct{value T}
func(b *Box[T])doubled()T{return twice(b.value)}
type Pair[T Public]struct{a,b T}
func(p Pair[T])total()T{return p.a+p.b}
func IntValue(x int)int{return (&Box[int]{x}).doubled()+(Pair[int]{x,x}).total()}
func ScoreValue(x int)int{return int(exact(keep(Score(x))))}
func Int8Value(x int8)int8{return keep(x)}
func Copy(xs []int)[]int{return copy(xs)}
func count[S Integers](xs S)int{sum:=0;for _,x:=range xs{sum+=x};return sum}
func DependentSum(xs []int)int{return count(xs)}
func Translate[S Dependent[bool]](x S)S{return x+1}
func First[E any,S Same[E]](xs S)E{return xs[0]}
func DoubleStable[E any,S Stable[[2]E,[]E]](x S)S{return x*2}
func DoubleWithoutRecursiveItem[E any,S Stable[E,[]E]](x S)S{return x*2}
func DoubleSharedFields[E any,S SharedFields[E]](x S)S{return x*2}
func DoubleByBounds[E Integral,F ScalarText,S Stable[E,F]](x S)S{return x*2}
func DoubleByExactTypes[E LeftCodes,F RightCodes,S Stable[E,F]](x S)S{return x*2}
func DoubleByArrayLengths[E Two,F Three,S Stable[E,F]](x S)S{return x*2}
func DoubleBySpecializedArrays[E IntPair[int],F ArrayPair[string],S Stable[E,F]](x S)S{return x*2}
func DoubleBySymbolicArrays[T,U any,E ArrayPair[T],F ArrayTriple[U],S Stable[E,F]](x S)S{return x*2}
func DoubleByThreeBounds[T any,E TwoOrThree[T],F ThreeOrFour[T],G TwoOrFour[T],H any,S SameFieldType[E,F,G,H]](x S)S{return x*2}
func DoubleByComparable[E comparable,S ComparableElement[E]](x S)S{return x*2}
func DoubleByMatchedComparable[T,U any,E ReferenceShape[T,T],F ReferenceShape[U,[]int],H comparable,S SameFieldType[E,F,H,H]](x S)S{return x*2}
func DoubleByNestedInteger[T Integral,E ReferenceShape[T,T],F ReferenceShape[string,string],S Stable[E,F]](x S)S{return x*2}
func DoubleByDependentNested[T any,A ArrayPair[T],E ReferenceShape[T,A],F ReferenceShape[int,[2]string],S Stable[E,F]](x S)S{return x*2}
func DoubleByJointNested[T any,A TwoOrThree[T],B ThreeOrFour[T],C TwoOrFour[T],D any,E ArrayFields[A,B,C],F ArrayFields[D,D,D],S Stable[E,F]](x S)S{return x*2}
func DoubleBySharedArgument[T any,A ArrayPair[T],B ArrayPair[T],E ReferenceShape[A,B],F ReferenceShape[[2]int,[2]string],S Stable[E,F]](x S)S{return x*2}
func DoubleByLinkedFields[T any,A ArrayPair[T],B ArrayPair[T],C ArrayPair[string],D any,E ArrayFields[A,B,C],F ArrayFields[[2]int,D,D],S Stable[E,F]](x S)S{return x*2}
func DoubleByMergedBounds[T,U,V any,A CallbackShape[T,U],B Integral,C ScalarText,E ArrayFields[A,B,C],F ArrayFields[func(V)V,T,U],S Stable[E,F]](x S)S{return x*2}
func DoubleWithFixedBounds(x int)int{return DoubleByExactTypes[LeftCode,RightCode](x)+DoubleByArrayLengths[[2]int,[3]int](x)}
func Text(xs []string)[]string{return copy(xs)}
func total[S NativeObjects[*Leaf]](xs S)int{result:=0;for _,x:=range xs{if x!=nil{result+=x.value}};return result}
func Objects(x int)int{leaf:=&Leaf{x};xs:=[]*Leaf{nil,leaf};result:=copy(xs);identity:=0;if First(result)==nil&&result[1]==leaf{identity=1};return total(result)+identity}
`
	comparison := `package intersections_test
import("reflect";"testing";generated "constraint-intersections.test";reference "constraint-intersections.test/reference")
type Named int
type Label string
type NamedList []int
type IntArray [2]int
type IntTriple [3]int
type TextArray [2]string
type TextTriple [3]string
type WithInterface struct{Value any}
type GoIntReference struct{Ref *int ` + "`json:\"Ref\"`" + `;Value int ` + "`json:\"Value\"`" + `}
type GoSliceReference struct{Ref *[]int ` + "`json:\"Ref\"`" + `;Value string ` + "`json:\"Value\"`" + `}
type GoTextReference struct{Ref *string ` + "`json:\"Ref\"`" + `;Value string ` + "`json:\"Value\"`" + `}
type GoIntPairReference struct{Ref *[2]int ` + "`json:\"Ref\"`" + `;Value int ` + "`json:\"Value\"`" + `}
type GoTextPairReference struct{Ref *[2]string ` + "`json:\"Ref\"`" + `;Value int ` + "`json:\"Value\"`" + `}
type GoVaryingRecord struct{A [2]int ` + "`json:\"A\"`" + `;B [3]int ` + "`json:\"B\"`" + `;C [4]int ` + "`json:\"C\"`" + `}
type GoUniformRecord struct{A [2]int ` + "`json:\"A\"`" + `;B [2]int ` + "`json:\"B\"`" + `;C [2]int ` + "`json:\"C\"`" + `}
type GoSameElementRecord struct{Ref *[2]int ` + "`json:\"Ref\"`" + `;Value [2]int ` + "`json:\"Value\"`" + `}
type GoDifferentElementRecord struct{Ref *[2]string ` + "`json:\"Ref\"`" + `;Value [2]int ` + "`json:\"Value\"`" + `}
type GoMixedElementRecord struct{A [2]int ` + "`json:\"A\"`" + `;B [2]int ` + "`json:\"B\"`" + `;C [2]string ` + "`json:\"C\"`" + `}
type GoMappedFields struct{A func(int)string ` + "`json:\"A\"`" + `;B int ` + "`json:\"B\"`" + `;C string ` + "`json:\"C\"`" + `}
type GoSameTypeFields struct{A func(int)int ` + "`json:\"A\"`" + `;B int ` + "`json:\"B\"`" + `;C string ` + "`json:\"C\"`" + `}
type Recursive []Recursive
func external[T generated.Public](x T)T{return x+x}
func externalDependent[T generated.Dependent[int]](x T)T{return x}
func externalShared[E any,S generated.Shared[E,E]](x S)E{return generated.First(x)}
func TestBehavior(t *testing.T){
 for _,x:=range []int{-127,-1,0,1,126}{
  for _,pair:=range [][2]int{{generated.IntValue(x),reference.IntValue(x)},{generated.ScoreValue(x),reference.ScoreValue(x)},{generated.Objects(x),reference.Objects(x)},{int(external(Named(x))),x+x},{generated.Translate(x),reference.Translate(x)}}{if pair[0]!=pair[1]{t.Errorf("x=%d got=%d want=%d",x,pair[0],pair[1])}}
  if got,want:=generated.Int8Value(int8(x)),reference.Int8Value(int8(x));got!=want{t.Errorf("int8=%d want=%d",got,want)}
  if got,want:=generated.DoubleStable[int](x),reference.DoubleStable[int](x);got!=want{t.Errorf("double=%d want=%d",got,want)}
  if got,want:=generated.DoubleWithoutRecursiveItem[Recursive](x),reference.DoubleWithoutRecursiveItem[Recursive](x);got!=want{t.Errorf("double with recursive named argument=%d want=%d",got,want)}
  if got,want:=generated.DoubleSharedFields[int](x),reference.DoubleSharedFields[int](x);got!=want{t.Errorf("double with int field argument=%d want=%d",got,want)}
  if got,want:=generated.DoubleSharedFields[string](x),reference.DoubleSharedFields[string](x);got!=want{t.Errorf("double with string field argument=%d want=%d",got,want)}
  if got,want:=generated.DoubleByBounds[Named,Label](x),reference.DoubleByBounds[Named,Label](x);got!=want{t.Errorf("double with disjoint bounds=%d want=%d",got,want)}
  if got,want:=generated.DoubleWithFixedBounds(x),reference.DoubleWithFixedBounds(x);got!=want{t.Errorf("double with exact names and array lengths=%d want=%d",got,want)}
  if got,want:=generated.DoubleBySpecializedArrays[IntArray,TextArray](x),reference.DoubleBySpecializedArrays[IntArray,TextArray](x);got!=want{t.Errorf("double with specialized array bounds=%d want=%d",got,want)}
  if got,want:=generated.DoubleBySymbolicArrays[int,string,IntArray,TextTriple](x),reference.DoubleBySymbolicArrays[int,string,IntArray,TextTriple](x);got!=want{t.Errorf("double with symbolic array bounds=%d want=%d",got,want)}
  if got,want:=generated.DoubleByThreeBounds[int,IntArray,IntTriple,IntArray,IntArray](x),reference.DoubleByThreeBounds[int,IntArray,IntTriple,IntArray,IntArray](x);got!=want{t.Errorf("double with three bounds=%d want=%d",got,want)}
  if got,want:=generated.DoubleByComparable[any](x),reference.DoubleByComparable[any](x);got!=want{t.Errorf("double with interface element=%d want=%d",got,want)}
  if got,want:=generated.DoubleByComparable[WithInterface](x),reference.DoubleByComparable[WithInterface](x);got!=want{t.Errorf("double with interface field=%d want=%d",got,want)}
  if got,want:=generated.DoubleByComparable[*[]int](x),reference.DoubleByComparable[*[]int](x);got!=want{t.Errorf("double with pointer element=%d want=%d",got,want)}
  if got,want:=generated.DoubleByMatchedComparable[int,string,GoIntReference,GoSliceReference,WithInterface](x),reference.DoubleByMatchedComparable[int,string,GoIntReference,GoSliceReference,WithInterface](x);got!=want{t.Errorf("double after matching comparable bounds=%d want=%d",got,want)}
  if got,want:=generated.DoubleByNestedInteger[int,GoIntReference,GoTextReference](x),reference.DoubleByNestedInteger[int,GoIntReference,GoTextReference](x);got!=want{t.Errorf("double with nested integer bound=%d want=%d",got,want)}
  if got,want:=generated.DoubleByDependentNested[int,[2]int,GoIntPairReference,GoTextPairReference](x),reference.DoubleByDependentNested[int,[2]int,GoIntPairReference,GoTextPairReference](x);got!=want{t.Errorf("double with nested dependent bound=%d want=%d",got,want)}
  if got,want:=generated.DoubleByJointNested[int,[2]int,[3]int,[4]int,[2]int,GoVaryingRecord,GoUniformRecord](x),reference.DoubleByJointNested[int,[2]int,[3]int,[4]int,[2]int,GoVaryingRecord,GoUniformRecord](x);got!=want{t.Errorf("double with joint nested bounds=%d want=%d",got,want)}
  if got,want:=generated.DoubleBySharedArgument[int,[2]int,[2]int,GoSameElementRecord,GoDifferentElementRecord](x),reference.DoubleBySharedArgument[int,[2]int,[2]int,GoSameElementRecord,GoDifferentElementRecord](x);got!=want{t.Errorf("double with shared field argument=%d want=%d",got,want)}
  if got,want:=generated.DoubleByLinkedFields[int,[2]int,[2]int,[2]string,[2]int,GoMixedElementRecord,GoUniformRecord](x),reference.DoubleByLinkedFields[int,[2]int,[2]int,[2]string,[2]int,GoMixedElementRecord,GoUniformRecord](x);got!=want{t.Errorf("double with a concrete and linked fields=%d want=%d",got,want)}
  if got,want:=generated.DoubleByMergedBounds[int,string,int,func(int)string,int,string,GoMappedFields,GoSameTypeFields](x),reference.DoubleByMergedBounds[int,string,int,func(int)string,int,string,GoMappedFields,GoSameTypeFields](x);got!=want{t.Errorf("double with merged bounds=%d want=%d",got,want)}
 }
 for _,xs:=range [][]int{nil,{}, {1,-3,4}}{
  if got,want:=generated.Copy(xs),reference.Copy(xs);!reflect.DeepEqual(got,want){t.Errorf("copy=%v want=%v",got,want)}
  if got,want:=generated.DependentSum(externalDependent(xs)),reference.DependentSum(xs);got!=want{t.Errorf("sum=%v want=%v",got,want)}
  if len(xs)!=0{if got,want:=externalShared(NamedList(xs)),reference.First(xs);got!=want{t.Errorf("first=%v want=%v",got,want)}}
 }
 for _,xs:=range [][]string{nil,{}, {"金木犀","hello"}}{if got,want:=generated.Text(xs),reference.Text(xs);!reflect.DeepEqual(got,want){t.Errorf("text=%v want=%v",got,want)}}
}
`
	runGeneratedGoDifferentialTest(t, root, "constraint-intersections.test", generated, reference, comparison)
}

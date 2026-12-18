package compiler

import (
	"strings"
	"testing"
)

// These cases cover the nonconstant clauses in Go 1.23's spec/conversions.go.
// Numeric pairs exercise both directions of the conversion check. Exact
// type terms retain their definitions in the record and pointer cases.
func TestUpstreamGo123ConversionRequirements(t *testing.T) {
	t.Parallel()

	const constraintsGo = `
type Signed interface{ ~int | ~int8 | ~int16 | ~int32 | ~int64 }
type Unsigned interface{ ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 }
type Float interface{ ~float32 | ~float64 }
type Complex interface{ ~complex64 | ~complex128 }
type Numeric interface{ Signed | Unsigned | Float }
type RealOrComplex interface{ Float | Complex }
type IntOrText interface{ Signed | ~string }
type Text interface{ ~string }
type Bytes interface{ ~[]byte }
type Runes interface{ ~[]rune }
type ByteOrRuneSlice interface{ Bytes | Runes }
type TextSource interface{ Signed | Bytes | Runes }
type TextPtr interface{ ~*string }
type First struct{ Value int }
type Second struct{ Value int }
type Other struct{ Value float64 }
type Leads int
type Follows int
type LeadPtr *Leads
type FollowPtr *Follows
type ByteArrayPtr interface{ ~*[3]byte }
type SignedArray interface{ ~[3]int }
type SignedSlice interface{ ~[]int }
type DependentSlice[E any] interface{ ~[]E }
type DependentArray[E any] interface{ ~[3]E }
type DependentPointer[E any] interface{ ~*[3]E }
type NamedText string
type NamedInt int32
`

	const constraintsKM = `
constraint Signed = ~int | ~int8 | ~int16 | ~int32 | ~int64;
constraint Unsigned = ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64;
constraint Float = ~float32 | ~float64;
constraint Complex = ~complex64 | ~complex128;
constraint Numeric = Signed | Unsigned | Float;
constraint RealOrComplex = Float | Complex;
constraint IntOrText = Signed | ~string;
constraint Text = ~string;
constraint RawText = ~bstring;
constraint Bytes = ~byte[];
constraint Runes = ~int32[];
constraint ByteOrRuneSlice = Bytes | Runes;
constraint TextSource = Signed | Bytes | Runes;
constraint TextPtr = ~*string;
alias TextPointer = *string;
constraint FirstTerm = First;
constraint SecondTerm = Second;
constraint OtherTerm = Other;
constraint LeadPtrTerm = LeadPtr;
constraint FollowPtrTerm = FollowPtr;
constraint FirstOrSecond = First | Second;
constraint FirstPointer = ~*First;
constraint SecondPointer = ~*Second;
constraint OtherPointer = ~*Other;
struct First { public value: int; }
struct Second { public value: int; }
struct Other { public value: float64; }
type Leads = distinct int;
type Follows = distinct int;
type LeadPtr = distinct *Leads;
type FollowPtr = distinct *Follows;
constraint ByteArrayPtr = ~*[3]byte;
constraint SignedArray = ~[3]int;
constraint SignedSlice = ~int[];
constraint DependentSlice<E> = ~E[];
constraint DependentArray<E> = ~[3]E;
constraint DependentPointer<E> = ~*[3]E;
type NamedText = distinct string;
type NamedInt = distinct int32;
`

	tests := []conversionRequirement{
		{"matching records", `[S First, D Second](value S) D { return D(value) }`, `<S extends FirstTerm, D extends SecondTerm>(value: S): D { return D(value); }`, false},
		{"matching record union source", `[S interface{First|Second}, D Second](value S) D { return D(value) }`, `<S extends FirstOrSecond, D extends SecondTerm>(value: S): D { return D(value); }`, false},
		{"matching record union target", `[S First, D interface{First|Second}](value S) D { return D(value) }`, `<S extends FirstTerm, D extends FirstOrSecond>(value: S): D { return D(value); }`, false},
		{"mismatching records", `[S First, D Other](value S) D { return D(value) }`, `<S extends FirstTerm, D extends OtherTerm>(value: S): D { return D(value); }`, true},
		{"matching record pointers", `[S ~*First, D ~*Second](value S) D { return D(value) }`, `<S extends FirstPointer, D extends SecondPointer>(value: S): D { return D(value); }`, false},
		{"mismatching record pointers", `[S ~*First, D ~*Other](value S) D { return D(value) }`, `<S extends FirstPointer, D extends OtherPointer>(value: S): D { return D(value); }`, true},
		{"defined pointer control", `(value LeadPtr) FollowPtr { return FollowPtr(value) }`, `(value: LeadPtr): FollowPtr { return FollowPtr(value); }`, true},
		{"defined pointer parameters", `[S LeadPtr,D FollowPtr](value S) D { return D(value) }`, `<S extends LeadPtrTerm,D extends FollowPtrTerm>(value: S): D { return D(value); }`, true},
		{"defined pointer target parameter", `[D FollowPtr](value LeadPtr) D { return D(value) }`, `<D extends FollowPtrTerm>(value: LeadPtr): D { return D(value); }`, true},
		{"defined pointer source parameter", `[S LeadPtr](value S) FollowPtr { return FollowPtr(value) }`, `<S extends LeadPtrTerm>(value: S): FollowPtr { return FollowPtr(value); }`, true},
		{"real numeric union", `[S Numeric,D Numeric](value S) D { return D(value) }`, `<S extends Numeric,D extends Numeric>(value: S): D { return D(value); }`, false},
		{"incompatible integer and text union", `[S IntOrText,D IntOrText](value S) D { return D(value) }`, `<S extends IntOrText,D extends IntOrText>(value: S): D { return D(value); }`, true},
		{"complex widths", `[S Complex,D Complex](value S) D { return D(value) }`, `<S extends Complex,D extends Complex>(value: S): D { return D(value); }`, false},
		{"incompatible real and complex union", `[S RealOrComplex,D RealOrComplex](value S) D { return D(value) }`, `<S extends RealOrComplex,D extends RealOrComplex>(value: S): D { return D(value); }`, true},
		{"integer to text parameter", `[D Text](value int32) D { return D(value) }`, `<D extends Text>(value: int32): D { return D(value); }`, false},
		{"defined integer to text parameter", `[D Text](value NamedInt) D { return D(value) }`, `<D extends Text>(value: NamedInt): D { return D(value); }`, false},
		{"integer parameter to text", `[S Signed](value S) string { return string(value) }`, `<S extends Signed>(value: S): string { return string(value); }`, false},
		{"integer parameter to defined text", `[S Signed](value S) NamedText { return NamedText(value) }`, `<S extends Signed>(value: S): NamedText { return NamedText(value); }`, false},
		{"integer parameter to text pointer", `[S Signed](value S) *string { return (*string)(value) }`, `<S extends Signed>(value: S): *string { return TextPointer(value); }`, true},
		{"bytes to raw text parameter", `[D Text](value []byte) D { return D(value) }`, `<D extends RawText>(value: byte[]): D { return D(value); }`, false},
		{"runes to text parameter", `[D Text](value []rune) D { return D(value) }`, `<D extends Text>(value: int32[]): D { return D(value); }`, false},
		{"byte slice parameter to raw text parameter", `[S Bytes,D Text](value S) D { return D(value) }`, `<S extends Bytes,D extends RawText>(value: S): D { return D(value); }`, false},
		{"rune slice parameter to text parameter", `[S Runes,D Text](value S) D { return D(value) }`, `<S extends Runes,D extends Text>(value: S): D { return D(value); }`, false},
		{"integer or slice to raw text", `[S TextSource,D Text](value S) D { return D(value) }`, `<S extends TextSource,D extends RawText>(value: S): D { return D(value); }`, false},
		{"integer or slice to text pointer", `[S TextSource,D TextPtr](value S) D { return D(value) }`, `<S extends TextSource,D extends TextPtr>(value: S): D { return D(value); }`, true},
		{"text to byte slice parameter", `[D Bytes](value string) D { return D(value) }`, `<D extends Bytes>(value: string): D { return D(value); }`, false},
		{"text to rune slice parameter", `[D Runes](value string) D { return D(value) }`, `<D extends Runes>(value: string): D { return D(value); }`, false},
		{"text pointer to rune slice parameter", `[D Runes](value *string) D { return D(value) }`, `<D extends Runes>(value: *string): D { return D(value); }`, true},
		{"text parameter to byte slice parameter", `[S Text,D Bytes](value S) D { return D(value) }`, `<S extends Text,D extends Bytes>(value: S): D { return D(value); }`, false},
		{"text parameter to rune slice parameter", `[S Text,D Runes](value S) D { return D(value) }`, `<S extends Text,D extends Runes>(value: S): D { return D(value); }`, false},
		{"text parameter to either slice", `[S Text,D ByteOrRuneSlice](value S) D { return D(value) }`, `<S extends Text,D extends ByteOrRuneSlice>(value: S): D { return D(value); }`, false},
		{"text pointer parameter to either slice", `[S TextPtr,D ByteOrRuneSlice](value S) D { return D(value) }`, `<S extends TextPtr,D extends ByteOrRuneSlice>(value: S): D { return D(value); }`, true},
		{"dependent slice to array", `[E any,S DependentSlice[E],D DependentArray[E]](value S) D { return D(value) }`, `<E,S extends DependentSlice<E>,D extends DependentArray<E>>(value: S): D { return D(value); }`, false},
		{"dependent slice to array pointer", `[E any,S DependentSlice[E],D DependentPointer[E]](value S) D { return D(value) }`, `<E,S extends DependentSlice<E>,D extends DependentPointer<E>>(value: S): D { return D(value); }`, false},
		{"nonmatching array elements", `[S Bytes,D SignedArray](value S) D { return D(value) }`, `<S extends Bytes,D extends SignedArray>(value: S): D { return D(value); }`, true},
		{"nonmatching array pointer elements", `[S SignedSlice,D ByteArrayPtr](value S) D { return D(value) }`, `<S extends SignedSlice,D extends ByteArrayPtr>(value: S): D { return D(value); }`, true},
	}

	for _, source := range []string{"Signed", "Unsigned", "Float"} {
		for _, target := range []string{"Signed", "Unsigned", "Float"} {
			tests = append(tests, conversionRequirement{
				name:   source + " to " + target,
				goDecl: "[S " + source + ",D " + target + "](value S) D { return D(value) }",
				kmDecl: "<S extends " + source + ",D extends " + target + ">(value: S): D { return D(value); }",
			})
		}
	}

	runUpstreamGoTypeChecks(t, conversionRequirementGroups(constraintsGo, constraintsKM, tests))
}

type conversionRequirement struct {
	name, goDecl, kmDecl string
	reject               bool
}

func conversionRequirementGroups(goSetup, kmSetup string, tests []conversionRequirement) []upstreamGoTypeGroup {
	groups := make([]upstreamGoTypeGroup, 0, len(tests))
	for _, tc := range tests {
		pair := upstreamGoTypeCase{name: "conversion"}
		marker := ""
		if tc.reject {
			marker = " // want-error"
			pair.goError = "cannot convert"
			pair.kmError = "cannot convert"
		}
		goDecl := strings.Replace(tc.goDecl, "{ return ", "{\nreturn ", 1)
		goDecl = strings.TrimSuffix(goDecl, " }") + marker + "\n}"
		kmDecl := strings.Replace(tc.kmDecl, "{ return ", "{\nreturn ", 1)
		kmDecl = strings.TrimSuffix(kmDecl, " }") + marker + "\n}"
		groups = append(groups, upstreamGoTypeGroup{
			upstream: "spec/conversions.go", topic: tc.name,
			goSetup: goSetup + "\nfunc convert" + goDecl,
			kmSetup: kmSetup + "\nfunction convert" + kmDecl,
			cases:   []upstreamGoTypeCase{pair},
		})
	}
	return groups
}

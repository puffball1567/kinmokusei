package compiler

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/puffball1567/kinmokusei/internal/project"
)

const conversionImportModule = "conversion-imports.test"

const conversionImportedTypes = `package types

type Before struct { Value int "json:\"before\"" }
type After struct { Value int "json:\"after\"" }
type Address = uintptr
type NamedAddress uintptr
`

func prepareConversionImports(t *testing.T, root string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(root, "types"), 0o755); err != nil {
		t.Fatal(err)
	}
	const dependency = conversionImportModule + "/types"
	const manifest = `[project]
name = "conversion-imports"
version = "0.1.0"
go-module = "conversion-imports.test"
go-version = "1.23"

[go.interop]
unsafe = "allow"

[go.dependencies]
"conversion-imports.test/types" = "v0.0.0"

[go.replacements]
"conversion-imports.test/types" = "types"
`
	for name, input := range map[string]string{
		"go.mod":          "module " + conversionImportModule + "\n\ngo 1.23\n\nrequire " + dependency + " v0.0.0\nreplace " + dependency + " => ./types\n",
		"kinmokusei.toml": manifest,
		"types/go.mod":    "module " + dependency + "\n\ngo 1.23\n",
		"types/types.go":  conversionImportedTypes,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(input), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := project.LockDependencies(root, true); err != nil {
		t.Fatal(err)
	}
}

func TestUpstreamGo123ImportedConversionRequirements(t *testing.T) {
	t.Parallel()

	const goSetup = `
import "unsafe"
type Before struct { Value int "json:\"before\"" }
type After struct { Value int "json:\"after\"" }
type BeforePointer interface{ ~*Before }
type AfterPointer interface{ ~*After }
type BeforeOrAfterPointer interface{ BeforePointer | AfterPointer }
type NamedAddress uintptr
type Addresses interface{ ~uintptr }
type UnsafePointers interface{ unsafe.Pointer }
`
	const kmSetup = `
import go types from "conversion-imports.test/types";
import go u from "unsafe";
constraint BeforeTerm = types.Before;
constraint AfterTerm = types.After;
constraint BeforePointer = ~*types.Before;
constraint AfterPointer = ~*types.After;
constraint BeforeOrAfterPointer = BeforePointer | AfterPointer;
constraint Addresses = ~types.Address;
constraint UnsafePointers = u.Pointer;
`
	groups := conversionRequirementGroups(goSetup, kmSetup, []conversionRequirement{
		{"tagged record values", `[S Before,D After](value S) D { return D(value) }`, `<S extends BeforeTerm,D extends AfterTerm>(value: S): D { return D(value); }`, false},
		{"tagged record pointer union source", `[S BeforeOrAfterPointer,D AfterPointer](value S) D { return D(value) }`, `<S extends BeforeOrAfterPointer,D extends AfterPointer>(value: S): D { return D(value); }`, false},
		{"tagged record pointer union target", `[S BeforePointer,D BeforeOrAfterPointer](value S) D { return D(value) }`, `<S extends BeforePointer,D extends BeforeOrAfterPointer>(value: S): D { return D(value); }`, false},
		{"uintptr parameter to unsafe pointer", `[S Addresses](value S) unsafe.Pointer { return unsafe.Pointer(value) }`, `<S extends Addresses>(value:S):u.Pointer { return u.Pointer(value); }`, false},
		{"named uintptr to unsafe pointer parameter", `[D UnsafePointers](value NamedAddress) D { return D(value) }`, `<D extends UnsafePointers>(value:types.NamedAddress):D { return D(value); }`, false},
		{"int64 to unsafe pointer parameter", `[D UnsafePointers](value int64) D { return D(value) }`, `<D extends UnsafePointers>(value:int64):D { return D(value); }`, true},
		{"unsafe pointer to uintptr parameter", `[D Addresses](value unsafe.Pointer) D { return D(value) }`, `<D extends Addresses>(value:u.Pointer):D { return D(value); }`, false},
		{"unsafe pointer parameter to uintptr", `[S UnsafePointers](value S) uintptr { return uintptr(value) }`, `<S extends UnsafePointers>(value:S):types.Address { return types.Address(value); }`, false},
		{"unsafe pointer parameter to named uintptr", `[S UnsafePointers](value S) NamedAddress { return NamedAddress(value) }`, `<S extends UnsafePointers>(value:S):types.NamedAddress { return types.NamedAddress(value); }`, false},
		{"unsafe pointer parameter to int64", `[S UnsafePointers](value S) int64 { return int64(value) }`, `<S extends UnsafePointers>(value:S):int64 { return int64(value); }`, true},
	})
	for i := range groups {
		groups[i].prepareKM = prepareConversionImports
	}
	runUpstreamGoTypeChecks(t, groups)
}

func TestUpstreamGo123ImportedConversionRequirementsRuntime(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	prepareConversionImports(t, root)
	entry := filepath.Join(root, "convert.km")
	const source = `
import go types from "conversion-imports.test/types";
import go u from "unsafe";

constraint Before = types.Before;
constraint After = types.After;
constraint BeforePointer = ~*types.Before;
constraint AfterPointer = ~*types.After;
constraint Address = ~types.Address;
constraint UnsafePointer = u.Pointer;

function valueCast<S extends Before,D extends After>(x:S):D { return D(x); }
function pointerCast<S extends BeforePointer,D extends AfterPointer>(x:S):D { return D(x); }
function addressOf<S extends UnsafePointer,D extends Address>(p:S):D { return D(p); }

export function Tagged(value:int):(types.After,int) {
  let x = types.Before{Value:value};
  const copy = valueCast<types.Before,types.After>(x);
  const view = pointerCast<*types.Before,*types.After>(&x);
  (*view).Value++;
  return copy,x.Value;
}

export function AddressOf(p:u.Pointer):types.NamedAddress {
  return addressOf<u.Pointer,types.NamedAddress>(p);
}
`
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{entry}, "conversionimports")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit: %v %v", err, diagnostics)
	}
	const reference = `package reference

import "unsafe"

type original struct { Value int "json:\"before\"" }
type converted struct { Value int "json:\"after\"" }

func Tagged(value int) (converted,int) {
 x := original{Value:value}
 copy := converted(x)
 view := (*converted)(&x)
 view.Value++
 return copy,x.Value
}

func AddressOf(p unsafe.Pointer) uintptr { return uintptr(p) }
`
	const comparison = `package conversionimports_test

import (
 "bytes"
 "encoding/json"
 "testing"
 "unsafe"

 g "conversion-imports.test"
 r "conversion-imports.test/reference"
)

func TestTagsAndAliasing(t *testing.T) {
 for _, n := range []int{-5,0,42} {
  actual,changed := g.Tagged(n)
  expected,wantChanged := r.Tagged(n)
  got,gotErr := json.Marshal(actual)
  want,wantErr := json.Marshal(expected)
  if gotErr!=nil || wantErr!=nil || !bytes.Equal(got,want) || changed!=wantChanged {
   t.Errorf("value %d: got (%s,%d,%v), want (%s,%d,%v)",n,got,changed,gotErr,want,wantChanged,wantErr)
  }
 }
}

func TestPointerAddress(t *testing.T) {
 var n int
 for _, pointer := range []unsafe.Pointer{nil,unsafe.Pointer(&n)} {
  if got,want := uintptr(g.AddressOf(pointer)),r.AddressOf(pointer); got!=want {
   t.Errorf("pointer %p converted to %x, want %x",pointer,got,want)
  }
 }
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "conversion-imports.test", generated, reference, comparison, nil, nil)
}

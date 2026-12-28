package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckRejectsGoConstraintInterfacesInValuePositions(t *testing.T) {
	for _, test := range []struct {
		name, source string
	}{
		{"parameter", `import go cmp from "cmp"; function probe(v: cmp.Ordered): void { _ = v; }`},
		{"named import", `import go { Ordered as Order } from "cmp"; function probe(v: Order): void { _ = v; }`},
		{"nested field", `import go cmp from "cmp"; struct Record { public values: cmp.Ordered[]; }`},
		{"alias in fixed array", `import go cmp from "cmp"; alias Order = cmp.Ordered; function probe(v: [1]Order): void { _ = v; }`},
		{"defined type", `import go cmp from "cmp"; type Order = distinct cmp.Ordered; function probe(v: Order): void { _ = v; }`},
		{"Go conversion", `import go cmp from "cmp"; function probe(): void { _ = cmp.Ordered(1); }`},
		{"source alias conversion", `import go cmp from "cmp"; alias Order = cmp.Ordered; function probe(): void { _ = Order(1); }`},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := filepath.Join(t.TempDir(), "constraint.km")
			if err := os.WriteFile(source, []byte(test.source), 0o644); err != nil {
				t.Fatal(err)
			}
			status, _, stderr := captureRun(t, "check", source)
			if status != 1 || !strings.Contains(stderr, "can only be used as a type constraint") {
				t.Fatalf("status=%d stderr=%q; want a constraint diagnostic", status, stderr)
			}
		})
	}
}

func TestGoConstraintInterfacesRemainUsableAsBounds(t *testing.T) {
	source := filepath.Join(t.TempDir(), "constraint.km")
	if err := os.WriteFile(source, []byte(`import go { Ordered as ImportedOrder } from "cmp";
import go fmt from "fmt";
alias Order = ImportedOrder;
constraint Integer = Order & ~int;
function pick<T extends ImportedOrder>(a: T, b: T): T { if (a < b) { return a; } return b; }
function aliasPick<T extends Order>(a: T, b: T): T { return pick(a, b); }
function integerPick<T extends Integer>(a: T, b: T): T { return aliasPick(a, b); }
function main(): void { fmt.Println(integerPick(4, 2), aliasPick(b"a", b"b")); }
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if status, _, stderr := captureRun(t, "check", source); status != 0 || stderr != "" {
		t.Fatalf("check status=%d stderr=%q", status, stderr)
	}
	if status, stdout, stderr := captureRun(t, "run", source); status != 0 || strings.TrimSpace(stdout) != "2 a" || stderr != "" {
		t.Fatalf("run status=%d stdout=%q stderr=%q", status, stdout, stderr)
	}
}

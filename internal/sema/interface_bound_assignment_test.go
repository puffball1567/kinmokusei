package sema

import (
	"strings"
	"testing"
)

func TestNamedInterfaceBoundAssignment(t *testing.T) {
	t.Parallel()
	const declarations = `
interface Reader<V> { function read(): V; }
interface Writer<V> { function write(value:V): void; }
interface Store<V> extends Reader<V>, Writer<V> {}
interface Other<V> { function read(): V; }
`
	for _, tc := range []struct {
		name, source, want string
	}{
		{"exact bound", `function f<E,T extends Reader<E>>(value:T):Reader<E>{return value;}`, ""},
		{"ancestor bound", `function f<E,T extends Store<E>>(value:T):Reader<E>{return value;}`, ""},
		{"store then return", `function f<E,T extends Store<E>>(value:T):Reader<E>{let result:Reader<E>=value;result=value;return result;}`, ""},
		{"call argument", `function read<E>(value:Reader<E>):E{return value.read();}function f<E,T extends Store<E>>(value:T):E{return read<E>(value);}`, ""},
		{"unrelated named interface", `function f<T extends Other<int>>(value:T):Reader<int>{return value;}`, "cannot use T as Reader<int>"},
		{"invariant result", `function f<T extends Store<string>>(value:T):Reader<bstring>{return value;}`, "cannot use T as Reader<bstring>"},
		{"invariant nullability", `function f<T extends Store<*int|null>>(value:T):Reader<*int>{return value;}`, "cannot use T as Reader<*int>"},
		{"wrong assignment direction", `function f<T extends Store<int>>(value:Reader<int>):T{return value;}`, "cannot use Reader<int> as T"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(checkSource(t, declarations+tc.source), "\n")
			if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
				t.Fatalf("diagnostics = %q, want %q", got, tc.want)
			}
		})
	}
}

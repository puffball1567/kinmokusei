package lsp

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConstraintIntersectionEditor(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	library := filepath.Join(root, "library.km")
	if err := os.WriteFile(library, []byte("export constraint Base<E> = ~E[] | ~[2]E;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "entry.km")
	uri := fileURI(path)
	input := `import { Base } from "./library";
constraint Slice<E> = Base<E> & ~E[];
function copy<S extends Slice<E>,E>(xs:S):E[]{let result:E[]=[];for(const x of xs){result=append(result,x);}return result;}
function use(xs:int[]):int[]{return copy(xs);}
`
	messages := serveMessages(t, openDocument(uri, input),
		requestAt("textDocument/definition", 2, uri, positionOf(input, "Base<E>", 0), ""),
		requestAt("textDocument/rename", 3, uri, positionOf(input, "Base<E>", 0), `"newName":"Storage"`),
		requestAt("textDocument/hover", 4, uri, positionOf(input, "Slice", 1), ""),
	)
	definition, ok := messages[2]["result"].(map[string]any)
	if !ok || definition["uri"] != fileURI(library) {
		t.Fatalf("definition=%#v", messages[2])
	}
	changes := messages[3]["result"].(map[string]any)["changes"].(map[string]any)
	if len(changes[uri].([]any)) != 2 || len(changes[fileURI(library)].([]any)) != 1 {
		t.Fatalf("rename=%#v", changes)
	}
	hover, ok := messages[4]["result"].(map[string]any)
	if !ok || !strings.Contains(hover["contents"].(map[string]any)["value"].(string), "constraint Slice<E> = Base<E> & ~E[]") {
		t.Fatalf("hover=%#v", messages[4])
	}
	items := completionLabels(completionItemsAt(t, path, input, 3, 0))
	if items["Slice"] == nil || items["Slice"]["detail"] != "constraint Slice<E> = Base<E> & ~E[]" {
		t.Fatalf("completion=%#v", items["Slice"])
	}
	label, _, _ := signatureResult(t, signatureHelpAt(t, path, input, positionOf(input, "xs);}", 0)))
	if label != "copy(xs: int[]): int[]" {
		t.Fatalf("signature=%q", label)
	}
}

func TestParameterConstraintIntersectionDiagnostics(t *testing.T) {
	t.Parallel()
	uri := fileURI(filepath.Join(t.TempDir(), "bounds.km"))
	for _, test := range []struct{ input, want string }{
		{`constraint A<E>=~E[]|~[2]E;constraint B<E>=A<E>&~E[];function first<E,S extends B<E>>(xs:S):E{return xs[0];}function use(xs:int[]):int{return first(xs);}`, ""},
		{`constraint A<E>=~E[]&~int[];function first<S extends A<int>>(xs:S):int{return xs[0];}`, ""},
		{`constraint A<E,F>=~E[]&~F[];function first<E,S extends A<E,E>>(xs:S):E{return xs[0];}`, ""},
		{`constraint A<E,F>=comparable&~[2]E&~[2]F;function same<E extends comparable,S extends A<E,E>>(a:S,b:S):boolean{return a===b;}`, ""},
		{`constraint A<E,F>=comparable&~[2]E&~[2]F;constraint B<E extends comparable>=A<E,E>&~[2]E;function same<E extends comparable,S extends B<E>>(a:S,b:S):boolean{return a===b;}`, ""},
		{`constraint P<E>=comparable&~*E;constraint Both<E,F>=P<E>&~*F;function same<A extends Both<E,E>,E>(a:A,b:A):boolean{return a===b;}`, ""},
		{`constraint A<E,F>=comparable&~[2]E&~[2]F;constraint B<E extends comparable>=A<E,E>&~[2]E;function keep<S extends B<E>,E extends comparable>(a:S):S{return a;}`, "bound is unavailable for value storage"},
		{`constraint A<E,F>=comparable&~[2]E&~[2]F;function keep<S extends A<E,E>,E extends comparable>(a:S):S{return a;}`, "bound is unavailable for value storage"},
		{`constraint A<E>=~E[]&~int[];function keep<E,S extends A<E>>(xs:S):S{return xs;}function use(xs:int[]):int[]{return keep(xs);}`, ""},
		{`constraint Left<E>=~E[]|~[2]E;constraint Right=~int[]|~[2]int;constraint A<E>=Left<E>&Right;function keep<E,S extends A<E>>(xs:S):S{return xs;}function use(xs:int[]):int[]{return keep(xs);}`, ""},
		{`constraint A<E,F>=~E[]&~F[];function keep<X,Y,T extends A<X,Y>>(xs:T):T{return xs;}function relay<E,F,S extends A<E,F>>(xs:S):S{return keep(xs);}`, ""},
		{`constraint A<E,F>=~E[]&~F[];constraint B<E,F>=~F[]&~E[];function keep<X,Y,T extends A<X,Y>>(xs:T):T{return xs;}function relay<E,F,S extends B<E,F>>(xs:S):S{return keep<E,F>(xs);}`, ""},
		{`constraint A<E,F>=~E[]&~F[];function keep<E,S extends A<E,string>>(xs:S):S{return xs;}function relay<E,S extends A<E,bstring>>(xs:S):S{return keep<E,S>(xs);}`, "cannot verify source contracts for an unresolved dependent type parameter"},
		{`constraint Left<E>=~E[]|int;constraint Right=~int[]|int;constraint A<E>=Left<E>&Right;function keep<E,S extends A<E>>(xs:S):S{return xs;}`, "type-set overlap still depends on unresolved type arguments"},
		{`constraint A<E>=~E[]&~int[];function keep<S extends A<boolean>>(xs:S):S{return xs;}`, "no common types"},
		{`constraint A<E>=~GoSendChannel<E>&~GoReceiveChannel<E>;`, "no common types"},
		{`constraint A<E>=~{value:E,left:int}|~{value:E,right:int};constraint B<E>=A<E>&~{value:E,left:int};`, ""},
		{`constraint A<E>=~(v:E)=>int&~(other:int)=>int;function call<F extends A<int>>(f:F):int{return f(1);}`, ""},
	} {
		var output bytes.Buffer
		if err := Serve(strings.NewReader(framed(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`, openDocument(uri, test.input), `{"jsonrpc":"2.0","id":2,"method":"shutdown"}`, `{"jsonrpc":"2.0","method":"exit"}`)), &output); err != nil {
			t.Fatal(err)
		}
		published, found := false, false
		for _, message := range decodeMessages(t, output.String()) {
			if message["method"] != "textDocument/publishDiagnostics" {
				continue
			}
			published = true
			for _, raw := range message["params"].(map[string]any)["diagnostics"].([]any) {
				message := raw.(map[string]any)["message"].(string)
				if test.want == "" || !strings.Contains(message, test.want) {
					t.Fatalf("unexpected diagnostic: %s", message)
				}
				found = true
			}
		}
		if !published || found != (test.want != "") {
			t.Fatalf("want=%q output=%s", test.want, output.String())
		}
	}
}

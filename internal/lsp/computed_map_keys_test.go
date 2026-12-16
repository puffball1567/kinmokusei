package lsp

import (
	"path/filepath"
	"testing"
)

func TestComputedMapKeyNavigation(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "keys.km")
	uri := fileURI(path)
	text := `function join(a:string, b:string):string{return a+b;}
function f(key:string):int {
 const a:Map<string,int>={key:1,[key]:2};
 const b=Map<string,int>{[join("x",key)]:3};
 return len(a)+len(b);
}`
	decl := positionOf(text, "key", 0)
	msgs := serveMessages(t,
		openDocument(uri, text),
		requestAt("textDocument/references", 2, uri, decl, `"context":{"includeDeclaration":true}`),
		requestAt("textDocument/definition", 3, uri, positionOf(text, "key", 2), ""),
		requestAt("textDocument/rename", 4, uri, positionOf(text, "key", 3), `"newName":"name"`),
	)
	if got := len(msgs[2]["result"].([]any)); got != 3 {
		t.Fatalf("references including declaration = %d, want 3: %v", got, msgs[2])
	}
	start := msgs[3]["result"].(map[string]any)["range"].(map[string]any)["start"].(map[string]any)
	if start["line"] != float64(decl.Line) || start["character"] != float64(decl.Character) {
		t.Fatalf("definition = %v, want %v", start, decl)
	}
	changes := msgs[4]["result"].(map[string]any)["changes"].(map[string]any)[uri].([]any)
	if len(changes) != 3 {
		t.Fatalf("rename should only edit parameter and bracketed references: %v", changes)
	}
	label, active, _ := signatureResult(t, signatureHelpAt(t, path, text, positionOf(text, "key", 3)))
	if label != "join(a: string, b: string): string" || active != 1 {
		t.Fatalf("signature=%q active=%v", label, active)
	}
}

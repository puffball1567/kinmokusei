package lsp

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestNewValueEditor(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "entry.km")
	uri := fileURI(path)
	input := `type Count=distinct int;
function f():void{
const pointer=new<Count>();
const other=new[Count]();
const initial=new<Count>(Count(5));
const inferred=new(7);

const count=*pointer;
}
`
	items := completionLabels(completionItemsAt(t, path, input, 6, 0))
	if items["new"] == nil || items["pointer"] == nil ||
		!strings.Contains(items["pointer"]["detail"].(string), "pointer: *Count") {
		t.Fatalf("completion new=%v pointer=%v", items["new"], items["pointer"])
	}
	for _, test := range []struct{ needle, want string }{
		{");\nconst other", "new(): *Count"},
		{");\nconst initial", "new(): *Count"},
		{"Count(5)", "new(value: Count): *Count"},
		{"7);", "new(value: int): *int"},
	} {
		position := positionOf(input, test.needle, 0)
		label, _, _ := signatureResult(t, signatureHelpAt(t, path, input, position))
		if label != test.want {
			t.Errorf("signature at %s = %q, want %q", test.needle, label, test.want)
		}
	}
	messages := serveMessages(t, openDocument(uri, input),
		requestAt("textDocument/definition", 2, uri, positionOf(input, "Count>();", 0), ""))
	definition, ok := messages[2]["result"].(map[string]any)
	if !ok || definition["range"].(map[string]any)["start"].(map[string]any)["line"] != float64(0) {
		t.Fatalf("definition=%v", messages[2])
	}
}

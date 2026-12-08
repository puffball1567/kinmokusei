package lsp

import (
	"path/filepath"
	"testing"
)

func TestIfInitializerNavigationAndCompletion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "if.km")
	uri := fileURI(path)
	text := `class Item { public count: int = 1; }
function classify(input: int): int {
  if (input < 0) { return 0; }
  else if (input === 0) { return 1; }
  else if (const scoped = new Item(); input > 1) {
    return scoped.count;
  } else {
    const other = scoped.count;
  }
  return input;
}`
	firstUse := positionOf(text, "scoped.count", 0)
	memberItems := completionLabels(completionItemsAt(t, path, text, firstUse.Line, firstUse.Character+len("scoped.")))
	if memberItems["count"] == nil {
		t.Fatalf("initializer binding member completion: %v", memberItems)
	}
	elseUse := positionOf(text, "scoped.count", 1)
	inside := completionLabels(completionItemsAt(t, path, text, elseUse.Line, elseUse.Character))
	out := positionOf(text, "input;", 0)
	outside := completionLabels(completionItemsAt(t, path, text, out.Line, out.Character))
	if inside["scoped"] == nil || outside["scoped"] != nil {
		t.Fatalf("initializer completion: inside=%v outside=%v", inside["scoped"], outside["scoped"])
	}

	messages := serveMessages(t, openDocument(uri, text), requestAt("textDocument/definition", 2, uri, elseUse, ""))
	definition, ok := messages[2]["result"].(map[string]any)
	if !ok || definition["uri"] != uri {
		t.Fatalf("definition: %v", messages[2])
	}
	start := definition["range"].(map[string]any)["start"].(map[string]any)
	want := positionOf(text, "scoped =", 0)
	if start["line"] != float64(want.Line) || start["character"] != float64(want.Character) {
		t.Fatalf("definition: got %v, want %v", start, want)
	}
}

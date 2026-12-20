package lsp

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestGroupedTypeSwitchNavigationAndCompletion(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "grouped.km")
	uri := fileURI(path)
	text := `import go io from "io";
import go bytes from "bytes";
import go strings from "strings";
alias Buffer = *bytes.Buffer;
function read(input: io.Reader, items: byte[]): int {
  switch (input) {
    case const matched as *strings.Reader, Buffer {
      const [count, _] = matched.Read(items);
      return count;
    }
    default { return 0; }
  }
}`
	use := positionOf(text, "matched.Read", 0)
	messages := serveMessages(t,
		openDocument(uri, text),
		requestAt("textDocument/hover", 2, uri, use, ""),
		requestAt("textDocument/definition", 3, uri, use, ""),
		requestAt("textDocument/definition", 4, uri, positionOf(text, "Buffer {", 0), ""),
	)
	hover, ok := messages[2]["result"].(map[string]any)
	if !ok || !strings.Contains(hover["contents"].(map[string]any)["value"].(string), "const matched as io.Reader") {
		t.Fatalf("binding hover: %v", messages[2])
	}
	for index, declaration := range []string{"matched as", "Buffer ="} {
		response := messages[float64(index+3)]
		definition, ok := response["result"].(map[string]any)
		if !ok || definition["uri"] != uri {
			t.Fatalf("definition of %s: %v", declaration, response)
		}
		start := definition["range"].(map[string]any)["start"].(map[string]any)
		want := positionOf(text, declaration, 0)
		if start["line"] != float64(want.Line) || start["character"] != float64(want.Character) {
			t.Fatalf("definition of %s: got %v, want %v", declaration, start, want)
		}
	}
	items := completionLabels(completionItemsAt(t, path, text, use.Line, use.Character+len("matched.")))
	if items["Read"] == nil || items["Len"] != nil {
		t.Fatalf("grouped binding member completion: %v", items)
	}
}

func TestTypeSwitchDefaultBindingNavigationAndCompletion(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "default.km")
	uri := fileURI(path)
	text := `import go io from "io";
import go bytes from "bytes";
function read(input: io.Reader, buf: byte[]): int {
  switch (input) {
    case const matched as *bytes.Buffer { return matched.Len(); }
    case nil { return 0; }
    default let matched {
      const [n, _] = matched.Read(buf);
      return n;
    }
  }
}`
	use := positionOf(text, "matched.Read", 0)
	messages := serveMessages(t, openDocument(uri, text),
		requestAt("textDocument/hover", 2, uri, use, ""),
		requestAt("textDocument/definition", 3, uri, use, ""))
	hover, ok := messages[2]["result"].(map[string]any)
	if !ok || !strings.Contains(hover["contents"].(map[string]any)["value"].(string), "let matched as io.Reader") {
		t.Fatalf("default hover: %v", messages[2])
	}
	definition, ok := messages[3]["result"].(map[string]any)
	if !ok || definition["uri"] != uri {
		t.Fatalf("default definition: %v", messages[3])
	}
	start := definition["range"].(map[string]any)["start"].(map[string]any)
	want := positionOf(text, "matched {", 0)
	if start["line"] != float64(want.Line) || start["character"] != float64(want.Character) {
		t.Fatalf("default definition: got %v, want %v", start, want)
	}
	items := completionLabels(completionItemsAt(t, path, text, use.Line, use.Character+len("matched.")))
	if items["Read"] == nil || items["Len"] != nil {
		t.Fatalf("default members: %v", items)
	}
}

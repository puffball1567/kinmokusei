package lsp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/puffball1567/kinmokusei/internal/project"
)

func TestTargetBranchEditor(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	manifest := `[project]
name="target-editor"
go-module="editor.test"
version="0.1.0"
go-version="1.23"
[target]
goos="js"
goarch="wasm"
cgo="disabled"
`
	if err := os.WriteFile(filepath.Join(root, "kinmokusei.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := project.LockDependencies(root, true); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "main.km")
	src := `//km:if js && wasm
function frame():int{return 1}
//km:else
function desktop():int{return missing}
//km:endif
function main():void{
  frame()
}`
	items := completionLabels(completionItemsAt(t, path, src, 6, 2))
	if items["frame"] == nil || items["desktop"] != nil {
		t.Fatalf("selected completions: %v, %v", items["frame"], items["desktop"])
	}
	uri := fileURI(path)
	messages := serveMessages(t, openDocument(uri, src), requestAt("textDocument/definition", 2, uri, positionOf(src, "frame", 1), ""))
	start := messages[2]["result"].(map[string]any)["range"].(map[string]any)["start"].(map[string]any)
	if start["line"] != float64(1) {
		t.Fatalf("definition: %v", start)
	}
}

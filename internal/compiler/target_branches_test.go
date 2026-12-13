package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puffball1567/kinmokusei/internal/project"
)

func TestTargetBranchesInImportsAndOverlays(t *testing.T) {
	for _, test := range []struct{ os, arch, chosen string }{{"linux", "amd64", "desktop"}, {"wasip1", "wasm", "wasi"}, {"js", "wasm", "web"}} {
		t.Run(test.os, func(t *testing.T) {
			root := targetConstantsProject(t, test.os, test.arch)
			entry := filepath.Join(root, "entry.km")
			platform := filepath.Join(root, "platform.km")
			src := `//km:if js && wasm
//go:wasmimport host draw
export function draw(n:int32):void
export function platform():string{return "web"}
//km:else
//km:if wasip1
export function platform():string{return "wasi"}
//km:else
export function platform():string{return "desktop"}
//km:endif
//km:endif`
			for path, text := range map[string]string{platform: src, entry: `import {platform} from "./platform"
export function probe():string{return platform()}`} {
				if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := project.LockDependencies(root, true); err != nil {
				t.Fatal(err)
			}
			t.Setenv("GOOS", "windows")
			generated, ds, err := EmitGo([]string{entry}, "probe")
			if err != nil || len(ds) > 0 || !strings.Contains(string(generated), `"`+test.chosen+`"`) || strings.Contains(string(generated), "wasmimport") != (test.os == "js") {
				t.Fatalf("generated %s, %v %v", generated, ds, err)
			}
			overlay := strings.Replace(src, `"`+test.chosen+`"`, "missing", 1)
			result, err := CheckFilesWithOverlay([]string{entry}, map[string]string{platform: overlay})
			if err != nil || len(result.Diagnostics) == 0 || result.Diagnostics[0].Span.Start.Offset != strings.Index(overlay, "missing") {
				t.Fatalf("overlay diagnostics: %v, %v", result.Diagnostics, err)
			}
		})
	}
}

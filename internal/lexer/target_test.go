package lexer

import (
	"strings"
	"testing"

	"github.com/puffball1567/kinmokusei/internal/token"
)

func TestTargetBranches(t *testing.T) {
	const src = `/*
//km:if ignored
*/
"//km:else"
  //km:if js && (wasm || preview)
//km:if !cgo
web
//km:else
wrong
//km:endif
//km:else
desktop
//km:endif
last`
	for _, test := range []struct {
		tags, want string
		line       int
	}{
		{"js wasm", "web", 7}, {"js preview", "web", 7}, {"js wasm cgo", "wrong", 9}, {"wasm", "desktop", 12}, {"", "desktop", 12},
	} {
		t.Run(test.tags, func(t *testing.T) {
			tokens, ds := LexForTarget("test.km", strings.ReplaceAll(src, "\n", "\r\n"), func(tag string) bool { return strings.Contains(" "+test.tags+" ", " "+tag+" ") })
			if len(ds) > 0 || len(tokens) != 4 || tokens[0].Kind != token.String || tokens[1].Lexeme != test.want || tokens[1].Span.Start.Line != test.line || tokens[2].Lexeme != "last" || tokens[3].Kind != token.EOF {
				t.Fatalf("tokens %v diagnostics %v", tokens, ds)
			}
		})
	}
}

func TestTargetDirectiveErrors(t *testing.T) {
	for src, want := range map[string]string{
		"//km:if js":    "missing //km:endif",
		"//km:if js &&": "invalid //km:if condition",
		"//km:else":     "without //km:if",
		"//km:if js\n//km:else\n//km:else\n//km:endif": "duplicate",
		"//km:endif bad":                       "unexpected text",
		"value //km:if js":                     "own line",
		"//km:if js\n//km:unknown\n//km:endif": "unknown target directive",
	} {
		_, ds := LexForTarget("test.km", src, func(string) bool { return false })
		if len(ds) == 0 || !strings.Contains(ds[0].Message, want) {
			t.Errorf("%s: %v, want %s", src, ds, want)
		}
	}
}

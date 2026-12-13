package lexer

import (
	"go/build/constraint"
	"strings"

	"github.com/puffball1567/kinmokusei/internal/diagnostic"
	"github.com/puffball1567/kinmokusei/internal/source"
	"github.com/puffball1567/kinmokusei/internal/token"
)

type targetBranch struct {
	start        source.Span
	parentActive bool
	selected     bool
	seenElse     bool
}

// LexForTarget keeps the original token spans, including offsets used by editor
// overlays and source maps. Only real line comments can introduce directives.
func LexForTarget(path, input string, match func(string) bool) ([]token.Token, []diagnostic.Diagnostic) {
	l := &Lexer{path: path, input: input, line: 1, column: 1, matchTag: match}
	var tokens []token.Token
	for {
		tok := l.next()
		if tok.Kind == token.EOF {
			tokens = append(tokens, tok)
			break
		}
		if l.active() {
			tokens = append(tokens, tok)
		}
	}
	for _, branch := range l.branches {
		l.diagnostics = append(l.diagnostics, diagnostic.Diagnostic{Span: branch.start, Message: "missing //km:endif for //km:if"})
	}
	return tokens, l.diagnostics
}

func (l *Lexer) active() bool {
	if len(l.branches) == 0 {
		return true
	}
	b := l.branches[len(l.branches)-1]
	return b.parentActive && b.selected
}

func (l *Lexer) targetDirective(comment string, start source.Position) {
	report := func(message string) {
		l.diagnostics = append(l.diagnostics, diagnostic.Diagnostic{Span: l.span(start), Message: message})
	}
	lineStart := strings.LastIndexByte(l.input[:start.Offset], '\n') + 1
	if strings.TrimSpace(l.input[lineStart:start.Offset]) != "" {
		report("target directive must start on its own line")
		return
	}
	fields := strings.Fields(comment)
	switch fields[0] {
	case "//km:if":
		expression, err := constraint.Parse("//go:build " + strings.TrimSpace(comment[len("//km:if"):]))
		if err != nil {
			report("invalid //km:if condition: " + err.Error())
			return
		}
		l.branches = append(l.branches, targetBranch{start: l.span(start), parentActive: l.active(), selected: expression.Eval(l.matchTag)})
	case "//km:else", "//km:endif":
		if len(fields) != 1 {
			report("unexpected text after " + fields[0])
			return
		}
		if len(l.branches) == 0 {
			report(fields[0] + " without //km:if")
			return
		}
		i := len(l.branches) - 1
		if fields[0] == "//km:endif" {
			l.branches = l.branches[:i]
			return
		}
		if l.branches[i].seenElse {
			report("duplicate //km:else")
			return
		}
		l.branches[i].seenElse = true
		l.branches[i].selected = !l.branches[i].selected
	default:
		report("unknown target directive " + fields[0])
	}
}

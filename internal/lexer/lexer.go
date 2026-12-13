package lexer

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/puffball1567/kinmokusei/internal/diagnostic"
	"github.com/puffball1567/kinmokusei/internal/source"
	"github.com/puffball1567/kinmokusei/internal/token"
)

type Lexer struct {
	matchTag    func(string) bool
	branches    []targetBranch
	path        string
	input       string
	offset      int
	line        int
	column      int
	diagnostics []diagnostic.Diagnostic
}

func Lex(path, input string) ([]token.Token, []diagnostic.Diagnostic) {
	return LexForTarget(path, input, nil)
}

func (l *Lexer) next() token.Token {
	if directive := l.skipTrivia(); directive != nil {
		return *directive
	}
	start := l.position()
	if l.eof() {
		return l.makeToken(token.EOF, start)
	}

	r, size := l.peek()
	if r == 'b' && l.peekNext('"') {
		l.advance()
		return l.scanString(start, token.ByteString)
	}
	if r == 'r' && strings.HasPrefix(l.input[l.offset:], "re\"") {
		l.advance()
		l.advance()
		return l.scanString(start, token.Regex)
	}
	if isIdentifierStart(r) {
		l.advance()
		for !l.eof() {
			r, _ = l.peek()
			if !isIdentifierContinue(r) {
				break
			}
			l.advance()
		}
		text := l.input[start.Offset:l.offset]
		return token.Token{Kind: token.LookupIdentifier(text), Lexeme: text, Span: l.span(start)}
	}
	if isDecimalDigit(r) || r == '.' && l.offset+1 < len(l.input) && isDecimalDigit(rune(l.input[l.offset+1])) {
		return l.scanNumber(start)
	}

	switch r {
	case '"':
		return l.scanString(start, token.String)
	case '(':
		l.advance()
		return l.makeToken(token.LeftParen, start)
	case ')':
		l.advance()
		return l.makeToken(token.RightParen, start)
	case '{':
		l.advance()
		return l.makeToken(token.LeftBrace, start)
	case '}':
		l.advance()
		return l.makeToken(token.RightBrace, start)
	case ':':
		l.advance()
		return l.makeToken(token.Colon, start)
	case '@':
		l.advance()
		return l.makeToken(token.At, start)
	case ',':
		l.advance()
		return l.makeToken(token.Comma, start)
	case ';':
		l.advance()
		return l.makeToken(token.Semicolon, start)
	case '[':
		l.advance()
		return l.makeToken(token.LeftBracket, start)
	case ']':
		l.advance()
		return l.makeToken(token.RightBracket, start)
	case '.':
		l.advance()
		if l.match('.') {
			if l.match('.') {
				return l.makeToken(token.Ellipsis, start)
			}
			tok := l.makeToken(token.Illegal, start)
			l.diagnostics = append(l.diagnostics, diagnostic.Diagnostic{Message: "unexpected character sequence " + tok.Lexeme, Span: tok.Span})
			return tok
		}
		return l.makeToken(token.Dot, start)
	case '+':
		l.advance()
		if l.match('+') {
			return l.makeToken(token.Increment, start)
		}
		if l.match('=') {
			return l.makeToken(token.PlusAssign, start)
		}
		return l.makeToken(token.Plus, start)
	case '-':
		l.advance()
		if l.match('-') {
			return l.makeToken(token.Decrement, start)
		}
		if l.match('=') {
			return l.makeToken(token.MinusAssign, start)
		}
		return l.makeToken(token.Minus, start)
	case '*':
		l.advance()
		if l.match('=') {
			return l.makeToken(token.StarAssign, start)
		}
		return l.makeToken(token.Star, start)
	case '/':
		l.advance()
		if l.match('=') {
			return l.makeToken(token.SlashAssign, start)
		}
		return l.makeToken(token.Slash, start)
	case '%':
		l.advance()
		if l.match('=') {
			return l.makeToken(token.PercentAssign, start)
		}
		return l.makeToken(token.Percent, start)
	case '=':
		l.advance()
		if l.match('>') {
			return l.makeToken(token.FatArrow, start)
		}
		if l.match('=') {
			if l.match('=') {
				return l.makeToken(token.StrictEqual, start)
			}
			return l.makeToken(token.Equal, start)
		}
		return l.makeToken(token.Assign, start)
	case '!':
		l.advance()
		if l.match('=') {
			if l.match('=') {
				return l.makeToken(token.StrictUnequal, start)
			}
			return l.makeToken(token.NotEqual, start)
		}
		return l.makeToken(token.Bang, start)
	case '<':
		l.advance()
		if l.match('-') {
			return l.makeToken(token.LeftArrow, start)
		}
		if l.match('<') {
			if l.match('=') {
				return l.makeToken(token.ShlAssign, start)
			}
			return l.makeToken(token.ShiftLeft, start)
		}
		if l.match('=') {
			return l.makeToken(token.LessEqual, start)
		}
		return l.makeToken(token.Less, start)
	case '>':
		l.advance()
		if l.match('>') {
			if l.match('=') {
				return l.makeToken(token.ShrAssign, start)
			}
			return l.makeToken(token.ShiftRight, start)
		}
		if l.match('=') {
			return l.makeToken(token.GreaterEqual, start)
		}
		return l.makeToken(token.Greater, start)
	case '&':
		l.advance()
		if l.match('&') {
			return l.makeToken(token.And, start)
		}
		if l.match('^') {
			if l.match('=') {
				return l.makeToken(token.AndNotAssign, start)
			}
			return l.makeToken(token.AndNot, start)
		}
		if l.match('=') {
			return l.makeToken(token.AndAssign, start)
		}
		return l.makeToken(token.Ampersand, start)
	case '^':
		l.advance()
		if l.match('=') {
			return l.makeToken(token.XorAssign, start)
		}
		return l.makeToken(token.Caret, start)
	case '~':
		l.advance()
		return l.makeToken(token.Tilde, start)
	case '?':
		l.advance()
		if l.match('.') {
			return l.makeToken(token.OptionalDot, start)
		}
		if l.match('?') {
			return l.makeToken(token.Coalesce, start)
		}
		return l.makeToken(token.Question, start)
	case '|':
		l.advance()
		if l.match('|') {
			return l.makeToken(token.Or, start)
		}
		if l.match('=') {
			return l.makeToken(token.OrAssign, start)
		}
		return l.makeToken(token.Pipe, start)
	default:
		l.advance()
	}

	tok := l.makeToken(token.Illegal, start)
	if r == utf8.RuneError && size == 1 || r == 0 {
		return tok // advance already reported the malformed source byte.
	}
	l.diagnostics = append(l.diagnostics, diagnostic.Diagnostic{Message: "unexpected character " + tok.Lexeme, Span: tok.Span})
	return tok
}

func (l *Lexer) scanString(start source.Position, kind token.Kind) token.Token {
	quoteOffset := l.offset
	l.advance()
	terminated := false
	for !l.eof() {
		r, _ := l.peek()
		if r == '"' {
			l.advance()
			terminated = true
			break
		}
		if r == '\n' || r == '\r' {
			break
		}
		if r == '\\' {
			l.advance()
			if !l.eof() {
				if next, _ := l.peek(); next == '\n' || next == '\r' {
					break
				}
				l.advance()
			}
			continue
		}
		l.advance()
	}
	tok := l.makeToken(kind, start)
	if !terminated {
		message := "unterminated string literal"
		if kind == token.Regex {
			message = "unterminated regular expression literal"
		}
		l.diagnostics = append(l.diagnostics, diagnostic.Diagnostic{Message: message, Span: tok.Span})
	} else if kind != token.Regex {
		if _, err := strconv.Unquote(l.input[quoteOffset:l.offset]); err != nil {
			l.diagnostics = append(l.diagnostics, diagnostic.Diagnostic{Message: "invalid string literal escape", Span: tok.Span})
		}
	}
	return tok
}

func (l *Lexer) skipTrivia() *token.Token {
	for !l.eof() {
		r, _ := l.peek()
		if unicode.IsSpace(r) {
			l.advance()
			continue
		}
		if r == '/' && l.peekNext('/') {
			start := l.position()
			for !l.eof() {
				r, _ = l.peek()
				if r == '\n' {
					break
				}
				l.advance()
			}
			comment := l.input[start.Offset:l.offset]
			if l.matchTag != nil && strings.HasPrefix(comment, "//km:") {
				l.targetDirective(comment, start)
				continue
			}
			for _, kind := range []token.Kind{token.WasmImport, token.WasmExport} {
				rest, directive := strings.CutPrefix(comment, string(kind))
				if directive && (rest == "" || rest[0] == ' ' || rest[0] == '\t' || rest[0] == '\r') {
					lineStart := strings.LastIndexByte(l.input[:start.Offset], '\n') + 1
					if strings.TrimSpace(l.input[lineStart:start.Offset]) != "" {
						l.diagnostics = append(l.diagnostics, diagnostic.Diagnostic{Message: string(kind) + " must start on its own line", Span: l.span(start)})
					}
					tok := l.makeToken(kind, start)
					return &tok
				}
			}
			continue
		}
		if r == '/' && l.peekNext('*') {
			start := l.position()
			l.advance()
			l.advance()
			closed := false
			for !l.eof() {
				if r, _ = l.peek(); r == '*' && l.peekNext('/') {
					l.advance()
					l.advance()
					closed = true
					break
				}
				l.advance()
			}
			if !closed {
				l.diagnostics = append(l.diagnostics, diagnostic.Diagnostic{Message: "unterminated block comment", Span: l.span(start)})
			}
			continue
		}
		break
	}
	return nil
}

func (l *Lexer) eof() bool { return l.offset >= len(l.input) }

func (l *Lexer) peek() (rune, int) {
	if l.eof() {
		return 0, 0
	}
	return utf8.DecodeRuneInString(l.input[l.offset:])
}

func (l *Lexer) peekNext(want rune) bool {
	_, size := l.peek()
	if size == 0 || l.offset+size >= len(l.input) {
		return false
	}
	r, _ := utf8.DecodeRuneInString(l.input[l.offset+size:])
	return r == want
}

func (l *Lexer) match(want rune) bool {
	r, _ := l.peek()
	if r != want {
		return false
	}
	l.advance()
	return true
}

func (l *Lexer) advance() {
	r, size := l.peek()
	if size == 0 {
		return
	}
	message := ""
	if r == utf8.RuneError && size == 1 {
		message = "invalid UTF-8 encoding"
	} else if r == 0 {
		message = "NUL character is not allowed in source text; use a string escape"
	}
	if message != "" {
		start := l.position()
		end := start
		end.Offset++
		end.Column++
		l.diagnostics = append(l.diagnostics, diagnostic.Diagnostic{
			Message: message,
			Span:    source.Span{Path: l.path, Start: start, End: end},
		})
	}
	l.offset += size
	if r == '\n' {
		l.line++
		l.column = 1
	} else {
		l.column++
	}
}

func (l *Lexer) position() source.Position {
	return source.Position{Offset: l.offset, Line: l.line, Column: l.column}
}

func (l *Lexer) span(start source.Position) source.Span {
	return source.Span{Path: l.path, Start: start, End: l.position()}
}

func (l *Lexer) makeToken(kind token.Kind, start source.Position) token.Token {
	return token.Token{Kind: kind, Lexeme: l.input[start.Offset:l.offset], Span: l.span(start)}
}

func isIdentifierStart(r rune) bool    { return r == '_' || unicode.IsLetter(r) }
func isIdentifierContinue(r rune) bool { return isIdentifierStart(r) || unicode.IsDigit(r) }

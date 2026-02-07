package lexer

import (
	"fmt"
	"strings"
	"unicode"
)

// Lexer tokenizes shell input
type Lexer struct {
	input   string
	pos     int
	tokens  []Token
}

// New creates a new lexer for the given input
func New(input string) *Lexer {
	return &Lexer{
		input:  input,
		pos:    0,
		tokens: make([]Token, 0),
	}
}

// Tokenize processes the input and returns tokens
func (l *Lexer) Tokenize() ([]Token, error) {
	for l.pos < len(l.input) {
		if err := l.nextToken(); err != nil {
			return nil, err
		}
	}
	l.tokens = append(l.tokens, Token{Type: TOKEN_EOF, Pos: l.pos})
	return l.tokens, nil
}

func (l *Lexer) peek() byte {
	if l.pos >= len(l.input) {
		return 0
	}
	return l.input[l.pos]
}

func (l *Lexer) peekAhead(n int) byte {
	if l.pos+n >= len(l.input) {
		return 0
	}
	return l.input[l.pos+n]
}

func (l *Lexer) advance() byte {
	ch := l.peek()
	l.pos++
	return ch
}

func (l *Lexer) skipWhitespace() {
	for l.pos < len(l.input) {
		ch := l.peek()
		if ch == ' ' || ch == '\t' {
			l.advance()
		} else {
			break
		}
	}
}

func (l *Lexer) nextToken() error {
	l.skipWhitespace()

	if l.pos >= len(l.input) {
		return nil
	}

	startPos := l.pos
	ch := l.peek()

	switch ch {
	case '\n':
		l.advance()
		l.tokens = append(l.tokens, Token{Type: TOKEN_NEWLINE, Value: "\n", Pos: startPos})
		return nil

	case '|':
		l.advance()
		if l.peek() == '|' {
			l.advance()
			l.tokens = append(l.tokens, Token{Type: TOKEN_OR, Value: "||", Pos: startPos})
		} else {
			l.tokens = append(l.tokens, Token{Type: TOKEN_PIPE, Value: "|", Pos: startPos})
		}
		return nil

	case '&':
		l.advance()
		if l.peek() == '&' {
			l.advance()
			l.tokens = append(l.tokens, Token{Type: TOKEN_AND, Value: "&&", Pos: startPos})
		} else if l.peek() == '>' {
			l.advance()
			l.tokens = append(l.tokens, Token{Type: TOKEN_REDIRECT_BOTH, Value: "&>", Pos: startPos, FD: 1})
		} else {
			l.tokens = append(l.tokens, Token{Type: TOKEN_AMP, Value: "&", Pos: startPos})
		}
		return nil

	case ';':
		l.advance()
		l.tokens = append(l.tokens, Token{Type: TOKEN_SEMI, Value: ";", Pos: startPos})
		return nil

	case '(':
		l.advance()
		l.tokens = append(l.tokens, Token{Type: TOKEN_LPAREN, Value: "(", Pos: startPos})
		return nil

	case ')':
		l.advance()
		l.tokens = append(l.tokens, Token{Type: TOKEN_RPAREN, Value: ")", Pos: startPos})
		return nil

	case '>':
		l.advance()
		if l.peek() == '>' {
			l.advance()
			l.tokens = append(l.tokens, Token{Type: TOKEN_REDIRECT_APP, Value: ">>", Pos: startPos, FD: 1})
		} else {
			l.tokens = append(l.tokens, Token{Type: TOKEN_REDIRECT_OUT, Value: ">", Pos: startPos, FD: 1})
		}
		return nil

	case '<':
		l.advance()
		l.tokens = append(l.tokens, Token{Type: TOKEN_REDIRECT_IN, Value: "<", Pos: startPos, FD: 0})
		return nil

	case '2':
		// Check for 2> or 2>> or 2>&1
		if l.peekAhead(1) == '>' {
			l.advance() // consume '2'
			l.advance() // consume '>'
			if l.peek() == '>' {
				l.advance()
				l.tokens = append(l.tokens, Token{Type: TOKEN_REDIRECT_APP, Value: "2>>", Pos: startPos, FD: 2})
			} else if l.peek() == '&' && l.peekAhead(1) == '1' {
				l.advance() // consume '&'
				l.advance() // consume '1'
				l.tokens = append(l.tokens, Token{Type: TOKEN_REDIRECT_BOTH, Value: "2>&1", Pos: startPos, FD: 2})
			} else {
				l.tokens = append(l.tokens, Token{Type: TOKEN_REDIRECT_ERR, Value: "2>", Pos: startPos, FD: 2})
			}
			return nil
		}
		// Otherwise treat as word
		return l.readWord()

	case '1':
		// Check for 1> or 1>>
		if l.peekAhead(1) == '>' {
			l.advance() // consume '1'
			l.advance() // consume '>'
			if l.peek() == '>' {
				l.advance()
				l.tokens = append(l.tokens, Token{Type: TOKEN_REDIRECT_APP, Value: "1>>", Pos: startPos, FD: 1})
			} else {
				l.tokens = append(l.tokens, Token{Type: TOKEN_REDIRECT_OUT, Value: "1>", Pos: startPos, FD: 1})
			}
			return nil
		}
		// Otherwise treat as word
		return l.readWord()

	case '#':
		// Comment - skip to end of line
		for l.pos < len(l.input) && l.peek() != '\n' {
			l.advance()
		}
		return nil

	case '"', '\'', '`':
		return l.readQuotedWord()

	case '$':
		return l.readWord()

	default:
		return l.readWord()
	}
}

func (l *Lexer) readWord() error {
	startPos := l.pos
	var word strings.Builder
	quoted := false

	for l.pos < len(l.input) {
		ch := l.peek()

		// Handle quotes inline (they don't end a word, they start a quoted section)
		if ch == '"' || ch == '\'' {
			// Handle embedded quotes
			quote := l.advance()
			quoted = true
			for l.pos < len(l.input) {
				ch = l.peek()
				if ch == quote {
					l.advance()
					break
				}
				if ch == '\\' && quote == '"' {
					l.advance()
					if l.pos < len(l.input) {
						escaped := l.advance()
						switch escaped {
						case 'n':
							word.WriteByte('\n')
						case 't':
							word.WriteByte('\t')
						case '\\':
							word.WriteByte('\\')
						case '"':
							word.WriteByte('"')
						case '$':
							word.WriteByte('$')
						default:
							word.WriteByte('\\')
							word.WriteByte(escaped)
						}
					}
				} else {
					word.WriteByte(l.advance())
				}
			}
		} else if ch == '\\' {
			// Escape character
			l.advance()
			if l.pos < len(l.input) {
				next := l.peek()
				if next == '\n' {
					// Line continuation - skip newline
					l.advance()
				} else {
					word.WriteByte(l.advance())
				}
			}
		} else if isSpecial(ch) || ch == ' ' || ch == '\t' || ch == '\n' {
			// End of word
			break
		} else {
			word.WriteByte(l.advance())
		}
	}

	if word.Len() > 0 {
		l.tokens = append(l.tokens, Token{
			Type:   TOKEN_WORD,
			Value:  word.String(),
			Pos:    startPos,
			Quoted: quoted,
		})
	}

	return nil
}

func (l *Lexer) readQuotedWord() error {
	startPos := l.pos
	quote := l.advance()
	var word strings.Builder

	for l.pos < len(l.input) {
		ch := l.peek()
		if ch == quote {
			l.advance()
			break
		}

		if ch == '\\' && quote == '"' {
			l.advance()
			if l.pos < len(l.input) {
				escaped := l.advance()
				switch escaped {
				case 'n':
					word.WriteByte('\n')
				case 't':
					word.WriteByte('\t')
				case '\\':
					word.WriteByte('\\')
				case '"':
					word.WriteByte('"')
				case '$':
					word.WriteByte('$')
				case '`':
					word.WriteByte('`')
				default:
					word.WriteByte('\\')
					word.WriteByte(escaped)
				}
			}
		} else {
			word.WriteByte(l.advance())
		}
	}

	l.tokens = append(l.tokens, Token{
		Type:   TOKEN_WORD,
		Value:  word.String(),
		Pos:    startPos,
		Quoted: true,
	})

	return nil
}

func isSpecial(ch byte) bool {
	// These characters end a word (operators and metacharacters)
	// Note: $, ", ', ` are NOT here because they can appear in words
	specials := "|&;<>()#"
	for i := 0; i < len(specials); i++ {
		if ch == specials[i] {
			return true
		}
	}
	return false
}

// ExpandVariables expands environment variables in a string
func ExpandVariables(s string, getenv func(string) string) string {
	var result strings.Builder
	i := 0

	for i < len(s) {
		if s[i] == '$' {
			if i+1 < len(s) {
				if s[i+1] == '{' {
					// ${VAR} form
					end := strings.Index(s[i+2:], "}")
					if end != -1 {
						varName := s[i+2 : i+2+end]
						result.WriteString(getenv(varName))
						i = i + 3 + end
						continue
					}
				} else if s[i+1] == '$' {
					// $$ - PID
					result.WriteString(fmt.Sprintf("%d", getPID()))
					i += 2
					continue
				} else if s[i+1] == '?' {
					// $? - last exit status (handled elsewhere)
					result.WriteString("$?")
					i += 2
					continue
				} else if unicode.IsLetter(rune(s[i+1])) || s[i+1] == '_' {
					// $VAR form
					j := i + 1
					for j < len(s) && (unicode.IsLetter(rune(s[j])) || unicode.IsDigit(rune(s[j])) || s[j] == '_') {
						j++
					}
					varName := s[i+1 : j]
					result.WriteString(getenv(varName))
					i = j
					continue
				}
			}
		}
		result.WriteByte(s[i])
		i++
	}

	return result.String()
}

func getPID() int {
	// We'll use syscall in the actual implementation
	return 0 // Placeholder
}

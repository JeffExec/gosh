// Package lexer provides tokenization for shell commands
package lexer

// TokenType represents the type of a token
type TokenType int

const (
	TOKEN_WORD TokenType = iota
	TOKEN_PIPE           // |
	TOKEN_AND            // &&
	TOKEN_OR             // ||
	TOKEN_SEMI           // ;
	TOKEN_AMP            // & (background)
	TOKEN_REDIRECT_OUT   // >
	TOKEN_REDIRECT_APP   // >>
	TOKEN_REDIRECT_IN    // <
	TOKEN_REDIRECT_ERR   // 2>
	TOKEN_REDIRECT_BOTH  // 2>&1 or &>
	TOKEN_LPAREN         // (
	TOKEN_RPAREN         // )
	TOKEN_NEWLINE
	TOKEN_EOF
)

func (t TokenType) String() string {
	names := []string{
		"WORD", "PIPE", "AND", "OR", "SEMI", "AMP",
		"REDIRECT_OUT", "REDIRECT_APP", "REDIRECT_IN",
		"REDIRECT_ERR", "REDIRECT_BOTH",
		"LPAREN", "RPAREN", "NEWLINE", "EOF",
	}
	if int(t) < len(names) {
		return names[t]
	}
	return "UNKNOWN"
}

// Token represents a lexical token
type Token struct {
	Type    TokenType
	Value   string
	Pos     int
	Quoted  bool // Was this token quoted?
	FD      int  // File descriptor for redirects (default 1 for stdout, 2 for stderr)
}

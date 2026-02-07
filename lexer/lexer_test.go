package lexer

import (
	"testing"
)

func TestTokenizeSimpleCommand(t *testing.T) {
	input := "ls -la"
	lex := New(input)
	tokens, err := lex.Tokenize()

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := []struct {
		typ   TokenType
		value string
	}{
		{TOKEN_WORD, "ls"},
		{TOKEN_WORD, "-la"},
		{TOKEN_EOF, ""},
	}

	if len(tokens) != len(expected) {
		t.Fatalf("expected %d tokens, got %d", len(expected), len(tokens))
	}

	for i, exp := range expected {
		if tokens[i].Type != exp.typ {
			t.Errorf("token %d: expected type %v, got %v", i, exp.typ, tokens[i].Type)
		}
		if tokens[i].Value != exp.value {
			t.Errorf("token %d: expected value %q, got %q", i, exp.value, tokens[i].Value)
		}
	}
}

func TestTokenizePipeline(t *testing.T) {
	input := "cat file.txt | grep foo | wc -l"
	lex := New(input)
	tokens, err := lex.Tokenize()

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := []struct {
		typ   TokenType
		value string
	}{
		{TOKEN_WORD, "cat"},
		{TOKEN_WORD, "file.txt"},
		{TOKEN_PIPE, "|"},
		{TOKEN_WORD, "grep"},
		{TOKEN_WORD, "foo"},
		{TOKEN_PIPE, "|"},
		{TOKEN_WORD, "wc"},
		{TOKEN_WORD, "-l"},
		{TOKEN_EOF, ""},
	}

	if len(tokens) != len(expected) {
		t.Fatalf("expected %d tokens, got %d", len(expected), len(tokens))
	}

	for i, exp := range expected {
		if tokens[i].Type != exp.typ {
			t.Errorf("token %d: expected type %v, got %v", i, exp.typ, tokens[i].Type)
		}
	}
}

func TestTokenizeRedirects(t *testing.T) {
	tests := []struct {
		input    string
		expected []TokenType
	}{
		{"echo hello > file.txt", []TokenType{TOKEN_WORD, TOKEN_WORD, TOKEN_REDIRECT_OUT, TOKEN_WORD, TOKEN_EOF}},
		{"echo hello >> file.txt", []TokenType{TOKEN_WORD, TOKEN_WORD, TOKEN_REDIRECT_APP, TOKEN_WORD, TOKEN_EOF}},
		{"cat < input.txt", []TokenType{TOKEN_WORD, TOKEN_REDIRECT_IN, TOKEN_WORD, TOKEN_EOF}},
		{"cmd 2> error.log", []TokenType{TOKEN_WORD, TOKEN_REDIRECT_ERR, TOKEN_WORD, TOKEN_EOF}},
		{"cmd 2>&1", []TokenType{TOKEN_WORD, TOKEN_REDIRECT_BOTH, TOKEN_EOF}},
		{"cmd &> output.txt", []TokenType{TOKEN_WORD, TOKEN_REDIRECT_BOTH, TOKEN_WORD, TOKEN_EOF}},
	}

	for _, test := range tests {
		lex := New(test.input)
		tokens, err := lex.Tokenize()

		if err != nil {
			t.Fatalf("input %q: unexpected error: %v", test.input, err)
		}

		if len(tokens) != len(test.expected) {
			t.Errorf("input %q: expected %d tokens, got %d", test.input, len(test.expected), len(tokens))
			continue
		}

		for i, expType := range test.expected {
			if tokens[i].Type != expType {
				t.Errorf("input %q, token %d: expected type %v, got %v", test.input, i, expType, tokens[i].Type)
			}
		}
	}
}

func TestTokenizeQuotedStrings(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{`"hello world"`, "hello world"},
		{`'hello world'`, "hello world"},
		{`"hello \"world\""`, `hello "world"`},
		{`"hello\nworld"`, "hello\nworld"},
		{`"hello\tworld"`, "hello\tworld"},
		{`'hello $world'`, "hello $world"}, // Single quotes preserve literal
	}

	for _, test := range tests {
		lex := New(test.input)
		tokens, err := lex.Tokenize()

		if err != nil {
			t.Fatalf("input %q: unexpected error: %v", test.input, err)
		}

		if len(tokens) < 1 {
			t.Fatalf("input %q: expected at least 1 token", test.input)
		}

		if tokens[0].Value != test.expected {
			t.Errorf("input %q: expected value %q, got %q", test.input, test.expected, tokens[0].Value)
		}

		if !tokens[0].Quoted {
			t.Errorf("input %q: expected Quoted=true", test.input)
		}
	}
}

func TestTokenizeOperators(t *testing.T) {
	tests := []struct {
		input    string
		expected []TokenType
	}{
		{"cmd1 && cmd2", []TokenType{TOKEN_WORD, TOKEN_AND, TOKEN_WORD, TOKEN_EOF}},
		{"cmd1 || cmd2", []TokenType{TOKEN_WORD, TOKEN_OR, TOKEN_WORD, TOKEN_EOF}},
		{"cmd1 ; cmd2", []TokenType{TOKEN_WORD, TOKEN_SEMI, TOKEN_WORD, TOKEN_EOF}},
		{"cmd &", []TokenType{TOKEN_WORD, TOKEN_AMP, TOKEN_EOF}},
	}

	for _, test := range tests {
		lex := New(test.input)
		tokens, err := lex.Tokenize()

		if err != nil {
			t.Fatalf("input %q: unexpected error: %v", test.input, err)
		}

		if len(tokens) != len(test.expected) {
			t.Errorf("input %q: expected %d tokens, got %d", test.input, len(test.expected), len(tokens))
			continue
		}

		for i, expType := range test.expected {
			if tokens[i].Type != expType {
				t.Errorf("input %q, token %d: expected type %v, got %v", test.input, i, expType, tokens[i].Type)
			}
		}
	}
}

func TestTokenizeEscapes(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{`hello\ world`, "hello world"},
		{`hello\\world`, `hello\world`},
		{`"hello\\world"`, `hello\world`},
	}

	for _, test := range tests {
		lex := New(test.input)
		tokens, err := lex.Tokenize()

		if err != nil {
			t.Fatalf("input %q: unexpected error: %v", test.input, err)
		}

		if len(tokens) < 1 || tokens[0].Type != TOKEN_WORD {
			t.Fatalf("input %q: expected WORD token", test.input)
		}

		if tokens[0].Value != test.expected {
			t.Errorf("input %q: expected value %q, got %q", test.input, test.expected, tokens[0].Value)
		}
	}
}

func TestTokenizeComment(t *testing.T) {
	input := "ls -la # this is a comment"
	lex := New(input)
	tokens, err := lex.Tokenize()

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should only have ls and -la tokens, comment is ignored
	if len(tokens) != 3 { // ls, -la, EOF
		t.Errorf("expected 3 tokens, got %d", len(tokens))
	}
}

func TestExpandVariables(t *testing.T) {
	getenv := func(name string) string {
		switch name {
		case "HOME":
			return "/home/user"
		case "USER":
			return "testuser"
		case "EMPTY":
			return ""
		default:
			return ""
		}
	}

	tests := []struct {
		input    string
		expected string
	}{
		{"$HOME", "/home/user"},
		{"${HOME}", "/home/user"},
		{"$HOME/bin", "/home/user/bin"},
		{"hello $USER", "hello testuser"},
		{"$UNDEFINED", ""},
		{"${USER}_suffix", "testuser_suffix"},
		{"no vars here", "no vars here"},
	}

	for _, test := range tests {
		result := ExpandVariables(test.input, getenv)
		if result != test.expected {
			t.Errorf("input %q: expected %q, got %q", test.input, test.expected, result)
		}
	}
}

func TestTokenizeMixedQuotes(t *testing.T) {
	input := `echo "hello 'world'" 'foo "bar"'`
	lex := New(input)
	tokens, err := lex.Tokenize()

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(tokens) != 4 { // echo, quoted1, quoted2, EOF
		t.Fatalf("expected 4 tokens, got %d", len(tokens))
	}

	if tokens[1].Value != "hello 'world'" {
		t.Errorf("expected %q, got %q", "hello 'world'", tokens[1].Value)
	}

	if tokens[2].Value != `foo "bar"` {
		t.Errorf("expected %q, got %q", `foo "bar"`, tokens[2].Value)
	}
}

func TestTokenizeEmptyInput(t *testing.T) {
	tests := []string{"", "   ", "\t\t"}

	for _, input := range tests {
		lex := New(input)
		tokens, err := lex.Tokenize()

		if err != nil {
			t.Fatalf("input %q: unexpected error: %v", input, err)
		}

		if len(tokens) != 1 || tokens[0].Type != TOKEN_EOF {
			t.Errorf("input %q: expected only EOF token", input)
		}
	}
}

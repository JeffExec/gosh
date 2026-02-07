package parser

import (
	"fmt"

	"github.com/openclaw/gosh/lexer"
)

// Parser parses tokens into an AST
type Parser struct {
	tokens []lexer.Token
	pos    int
}

// New creates a new parser for the given tokens
func New(tokens []lexer.Token) *Parser {
	return &Parser{
		tokens: tokens,
		pos:    0,
	}
}

// Parse parses the tokens into an AST
func (p *Parser) Parse() (Node, error) {
	return p.parseList()
}

func (p *Parser) peek() lexer.Token {
	if p.pos >= len(p.tokens) {
		return lexer.Token{Type: lexer.TOKEN_EOF}
	}
	return p.tokens[p.pos]
}

func (p *Parser) advance() lexer.Token {
	tok := p.peek()
	p.pos++
	return tok
}

func (p *Parser) skipNewlines() {
	for p.peek().Type == lexer.TOKEN_NEWLINE {
		p.advance()
	}
}

// parseList parses a list of pipelines separated by ; or newlines
func (p *Parser) parseList() (Node, error) {
	p.skipNewlines()

	if p.peek().Type == lexer.TOKEN_EOF {
		return nil, nil
	}

	first, err := p.parseAndOr()
	if err != nil {
		return nil, err
	}

	if first == nil {
		return nil, nil
	}

	list := &List{Pipelines: []Node{first}}

	for {
		tok := p.peek()
		if tok.Type == lexer.TOKEN_SEMI || tok.Type == lexer.TOKEN_NEWLINE {
			p.advance()
			p.skipNewlines()

			if p.peek().Type == lexer.TOKEN_EOF {
				break
			}

			next, err := p.parseAndOr()
			if err != nil {
				return nil, err
			}
			if next != nil {
				list.Pipelines = append(list.Pipelines, next)
			}
		} else {
			break
		}
	}

	if len(list.Pipelines) == 1 {
		return list.Pipelines[0], nil
	}

	return list, nil
}

// parseAndOr parses && and || constructs
func (p *Parser) parseAndOr() (Node, error) {
	left, err := p.parsePipeline()
	if err != nil {
		return nil, err
	}

	for {
		tok := p.peek()
		if tok.Type == lexer.TOKEN_AND {
			p.advance()
			p.skipNewlines()
			right, err := p.parsePipeline()
			if err != nil {
				return nil, err
			}
			left = &AndNode{Left: left, Right: right}
		} else if tok.Type == lexer.TOKEN_OR {
			p.advance()
			p.skipNewlines()
			right, err := p.parsePipeline()
			if err != nil {
				return nil, err
			}
			left = &OrNode{Left: left, Right: right}
		} else {
			break
		}
	}

	return left, nil
}

// parsePipeline parses a pipeline of commands
func (p *Parser) parsePipeline() (Node, error) {
	first, err := p.parseCommand()
	if err != nil {
		return nil, err
	}

	if first == nil {
		return nil, nil
	}

	commands := []*Command{first}

	for p.peek().Type == lexer.TOKEN_PIPE {
		p.advance()
		p.skipNewlines()

		cmd, err := p.parseCommand()
		if err != nil {
			return nil, err
		}
		if cmd == nil {
			return nil, fmt.Errorf("expected command after |")
		}
		commands = append(commands, cmd)
	}

	// Check for background
	background := false
	if p.peek().Type == lexer.TOKEN_AMP {
		p.advance()
		background = true
	}

	if len(commands) == 1 {
		commands[0].Background = background
		return commands[0], nil
	}

	return &Pipeline{Commands: commands, Background: background}, nil
}

// parseCommand parses a single command with its arguments and redirects
func (p *Parser) parseCommand() (*Command, error) {
	cmd := &Command{
		Args:      make([]string, 0),
		Redirects: make([]Redirect, 0),
		Quoted:    make([]bool, 0),
	}

	// Handle subshell - for now skip, we'll handle simple commands
	if p.peek().Type == lexer.TOKEN_LPAREN {
		p.advance()
		// For simplicity, we'll just skip to matching paren
		// A full implementation would recursively parse
		depth := 1
		for depth > 0 && p.peek().Type != lexer.TOKEN_EOF {
			tok := p.advance()
			if tok.Type == lexer.TOKEN_LPAREN {
				depth++
			} else if tok.Type == lexer.TOKEN_RPAREN {
				depth--
			}
		}
		return nil, fmt.Errorf("subshells not fully implemented")
	}

	for {
		tok := p.peek()

		switch tok.Type {
		case lexer.TOKEN_WORD:
			p.advance()
			cmd.Args = append(cmd.Args, tok.Value)
			cmd.Quoted = append(cmd.Quoted, tok.Quoted)

		case lexer.TOKEN_REDIRECT_OUT, lexer.TOKEN_REDIRECT_APP,
			lexer.TOKEN_REDIRECT_IN, lexer.TOKEN_REDIRECT_ERR:
			p.advance()
			// Next token should be the file
			fileTok := p.peek()
			if fileTok.Type != lexer.TOKEN_WORD {
				return nil, fmt.Errorf("expected filename after redirect")
			}
			p.advance()
			cmd.Redirects = append(cmd.Redirects, Redirect{
				Type: tok.Type,
				FD:   tok.FD,
				File: fileTok.Value,
			})

		case lexer.TOKEN_REDIRECT_BOTH:
			p.advance()
			// 2>&1 doesn't need a file, &> does
			if tok.Value == "2>&1" {
				cmd.Redirects = append(cmd.Redirects, Redirect{
					Type: tok.Type,
					FD:   2,
					File: "&1",
				})
			} else {
				// &> file
				fileTok := p.peek()
				if fileTok.Type != lexer.TOKEN_WORD {
					return nil, fmt.Errorf("expected filename after &>")
				}
				p.advance()
				cmd.Redirects = append(cmd.Redirects, Redirect{
					Type: tok.Type,
					FD:   1,
					File: fileTok.Value,
				})
			}

		default:
			// End of command
			if len(cmd.Args) == 0 {
				return nil, nil
			}
			return cmd, nil
		}
	}
}

// ParseLine is a convenience function to parse a line of input
func ParseLine(input string) (Node, error) {
	lex := lexer.New(input)
	tokens, err := lex.Tokenize()
	if err != nil {
		return nil, err
	}

	parser := New(tokens)
	return parser.Parse()
}

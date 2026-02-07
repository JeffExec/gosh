// Package parser provides AST definitions and parsing for shell commands
package parser

import "github.com/openclaw/gosh/lexer"

// NodeType represents the type of AST node
type NodeType int

const (
	NODE_COMMAND NodeType = iota
	NODE_PIPELINE
	NODE_LIST
	NODE_AND
	NODE_OR
	NODE_SUBSHELL
)

// Node is the interface for all AST nodes
type Node interface {
	Type() NodeType
}

// Redirect represents a file redirection
type Redirect struct {
	Type lexer.TokenType
	FD   int    // File descriptor (0=stdin, 1=stdout, 2=stderr)
	File string // Target file or fd
}

// Command represents a simple command with arguments and redirects
type Command struct {
	Args       []string
	Redirects  []Redirect
	Background bool
	Quoted     []bool // Track which args were quoted (prevents globbing)
}

func (c *Command) Type() NodeType { return NODE_COMMAND }

// Pipeline represents a series of commands connected by pipes
type Pipeline struct {
	Commands   []*Command
	Background bool
}

func (p *Pipeline) Type() NodeType { return NODE_PIPELINE }

// List represents a sequence of pipelines separated by ; or newlines
type List struct {
	Pipelines []Node
}

func (l *List) Type() NodeType { return NODE_LIST }

// AndNode represents cmd1 && cmd2
type AndNode struct {
	Left  Node
	Right Node
}

func (a *AndNode) Type() NodeType { return NODE_AND }

// OrNode represents cmd1 || cmd2
type OrNode struct {
	Left  Node
	Right Node
}

func (o *OrNode) Type() NodeType { return NODE_OR }

// Subshell represents ( commands )
type Subshell struct {
	Body       Node
	Background bool
}

func (s *Subshell) Type() NodeType { return NODE_SUBSHELL }

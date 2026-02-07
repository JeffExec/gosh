package parser

import (
	"testing"
)

func TestParseSimpleCommand(t *testing.T) {
	node, err := ParseLine("ls -la /home")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cmd, ok := node.(*Command)
	if !ok {
		t.Fatalf("expected *Command, got %T", node)
	}

	if len(cmd.Args) != 3 {
		t.Errorf("expected 3 args, got %d", len(cmd.Args))
	}

	expected := []string{"ls", "-la", "/home"}
	for i, exp := range expected {
		if cmd.Args[i] != exp {
			t.Errorf("arg %d: expected %q, got %q", i, exp, cmd.Args[i])
		}
	}
}

func TestParsePipeline(t *testing.T) {
	node, err := ParseLine("cat file.txt | grep foo | wc -l")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	pipeline, ok := node.(*Pipeline)
	if !ok {
		t.Fatalf("expected *Pipeline, got %T", node)
	}

	if len(pipeline.Commands) != 3 {
		t.Fatalf("expected 3 commands in pipeline, got %d", len(pipeline.Commands))
	}

	// Check first command
	if pipeline.Commands[0].Args[0] != "cat" {
		t.Errorf("first command should be 'cat', got %q", pipeline.Commands[0].Args[0])
	}

	// Check second command
	if pipeline.Commands[1].Args[0] != "grep" {
		t.Errorf("second command should be 'grep', got %q", pipeline.Commands[1].Args[0])
	}

	// Check third command
	if pipeline.Commands[2].Args[0] != "wc" {
		t.Errorf("third command should be 'wc', got %q", pipeline.Commands[2].Args[0])
	}
}

func TestParseRedirects(t *testing.T) {
	tests := []struct {
		input       string
		numRedirs   int
		description string
	}{
		{"echo hello > out.txt", 1, "stdout redirect"},
		{"echo hello >> out.txt", 1, "stdout append"},
		{"cat < input.txt", 1, "stdin redirect"},
		{"cmd 2> err.log", 1, "stderr redirect"},
		{"cmd > out.txt 2> err.txt", 2, "stdout and stderr"},
		{"cmd > out.txt 2>&1", 2, "stderr to stdout"},
	}

	for _, test := range tests {
		node, err := ParseLine(test.input)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", test.description, err)
		}

		cmd, ok := node.(*Command)
		if !ok {
			t.Fatalf("%s: expected *Command, got %T", test.description, node)
		}

		if len(cmd.Redirects) != test.numRedirs {
			t.Errorf("%s: expected %d redirects, got %d", test.description, test.numRedirs, len(cmd.Redirects))
		}
	}
}

func TestParseBackground(t *testing.T) {
	node, err := ParseLine("sleep 10 &")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cmd, ok := node.(*Command)
	if !ok {
		t.Fatalf("expected *Command, got %T", node)
	}

	if !cmd.Background {
		t.Error("expected background=true")
	}
}

func TestParsePipelineBackground(t *testing.T) {
	node, err := ParseLine("cat file | grep foo &")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	pipeline, ok := node.(*Pipeline)
	if !ok {
		t.Fatalf("expected *Pipeline, got %T", node)
	}

	if !pipeline.Background {
		t.Error("expected background=true for pipeline")
	}
}

func TestParseAndOr(t *testing.T) {
	tests := []struct {
		input    string
		nodeType NodeType
	}{
		{"cmd1 && cmd2", NODE_AND},
		{"cmd1 || cmd2", NODE_OR},
	}

	for _, test := range tests {
		node, err := ParseLine(test.input)
		if err != nil {
			t.Fatalf("input %q: unexpected error: %v", test.input, err)
		}

		if node.Type() != test.nodeType {
			t.Errorf("input %q: expected node type %v, got %v", test.input, test.nodeType, node.Type())
		}
	}
}

func TestParseChainedAndOr(t *testing.T) {
	node, err := ParseLine("cmd1 && cmd2 && cmd3")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should be left-associative: ((cmd1 && cmd2) && cmd3)
	and1, ok := node.(*AndNode)
	if !ok {
		t.Fatalf("expected *AndNode, got %T", node)
	}

	and2, ok := and1.Left.(*AndNode)
	if !ok {
		t.Fatalf("expected left to be *AndNode, got %T", and1.Left)
	}

	cmd1, ok := and2.Left.(*Command)
	if !ok {
		t.Fatalf("expected *Command for cmd1, got %T", and2.Left)
	}
	if cmd1.Args[0] != "cmd1" {
		t.Errorf("expected 'cmd1', got %q", cmd1.Args[0])
	}
}

func TestParseList(t *testing.T) {
	node, err := ParseLine("cmd1 ; cmd2 ; cmd3")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	list, ok := node.(*List)
	if !ok {
		t.Fatalf("expected *List, got %T", node)
	}

	if len(list.Pipelines) != 3 {
		t.Errorf("expected 3 items in list, got %d", len(list.Pipelines))
	}
}

func TestParseQuotedArgs(t *testing.T) {
	node, err := ParseLine(`echo "hello world" 'foo bar'`)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cmd, ok := node.(*Command)
	if !ok {
		t.Fatalf("expected *Command, got %T", node)
	}

	if len(cmd.Args) != 3 {
		t.Fatalf("expected 3 args, got %d", len(cmd.Args))
	}

	if cmd.Args[1] != "hello world" {
		t.Errorf("expected 'hello world', got %q", cmd.Args[1])
	}

	if cmd.Args[2] != "foo bar" {
		t.Errorf("expected 'foo bar', got %q", cmd.Args[2])
	}

	// Check quoted flags
	if len(cmd.Quoted) < 3 {
		t.Fatal("Quoted slice too short")
	}
	if !cmd.Quoted[1] {
		t.Error("arg 1 should be marked as quoted")
	}
	if !cmd.Quoted[2] {
		t.Error("arg 2 should be marked as quoted")
	}
}

func TestParseEmptyInput(t *testing.T) {
	tests := []string{"", "   ", "\t\n"}

	for _, input := range tests {
		node, err := ParseLine(input)
		if err != nil {
			t.Fatalf("input %q: unexpected error: %v", input, err)
		}

		if node != nil {
			t.Errorf("input %q: expected nil node, got %T", input, node)
		}
	}
}

func TestParseComplexCommand(t *testing.T) {
	// A realistic complex command
	input := `cat /etc/passwd | grep "root" | cut -d: -f1 > users.txt 2>&1 &`

	node, err := ParseLine(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	pipeline, ok := node.(*Pipeline)
	if !ok {
		t.Fatalf("expected *Pipeline, got %T", node)
	}

	if len(pipeline.Commands) != 3 {
		t.Errorf("expected 3 commands, got %d", len(pipeline.Commands))
	}

	if !pipeline.Background {
		t.Error("expected background=true")
	}

	// Check last command has redirects
	lastCmd := pipeline.Commands[2]
	if len(lastCmd.Redirects) != 2 {
		t.Errorf("expected 2 redirects on last command, got %d", len(lastCmd.Redirects))
	}
}

func TestParseRedirectWithFD(t *testing.T) {
	node, err := ParseLine("cmd 2>> error.log")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cmd, ok := node.(*Command)
	if !ok {
		t.Fatalf("expected *Command, got %T", node)
	}

	if len(cmd.Redirects) != 1 {
		t.Fatalf("expected 1 redirect, got %d", len(cmd.Redirects))
	}

	if cmd.Redirects[0].FD != 2 {
		t.Errorf("expected FD=2, got %d", cmd.Redirects[0].FD)
	}

	if cmd.Redirects[0].File != "error.log" {
		t.Errorf("expected file='error.log', got %q", cmd.Redirects[0].File)
	}
}

package executor

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openclaw/gosh/builtins"
	"github.com/openclaw/gosh/jobs"
	"github.com/openclaw/gosh/parser"
)

func setupExecutor() *Executor {
	env := builtins.NewEnvironment()
	jobMgr := jobs.NewJobManager()
	return NewExecutor(env, jobMgr)
}

func TestExecuteSimpleCommand(t *testing.T) {
	e := setupExecutor()

	node, _ := parser.ParseLine("true")
	status := e.Execute(node)

	if status != 0 {
		t.Errorf("expected status 0, got %d", status)
	}
}

func TestExecuteBuiltinEcho(t *testing.T) {
	e := setupExecutor()

	// Capture output
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	node, _ := parser.ParseLine("echo hello world")
	e.Execute(node)

	w.Close()
	os.Stdout = oldStdout

	buf := make([]byte, 256)
	n, _ := r.Read(buf)
	output := strings.TrimSpace(string(buf[:n]))

	if output != "hello world" {
		t.Errorf("expected 'hello world', got %q", output)
	}
}

func TestExecuteBuiltinPwd(t *testing.T) {
	e := setupExecutor()

	// Get current directory
	expected, _ := os.Getwd()

	// Capture output
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	node, _ := parser.ParseLine("pwd")
	e.Execute(node)

	w.Close()
	os.Stdout = oldStdout

	buf := make([]byte, 1024)
	n, _ := r.Read(buf)
	output := strings.TrimSpace(string(buf[:n]))

	if output != expected {
		t.Errorf("expected %q, got %q", expected, output)
	}
}

func TestExecuteBuiltinCd(t *testing.T) {
	e := setupExecutor()

	// Save current directory
	original, _ := os.Getwd()
	defer os.Chdir(original)

	// Change to temp directory
	tmpDir := os.TempDir()
	node, _ := parser.ParseLine("cd " + tmpDir)
	status := e.Execute(node)

	if status != 0 {
		t.Errorf("cd should return 0, got %d", status)
	}

	current, _ := os.Getwd()
	// Resolve symlinks for comparison (important on macOS where /tmp -> /private/tmp)
	tmpResolved, _ := filepath.EvalSymlinks(tmpDir)
	currentResolved, _ := filepath.EvalSymlinks(current)

	if currentResolved != tmpResolved {
		t.Errorf("expected directory %q, got %q", tmpResolved, currentResolved)
	}
}

func TestExecuteExternalCommand(t *testing.T) {
	// Check if 'echo' exists
	_, err := exec.LookPath("echo")
	if err != nil {
		t.Skip("echo not found in PATH")
	}

	e := setupExecutor()

	// Use /bin/echo to ensure we're testing external commands
	node, _ := parser.ParseLine("/bin/echo test")
	if node == nil {
		t.Skip("could not parse command")
	}

	// Just check it doesn't error
	status := e.Execute(node)
	if status != 0 {
		t.Errorf("expected status 0, got %d", status)
	}
}

func TestExecuteVariableExpansion(t *testing.T) {
	e := setupExecutor()
	e.Env.Set("TEST_VAR", "hello")

	// Capture output
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	node, _ := parser.ParseLine("echo $TEST_VAR")
	e.Execute(node)

	w.Close()
	os.Stdout = oldStdout

	buf := make([]byte, 256)
	n, _ := r.Read(buf)
	output := strings.TrimSpace(string(buf[:n]))

	if output != "hello" {
		t.Errorf("expected 'hello', got %q", output)
	}
}

func TestExecuteVariableAssignment(t *testing.T) {
	e := setupExecutor()

	node, _ := parser.ParseLine("FOO=bar")
	e.Execute(node)

	if e.Env.Get("FOO") != "bar" {
		t.Errorf("expected FOO=bar, got FOO=%s", e.Env.Get("FOO"))
	}
}

func TestExecuteAndOperator(t *testing.T) {
	e := setupExecutor()

	// true && echo success
	node, _ := parser.ParseLine("true && true")
	status := e.Execute(node)
	if status != 0 {
		t.Errorf("true && true should return 0, got %d", status)
	}

	// false && echo failure (should not execute second)
	node, _ = parser.ParseLine("false && true")
	status = e.Execute(node)
	if status == 0 {
		t.Errorf("false && true should return non-zero, got %d", status)
	}
}

func TestExecuteOrOperator(t *testing.T) {
	e := setupExecutor()

	// false || true (should execute second)
	node, _ := parser.ParseLine("false || true")
	status := e.Execute(node)
	if status != 0 {
		t.Errorf("false || true should return 0, got %d", status)
	}

	// true || false (should not execute second)
	node, _ = parser.ParseLine("true || false")
	status = e.Execute(node)
	if status != 0 {
		t.Errorf("true || false should return 0, got %d", status)
	}
}

func TestExecuteList(t *testing.T) {
	e := setupExecutor()

	node, _ := parser.ParseLine("true ; false ; true")
	status := e.Execute(node)

	// Should return status of last command (true = 0)
	if status != 0 {
		t.Errorf("expected status 0, got %d", status)
	}
}

func TestExecuteRedirectOutput(t *testing.T) {
	e := setupExecutor()

	// Create temp file
	tmpFile := filepath.Join(os.TempDir(), "gosh_test_output.txt")
	defer os.Remove(tmpFile)

	node, _ := parser.ParseLine("echo hello > " + tmpFile)
	status := e.Execute(node)

	if status != 0 {
		t.Errorf("expected status 0, got %d", status)
	}

	// Check file contents
	content, err := os.ReadFile(tmpFile)
	if err != nil {
		t.Fatalf("could not read output file: %v", err)
	}

	if strings.TrimSpace(string(content)) != "hello" {
		t.Errorf("expected 'hello', got %q", string(content))
	}
}

func TestExecuteRedirectAppend(t *testing.T) {
	e := setupExecutor()

	tmpFile := filepath.Join(os.TempDir(), "gosh_test_append.txt")
	defer os.Remove(tmpFile)

	// Write first line
	node, _ := parser.ParseLine("echo line1 > " + tmpFile)
	e.Execute(node)

	// Append second line
	node, _ = parser.ParseLine("echo line2 >> " + tmpFile)
	e.Execute(node)

	content, err := os.ReadFile(tmpFile)
	if err != nil {
		t.Fatalf("could not read output file: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(content)), "\n")
	if len(lines) != 2 {
		t.Errorf("expected 2 lines, got %d", len(lines))
	}
}

func TestExecuteRedirectInput(t *testing.T) {
	e := setupExecutor()

	// Create input file
	tmpFile := filepath.Join(os.TempDir(), "gosh_test_input.txt")
	os.WriteFile(tmpFile, []byte("test input\n"), 0644)
	defer os.Remove(tmpFile)

	// Check if cat exists
	_, err := exec.LookPath("cat")
	if err != nil {
		t.Skip("cat not found in PATH")
	}

	// Capture output
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	node, _ := parser.ParseLine("cat < " + tmpFile)
	e.Execute(node)

	w.Close()
	os.Stdout = oldStdout

	buf := make([]byte, 256)
	n, _ := r.Read(buf)
	output := strings.TrimSpace(string(buf[:n]))

	if output != "test input" {
		t.Errorf("expected 'test input', got %q", output)
	}
}

func TestExecuteLastStatus(t *testing.T) {
	e := setupExecutor()

	node, _ := parser.ParseLine("false")
	e.Execute(node)

	if e.Env.LastStatus == 0 {
		t.Error("LastStatus should be non-zero after false")
	}

	node, _ = parser.ParseLine("true")
	e.Execute(node)

	if e.Env.LastStatus != 0 {
		t.Errorf("LastStatus should be 0 after true, got %d", e.Env.LastStatus)
	}
}

func TestExecuteCommandNotFound(t *testing.T) {
	e := setupExecutor()

	node, _ := parser.ParseLine("nonexistent_command_12345")
	status := e.Execute(node)

	if status != 127 {
		t.Errorf("expected status 127 for command not found, got %d", status)
	}
}

func TestExecuteExport(t *testing.T) {
	e := setupExecutor()

	node, _ := parser.ParseLine("export TEST_EXPORT=value123")
	e.Execute(node)

	if e.Env.Get("TEST_EXPORT") != "value123" {
		t.Error("export should set variable value")
	}

	// Clean up
	os.Unsetenv("TEST_EXPORT")
}

func TestExecuteHistory(t *testing.T) {
	e := setupExecutor()

	// Add some history
	e.Env.AddHistory("ls -la")
	e.Env.AddHistory("cd /tmp")
	e.Env.AddHistory("echo hello")

	if len(e.Env.History) != 3 {
		t.Errorf("expected 3 history entries, got %d", len(e.Env.History))
	}
}

func TestExpandArgsGlobbing(t *testing.T) {
	e := setupExecutor()

	// Create temp directory with files
	tmpDir, _ := os.MkdirTemp("", "gosh_test")
	defer os.RemoveAll(tmpDir)

	os.WriteFile(filepath.Join(tmpDir, "file1.txt"), []byte(""), 0644)
	os.WriteFile(filepath.Join(tmpDir, "file2.txt"), []byte(""), 0644)
	os.WriteFile(filepath.Join(tmpDir, "other.log"), []byte(""), 0644)

	// Test globbing
	pattern := filepath.Join(tmpDir, "*.txt")
	args := e.expandArgs([]string{pattern}, []bool{false})

	if len(args) != 2 {
		t.Errorf("expected 2 matches, got %d: %v", len(args), args)
	}
}

func TestExpandArgsNoGlobForQuoted(t *testing.T) {
	e := setupExecutor()

	// Create temp directory with files
	tmpDir, _ := os.MkdirTemp("", "gosh_test")
	defer os.RemoveAll(tmpDir)

	os.WriteFile(filepath.Join(tmpDir, "file1.txt"), []byte(""), 0644)

	// Quoted argument should not glob
	pattern := filepath.Join(tmpDir, "*.txt")
	args := e.expandArgs([]string{pattern}, []bool{true})

	if len(args) != 1 {
		t.Errorf("quoted args should not glob, got %d results", len(args))
	}
}

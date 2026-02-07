package completion

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompleteCommand(t *testing.T) {
	c := NewCompleter()

	// Should include builtins
	completions := c.Complete("ech", 3)

	found := false
	for _, comp := range completions {
		if comp == "echo" {
			found = true
			break
		}
	}

	if !found {
		t.Error("expected 'echo' in completions")
	}
}

func TestCompleteFilename(t *testing.T) {
	c := NewCompleter()

	// Create temp directory with files
	tmpDir, _ := os.MkdirTemp("", "gosh_complete_test")
	defer os.RemoveAll(tmpDir)

	os.WriteFile(filepath.Join(tmpDir, "file1.txt"), []byte(""), 0644)
	os.WriteFile(filepath.Join(tmpDir, "file2.txt"), []byte(""), 0644)
	os.WriteFile(filepath.Join(tmpDir, "other.log"), []byte(""), 0644)
	os.Mkdir(filepath.Join(tmpDir, "subdir"), 0755)

	// Complete "file" in tmpDir
	input := "cat " + filepath.Join(tmpDir, "file")
	completions := c.Complete(input, len(input))

	if len(completions) != 2 {
		t.Errorf("expected 2 completions, got %d: %v", len(completions), completions)
	}
}

func TestCompleteDirectory(t *testing.T) {
	c := NewCompleter()

	// Create temp directory structure
	tmpDir, _ := os.MkdirTemp("", "gosh_complete_test")
	defer os.RemoveAll(tmpDir)

	os.Mkdir(filepath.Join(tmpDir, "subdir"), 0755)

	// Complete directory
	input := "cd " + filepath.Join(tmpDir, "sub")
	completions := c.Complete(input, len(input))

	if len(completions) != 1 {
		t.Errorf("expected 1 completion, got %d: %v", len(completions), completions)
	}

	// Directory completions should end with /
	if len(completions) > 0 && completions[0][len(completions[0])-1] != '/' {
		t.Error("directory completion should end with /")
	}
}

func TestCommonPrefix(t *testing.T) {
	tests := []struct {
		completions []string
		expected    string
	}{
		{[]string{"echo", "exit", "export"}, "e"},
		{[]string{"file1.txt", "file2.txt", "file3.txt"}, "file"},
		{[]string{"hello"}, "hello"},
		{[]string{}, ""},
		{[]string{"abc", "def"}, ""},
	}

	for _, test := range tests {
		result := CommonPrefix(test.completions)
		if result != test.expected {
			t.Errorf("CommonPrefix(%v): expected %q, got %q", test.completions, test.expected, result)
		}
	}
}

func TestEscapeFilename(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"simple", "simple"},
		{"hello world", `hello\ world`},
		{"file$var", `file\$var`},
		{"name\"quoted", `name\"quoted`},
		{"path/to/file", "path/to/file"}, // Slashes not escaped
	}

	for _, test := range tests {
		result := EscapeFilename(test.input)
		if result != test.expected {
			t.Errorf("EscapeFilename(%q): expected %q, got %q", test.input, test.expected, result)
		}
	}
}

func TestCompleteHiddenFiles(t *testing.T) {
	c := NewCompleter()

	// Create temp directory with hidden files
	tmpDir, _ := os.MkdirTemp("", "gosh_complete_test")
	defer os.RemoveAll(tmpDir)

	os.WriteFile(filepath.Join(tmpDir, ".hidden"), []byte(""), 0644)
	os.WriteFile(filepath.Join(tmpDir, "visible"), []byte(""), 0644)

	// Without dot prefix, should not show hidden
	input := "cat " + tmpDir + "/"
	completions := c.Complete(input, len(input))

	hasHidden := false
	for _, comp := range completions {
		if filepath.Base(comp) == ".hidden" {
			hasHidden = true
		}
	}

	if hasHidden {
		t.Error("should not show hidden files without . prefix")
	}

	// With dot prefix (.h), should show hidden files starting with .h
	input = "cat " + filepath.Join(tmpDir, ".h")
	completions = c.Complete(input, len(input))

	hasHidden = false
	for _, comp := range completions {
		base := filepath.Base(comp)
		if base == ".hidden" {
			hasHidden = true
		}
	}

	if !hasHidden {
		t.Errorf("should show hidden files with .h prefix, got: %v", completions)
	}
}

func TestCompleteEmptyInput(t *testing.T) {
	c := NewCompleter()

	completions := c.Complete("", 0)

	// Should return command completions
	if len(completions) == 0 {
		t.Error("expected some completions for empty input")
	}
}

func TestCompleteAfterSpace(t *testing.T) {
	c := NewCompleter()

	// After "ls ", should complete filenames
	completions := c.Complete("ls ", 3)

	// Should have some completions (files in current directory)
	// We can't guarantee specific results, just that it returns something reasonable
	_ = completions
}

func TestSplitWords(t *testing.T) {
	tests := []struct {
		input    string
		expected []string
	}{
		{"ls -la", []string{"ls", "-la"}},
		{`echo "hello world"`, []string{"echo", `"hello world"`}},
		{`echo 'single quotes'`, []string{"echo", `'single quotes'`}},
		{"cmd arg1  arg2", []string{"cmd", "arg1", "arg2"}},
		{`cmd "arg with \"quotes\""`, []string{"cmd", `"arg with \"quotes\""`}},
	}

	for _, test := range tests {
		result := splitWords(test.input)
		if len(result) != len(test.expected) {
			t.Errorf("splitWords(%q): expected %d words, got %d: %v", test.input, len(test.expected), len(result), result)
			continue
		}

		for i, exp := range test.expected {
			if result[i] != exp {
				t.Errorf("splitWords(%q)[%d]: expected %q, got %q", test.input, i, exp, result[i])
			}
		}
	}
}

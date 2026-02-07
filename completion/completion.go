// Package completion provides tab completion functionality
package completion

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/openclaw/gosh/builtins"
)

// Completer handles tab completion
type Completer struct {
	pathDirs []string
}

// NewCompleter creates a new completer
func NewCompleter() *Completer {
	pathEnv := os.Getenv("PATH")
	paths := strings.Split(pathEnv, ":")

	return &Completer{
		pathDirs: paths,
	}
}

// Complete returns completions for the given line and cursor position
func (c *Completer) Complete(line string, pos int) []string {
	// Get the word being completed
	line = line[:pos]
	words := splitWords(line)

	if len(words) == 0 {
		return c.completeCommand("")
	}

	// Check if we're at the start of a new word (after space)
	if len(line) > 0 && line[len(line)-1] == ' ' {
		// Starting a new argument - complete filenames
		return c.completeFilename("")
	}

	currentWord := words[len(words)-1]

	if len(words) == 1 {
		// Completing command name
		return c.completeCommand(currentWord)
	}

	// Completing an argument - use filename completion
	return c.completeFilename(currentWord)
}

func splitWords(line string) []string {
	words := make([]string, 0)
	var current strings.Builder
	inQuote := byte(0)

	for i := 0; i < len(line); i++ {
		ch := line[i]

		if inQuote != 0 {
			if ch == inQuote {
				inQuote = 0
			}
			current.WriteByte(ch)
		} else if ch == '"' || ch == '\'' {
			inQuote = ch
			current.WriteByte(ch)
		} else if ch == ' ' || ch == '\t' {
			if current.Len() > 0 {
				words = append(words, current.String())
				current.Reset()
			}
		} else if ch == '\\' && i+1 < len(line) {
			current.WriteByte(ch)
			i++
			current.WriteByte(line[i])
		} else {
			current.WriteByte(ch)
		}
	}

	if current.Len() > 0 {
		words = append(words, current.String())
	}

	return words
}

func (c *Completer) completeCommand(prefix string) []string {
	completions := make([]string, 0)
	seen := make(map[string]bool)

	// Complete builtins
	for name := range builtins.Builtins {
		if strings.HasPrefix(name, prefix) && !seen[name] {
			completions = append(completions, name)
			seen[name] = true
		}
	}

	// If prefix contains /, complete as filename
	if strings.Contains(prefix, "/") {
		return c.completeFilename(prefix)
	}

	// Complete from PATH
	for _, dir := range c.pathDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}

		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, prefix) && !seen[name] {
				// Check if executable
				path := filepath.Join(dir, name)
				info, err := os.Stat(path)
				if err != nil {
					continue
				}
				if info.Mode()&0111 != 0 {
					completions = append(completions, name)
					seen[name] = true
				}
			}
		}
	}

	sort.Strings(completions)
	return completions
}

func (c *Completer) completeFilename(prefix string) []string {
	completions := make([]string, 0)

	// Handle ~ expansion
	if strings.HasPrefix(prefix, "~") {
		home := os.Getenv("HOME")
		if prefix == "~" {
			prefix = home
		} else if strings.HasPrefix(prefix, "~/") {
			prefix = home + prefix[1:]
		}
	}

	// Get directory and file prefix
	dir := filepath.Dir(prefix)
	filePrefix := filepath.Base(prefix)

	if prefix == "" {
		dir = "."
		filePrefix = ""
	} else if strings.HasSuffix(prefix, "/") {
		dir = prefix
		filePrefix = ""
	}

	// Special case for root
	if dir == "" {
		dir = "/"
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return completions
	}

	for _, entry := range entries {
		name := entry.Name()

		// Skip hidden files unless prefix starts with .
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(filePrefix, ".") {
			continue
		}

		if strings.HasPrefix(name, filePrefix) {
			var completion string
			if dir == "." {
				completion = name
			} else if dir == "/" {
				completion = "/" + name
			} else {
				completion = filepath.Join(dir, name)
			}

			// Add / suffix for directories
			if entry.IsDir() {
				completion += "/"
			}

			completions = append(completions, completion)
		}
	}

	sort.Strings(completions)
	return completions
}

// CommonPrefix returns the longest common prefix of the completions
func CommonPrefix(completions []string) string {
	if len(completions) == 0 {
		return ""
	}
	if len(completions) == 1 {
		return completions[0]
	}

	prefix := completions[0]
	for _, s := range completions[1:] {
		for len(prefix) > 0 && !strings.HasPrefix(s, prefix) {
			prefix = prefix[:len(prefix)-1]
		}
	}

	return prefix
}

// EscapeFilename escapes special characters in a filename for shell use
func EscapeFilename(name string) string {
	var result strings.Builder

	for _, ch := range name {
		switch ch {
		case ' ', '\\', '"', '\'', '`', '$', '!', '&', '|', ';', '<', '>', '(', ')', '[', ']', '{', '}', '*', '?', '#':
			result.WriteByte('\\')
			result.WriteRune(ch)
		default:
			result.WriteRune(ch)
		}
	}

	return result.String()
}

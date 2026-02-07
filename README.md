# gosh - Go Shell 🐚

A Unix shell implementation written from scratch in Go. This is an educational project demonstrating process management, signal handling, file descriptors, and parsing.

## Features

### Core Shell Features
- **REPL** — Interactive read-eval-print loop with colored prompt
- **Parsing** — Full tokenizer with quotes, escapes, and operators
- **Execution** — Fork/exec model for running external commands
- **Environment** — Variable expansion, PATH lookup, export

### Built-in Commands
| Command | Description |
|---------|-------------|
| `cd [dir]` | Change directory (`cd -` returns to previous) |
| `pwd` | Print working directory |
| `echo [-n] [-e] [args]` | Print arguments |
| `exit [n]` | Exit shell with status code |
| `export VAR=val` | Export variable to child processes |
| `unset VAR` | Remove environment variable |
| `history [n]` | Show command history |
| `jobs` | List background jobs |
| `fg [%n]` | Bring job to foreground |
| `bg [%n]` | Continue job in background |
| `alias name=value` | Define command alias |
| `type cmd` | Show command type |
| `true` / `false` | Return success/failure |

### Pipes & Redirects
```bash
# Pipelines
cat file.txt | grep pattern | wc -l

# Output redirection
echo "hello" > output.txt      # Overwrite
echo "world" >> output.txt     # Append

# Input redirection
sort < unsorted.txt

# Error redirection
command 2> errors.log          # Redirect stderr
command 2>&1                   # Stderr to stdout
command &> all.log             # Both to file
```

### Job Control
```bash
sleep 100 &                    # Run in background
jobs                           # List jobs
fg %1                          # Bring job 1 to foreground
bg %1                          # Continue job 1 in background
# Ctrl+C                       # Interrupt foreground job
# Ctrl+Z                       # Suspend foreground job
```

### Conditionals
```bash
make && ./run                  # Run ./run only if make succeeds
make || echo "Build failed"   # Echo only if make fails
cmd1 ; cmd2 ; cmd3            # Run commands sequentially
```

### Variable Expansion
```bash
echo $HOME                     # Simple expansion
echo ${USER}_config            # Braced expansion
echo "Hello, $USER"            # In double quotes
echo 'Literal $USER'           # Single quotes preserve literal
echo $?                        # Last exit status
echo $$                        # Shell PID
```

### Globbing (Wildcards)
```bash
ls *.txt                       # All .txt files
ls file?.log                   # file1.log, fileA.log, etc.
ls [abc]*.sh                   # Starting with a, b, or c
ls "*.txt"                     # Quoted = literal (no glob)
```

### Quoting & Escaping
```bash
echo "hello world"             # Spaces preserved
echo 'single $quotes'          # Literal dollar sign
echo "tab\there"               # Escape sequences in double quotes
echo hello\ world              # Escaped space
```

## Installation

### From Source
```bash
git clone https://github.com/openclaw/gosh.git
cd gosh
go build -o gosh .
```

### Install to PATH
```bash
go install github.com/openclaw/gosh@latest
```

## Usage

### Interactive Mode
```bash
./gosh
```

### Execute Command
```bash
./gosh -c "echo hello world"
```

### Execute Script
```bash
./gosh script.sh
./gosh script.sh arg1 arg2
```

### Options
```
  -c string    Execute commands from string
  --version    Show version information
  --help       Show help message
```

## Customization

### Custom Prompt
Set `PS1` to customize your prompt:
```bash
export PS1="\u@\h:\w\$ "
```

Supported escape sequences:
| Sequence | Description |
|----------|-------------|
| `\u` | Username |
| `\h` | Hostname (short) |
| `\H` | Hostname (full) |
| `\w` | Working directory |
| `\W` | Working directory (basename) |
| `\$` | `#` for root, `$` otherwise |
| `\n` | Newline |
| `\e` | Escape character |

## Project Structure

```
gosh/
├── main.go              # Entry point
├── lexer/
│   ├── token.go         # Token definitions
│   ├── lexer.go         # Tokenization
│   └── lexer_test.go    # Lexer tests
├── parser/
│   ├── ast.go           # AST node definitions
│   ├── parser.go        # Parser implementation
│   └── parser_test.go   # Parser tests
├── executor/
│   ├── executor.go      # Command execution
│   └── executor_test.go # Executor tests
├── builtins/
│   └── builtins.go      # Built-in commands
├── jobs/
│   └── jobs.go          # Job control
├── completion/
│   └── completion.go    # Tab completion
└── shell/
    └── shell.go         # Main REPL
```

## Running Tests

```bash
go test ./...

# With verbose output
go test -v ./...

# Specific package
go test -v ./lexer
go test -v ./parser
go test -v ./executor
```

## Architecture

### Lexer
The lexer (tokenizer) breaks input into tokens:
- Words (commands, arguments)
- Operators (`|`, `&&`, `||`, `;`, `&`)
- Redirects (`>`, `>>`, `<`, `2>`, `2>&1`)
- Handles quoted strings and escape sequences

### Parser
The parser builds an AST (Abstract Syntax Tree):
- `Command` — Simple command with args and redirects
- `Pipeline` — Commands connected by pipes
- `List` — Commands separated by `;`
- `AndNode` / `OrNode` — Conditional execution

### Executor
The executor walks the AST and runs commands:
- Builtins run in the shell process
- External commands fork/exec
- Sets up pipes and file redirects
- Manages job control

### Signal Handling
- `SIGINT` (Ctrl+C) — Interrupt foreground process
- `SIGTSTP` (Ctrl+Z) — Suspend foreground process
- `SIGCHLD` — Detect child process state changes

## Comparison with Bash

| Feature | gosh | bash |
|---------|------|------|
| Basic commands | ✅ | ✅ |
| Pipes | ✅ | ✅ |
| Redirects | ✅ | ✅ |
| Variables | ✅ | ✅ |
| Job control | ✅ | ✅ |
| Globbing | ✅ | ✅ |
| Functions | ❌ | ✅ |
| Arrays | ❌ | ✅ |
| Brace expansion | ❌ | ✅ |
| Process substitution | ❌ | ✅ |
| Arithmetic | ❌ | ✅ |

## Learning Points

This project teaches:
1. **Process Management** — `fork()`, `exec()`, `wait()`
2. **Signal Handling** — `SIGINT`, `SIGTSTP`, `SIGCHLD`
3. **File Descriptors** — Pipes, redirects, `dup2()`
4. **Parsing** — Lexer/tokenizer, recursive descent parser
5. **Job Control** — Process groups, foreground/background

## Contributing

1. Fork the repository
2. Create a feature branch
3. Write tests for new features
4. Submit a pull request

## License

MIT License - see LICENSE file for details.

## Acknowledgments

- Inspired by [Writing a Shell in C](https://brennan.io/2015/01/16/write-a-shell-in-c/)
- Unix shell design from "Advanced Programming in the UNIX Environment"
- Go idioms from the Go standard library

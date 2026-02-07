// gosh - Go Shell
// A Unix shell implementation in Go
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/openclaw/gosh/shell"
)

var (
	version = "0.1.0"
)

func main() {
	// Parse flags
	cmdFlag := flag.String("c", "", "Execute command string")
	versionFlag := flag.Bool("version", false, "Show version")
	helpFlag := flag.Bool("help", false, "Show help")

	flag.Parse()

	if *helpFlag {
		printUsage()
		os.Exit(0)
	}

	if *versionFlag {
		fmt.Printf("gosh version %s\n", version)
		os.Exit(0)
	}

	sh := shell.New()

	// Execute command string with -c
	if *cmdFlag != "" {
		status := sh.RunCommand(*cmdFlag)
		os.Exit(status)
	}

	// Execute script file
	if flag.NArg() > 0 {
		filename := flag.Arg(0)
		
		// Set positional parameters
		if flag.NArg() > 1 {
			for i, arg := range flag.Args()[1:] {
				sh.Env.Set(fmt.Sprintf("%d", i+1), arg)
			}
		}
		sh.Env.Set("0", filename)
		
		status := sh.RunFile(filename)
		os.Exit(status)
	}

	// Interactive mode
	sh.Run()
}

func printUsage() {
	fmt.Println(`gosh - Go Shell

Usage:
  gosh [options] [script [arguments]]

Options:
  -c string    Execute commands from string
  --version    Show version information
  --help       Show this help message

Interactive Mode:
  When run without arguments, gosh starts an interactive shell.

Builtins:
  cd [dir]     Change directory (cd - returns to previous)
  pwd          Print working directory
  echo [args]  Print arguments (-n: no newline, -e: interpret escapes)
  exit [n]     Exit shell with status n (default 0)
  export       Export variables to child processes
  unset        Remove environment variables
  history      Show command history
  jobs         List background jobs
  fg [%n]      Bring job to foreground
  bg [%n]      Continue job in background
  alias        Define or display aliases
  type         Show command type (builtin, alias, or external)
  true         Return success (exit 0)
  false        Return failure (exit 1)
  source/.     Execute commands from file in current shell

Features:
  - Command pipelines: cmd1 | cmd2 | cmd3
  - Redirections: >, >>, <, 2>, 2>&1, &>
  - Background execution: command &
  - Conditionals: cmd1 && cmd2, cmd1 || cmd2
  - Variable expansion: $VAR, ${VAR}
  - Globbing: *, ?, [abc]
  - Quoting: "double quotes", 'single quotes'
  - Escape sequences: \n, \t, \\
  - Command history with up/down arrows
  - Tab completion for commands and files

Environment Variables:
  PS1          Custom prompt string (supports \u, \h, \w, \$)
  HOME         Home directory
  PATH         Command search path
  PWD          Current working directory
  OLDPWD       Previous working directory

Examples:
  gosh                    Start interactive shell
  gosh script.sh          Execute script
  gosh -c 'echo hello'    Execute command string
  ls -la | grep foo       Pipeline example
  echo hello > file.txt   Redirect output
  sleep 10 &              Background job

For more information, see: https://github.com/openclaw/gosh`)
}

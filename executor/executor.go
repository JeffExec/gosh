// Package executor handles command execution
package executor

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/openclaw/gosh/builtins"
	"github.com/openclaw/gosh/jobs"
	"github.com/openclaw/gosh/lexer"
	"github.com/openclaw/gosh/parser"
)

// Executor executes parsed commands
type Executor struct {
	Env    *builtins.Environment
	JobMgr *jobs.JobManager
}

// NewExecutor creates a new executor
func NewExecutor(env *builtins.Environment, jobMgr *jobs.JobManager) *Executor {
	return &Executor{
		Env:    env,
		JobMgr: jobMgr,
	}
}

// Execute executes an AST node and returns the exit status
func (e *Executor) Execute(node parser.Node) int {
	if node == nil {
		return 0
	}

	switch n := node.(type) {
	case *parser.Command:
		return e.executeCommand(n)
	case *parser.Pipeline:
		return e.executePipeline(n)
	case *parser.List:
		return e.executeList(n)
	case *parser.AndNode:
		return e.executeAnd(n)
	case *parser.OrNode:
		return e.executeOr(n)
	default:
		fmt.Fprintf(os.Stderr, "unknown node type: %T\n", node)
		return 1
	}
}

func (e *Executor) executeCommand(cmd *parser.Command) int {
	if len(cmd.Args) == 0 {
		return 0
	}

	// Expand variables and globs
	args := e.expandArgs(cmd.Args, cmd.Quoted)

	if len(args) == 0 {
		return 0
	}

	// Check for variable assignment
	if strings.Contains(args[0], "=") && !strings.HasPrefix(args[0], "=") {
		return e.handleAssignment(args)
	}

	// Check for alias
	if alias, ok := builtins.GetAlias(args[0]); ok {
		// Expand alias and re-parse
		newLine := alias + " " + strings.Join(args[1:], " ")
		newNode, err := parser.ParseLine(newLine)
		if err == nil && newNode != nil {
			return e.Execute(newNode)
		}
	}

	// Check for builtin
	if builtin, ok := builtins.Builtins[args[0]]; ok {
		// Handle builtins with redirects
		oldStdout := os.Stdout
		oldStderr := os.Stderr
		oldStdin := os.Stdin

		if len(cmd.Redirects) > 0 {
			if err := e.setupRedirects(cmd.Redirects); err != nil {
				fmt.Fprintf(os.Stderr, "%v\n", err)
				return 1
			}
		}

		status := builtin(args, e.Env, e.JobMgr)

		os.Stdout = oldStdout
		os.Stderr = oldStderr
		os.Stdin = oldStdin

		e.Env.LastStatus = status
		return status
	}

	// External command
	return e.executeExternal(args, cmd.Redirects, cmd.Background)
}

func (e *Executor) expandArgs(args []string, quoted []bool) []string {
	result := make([]string, 0, len(args))

	for i, arg := range args {
		// Expand variables
		expanded := e.expandVariables(arg)

		// Check if this arg was quoted
		isQuoted := i < len(quoted) && quoted[i]

		// Expand globs (but not for quoted strings)
		if !isQuoted && containsGlob(expanded) {
			matches, err := filepath.Glob(expanded)
			if err == nil && len(matches) > 0 {
				result = append(result, matches...)
				continue
			}
		}

		result = append(result, expanded)
	}

	return result
}

func (e *Executor) expandVariables(s string) string {
	return lexer.ExpandVariables(s, func(name string) string {
		if name == "?" {
			return fmt.Sprintf("%d", e.Env.LastStatus)
		}
		if name == "$" {
			return fmt.Sprintf("%d", os.Getpid())
		}
		return e.Env.Get(name)
	})
}

func containsGlob(s string) bool {
	return strings.ContainsAny(s, "*?[")
}

func (e *Executor) handleAssignment(args []string) int {
	for _, arg := range args {
		if !strings.Contains(arg, "=") {
			break
		}
		parts := strings.SplitN(arg, "=", 2)
		e.Env.Set(parts[0], parts[1])
	}
	return 0
}

func (e *Executor) executeExternal(args []string, redirects []parser.Redirect, background bool) int {
	// Find the command in PATH
	cmdPath := e.findCommand(args[0])
	if cmdPath == "" {
		fmt.Fprintf(os.Stderr, "%s: command not found\n", args[0])
		return 127
	}

	cmd := exec.Command(cmdPath, args[1:]...)
	cmd.Env = e.Env.GetExported()

	// Setup standard I/O
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	// Apply redirects
	var files []*os.File
	for _, redir := range redirects {
		file, target, err := e.openRedirect(redir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			for _, f := range files {
				f.Close()
			}
			return 1
		}

		if file != nil {
			files = append(files, file)
		}

		switch target {
		case 0:
			cmd.Stdin = file
		case 1:
			cmd.Stdout = file
		case 2:
			cmd.Stderr = file
		case -1: // 2>&1
			cmd.Stderr = cmd.Stdout
		}
	}

	// Setup process group for job control
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}

	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", args[0], err)
		for _, f := range files {
			f.Close()
		}
		return 126
	}

	if background {
		jobID := e.JobMgr.Add(cmd.Process.Pid, cmd.Process.Pid, strings.Join(args, " "), cmd.Process)
		fmt.Printf("[%d] %d\n", jobID, cmd.Process.Pid)
		return 0
	}

	// Wait for foreground process
	err := cmd.Wait()

	// Close redirect files
	for _, f := range files {
		f.Close()
	}

	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			status := exitError.ExitCode()
			e.Env.LastStatus = status
			return status
		}
		return 1
	}

	e.Env.LastStatus = 0
	return 0
}

func (e *Executor) findCommand(name string) string {
	// If it contains a /, treat as path
	if strings.Contains(name, "/") {
		if info, err := os.Stat(name); err == nil && !info.IsDir() {
			return name
		}
		return ""
	}

	// Search PATH
	pathEnv := e.Env.Get("PATH")
	paths := strings.Split(pathEnv, ":")

	for _, dir := range paths {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			if info.Mode()&0111 != 0 {
				return path
			}
		}
	}

	return ""
}

func (e *Executor) openRedirect(redir parser.Redirect) (*os.File, int, error) {
	switch redir.Type {
	case lexer.TOKEN_REDIRECT_OUT:
		file, err := os.OpenFile(redir.File, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
		if err != nil {
			return nil, 0, fmt.Errorf("cannot open %s: %v", redir.File, err)
		}
		return file, redir.FD, nil

	case lexer.TOKEN_REDIRECT_APP:
		file, err := os.OpenFile(redir.File, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0644)
		if err != nil {
			return nil, 0, fmt.Errorf("cannot open %s: %v", redir.File, err)
		}
		return file, redir.FD, nil

	case lexer.TOKEN_REDIRECT_IN:
		file, err := os.Open(redir.File)
		if err != nil {
			return nil, 0, fmt.Errorf("cannot open %s: %v", redir.File, err)
		}
		return file, 0, nil

	case lexer.TOKEN_REDIRECT_ERR:
		file, err := os.OpenFile(redir.File, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
		if err != nil {
			return nil, 0, fmt.Errorf("cannot open %s: %v", redir.File, err)
		}
		return file, 2, nil

	case lexer.TOKEN_REDIRECT_BOTH:
		if redir.File == "&1" {
			// 2>&1 - redirect stderr to stdout
			return nil, -1, nil
		}
		// &> file - redirect both stdout and stderr
		file, err := os.OpenFile(redir.File, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
		if err != nil {
			return nil, 0, fmt.Errorf("cannot open %s: %v", redir.File, err)
		}
		return file, 1, nil

	default:
		return nil, 0, fmt.Errorf("unknown redirect type")
	}
}

func (e *Executor) setupRedirects(redirects []parser.Redirect) error {
	for _, redir := range redirects {
		switch redir.Type {
		case lexer.TOKEN_REDIRECT_OUT, lexer.TOKEN_REDIRECT_APP:
			flags := os.O_WRONLY | os.O_CREATE
			if redir.Type == lexer.TOKEN_REDIRECT_APP {
				flags |= os.O_APPEND
			} else {
				flags |= os.O_TRUNC
			}
			file, err := os.OpenFile(redir.File, flags, 0644)
			if err != nil {
				return fmt.Errorf("cannot open %s: %v", redir.File, err)
			}
			if redir.FD == 1 {
				os.Stdout = file
			} else if redir.FD == 2 {
				os.Stderr = file
			}

		case lexer.TOKEN_REDIRECT_IN:
			file, err := os.Open(redir.File)
			if err != nil {
				return fmt.Errorf("cannot open %s: %v", redir.File, err)
			}
			os.Stdin = file

		case lexer.TOKEN_REDIRECT_BOTH:
			if redir.File == "&1" {
				os.Stderr = os.Stdout
			}
		}
	}
	return nil
}

func (e *Executor) executePipeline(pipeline *parser.Pipeline) int {
	if len(pipeline.Commands) == 0 {
		return 0
	}

	if len(pipeline.Commands) == 1 {
		pipeline.Commands[0].Background = pipeline.Background
		return e.executeCommand(pipeline.Commands[0])
	}

	// Create pipes
	numPipes := len(pipeline.Commands) - 1
	pipes := make([][2]int, numPipes)

	for i := 0; i < numPipes; i++ {
		if err := syscall.Pipe(pipes[i][:]); err != nil {
			fmt.Fprintf(os.Stderr, "pipe: %v\n", err)
			return 1
		}
	}

	// Start all commands
	var processes []*os.Process

	for i, cmd := range pipeline.Commands {
		args := e.expandArgs(cmd.Args, cmd.Quoted)
		if len(args) == 0 {
			continue
		}

		// Check for builtin - builtins in pipeline need special handling
		// For simplicity, we'll just run them externally or skip
		cmdPath := e.findCommand(args[0])
		if cmdPath == "" {
			if !builtins.IsBuiltin(args[0]) {
				fmt.Fprintf(os.Stderr, "%s: command not found\n", args[0])
				continue
			}
			// Skip builtins in pipeline for now (complex to handle)
			continue
		}

		execCmd := exec.Command(cmdPath, args[1:]...)
		execCmd.Env = e.Env.GetExported()

		// Setup pipes
		if i > 0 {
			execCmd.Stdin = os.NewFile(uintptr(pipes[i-1][0]), "pipe")
		} else {
			execCmd.Stdin = os.Stdin
		}

		if i < numPipes {
			execCmd.Stdout = os.NewFile(uintptr(pipes[i][1]), "pipe")
		} else {
			execCmd.Stdout = os.Stdout
		}

		execCmd.Stderr = os.Stderr

		// Apply additional redirects
		for _, redir := range cmd.Redirects {
			file, target, err := e.openRedirect(redir)
			if err != nil {
				fmt.Fprintf(os.Stderr, "%v\n", err)
				continue
			}
			switch target {
			case 0:
				if file != nil {
					execCmd.Stdin = file
				}
			case 1:
				if file != nil {
					execCmd.Stdout = file
				}
			case 2:
				if file != nil {
					execCmd.Stderr = file
				}
			case -1:
				execCmd.Stderr = execCmd.Stdout
			}
		}

		execCmd.SysProcAttr = &syscall.SysProcAttr{
			Setpgid: true,
		}

		if err := execCmd.Start(); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", args[0], err)
			continue
		}

		processes = append(processes, execCmd.Process)
	}

	// Close pipe ends in parent
	for i := 0; i < numPipes; i++ {
		syscall.Close(pipes[i][0])
		syscall.Close(pipes[i][1])
	}

	if pipeline.Background {
		cmdStr := ""
		for i, cmd := range pipeline.Commands {
			if i > 0 {
				cmdStr += " | "
			}
			cmdStr += strings.Join(cmd.Args, " ")
		}
		if len(processes) > 0 {
			jobID := e.JobMgr.Add(processes[len(processes)-1].Pid,
				processes[0].Pid, cmdStr, processes[len(processes)-1])
			fmt.Printf("[%d] %d\n", jobID, processes[len(processes)-1].Pid)
		}
		return 0
	}

	// Wait for all processes
	var lastStatus int
	for _, proc := range processes {
		state, err := proc.Wait()
		if err == nil {
			lastStatus = state.ExitCode()
		}
	}

	e.Env.LastStatus = lastStatus
	return lastStatus
}

func (e *Executor) executeList(list *parser.List) int {
	var status int
	for _, node := range list.Pipelines {
		status = e.Execute(node)
	}
	return status
}

func (e *Executor) executeAnd(and *parser.AndNode) int {
	leftStatus := e.Execute(and.Left)
	if leftStatus != 0 {
		return leftStatus
	}
	return e.Execute(and.Right)
}

func (e *Executor) executeOr(or *parser.OrNode) int {
	leftStatus := e.Execute(or.Left)
	if leftStatus == 0 {
		return leftStatus
	}
	return e.Execute(or.Right)
}

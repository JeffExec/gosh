// Package shell provides the main shell REPL
package shell

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/openclaw/gosh/builtins"
	"github.com/openclaw/gosh/completion"
	"github.com/openclaw/gosh/executor"
	"github.com/openclaw/gosh/jobs"
	"github.com/openclaw/gosh/parser"
)

// Shell represents the main shell instance
type Shell struct {
	Env       *builtins.Environment
	JobMgr    *jobs.JobManager
	Executor  *executor.Executor
	Completer *completion.Completer

	interactive bool
	running     bool

	// Line editing state
	line     []byte
	cursor   int
	histIdx  int
	tempLine string
}

// New creates a new shell instance
func New() *Shell {
	env := builtins.NewEnvironment()
	jobMgr := jobs.NewJobManager()

	shell := &Shell{
		Env:         env,
		JobMgr:      jobMgr,
		Executor:    executor.NewExecutor(env, jobMgr),
		Completer:   completion.NewCompleter(),
		interactive: true,
		running:     true,
	}

	// Set shell-specific variables
	env.Set("SHELL", os.Args[0])
	if pwd, err := os.Getwd(); err == nil {
		env.Set("PWD", pwd)
	}

	return shell
}

// Run starts the shell REPL
func (s *Shell) Run() {
	s.setupSignals()
	s.loadHistory()
	s.runREPL()
	s.saveHistory()
}

// RunCommand executes a single command string
func (s *Shell) RunCommand(cmdStr string) int {
	return s.executeLine(cmdStr)
}

// RunFile executes commands from a file
func (s *Shell) RunFile(filename string) int {
	file, err := os.Open(filename)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", filename, err)
		return 1
	}
	defer file.Close()

	s.interactive = false
	return s.runFromReader(file)
}

func (s *Shell) runREPL() {
	reader := bufio.NewReader(os.Stdin)

	for s.running {
		// Check for completed background jobs
		s.checkJobs()

		// Display prompt
		prompt := s.getPrompt()
		fmt.Print(prompt)

		// Read line
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				fmt.Println()
				break
			}
			continue
		}

		line = strings.TrimSuffix(line, "\n")
		if line == "" {
			continue
		}

		// Add to history
		s.Env.AddHistory(line)

		// Execute
		s.executeLine(line)
	}
}

func (s *Shell) runFromReader(r io.Reader) int {
	scanner := bufio.NewScanner(r)
	var lastStatus int

	for scanner.Scan() {
		line := scanner.Text()
		line = strings.TrimSpace(line)

		// Skip empty lines and comments
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		lastStatus = s.executeLine(line)
	}

	return lastStatus
}

func (s *Shell) executeLine(line string) int {
	// Handle multi-line (line continuation)
	for strings.HasSuffix(line, "\\") {
		line = strings.TrimSuffix(line, "\\")
		if s.interactive {
			fmt.Print("> ")
			reader := bufio.NewReader(os.Stdin)
			cont, err := reader.ReadString('\n')
			if err != nil {
				break
			}
			line += strings.TrimSuffix(cont, "\n")
		} else {
			break
		}
	}

	// Parse
	node, err := parser.ParseLine(line)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gosh: %v\n", err)
		return 1
	}

	if node == nil {
		return 0
	}

	// Execute
	return s.Executor.Execute(node)
}

func (s *Shell) getPrompt() string {
	// Check for custom prompt
	ps1 := s.Env.Get("PS1")
	if ps1 != "" {
		return s.expandPrompt(ps1)
	}

	// Default prompt
	user := s.Env.Get("USER")
	if user == "" {
		user = "user"
	}

	hostname, _ := os.Hostname()
	if idx := strings.Index(hostname, "."); idx != -1 {
		hostname = hostname[:idx]
	}
	if hostname == "" {
		hostname = "gosh"
	}

	pwd, _ := os.Getwd()
	home := s.Env.Get("HOME")
	if home != "" && strings.HasPrefix(pwd, home) {
		pwd = "~" + pwd[len(home):]
	}

	// Color codes
	green := "\033[32m"
	blue := "\033[34m"
	reset := "\033[0m"

	symbol := "$"
	if os.Getuid() == 0 {
		symbol = "#"
	}

	return fmt.Sprintf("%s%s@%s%s:%s%s%s %s ", green, user, hostname, reset, blue, pwd, reset, symbol)
}

func (s *Shell) expandPrompt(ps1 string) string {
	var result strings.Builder
	i := 0

	for i < len(ps1) {
		if ps1[i] == '\\' && i+1 < len(ps1) {
			switch ps1[i+1] {
			case 'u':
				result.WriteString(s.Env.Get("USER"))
			case 'h':
				hostname, _ := os.Hostname()
				if idx := strings.Index(hostname, "."); idx != -1 {
					hostname = hostname[:idx]
				}
				result.WriteString(hostname)
			case 'H':
				hostname, _ := os.Hostname()
				result.WriteString(hostname)
			case 'w':
				pwd, _ := os.Getwd()
				home := s.Env.Get("HOME")
				if home != "" && strings.HasPrefix(pwd, home) {
					pwd = "~" + pwd[len(home):]
				}
				result.WriteString(pwd)
			case 'W':
				pwd, _ := os.Getwd()
				home := s.Env.Get("HOME")
				if pwd == home {
					result.WriteString("~")
				} else {
					parts := strings.Split(pwd, "/")
					result.WriteString(parts[len(parts)-1])
				}
			case '$':
				if os.Getuid() == 0 {
					result.WriteByte('#')
				} else {
					result.WriteByte('$')
				}
			case 'n':
				result.WriteByte('\n')
			case '[':
				result.WriteString("\001")
			case ']':
				result.WriteString("\002")
			case 'e':
				result.WriteByte('\033')
			case '0', '1', '2', '3':
				// Octal escape
				if i+3 < len(ps1) {
					octal := ps1[i+1 : i+4]
					var val byte
					fmt.Sscanf(octal, "%o", &val)
					result.WriteByte(val)
					i += 3
					continue
				}
				result.WriteByte(ps1[i+1])
			default:
				result.WriteByte(ps1[i+1])
			}
			i += 2
		} else {
			result.WriteByte(ps1[i])
			i++
		}
	}

	return result.String()
}

func (s *Shell) setupSignals() {
	// Handle SIGINT (Ctrl+C)
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTSTP, syscall.SIGCHLD)

	go func() {
		for sig := range sigChan {
			switch sig {
			case syscall.SIGINT:
				// Just print a new prompt
				if s.interactive {
					fmt.Println()
				}
			case syscall.SIGTSTP:
				// Ignore in shell, it's for foreground processes
			case syscall.SIGCHLD:
				// Check for job status changes
				s.checkJobs()
			}
		}
	}()

	// Ignore certain signals
	signal.Ignore(syscall.SIGQUIT)
	signal.Ignore(syscall.SIGTERM)
}

func (s *Shell) checkJobs() {
	changed := s.JobMgr.CheckJobs()
	for _, job := range changed {
		switch job.State {
		case jobs.Done:
			fmt.Printf("[%d]+  Done\t\t\t%s\n", job.ID, job.Command)
		case jobs.Stopped:
			fmt.Printf("[%d]+  Stopped\t\t\t%s\n", job.ID, job.Command)
		}
	}

	// Clean up done jobs
	s.JobMgr.CleanupDone()
}

func (s *Shell) loadHistory() {
	file, err := os.Open(s.Env.HistoryFile)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		s.Env.History = append(s.Env.History, scanner.Text())
	}
}

func (s *Shell) saveHistory() {
	if !s.interactive {
		return
	}

	file, err := os.OpenFile(s.Env.HistoryFile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return
	}
	defer file.Close()

	// Save last 1000 entries
	start := 0
	if len(s.Env.History) > 1000 {
		start = len(s.Env.History) - 1000
	}

	for i := start; i < len(s.Env.History); i++ {
		fmt.Fprintln(file, s.Env.History[i])
	}
}

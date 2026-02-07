// Package builtins provides built-in shell commands
package builtins

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/openclaw/gosh/jobs"
)

// Builtin represents a built-in command
type Builtin func(args []string, env *Environment, jobMgr *jobs.JobManager) int

// Environment holds shell environment state
type Environment struct {
	Vars        map[string]string
	ExportedVars map[string]bool
	LastStatus  int
	History     []string
	HistoryFile string
}

// NewEnvironment creates a new environment with system env vars
func NewEnvironment() *Environment {
	env := &Environment{
		Vars:        make(map[string]string),
		ExportedVars: make(map[string]bool),
		History:     make([]string, 0),
		HistoryFile: os.Getenv("HOME") + "/.gosh_history",
	}

	// Import system environment
	for _, e := range os.Environ() {
		parts := strings.SplitN(e, "=", 2)
		if len(parts) == 2 {
			env.Vars[parts[0]] = parts[1]
			env.ExportedVars[parts[0]] = true
		}
	}

	return env
}

// Get returns an environment variable
func (e *Environment) Get(name string) string {
	if val, ok := e.Vars[name]; ok {
		return val
	}
	return os.Getenv(name)
}

// Set sets an environment variable
func (e *Environment) Set(name, value string) {
	e.Vars[name] = value
	// If exported, update OS environment
	if e.ExportedVars[name] {
		os.Setenv(name, value)
	}
}

// Export exports a variable to child processes
func (e *Environment) Export(name string) {
	e.ExportedVars[name] = true
	if val, ok := e.Vars[name]; ok {
		os.Setenv(name, val)
	}
}

// Unset removes an environment variable
func (e *Environment) Unset(name string) {
	delete(e.Vars, name)
	delete(e.ExportedVars, name)
	os.Unsetenv(name)
}

// GetExported returns all exported variables for child processes
func (e *Environment) GetExported() []string {
	result := make([]string, 0, len(e.ExportedVars))
	for name := range e.ExportedVars {
		if val, ok := e.Vars[name]; ok {
			result = append(result, name+"="+val)
		}
	}
	return result
}

// AddHistory adds a command to history
func (e *Environment) AddHistory(cmd string) {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return
	}
	// Don't add duplicates of the last command
	if len(e.History) > 0 && e.History[len(e.History)-1] == cmd {
		return
	}
	e.History = append(e.History, cmd)
}

// Builtins is a map of built-in command names to their implementations
var Builtins = map[string]Builtin{
	"cd":      builtinCd,
	"pwd":     builtinPwd,
	"echo":    builtinEcho,
	"exit":    builtinExit,
	"export":  builtinExport,
	"unset":   builtinUnset,
	"history": builtinHistory,
	"jobs":    builtinJobs,
	"fg":      builtinFg,
	"bg":      builtinBg,
	"source":  builtinSource,
	".":       builtinSource,
	"set":     builtinSet,
	"true":    builtinTrue,
	"false":   builtinFalse,
	"type":    builtinType,
	"alias":   builtinAlias,
}

func builtinCd(args []string, env *Environment, _ *jobs.JobManager) int {
	var dir string

	if len(args) < 2 {
		dir = env.Get("HOME")
		if dir == "" {
			fmt.Fprintln(os.Stderr, "cd: HOME not set")
			return 1
		}
	} else if args[1] == "-" {
		dir = env.Get("OLDPWD")
		if dir == "" {
			fmt.Fprintln(os.Stderr, "cd: OLDPWD not set")
			return 1
		}
		fmt.Println(dir)
	} else if args[1] == "~" || strings.HasPrefix(args[1], "~/") {
		home := env.Get("HOME")
		if args[1] == "~" {
			dir = home
		} else {
			dir = home + args[1][1:]
		}
	} else {
		dir = args[1]
	}

	oldpwd, _ := os.Getwd()

	if err := os.Chdir(dir); err != nil {
		fmt.Fprintf(os.Stderr, "cd: %s: %v\n", dir, err)
		return 1
	}

	env.Set("OLDPWD", oldpwd)
	newpwd, _ := os.Getwd()
	env.Set("PWD", newpwd)

	return 0
}

func builtinPwd(args []string, _ *Environment, _ *jobs.JobManager) int {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "pwd: %v\n", err)
		return 1
	}
	fmt.Println(dir)
	return 0
}

func builtinEcho(args []string, env *Environment, _ *jobs.JobManager) int {
	newline := true
	escape := false
	startIdx := 1

	// Parse flags
	for i := 1; i < len(args); i++ {
		if args[i] == "-n" {
			newline = false
			startIdx = i + 1
		} else if args[i] == "-e" {
			escape = true
			startIdx = i + 1
		} else if args[i] == "-E" {
			escape = false
			startIdx = i + 1
		} else if args[i] == "--" {
			startIdx = i + 1
			break
		} else if !strings.HasPrefix(args[i], "-") {
			break
		}
	}

	output := strings.Join(args[startIdx:], " ")

	if escape {
		output = interpretEscapes(output)
	}

	if newline {
		fmt.Println(output)
	} else {
		fmt.Print(output)
	}

	return 0
}

func interpretEscapes(s string) string {
	var result strings.Builder
	i := 0

	for i < len(s) {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 'n':
				result.WriteByte('\n')
				i += 2
			case 't':
				result.WriteByte('\t')
				i += 2
			case 'r':
				result.WriteByte('\r')
				i += 2
			case '\\':
				result.WriteByte('\\')
				i += 2
			case 'a':
				result.WriteByte('\a')
				i += 2
			case 'b':
				result.WriteByte('\b')
				i += 2
			case 'e':
				result.WriteByte('\033')
				i += 2
			case 'f':
				result.WriteByte('\f')
				i += 2
			case 'v':
				result.WriteByte('\v')
				i += 2
			default:
				result.WriteByte(s[i])
				i++
			}
		} else {
			result.WriteByte(s[i])
			i++
		}
	}

	return result.String()
}

func builtinExit(args []string, _ *Environment, _ *jobs.JobManager) int {
	code := 0
	if len(args) > 1 {
		var err error
		code, err = strconv.Atoi(args[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "exit: %s: numeric argument required\n", args[1])
			code = 2
		}
	}
	os.Exit(code)
	return code
}

func builtinExport(args []string, env *Environment, _ *jobs.JobManager) int {
	if len(args) < 2 {
		// List all exported variables
		for name := range env.ExportedVars {
			if val, ok := env.Vars[name]; ok {
				fmt.Printf("export %s=\"%s\"\n", name, val)
			}
		}
		return 0
	}

	for _, arg := range args[1:] {
		if strings.Contains(arg, "=") {
			parts := strings.SplitN(arg, "=", 2)
			env.Set(parts[0], parts[1])
			env.Export(parts[0])
		} else {
			env.Export(arg)
		}
	}

	return 0
}

func builtinUnset(args []string, env *Environment, _ *jobs.JobManager) int {
	for _, arg := range args[1:] {
		env.Unset(arg)
	}
	return 0
}

func builtinHistory(args []string, env *Environment, _ *jobs.JobManager) int {
	// Parse options
	showNumbers := true
	count := -1

	for i := 1; i < len(args); i++ {
		if args[i] == "-c" {
			env.History = make([]string, 0)
			return 0
		}
		if n, err := strconv.Atoi(args[i]); err == nil {
			count = n
		}
	}

	history := env.History
	start := 0
	if count > 0 && count < len(history) {
		start = len(history) - count
	}

	for i := start; i < len(history); i++ {
		if showNumbers {
			fmt.Printf("%5d  %s\n", i+1, history[i])
		} else {
			fmt.Println(history[i])
		}
	}

	return 0
}

func builtinJobs(args []string, _ *Environment, jobMgr *jobs.JobManager) int {
	jobList := jobMgr.List()

	if len(jobList) == 0 {
		return 0
	}

	current := jobMgr.Current()
	prev := jobMgr.Previous()

	for _, job := range jobList {
		marker := " "
		if current != nil && job.ID == current.ID {
			marker = "+"
		} else if prev != nil && job.ID == prev.ID {
			marker = "-"
		}

		fmt.Printf("[%d]%s  %s\t\t%s\n", job.ID, marker, job.State, job.Command)
	}

	return 0
}

func builtinFg(args []string, env *Environment, jobMgr *jobs.JobManager) int {
	var job *jobs.Job

	if len(args) < 2 {
		job = jobMgr.Current()
	} else {
		// Parse job spec
		spec := args[1]
		if strings.HasPrefix(spec, "%") {
			spec = spec[1:]
		}
		id, err := strconv.Atoi(spec)
		if err != nil {
			fmt.Fprintf(os.Stderr, "fg: %s: no such job\n", args[1])
			return 1
		}
		job = jobMgr.Get(id)
	}

	if job == nil {
		fmt.Fprintln(os.Stderr, "fg: no current job")
		return 1
	}

	fmt.Println(job.Command)

	if err := jobMgr.Continue(job.ID, true); err != nil {
		fmt.Fprintf(os.Stderr, "fg: %v\n", err)
		return 1
	}

	// Wait for the job
	exitCode, err := jobMgr.WaitForJob(job.ID)
	if err != nil {
		return 1
	}

	jobMgr.Remove(job.ID)
	env.LastStatus = exitCode

	return exitCode
}

func builtinBg(args []string, _ *Environment, jobMgr *jobs.JobManager) int {
	var job *jobs.Job

	if len(args) < 2 {
		job = jobMgr.Current()
	} else {
		spec := args[1]
		if strings.HasPrefix(spec, "%") {
			spec = spec[1:]
		}
		id, err := strconv.Atoi(spec)
		if err != nil {
			fmt.Fprintf(os.Stderr, "bg: %s: no such job\n", args[1])
			return 1
		}
		job = jobMgr.Get(id)
	}

	if job == nil {
		fmt.Fprintln(os.Stderr, "bg: no current job")
		return 1
	}

	if job.State != jobs.Stopped {
		fmt.Fprintf(os.Stderr, "bg: job %d is not stopped\n", job.ID)
		return 1
	}

	fmt.Printf("[%d]+ %s &\n", job.ID, job.Command)

	if err := jobMgr.Continue(job.ID, false); err != nil {
		fmt.Fprintf(os.Stderr, "bg: %v\n", err)
		return 1
	}

	return 0
}

func builtinSource(args []string, _ *Environment, _ *jobs.JobManager) int {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "source: filename argument required")
		return 1
	}

	// Source will be handled by the shell's main loop
	// For now, just indicate success
	return 0
}

func builtinSet(args []string, env *Environment, _ *jobs.JobManager) int {
	if len(args) < 2 {
		// Print all variables
		for name, val := range env.Vars {
			fmt.Printf("%s=%s\n", name, val)
		}
		return 0
	}

	// Handle set options (simplified)
	for _, arg := range args[1:] {
		if strings.Contains(arg, "=") {
			parts := strings.SplitN(arg, "=", 2)
			env.Set(parts[0], parts[1])
		}
	}

	return 0
}

func builtinTrue(_ []string, _ *Environment, _ *jobs.JobManager) int {
	return 0
}

func builtinFalse(_ []string, _ *Environment, _ *jobs.JobManager) int {
	return 1
}

func builtinType(args []string, env *Environment, _ *jobs.JobManager) int {
	if len(args) < 2 {
		return 0
	}

	builtinNames := map[string]bool{
		"cd": true, "pwd": true, "echo": true, "exit": true,
		"export": true, "unset": true, "history": true, "jobs": true,
		"fg": true, "bg": true, "source": true, ".": true,
		"set": true, "true": true, "false": true, "type": true, "alias": true,
	}

	for _, name := range args[1:] {
		if builtinNames[name] {
			fmt.Printf("%s is a shell builtin\n", name)
		} else if path := findInPath(name, env.Get("PATH")); path != "" {
			fmt.Printf("%s is %s\n", name, path)
		} else {
			fmt.Printf("-bash: type: %s: not found\n", name)
			return 1
		}
	}

	return 0
}

func findInPath(name, pathEnv string) string {
	if strings.Contains(name, "/") {
		if _, err := os.Stat(name); err == nil {
			return name
		}
		return ""
	}

	paths := strings.Split(pathEnv, ":")
	for _, dir := range paths {
		path := dir + "/" + name
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

// Aliases storage
var aliases = make(map[string]string)

func builtinAlias(args []string, _ *Environment, _ *jobs.JobManager) int {
	if len(args) < 2 {
		for name, value := range aliases {
			fmt.Printf("alias %s='%s'\n", name, value)
		}
		return 0
	}

	for _, arg := range args[1:] {
		if strings.Contains(arg, "=") {
			parts := strings.SplitN(arg, "=", 2)
			name := parts[0]
			value := strings.Trim(parts[1], "'\"")
			aliases[name] = value
		} else {
			if value, ok := aliases[arg]; ok {
				fmt.Printf("alias %s='%s'\n", arg, value)
			} else {
				fmt.Fprintf(os.Stderr, "alias: %s: not found\n", arg)
				return 1
			}
		}
	}

	return 0
}

// GetAlias returns an alias value if it exists
func GetAlias(name string) (string, bool) {
	val, ok := aliases[name]
	return val, ok
}

// IsBuiltin checks if a command is a builtin
func IsBuiltin(name string) bool {
	_, ok := Builtins[name]
	return ok
}

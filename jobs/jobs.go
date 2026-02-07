// Package jobs provides job control functionality
package jobs

import (
	"fmt"
	"os"
	"sync"
	"syscall"
)

// JobState represents the state of a job
type JobState int

const (
	Running JobState = iota
	Stopped
	Done
)

func (s JobState) String() string {
	switch s {
	case Running:
		return "Running"
	case Stopped:
		return "Stopped"
	case Done:
		return "Done"
	default:
		return "Unknown"
	}
}

// Job represents a background job
type Job struct {
	ID      int
	PID     int
	PGID    int
	Command string
	State   JobState
	Process *os.Process
}

// JobManager manages background jobs
type JobManager struct {
	jobs    map[int]*Job
	nextID  int
	current int // Current job (most recent)
	prev    int // Previous job
	mu      sync.Mutex
}

// NewJobManager creates a new job manager
func NewJobManager() *JobManager {
	return &JobManager{
		jobs:   make(map[int]*Job),
		nextID: 1,
	}
}

// Add adds a new job and returns its ID
func (jm *JobManager) Add(pid int, pgid int, command string, process *os.Process) int {
	jm.mu.Lock()
	defer jm.mu.Unlock()

	id := jm.nextID
	jm.nextID++

	jm.jobs[id] = &Job{
		ID:      id,
		PID:     pid,
		PGID:    pgid,
		Command: command,
		State:   Running,
		Process: process,
	}

	jm.prev = jm.current
	jm.current = id

	return id
}

// Get returns a job by ID
func (jm *JobManager) Get(id int) *Job {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	return jm.jobs[id]
}

// GetByPID returns a job by its PID
func (jm *JobManager) GetByPID(pid int) *Job {
	jm.mu.Lock()
	defer jm.mu.Unlock()

	for _, job := range jm.jobs {
		if job.PID == pid {
			return job
		}
	}
	return nil
}

// Current returns the current job
func (jm *JobManager) Current() *Job {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	return jm.jobs[jm.current]
}

// Previous returns the previous job
func (jm *JobManager) Previous() *Job {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	return jm.jobs[jm.prev]
}

// Remove removes a job by ID
func (jm *JobManager) Remove(id int) {
	jm.mu.Lock()
	defer jm.mu.Unlock()

	delete(jm.jobs, id)

	if jm.current == id {
		jm.current = jm.prev
		jm.prev = 0
		// Find a new previous
		for jobID := range jm.jobs {
			if jobID != jm.current {
				jm.prev = jobID
				break
			}
		}
	}
}

// SetState updates the state of a job
func (jm *JobManager) SetState(id int, state JobState) {
	jm.mu.Lock()
	defer jm.mu.Unlock()

	if job, ok := jm.jobs[id]; ok {
		job.State = state
	}
}

// List returns all jobs
func (jm *JobManager) List() []*Job {
	jm.mu.Lock()
	defer jm.mu.Unlock()

	jobs := make([]*Job, 0, len(jm.jobs))
	for _, job := range jm.jobs {
		jobs = append(jobs, job)
	}
	return jobs
}

// CleanupDone removes all done jobs
func (jm *JobManager) CleanupDone() []*Job {
	jm.mu.Lock()
	defer jm.mu.Unlock()

	done := make([]*Job, 0)
	for id, job := range jm.jobs {
		if job.State == Done {
			done = append(done, job)
			delete(jm.jobs, id)
		}
	}
	return done
}

// Continue continues a stopped job (for fg/bg)
func (jm *JobManager) Continue(id int, foreground bool) error {
	jm.mu.Lock()
	job, ok := jm.jobs[id]
	jm.mu.Unlock()

	if !ok {
		return fmt.Errorf("job %d not found", id)
	}

	// Send SIGCONT to the process group
	if job.PGID > 0 {
		if err := syscall.Kill(-job.PGID, syscall.SIGCONT); err != nil {
			return fmt.Errorf("failed to continue job: %v", err)
		}
	} else {
		if err := job.Process.Signal(syscall.SIGCONT); err != nil {
			return fmt.Errorf("failed to continue job: %v", err)
		}
	}

	jm.mu.Lock()
	job.State = Running
	jm.prev = jm.current
	jm.current = id
	jm.mu.Unlock()

	return nil
}

// Kill sends a signal to a job
func (jm *JobManager) Kill(id int, sig syscall.Signal) error {
	jm.mu.Lock()
	job, ok := jm.jobs[id]
	jm.mu.Unlock()

	if !ok {
		return fmt.Errorf("job %d not found", id)
	}

	if job.PGID > 0 {
		return syscall.Kill(-job.PGID, sig)
	}
	return job.Process.Signal(sig)
}

// WaitForJob waits for a specific job to complete
func (jm *JobManager) WaitForJob(id int) (int, error) {
	jm.mu.Lock()
	job, ok := jm.jobs[id]
	jm.mu.Unlock()

	if !ok {
		return -1, fmt.Errorf("job %d not found", id)
	}

	state, err := job.Process.Wait()
	if err != nil {
		return -1, err
	}

	jm.SetState(id, Done)
	return state.ExitCode(), nil
}

// CheckJobs checks for completed or stopped jobs
func (jm *JobManager) CheckJobs() []*Job {
	jm.mu.Lock()
	defer jm.mu.Unlock()

	changed := make([]*Job, 0)

	for _, job := range jm.jobs {
		if job.State == Running {
			var status syscall.WaitStatus
			pid, err := syscall.Wait4(job.PID, &status, syscall.WNOHANG|syscall.WUNTRACED, nil)
			if err != nil || pid == 0 {
				continue
			}

			if status.Exited() || status.Signaled() {
				job.State = Done
				changed = append(changed, job)
			} else if status.Stopped() {
				job.State = Stopped
				changed = append(changed, job)
			}
		}
	}

	return changed
}

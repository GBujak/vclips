package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

// Recorder abstracts recording so tests can substitute a fake implementation.
type Recorder interface {
	Start(path string) error
	Stop() error
}

// ProcessRecorder records by running pw-record and stops it with SIGINT.
type ProcessRecorder struct {
	Bin string

	mu   sync.Mutex
	cmd  *exec.Cmd
	done chan error
}

func NewProcessRecorder(bin string) *ProcessRecorder {
	return &ProcessRecorder{Bin: bin}
}

func (r *ProcessRecorder) Start(path string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.cmd != nil {
		return errors.New("recording already in progress")
	}

	cmd := exec.Command(r.Bin, path)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start pw-record: %w", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	r.cmd = cmd
	r.done = done
	return nil
}

func (r *ProcessRecorder) Stop() error {
	r.mu.Lock()
	cmd, done := r.cmd, r.done
	r.cmd = nil
	r.done = nil
	r.mu.Unlock()

	if cmd == nil {
		return errors.New("not recording")
	}

	_ = cmd.Process.Signal(os.Interrupt)

	select {
	case err := <-done:
		if err == nil {
			return nil
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == -1 {
			// Terminated by the SIGINT we sent; this is the normal stop path.
			return nil
		}
		return fmt.Errorf("stop pw-record: %w", err)
	case <-time.After(3 * time.Second):
		_ = cmd.Process.Kill()
		<-done
		return errors.New("pw-record did not stop in time")
	}
}

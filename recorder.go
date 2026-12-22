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

	// Signal delivery tells us whether the process was still running when we
	// asked it to stop. If it was already gone, its exit was not caused by us.
	signalErr := cmd.Process.Signal(os.Interrupt)

	select {
	case err := <-done:
		if err == nil {
			return nil
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			// Terminated directly by the SIGINT we sent.
			if exitErr.ExitCode() == -1 {
				return nil
			}
			// PipeWire's pw-record handles SIGINT itself and exits with
			// status 1 on some versions. Since we successfully delivered
			// the interrupt, treat that as the normal stop path.
			if signalErr == nil && exitErr.ExitCode() == 1 {
				return nil
			}
		}
		return fmt.Errorf("stop pw-record: %w", err)
	case <-time.After(3 * time.Second):
		_ = cmd.Process.Kill()
		<-done
		return errors.New("pw-record did not stop in time")
	}
}

package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

// Monitor plays live microphone input back to the default output device so the
// user can hear themselves while recording. Tests can substitute a fake.
type Monitor interface {
	Start() error
	Stop()
}

// monitorFormatArgs are passed to both pw-record and pw-play so the raw PCM
// streaming through the pipe has a matching format on each end.
var monitorFormatArgs = []string{"--format", "s16", "--rate", "48000", "--channels", "2"}

// LiveMonitor runs an independent capture stream piped straight into playback.
// The actual recording is handled by Recorder; this only adds an audible
// monitor of the same default source while recording.
type LiveMonitor struct {
	RecordBin string
	PlayBin   string

	mu       sync.Mutex
	rec      *exec.Cmd
	play     *exec.Cmd
	recDone  chan struct{}
	playDone chan struct{}
}

func NewLiveMonitor(recordBin, playBin string) *LiveMonitor {
	return &LiveMonitor{RecordBin: recordBin, PlayBin: playBin}
}

func (m *LiveMonitor) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.rec != nil {
		return nil
	}

	pr, pw, err := os.Pipe()
	if err != nil {
		return fmt.Errorf("create monitor pipe: %w", err)
	}

	recArgs := append(append([]string{}, monitorFormatArgs...), "-")
	rec := exec.Command(m.RecordBin, recArgs...)
	rec.Stdout = pw
	rec.Stderr = io.Discard

	playArgs := append(append([]string{}, monitorFormatArgs...), "-")
	play := exec.Command(m.PlayBin, playArgs...)
	play.Stdin = pr
	play.Stdout = io.Discard
	play.Stderr = io.Discard

	if err := rec.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		return fmt.Errorf("start monitor capture: %w", err)
	}
	if err := play.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		_ = rec.Process.Kill()
		_ = rec.Wait()
		return fmt.Errorf("start monitor playback: %w", err)
	}

	// The children own the pipe ends now; closing our copies lets EOF flow from
	// the recorder to the player when either side exits.
	_ = pw.Close()
	_ = pr.Close()

	recDone := make(chan struct{})
	playDone := make(chan struct{})
	go func() {
		_ = rec.Wait()
		close(recDone)
	}()
	go func() {
		_ = play.Wait()
		close(playDone)
	}()

	m.rec = rec
	m.play = play
	m.recDone = recDone
	m.playDone = playDone
	return nil
}

func (m *LiveMonitor) Stop() {
	m.mu.Lock()
	rec, play := m.rec, m.play
	recDone, playDone := m.recDone, m.playDone
	m.rec, m.play = nil, nil
	m.recDone, m.playDone = nil, nil
	m.mu.Unlock()

	if rec == nil || play == nil {
		return
	}

	// Interrupt the capture side so the pipe closes and playback sees EOF.
	if rec.Process != nil {
		_ = rec.Process.Signal(os.Interrupt)
	}
	stopProcess(rec, recDone)
	stopProcess(play, playDone)
}

// stopProcess signals the process and waits for it to exit, escalating to Kill
// if it does not stop promptly. done is closed when the process has been reaped.
func stopProcess(cmd *exec.Cmd, done <-chan struct{}) {
	select {
	case <-done:
		return
	default:
	}
	if cmd.Process != nil {
		_ = cmd.Process.Signal(os.Interrupt)
	}
	select {
	case <-done:
		return
	case <-time.After(500 * time.Millisecond):
	}
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	select {
	case <-done:
	case <-time.After(time.Second):
	}
}

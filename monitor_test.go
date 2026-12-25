package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLiveMonitorWithMocks(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "mock.log")
	t.Setenv("VCLIPS_MOCK_LOG", logPath)

	mon := NewLiveMonitor(mockPath(t, "pw-record"), mockPath(t, "pw-play"))
	if err := mon.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := mon.Start(); err != nil {
		t.Fatalf("second Start should be a no-op: %v", err)
	}
	// Wait for both mock processes to log before stopping them.
	deadline := time.Now().Add(2 * time.Second)
	for {
		data, err := os.ReadFile(logPath)
		if err == nil && strings.Contains(string(data), "pw-play") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("mocks did not log invocations in time")
		}
		time.Sleep(10 * time.Millisecond)
	}
	mon.Stop()
	// Stop is idempotent.
	mon.Stop()

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read mock log: %v", err)
	}
	log := string(data)
	if !strings.Contains(log, "pw-record --format s16 --rate 48000 --channels 2 -") {
		t.Fatalf("mock log missing monitor capture invocation: %q", log)
	}
	if !strings.Contains(log, "pw-play --format s16 --rate 48000 --channels 2 -") {
		t.Fatalf("mock log missing monitor playback invocation: %q", log)
	}
}

func TestLiveMonitorStartError(t *testing.T) {
	mon := NewLiveMonitor(filepath.Join(t.TempDir(), "missing-record"), mockPath(t, "pw-play"))
	if err := mon.Start(); err == nil {
		mon.Stop()
		t.Fatal("Start should fail for a missing capture binary")
	}
	// Playback binary failure should also be reported and leave no capture behind.
	mon = NewLiveMonitor(mockPath(t, "pw-record"), filepath.Join(t.TempDir(), "missing-play"))
	if err := mon.Start(); err == nil {
		mon.Stop()
		t.Fatal("Start should fail for a missing playback binary")
	}
}

type fakeMonitor struct {
	startErr error
	starts   int
	stops    int
}

func (f *fakeMonitor) Start() error {
	f.starts++
	if f.startErr != nil {
		return f.startErr
	}
	return nil
}

func (f *fakeMonitor) Stop() { f.stops++ }

func TestRecordingStartsAndStopsMonitor(t *testing.T) {
	m := newTestModel(t, nil)
	fm := &fakeMonitor{}
	m.monitor = fm

	pressKey(m, keyRunes("r"))
	if !m.recording || !m.monitoring {
		t.Fatalf("recording=%v monitoring=%v, want both true", m.recording, m.monitoring)
	}
	if fm.starts != 1 {
		t.Fatalf("monitor starts = %d, want 1", fm.starts)
	}
	if !strings.Contains(m.View(), "monitor on") {
		t.Fatalf("view should show monitor state:\n%s", m.View())
	}

	pressKey(m, keyRunes("s"))
	if m.monitoring {
		t.Fatal("monitoring should stop with recording")
	}
	if fm.stops != 1 {
		t.Fatalf("monitor stops = %d, want 1", fm.stops)
	}
}

func TestToggleMonitorWhileRecording(t *testing.T) {
	m := newTestModel(t, nil)
	fm := &fakeMonitor{}
	m.monitor = fm

	pressKey(m, keyRunes("r"))
	if !m.monitoring {
		t.Fatal("monitoring should be on by default")
	}

	pressKey(m, keyRunes("m"))
	if m.monitoring {
		t.Fatal("m should turn monitoring off")
	}
	if fm.stops != 1 {
		t.Fatalf("monitor stops = %d, want 1", fm.stops)
	}

	pressKey(m, keyRunes("m"))
	if !m.monitoring {
		t.Fatal("m should turn monitoring back on")
	}
	if fm.starts != 2 {
		t.Fatalf("monitor starts = %d, want 2", fm.starts)
	}

	pressKey(m, keyRunes("s"))
	if fm.stops != 2 {
		t.Fatalf("monitor stops = %d, want 2", fm.stops)
	}
}

func TestMonitorFailureDoesNotBlockRecording(t *testing.T) {
	m := newTestModel(t, nil)
	m.monitor = &fakeMonitor{startErr: errFakeMonitor}

	pressKey(m, keyRunes("r"))
	if !m.recording {
		t.Fatal("recording should still start when monitoring fails")
	}
	if m.monitoring {
		t.Fatal("monitoring should be reported off after failure")
	}
	if strings.Contains(m.View(), "monitor on") {
		t.Fatalf("view should not claim monitoring is on:\n%s", m.View())
	}
	pressKey(m, keyRunes("s"))
	if len(m.clips) != 1 {
		t.Fatalf("recording should still produce a clip: %v", clipNames(m))
	}
}

var errFakeMonitor = errors.New("monitor unavailable")

func TestToggleMonitorOutsideRecordingIsRemembered(t *testing.T) {
	m := newTestModel(t, nil)
	fm := &fakeMonitor{}
	m.monitor = fm

	// Turning monitoring off before recording must be remembered.
	pressKey(m, keyRunes("m"))
	if m.monitorEnabled {
		t.Fatal("m outside recording should toggle the monitor preference off")
	}
	if !strings.Contains(m.status, "off") {
		t.Fatalf("status = %q, want monitoring off message", m.status)
	}

	pressKey(m, keyRunes("r"))
	if m.monitoring {
		t.Fatal("recording should not enable monitoring when it was toggled off")
	}
	if fm.starts != 0 {
		t.Fatalf("monitor starts = %d, want 0", fm.starts)
	}
	pressKey(m, keyRunes("s"))

	// Turning it back on outside recording applies to the next recording.
	pressKey(m, keyRunes("m"))
	if !m.monitorEnabled {
		t.Fatal("m should toggle the monitor preference back on")
	}
	pressKey(m, keyRunes("r"))
	if !m.monitoring {
		t.Fatal("monitoring should be on for the next recording")
	}
	if fm.starts != 1 {
		t.Fatalf("monitor starts = %d, want 1", fm.starts)
	}
	pressKey(m, keyRunes("s"))
	if fm.stops != 1 {
		t.Fatalf("monitor stops = %d, want 1", fm.stops)
	}
}

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func runCommand(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestProcessRecorderWithMock(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "mock.log")
	t.Setenv("VCLIPS_MOCK_LOG", logPath)

	rec := NewProcessRecorder(mockPath(t, "pw-record"))
	out := filepath.Join(dir, "recording.wav")
	if err := rec.Start(out); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForFile(t, out)
	if err := rec.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read recording: %v", err)
	}
	if len(data) == 0 || !strings.HasPrefix(string(data), "RIFF") {
		t.Fatalf("unexpected recording content: %q", data)
	}

	if err := rec.Stop(); err == nil {
		t.Fatal("second Stop should return an error")
	}

	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read mock log: %v", err)
	}
	if !strings.Contains(string(logData), "pw-record "+out) {
		t.Fatalf("mock log missing pw-record invocation: %q", logData)
	}
}

func TestProcessRecorderAlreadyRecording(t *testing.T) {
	dir := t.TempDir()
	rec := NewProcessRecorder(mockPath(t, "pw-record"))
	out1 := filepath.Join(dir, "one.wav")
	out2 := filepath.Join(dir, "two.wav")
	if err := rec.Start(out1); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		_ = rec.Stop()
	})
	waitForFile(t, out1)

	if err := rec.Start(out2); err == nil {
		t.Fatal("second Start while recording should fail")
	}
	if err := rec.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}

func TestProcessRecorderStartError(t *testing.T) {
	dir := t.TempDir()
	rec := NewProcessRecorder(filepath.Join(dir, "does-not-exist"))
	if err := rec.Start(filepath.Join(dir, "out.wav")); err == nil {
		t.Fatal("Start should fail for a missing binary")
	}
}

func TestProcessRecorderStopExitStatusOne(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "pw-record-exit-1")
	body := "#!/bin/sh\nprintf 'RIFF' > \"$1\"\ntrap 'exit 1' INT\nwhile true; do sleep 0.05; done\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}

	rec := NewProcessRecorder(script)
	out := filepath.Join(dir, "recording.wav")
	if err := rec.Start(out); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitForFile(t, out)
	if err := rec.Stop(); err != nil {
		t.Fatalf("Stop should accept pw-record's SIGINT exit status 1: %v", err)
	}
}

func TestProcessRecorderReportsEarlyFailure(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "pw-record-fail")
	body := "#!/bin/sh\nexit 1\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}

	rec := NewProcessRecorder(script)
	if err := rec.Start(filepath.Join(dir, "recording.wav")); err != nil {
		t.Fatalf("Start: %v", err)
	}
	// Give the script time to exit before Stop signals it.
	time.Sleep(100 * time.Millisecond)
	if err := rec.Stop(); err == nil {
		t.Fatal("Stop should report a failure that happened before it was signalled")
	}
}

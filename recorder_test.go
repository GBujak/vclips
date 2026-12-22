package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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

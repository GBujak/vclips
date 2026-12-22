package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestBuildFfmpegArgs(t *testing.T) {
	if _, err := BuildFfmpegArgs(nil, "out.mp3"); err == nil {
		t.Fatal("empty files should return an error")
	}
	if _, err := BuildFfmpegArgs([]string{"a.wav"}, ""); err == nil {
		t.Fatal("empty output path should return an error")
	}

	one, err := BuildFfmpegArgs([]string{"a.wav"}, "out.mp3")
	if err != nil {
		t.Fatalf("single build: %v", err)
	}
	wantOne := []string{"-y", "-i", "a.wav", "-c:a", "libmp3lame", "out.mp3"}
	if !reflect.DeepEqual(one, wantOne) {
		t.Fatalf("single args = %v, want %v", one, wantOne)
	}

	two, err := BuildFfmpegArgs([]string{"a.wav", "b.wav"}, "out.mp3")
	if err != nil {
		t.Fatalf("multi build: %v", err)
	}
	wantTwo := []string{
		"-y",
		"-i", "a.wav",
		"-i", "b.wav",
		"-filter_complex", "[0:a][1:a]concat=n=2:v=0:a=1[out]",
		"-map", "[out]",
		"-c:a", "libmp3lame",
		"out.mp3",
	}
	if !reflect.DeepEqual(two, wantTwo) {
		t.Fatalf("multi args = %v, want %v", two, wantTwo)
	}

	three, err := BuildFfmpegArgs([]string{"a", "b", "c"}, "out.mp3")
	if err != nil {
		t.Fatalf("three build: %v", err)
	}
	foundFilter := false
	for i, arg := range three {
		if arg == "-filter_complex" && i+1 < len(three) &&
			three[i+1] == "[0:a][1:a][2:a]concat=n=3:v=0:a=1[out]" {
			foundFilter = true
		}
	}
	if !foundFilter {
		t.Fatalf("three-file filter missing: %v", three)
	}
}

func TestExportMP3WithMock(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "mock.log")
	t.Setenv("VCLIPS_MOCK_LOG", logPath)

	f1 := filepath.Join(dir, "one.wav")
	f2 := filepath.Join(dir, "two.wav")
	out := filepath.Join(dir, "export.mp3")
	if err := os.WriteFile(f1, []byte("audio1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("audio2"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := ExportMP3(mockPath(t, "ffmpeg"), []string{f1, f2}, out); err != nil {
		t.Fatalf("ExportMP3: %v", err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read export: %v", err)
	}
	if !strings.HasPrefix(string(data), "ID3") {
		t.Fatalf("unexpected export content: %q", data)
	}

	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read mock log: %v", err)
	}
	want := "ffmpeg -y -i " + f1 + " -i " + f2 +
		" -filter_complex [0:a][1:a]concat=n=2:v=0:a=1[out] -map [out] -c:a libmp3lame " + out
	if !strings.Contains(string(logData), want) {
		t.Fatalf("mock log = %q, want it to contain %q", logData, want)
	}
}

func TestExportMP3SingleClipWithMock(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "mock.log")
	t.Setenv("VCLIPS_MOCK_LOG", logPath)

	f1 := filepath.Join(dir, "one.wav")
	out := filepath.Join(dir, "export.mp3")
	if err := os.WriteFile(f1, []byte("audio1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ExportMP3(mockPath(t, "ffmpeg"), []string{f1}, out); err != nil {
		t.Fatalf("ExportMP3: %v", err)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("output missing: %v", err)
	}
	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read mock log: %v", err)
	}
	logText := string(logData)
	if !strings.Contains(logText, "-i "+f1+" -c:a libmp3lame "+out) {
		t.Fatalf("single clip log = %q", logText)
	}
	if strings.Contains(logText, "filter_complex") {
		t.Fatalf("single clip export should not use concat filter: %q", logText)
	}
}

func TestExportMP3FailureWithMock(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("VCLIPS_MOCK_FFMPEG_FAIL", "1")

	f1 := filepath.Join(dir, "one.wav")
	out := filepath.Join(dir, "export.mp3")
	if err := os.WriteFile(f1, []byte("audio1"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := ExportMP3(mockPath(t, "ffmpeg"), []string{f1}, out)
	if err == nil {
		t.Fatal("ExportMP3 should fail when mock ffmpeg fails")
	}
	if !strings.Contains(err.Error(), "ffmpeg failed") ||
		!strings.Contains(err.Error(), "mock ffmpeg: forced failure") {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, statErr := os.Stat(out); statErr == nil {
		t.Fatal("failed export should not create output")
	}
}

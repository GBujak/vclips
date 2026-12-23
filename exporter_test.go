package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestNormalizeMP3Name(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"mix", "mix.mp3", false},
		{"mix.mp3", "mix.mp3", false},
		{"MIX.MP3", "MIX.MP3", false},
		{" my mix ", "my mix.mp3", false},
		{"song.wav", "song.wav.mp3", false},
		{"", "", true},
		{"   ", "", true},
		{"dir/mix", "", true},
		{`dir\mix`, "", true},
		{".", "", true},
		{"..", "", true},
		{".mp3", "", true},
	}
	for _, tc := range cases {
		got, err := normalizeMP3Name(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("normalizeMP3Name(%q) = %q, want error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("normalizeMP3Name(%q) error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("normalizeMP3Name(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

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

func TestBuildNormalizeArgs(t *testing.T) {
	if _, err := BuildNormalizeArgs("", "out.wav"); err == nil {
		t.Fatal("empty input should return an error")
	}
	if _, err := BuildNormalizeArgs("in.wav", ""); err == nil {
		t.Fatal("empty output should return an error")
	}
	args, err := BuildNormalizeArgs("in.wav", "out.wav")
	if err != nil {
		t.Fatalf("BuildNormalizeArgs: %v", err)
	}
	want := []string{"-y", "-i", "in.wav", "-af", "afftdn=nf=-25,loudnorm=I=-16:TP=-1.5:LRA=11", "out.wav"}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("normalize args = %v, want %v", args, want)
	}
}

func TestNormalizeAudioWithMock(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "mock.log")
	t.Setenv("VCLIPS_MOCK_LOG", logPath)

	path := filepath.Join(dir, "clip.wav")
	if err := os.WriteFile(path, []byte("RIFF raw"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := NormalizeAudio(mockPath(t, "ffmpeg"), path); err != nil {
		t.Fatalf("NormalizeAudio: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read normalized file: %v", err)
	}
	if !strings.HasPrefix(string(data), "ID3") {
		t.Fatalf("normalized content not replaced: %q", data)
	}
	if _, err := os.Stat(path + ".normalized.wav"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary normalized file should be gone: %v", err)
	}

	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read mock log: %v", err)
	}
	want := "ffmpeg -y -i " + path + " -af afftdn=nf=-25,loudnorm=I=-16:TP=-1.5:LRA=11 " + path + ".normalized.wav"
	if !strings.Contains(string(logData), want) {
		t.Fatalf("mock log = %q, want it to contain %q", logData, want)
	}
}

func TestNormalizeAudioFailureWithMock(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("VCLIPS_MOCK_FFMPEG_FAIL", "1")
	path := filepath.Join(dir, "clip.wav")
	original := []byte("RIFF raw")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}

	err := NormalizeAudio(mockPath(t, "ffmpeg"), path)
	if err == nil {
		t.Fatal("NormalizeAudio should fail when mock ffmpeg fails")
	}
	if !strings.Contains(err.Error(), "normalize audio") {
		t.Fatalf("unexpected error: %v", err)
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("read original: %v", readErr)
	}
	if !reflect.DeepEqual(data, original) {
		t.Fatalf("failed normalize should preserve original, got %q", data)
	}
	if _, statErr := os.Stat(path + ".normalized.wav"); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("failed normalize should remove temp file: %v", statErr)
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

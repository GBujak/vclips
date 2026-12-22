package main

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// normalizeMP3Name validates a user-provided MP3 file name and guarantees an
// .mp3 extension.
func normalizeMP3Name(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", errors.New("file name cannot be empty")
	}
	if strings.ContainsAny(name, `/\`) {
		return "", errors.New("file name must not contain path separators")
	}
	if name == "." || name == ".." {
		return "", errors.New("invalid file name")
	}
	if !strings.HasSuffix(strings.ToLower(name), ".mp3") {
		name += ".mp3"
	}
	if name == ".mp3" {
		return "", errors.New("invalid file name")
	}
	return name, nil
}

// BuildFfmpegArgs constructs an ffmpeg invocation that concatenates all input
// audio files in order and encodes the result as a single MP3 file.
func BuildFfmpegArgs(files []string, outPath string) ([]string, error) {
	if len(files) == 0 {
		return nil, errors.New("no clips to export")
	}
	if outPath == "" {
		return nil, errors.New("missing output path")
	}

	args := []string{"-y"}
	for _, file := range files {
		args = append(args, "-i", file)
	}

	if len(files) == 1 {
		args = append(args, "-c:a", "libmp3lame")
	} else {
		var filter strings.Builder
		for i := range files {
			fmt.Fprintf(&filter, "[%d:a]", i)
		}
		fmt.Fprintf(&filter, "concat=n=%d:v=0:a=1[out]", len(files))
		args = append(args,
			"-filter_complex", filter.String(),
			"-map", "[out]",
			"-c:a", "libmp3lame",
		)
	}
	args = append(args, outPath)
	return args, nil
}

// ExportMP3 runs ffmpeg to combine the given files into a single MP3.
func ExportMP3(ffmpegBin string, files []string, outPath string) error {
	args, err := BuildFfmpegArgs(files, outPath)
	if err != nil {
		return err
	}
	cmd := exec.Command(ffmpegBin, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(output))
		if msg != "" {
			return fmt.Errorf("ffmpeg failed: %w: %s", err, msg)
		}
		return fmt.Errorf("ffmpeg failed: %w", err)
	}
	return nil
}

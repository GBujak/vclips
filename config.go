package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Config holds all runtime configuration, including paths to external tools.
// DataDir is optional: when empty, NewModel creates a randomized directory in
// os.TempDir() named vclips-<uuid-v4>. OutputDir is the shell's working
// directory where exported MP3 files are written.
type Config struct {
	DataDir   string
	OutputDir string
	PwRecord  string
	PwPlay    string
	Mpv       string
	Ffmpeg    string
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// ConfigFromEnv builds a Config using environment variable overrides.
func ConfigFromEnv() Config {
	return Config{
		PwRecord: envOr("VCLIPS_PWRECORD", "pw-record"),
		PwPlay:   envOr("VCLIPS_PWPLAY", "pw-play"),
		Mpv:      envOr("VCLIPS_MPV", "mpv"),
		Ffmpeg:   envOr("VCLIPS_FFMPEG", "ffmpeg"),
	}
}

func newTempDataDir() (string, error) {
	for i := 0; i < 10; i++ {
		id, err := newUUIDv4()
		if err != nil {
			return "", fmt.Errorf("generate uuid: %w", err)
		}
		dir := filepath.Join(os.TempDir(), "vclips-"+id)
		if err := os.Mkdir(dir, 0o700); err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}
			return "", fmt.Errorf("create temp dir: %w", err)
		}
		return dir, nil
	}
	return "", errors.New("could not create unique temporary directory")
}

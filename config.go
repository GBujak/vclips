package main

import "os"

// Config holds all runtime configuration, including paths to external tools.
type Config struct {
	DataDir  string
	PwRecord string
	Mpv      string
	Ffmpeg   string
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// ConfigFromEnv builds a Config using environment variable overrides.
func ConfigFromEnv(dir string) Config {
	if dir == "" {
		dir = envOr("VCLIPS_DIR", ".")
	}
	return Config{
		DataDir:  dir,
		PwRecord: envOr("VCLIPS_PWRECORD", "pw-record"),
		Mpv:      envOr("VCLIPS_MPV", "mpv"),
		Ffmpeg:   envOr("VCLIPS_FFMPEG", "ffmpeg"),
	}
}

package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	dir := flag.String("dir", os.Getenv("VCLIPS_DIR"), "directory for clips, state.json, and export.mp3 (default \".\")")
	flag.Parse()

	cfg := ConfigFromEnv(*dir)
	model, err := NewModel(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "vclips:", err)
		os.Exit(1)
	}

	program := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "vclips:", err)
		os.Exit(1)
	}
}

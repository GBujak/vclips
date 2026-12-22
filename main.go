package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	cfg := ConfigFromEnv()
	model, err := NewModel(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "vclips:", err)
		os.Exit(1)
	}
	defer func() {
		_ = os.RemoveAll(model.cfg.DataDir)
	}()

	program := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "vclips:", err)
		os.Exit(1)
	}
}

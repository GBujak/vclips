package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	titleStyle     = lipgloss.NewStyle().Bold(true)
	selectedStyle  = lipgloss.NewStyle().Bold(true).Reverse(true)
	statusStyle    = lipgloss.NewStyle().Faint(true)
	recordingStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("9"))
	helpHeader     = lipgloss.NewStyle().Bold(true).Underline(true)
)

func (m *Model) View() string {
	if m.showHelp {
		return m.helpView()
	}

	var b strings.Builder
	b.WriteString(titleStyle.Render("vclips"))
	b.WriteString("\n\n")

	if len(m.clips) == 0 {
		b.WriteString("  (no clips yet - press r to record)\n")
	} else {
		for i, clip := range m.clips {
			marker := "  "
			if i == m.cursor {
				marker = "> "
			}
			line := fmt.Sprintf("%s%d. %s", marker, i+1, clip.Name)
			if i == m.cursor {
				line = selectedStyle.Render(line)
			}
			b.WriteString(line)
			b.WriteString("\n")
		}
	}

	if m.recording {
		b.WriteString("\n")
		label := fmt.Sprintf("RECORDING %q - press s or enter to stop", m.recordingName)
		if m.monitoring {
			label += " [monitor on]"
		}
		b.WriteString(recordingStyle.Render(label))
		b.WriteString("\n")
	}

	if m.renaming {
		b.WriteString("\n")
		fmt.Fprintf(&b, "Rename: %s█\n", string(m.renameInput))
		b.WriteString("Enter save - Esc cancel\n")
	}

	switch m.promptMode {
	case promptExport:
		b.WriteString("\nExport to MP3\n")
		fmt.Fprintf(&b, "Output directory: %s\n", m.cfg.OutputDir)
		fmt.Fprintf(&b, "File name: %s█\n", string(m.fileNameInput))
		if name, err := normalizeMP3Name(string(m.fileNameInput)); err == nil {
			fmt.Fprintf(&b, "Will write: %s\n", filepath.Join(m.cfg.OutputDir, name))
		}
		b.WriteString("Enter: export - Esc: cancel\n")

	case promptQuitSave:
		b.WriteString("\nSave mix as MP3 and quit\n")
		fmt.Fprintf(&b, "Output directory: %s\n", m.cfg.OutputDir)
		fmt.Fprintf(&b, "File name: %s█\n", string(m.fileNameInput))
		if name, err := normalizeMP3Name(string(m.fileNameInput)); err == nil {
			fmt.Fprintf(&b, "Will write: %s\n", filepath.Join(m.cfg.OutputDir, name))
		}
		b.WriteString("Enter: save & quit - Ctrl+D: exit without saving - Esc: cancel\n")

	case promptConfirmDiscard:
		b.WriteString("\nExit without saving?\n")
		b.WriteString("All temporary clips will be deleted.\n")
		b.WriteString("y: exit without saving - n/Esc: go back\n")
	}

	if m.exporting {
		b.WriteString("\nExporting...\n")
	}

	if m.status != "" {
		b.WriteString("\n")
		b.WriteString(statusStyle.Render("Status: " + m.status))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	switch {
	case m.exporting:
		b.WriteString("Please wait for export to finish")
	case m.promptMode != promptNone:
		// Prompt-specific hints are shown above.
	case m.recording:
		b.WriteString("s stop  m monitor  q save/quit")
	default:
		b.WriteString("? help  q save/quit")
	}
	return b.String()
}

func (m *Model) helpView() string {
	lines := []string{
		titleStyle.Render("vclips - keyboard shortcuts"),
		"",
		helpHeader.Render("Navigation"),
		"  j / down      Move selection down",
		"  k / up        Move selection up",
		"  J             Move clip down",
		"  K             Move clip up",
		"",
		helpHeader.Render("Clips"),
		"  r             Record new clip (pw-record)",
		"  s / enter     Stop recording (while recording)",
		"  m             Toggle live microphone monitoring (remembered across recordings)",
		"  R             Re-record selected clip (replaces it)",
		"  p / enter     Play selected clip with mpv in the terminal",
		"  P             Preview-play the whole mix joined in the temp dir",
		"  e             Rename selected clip",
		"  d             Delete selected clip",
		"  x             Export all clips to an MP3 in the current directory",
		"",
		helpHeader.Render("General"),
		"  ?             Toggle this help",
		"  esc           Close this help / cancel rename or prompt",
		"  q / ctrl+c    Save as MP3 and quit, or confirm exit without saving",
		fmt.Sprintf("  Temporary clips: %s", m.cfg.DataDir),
		fmt.Sprintf("  Export directory: %s", m.cfg.OutputDir),
		"",
		"Press ? or esc to close help.",
	}
	return strings.Join(lines, "\n") + "\n"
}

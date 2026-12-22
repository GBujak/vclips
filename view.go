package main

import (
	"fmt"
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
		b.WriteString(recordingStyle.Render(label))
		b.WriteString("\n")
	}

	if m.renaming {
		b.WriteString("\n")
		fmt.Fprintf(&b, "Rename: %s█\n", string(m.renameInput))
		b.WriteString("Enter save - Esc cancel\n")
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
	if m.recording {
		b.WriteString("s stop  q quit")
	} else {
		b.WriteString("? help  q quit")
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
		"  R             Re-record selected clip (replaces it)",
		"  p / enter     Play selected clip with mpv in the terminal",
		"  e             Rename selected clip",
		"  d             Delete selected clip",
		"  x             Export all clips to export.mp3 with ffmpeg",
		"",
		helpHeader.Render("General"),
		"  ?             Toggle this help",
		"  esc           Close this help / cancel rename",
		"  q / ctrl+c    Quit",
		"",
		"Press ? or esc to close help.",
	}
	return strings.Join(lines, "\n") + "\n"
}

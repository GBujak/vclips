package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type playbackDoneMsg struct {
	err error
}

type exportDoneMsg struct {
	path string
	err  error
}

// Model is the Bubble Tea model for the vclips TUI.
type Model struct {
	cfg Config

	clips  []Clip
	cursor int

	showHelp bool

	renaming      bool
	renamingIndex int
	renameInput   []rune

	recording     bool
	recordTarget  int // -1 for a new clip, otherwise index of the clip being replaced
	recordFile    string
	recordingName string

	recorder Recorder

	exporting bool
	status    string

	width  int
	height int
}

// NewModel creates the model, ensures the data directory exists, and loads
// persisted state.
func NewModel(cfg Config) (*Model, error) {
	if cfg.DataDir == "" {
		cfg.DataDir = "."
	}
	if cfg.PwRecord == "" {
		cfg.PwRecord = "pw-record"
	}
	if cfg.Mpv == "" {
		cfg.Mpv = "mpv"
	}
	if cfg.Ffmpeg == "" {
		cfg.Ffmpeg = "ffmpeg"
	}

	absDir, err := filepath.Abs(cfg.DataDir)
	if err != nil {
		return nil, fmt.Errorf("resolve data dir: %w", err)
	}
	cfg.DataDir = absDir

	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}

	state, err := loadState(cfg.DataDir)
	if err != nil {
		return nil, err
	}

	m := &Model{
		cfg:          cfg,
		clips:        state.Clips,
		recorder:     NewProcessRecorder(cfg.PwRecord),
		recordTarget: -1,
	}
	if m.cursor >= len(m.clips) {
		m.cursor = len(m.clips) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	return m, nil
}

func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case playbackDoneMsg:
		if msg.err != nil {
			m.status = "Playback failed: " + msg.err.Error()
		} else {
			m.status = "Playback finished"
		}
		return m, nil

	case exportDoneMsg:
		m.exporting = false
		if msg.err != nil {
			m.status = "Export failed: " + msg.err.Error()
		} else {
			m.status = "Exported to " + msg.path
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.renaming {
		return m.handleRenameKey(msg)
	}

	if m.recording {
		switch msg.String() {
		case "s", "enter":
			return m.stopRecording()
		case "q", "ctrl+c":
			m.stopRecording()
			return m, tea.Quit
		case "?":
			m.showHelp = !m.showHelp
		}
		return m, nil
	}

	if m.showHelp {
		switch msg.String() {
		case "?", "esc":
			m.showHelp = false
		case "q", "ctrl+c":
			return m, tea.Quit
		}
		return m, nil
	}

	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "?":
		m.showHelp = true
		return m, nil
	case "j", "down":
		m.moveCursor(1)
		return m, nil
	case "k", "up":
		m.moveCursor(-1)
		return m, nil
	case "J":
		m.moveClip(1)
		return m, nil
	case "K":
		m.moveClip(-1)
		return m, nil
	case "r":
		return m.startRecording(-1)
	case "R":
		if len(m.clips) == 0 {
			m.status = "No clip selected to re-record"
			return m, nil
		}
		return m.startRecording(m.cursor)
	case "p", "enter":
		return m.playSelected()
	case "d":
		m.deleteSelected()
		return m, nil
	case "e":
		m.startRename()
		return m, nil
	case "x":
		return m.startExport()
	}
	return m, nil
}

func (m *Model) handleRenameKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		m.renaming = false
		m.renameInput = nil
		return m, tea.Quit
	case tea.KeyEsc:
		m.renaming = false
		m.renameInput = nil
		m.status = "Rename cancelled"
		return m, nil
	case tea.KeyEnter:
		name := strings.TrimSpace(string(m.renameInput))
		if name == "" {
			m.status = "Name cannot be empty"
			return m, nil
		}
		if m.renamingIndex >= 0 && m.renamingIndex < len(m.clips) {
			m.clips[m.renamingIndex].Name = name
			m.renaming = false
			m.renameInput = nil
			m.saveWithStatus(fmt.Sprintf("Renamed to %q", name))
		} else {
			m.renaming = false
			m.renameInput = nil
			m.status = "Rename target no longer exists"
		}
		return m, nil
	case tea.KeyBackspace:
		if len(m.renameInput) > 0 {
			m.renameInput = m.renameInput[:len(m.renameInput)-1]
		}
		return m, nil
	case tea.KeyCtrlU:
		m.renameInput = nil
		return m, nil
	case tea.KeyRunes:
		m.renameInput = append(m.renameInput, msg.Runes...)
		return m, nil
	case tea.KeySpace:
		m.renameInput = append(m.renameInput, ' ')
		return m, nil
	}
	return m, nil
}

func (m *Model) moveCursor(delta int) {
	if len(m.clips) == 0 {
		m.cursor = 0
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.clips) {
		m.cursor = len(m.clips) - 1
	}
}

func (m *Model) moveClip(delta int) {
	if len(m.clips) < 2 {
		return
	}
	next := m.cursor + delta
	if next < 0 || next >= len(m.clips) {
		return
	}
	m.clips[m.cursor], m.clips[next] = m.clips[next], m.clips[m.cursor]
	m.cursor = next
	if delta > 0 {
		m.saveWithStatus("Moved clip down")
	} else {
		m.saveWithStatus("Moved clip up")
	}
}

func (m *Model) startRename() {
	if len(m.clips) == 0 {
		m.status = "No clips to rename"
		return
	}
	m.renaming = true
	m.renamingIndex = m.cursor
	m.renameInput = []rune(m.clips[m.cursor].Name)
	m.status = "Rename clip: enter to save, esc to cancel"
}

func (m *Model) deleteSelected() {
	if len(m.clips) == 0 {
		m.status = "No clips to delete"
		return
	}
	clip := m.clips[m.cursor]
	path := m.clipPath(clip)
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		m.status = "Delete failed: " + err.Error()
		return
	}
	m.clips = append(m.clips[:m.cursor], m.clips[m.cursor+1:]...)
	if m.cursor >= len(m.clips) {
		m.cursor = len(m.clips) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.saveWithStatus(fmt.Sprintf("Deleted %q", clip.Name))
}

func (m *Model) startRecording(target int) (tea.Model, tea.Cmd) {
	if m.recording {
		m.status = "Already recording"
		return m, nil
	}
	if target < -1 || target >= len(m.clips) {
		m.status = "No clip selected to re-record"
		return m, nil
	}

	file := m.newClipFile()
	path := filepath.Join(m.cfg.DataDir, file)
	if err := m.recorder.Start(path); err != nil {
		m.status = "Record failed: " + err.Error()
		return m, nil
	}

	m.recording = true
	m.recordTarget = target
	m.recordFile = file
	if target < 0 {
		m.recordingName = m.uniqueClipName()
		m.status = fmt.Sprintf("Recording %q... press s or enter to stop", m.recordingName)
	} else {
		m.recordingName = m.clips[target].Name
		m.status = fmt.Sprintf("Re-recording %q... press s or enter to stop", m.recordingName)
	}
	return m, nil
}

func (m *Model) stopRecording() (tea.Model, tea.Cmd) {
	if !m.recording {
		return m, nil
	}

	target := m.recordTarget
	file := m.recordFile
	name := m.recordingName
	err := m.recorder.Stop()

	m.recording = false
	m.recordTarget = -1
	m.recordFile = ""
	m.recordingName = ""

	newPath := filepath.Join(m.cfg.DataDir, file)
	if err != nil {
		_ = os.Remove(newPath)
		m.status = "Recording failed: " + err.Error()
		return m, nil
	}

	if target < 0 {
		m.clips = append(m.clips, Clip{Name: name, File: file})
		m.cursor = len(m.clips) - 1
		m.saveWithStatus(fmt.Sprintf("Recorded %q", name))
		return m, nil
	}

	if target >= len(m.clips) {
		_ = os.Remove(newPath)
		m.status = "Re-record target no longer exists"
		return m, nil
	}

	oldFile := m.clips[target].File
	if oldFile != "" && oldFile != file {
		_ = os.Remove(filepath.Join(m.cfg.DataDir, oldFile))
	}
	m.clips[target].File = file
	m.cursor = target
	m.saveWithStatus(fmt.Sprintf("Re-recorded %q", m.clips[target].Name))
	return m, nil
}

func (m *Model) playCommand(clip Clip) *exec.Cmd {
	return exec.Command(m.cfg.Mpv, m.clipPath(clip))
}

func (m *Model) playSelected() (tea.Model, tea.Cmd) {
	if len(m.clips) == 0 {
		m.status = "No clips to play"
		return m, nil
	}
	clip := m.clips[m.cursor]
	cmd := m.playCommand(clip)
	m.status = fmt.Sprintf("Playing %q", clip.Name)
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
		return playbackDoneMsg{err: err}
	})
}

func (m *Model) startExport() (tea.Model, tea.Cmd) {
	if m.exporting {
		m.status = "Export already in progress"
		return m, nil
	}
	if len(m.clips) == 0 {
		m.status = "No clips to export"
		return m, nil
	}

	files := make([]string, 0, len(m.clips))
	for _, clip := range m.clips {
		files = append(files, m.clipPath(clip))
	}
	outPath := filepath.Join(m.cfg.DataDir, "export.mp3")
	ffmpeg := m.cfg.Ffmpeg
	m.exporting = true
	m.status = "Exporting to " + outPath + "..."
	return m, func() tea.Msg {
		err := ExportMP3(ffmpeg, files, outPath)
		return exportDoneMsg{path: outPath, err: err}
	}
}

func (m *Model) clipPath(clip Clip) string {
	return filepath.Join(m.cfg.DataDir, clip.File)
}

func (m *Model) newClipFile() string {
	now := time.Now().UnixNano()
	for i := 0; ; i++ {
		name := fmt.Sprintf("clip-%d-%d.wav", now, i)
		if _, err := os.Stat(filepath.Join(m.cfg.DataDir, name)); errors.Is(err, os.ErrNotExist) {
			return name
		}
	}
}

func (m *Model) uniqueClipName() string {
	used := make(map[string]bool, len(m.clips))
	for _, clip := range m.clips {
		used[clip.Name] = true
	}
	for i := 1; ; i++ {
		name := fmt.Sprintf("Clip %d", i)
		if !used[name] {
			return name
		}
	}
}

func (m *Model) persist() error {
	return saveState(m.cfg.DataDir, State{Clips: m.clips})
}

func (m *Model) saveWithStatus(status string) {
	if err := m.persist(); err != nil {
		m.status = "Save failed: " + err.Error()
		return
	}
	m.status = status
}

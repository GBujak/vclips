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

type promptMode int

const (
	promptNone promptMode = iota
	promptExport
	promptQuitSave
	promptConfirmDiscard
)

type playbackDoneMsg struct {
	err error
}

type exportDoneMsg struct {
	path   string
	err    error
	quit   bool
	prompt promptMode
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

	recorder       Recorder
	monitor        Monitor
	monitorEnabled bool // user preference toggled with m
	monitoring     bool // whether the monitor is active during this recording

	exporting bool
	status    string

	promptMode    promptMode
	fileNameInput []rune
	discardReturn promptMode

	width  int
	height int
}

// NewModel creates the model, ensures the temporary data directory exists, and
// loads any in-memory persisted state.
func NewModel(cfg Config) (*Model, error) {
	if cfg.PwRecord == "" {
		cfg.PwRecord = "pw-record"
	}
	if cfg.PwPlay == "" {
		cfg.PwPlay = "pw-play"
	}
	if cfg.Mpv == "" {
		cfg.Mpv = "mpv"
	}
	if cfg.Ffmpeg == "" {
		cfg.Ffmpeg = "ffmpeg"
	}

	if cfg.OutputDir == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("resolve working directory: %w", err)
		}
		cfg.OutputDir = cwd
	} else {
		absOut, err := filepath.Abs(cfg.OutputDir)
		if err != nil {
			return nil, fmt.Errorf("resolve output dir: %w", err)
		}
		cfg.OutputDir = absOut
	}

	createdTempDir := false
	if cfg.DataDir == "" {
		dir, err := newTempDataDir()
		if err != nil {
			return nil, err
		}
		cfg.DataDir = dir
		createdTempDir = true
	} else {
		absDir, err := filepath.Abs(cfg.DataDir)
		if err != nil {
			return nil, fmt.Errorf("resolve data dir: %w", err)
		}
		cfg.DataDir = absDir
		if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
			return nil, fmt.Errorf("create data dir: %w", err)
		}
	}

	state, err := loadState(cfg.DataDir)
	if err != nil {
		if createdTempDir {
			_ = os.RemoveAll(cfg.DataDir)
		}
		return nil, err
	}

	m := &Model{
		cfg:            cfg,
		clips:          state.Clips,
		recorder:       NewProcessRecorder(cfg.PwRecord),
		monitor:        NewLiveMonitor(cfg.PwRecord, cfg.PwPlay),
		monitorEnabled: true,
		recordTarget:   -1,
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
			if msg.prompt != promptNone {
				m.promptMode = msg.prompt
			}
			return m, nil
		}
		m.status = "Exported to " + msg.path
		m.fileNameInput = nil
		if msg.quit {
			m.promptMode = promptNone
			m.cleanupDataDir()
			return m, tea.Quit
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.exporting {
		return m, nil
	}
	if m.promptMode != promptNone {
		return m.handlePromptKey(msg)
	}
	if m.renaming {
		return m.handleRenameKey(msg)
	}

	if m.recording {
		switch msg.String() {
		case "s", "enter":
			return m.stopRecording()
		case "q", "ctrl+c":
			m.stopRecording()
			return m.startQuitPrompt()
		case "m":
			m.toggleMonitor()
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
			m.showHelp = false
			return m.startQuitPrompt()
		}
		return m, nil
	}

	switch msg.String() {
	case "q", "ctrl+c":
		return m.startQuitPrompt()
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
	case "m":
		m.toggleMonitor()
		return m, nil
	case "p", "enter":
		return m.playSelected()
	case "P":
		return m.playAll()
	case "d":
		m.deleteSelected()
		return m, nil
	case "e":
		m.startRename()
		return m, nil
	case "x":
		return m.startExportPrompt()
	}
	return m, nil
}

func (m *Model) startQuitPrompt() (tea.Model, tea.Cmd) {
	m.showHelp = false
	m.renaming = false
	m.renameInput = nil
	m.promptMode = promptQuitSave
	m.fileNameInput = nil
	m.discardReturn = promptNone
	m.status = ""
	return m, nil
}

func (m *Model) startExportPrompt() (tea.Model, tea.Cmd) {
	if len(m.clips) == 0 {
		m.status = "No clips to export"
		return m, nil
	}
	m.showHelp = false
	m.promptMode = promptExport
	m.fileNameInput = nil
	m.discardReturn = promptNone
	m.status = ""
	return m, nil
}

func (m *Model) handlePromptKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.promptMode {
	case promptConfirmDiscard:
		switch msg.String() {
		case "y", "Y":
			m.promptMode = promptNone
			m.cleanupDataDir()
			return m, tea.Quit
		case "n", "N", "esc", "ctrl+c":
			next := m.discardReturn
			if next == promptNone {
				next = promptQuitSave
			}
			m.promptMode = next
			m.discardReturn = promptNone
			if next == promptQuitSave {
				m.status = "Enter a file name to save and quit, or ctrl+d to exit without saving"
			} else {
				m.status = "Discard cancelled"
			}
			return m, nil
		}
		return m, nil

	case promptExport, promptQuitSave:
		switch msg.Type {
		case tea.KeyEsc:
			was := m.promptMode
			m.promptMode = promptNone
			m.fileNameInput = nil
			if was == promptQuitSave {
				m.status = "Quit cancelled"
			} else {
				m.status = "Export cancelled"
			}
			return m, nil
		case tea.KeyEnter:
			return m.submitPrompt()
		case tea.KeyCtrlD:
			if m.promptMode == promptQuitSave {
				m.discardReturn = promptQuitSave
				m.promptMode = promptConfirmDiscard
				m.status = ""
			}
			return m, nil
		case tea.KeyCtrlC:
			m.discardReturn = m.promptMode
			m.promptMode = promptConfirmDiscard
			m.status = ""
			return m, nil
		case tea.KeyBackspace:
			if len(m.fileNameInput) > 0 {
				m.fileNameInput = m.fileNameInput[:len(m.fileNameInput)-1]
			}
			return m, nil
		case tea.KeyCtrlU:
			m.fileNameInput = nil
			return m, nil
		case tea.KeyRunes:
			m.fileNameInput = append(m.fileNameInput, msg.Runes...)
			return m, nil
		case tea.KeySpace:
			m.fileNameInput = append(m.fileNameInput, ' ')
			return m, nil
		}
	}
	return m, nil
}

func (m *Model) submitPrompt() (tea.Model, tea.Cmd) {
	raw := string(m.fileNameInput)
	if m.promptMode == promptQuitSave && strings.TrimSpace(raw) == "" {
		m.discardReturn = promptQuitSave
		m.promptMode = promptConfirmDiscard
		m.status = ""
		return m, nil
	}

	name, err := normalizeMP3Name(raw)
	if err != nil {
		m.status = "File name error: " + err.Error()
		return m, nil
	}
	if len(m.clips) == 0 {
		m.status = "No clips to export"
		return m, nil
	}

	outPath := filepath.Join(m.cfg.OutputDir, name)
	if m.promptMode == promptQuitSave {
		return m, m.beginExport(outPath, promptQuitSave, true)
	}
	return m, m.beginExport(outPath, promptExport, false)
}

func (m *Model) handleRenameKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		m.renaming = false
		m.renameInput = nil
		return m.startQuitPrompt()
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
	m.monitoring = false
	if m.monitorEnabled && m.monitor != nil {
		if err := m.monitor.Start(); err == nil {
			m.monitoring = true
		}
	}
	if target < 0 {
		m.recordingName = m.uniqueClipName()
	} else {
		m.recordingName = m.clips[target].Name
	}
	m.status = m.recordingStatus()
	return m, nil
}

func (m *Model) recordingStatus() string {
	action := "Recording"
	if m.recordTarget >= 0 {
		action = "Re-recording"
	}
	monitorState := "monitor off"
	if m.monitoring {
		monitorState = "monitor on"
	}
	return fmt.Sprintf("%s %q... press s or enter to stop (%s)", action, m.recordingName, monitorState)
}

// toggleMonitor flips live monitoring for the current and subsequent
// recordings. When turned on mid-recording it starts immediately.
func (m *Model) toggleMonitor() {
	m.monitorEnabled = !m.monitorEnabled
	if !m.recording {
		if m.monitorEnabled {
			m.status = "Live monitoring on"
		} else {
			m.status = "Live monitoring off"
		}
		return
	}
	if m.monitorEnabled {
		if m.monitor != nil {
			if err := m.monitor.Start(); err == nil {
				m.monitoring = true
			} else {
				m.monitoring = false
			}
		}
	} else if m.monitoring {
		if m.monitor != nil {
			m.monitor.Stop()
		}
		m.monitoring = false
	}
	m.status = m.recordingStatus()
}

func (m *Model) stopRecording() (tea.Model, tea.Cmd) {
	if !m.recording {
		return m, nil
	}

	target := m.recordTarget
	file := m.recordFile
	name := m.recordingName
	if m.monitoring && m.monitor != nil {
		m.monitor.Stop()
	}
	m.monitoring = false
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

	if target >= 0 && target >= len(m.clips) {
		_ = os.Remove(newPath)
		m.status = "Re-record target no longer exists"
		return m, nil
	}

	if err := NormalizeAudio(m.cfg.Ffmpeg, newPath); err != nil {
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

func (m *Model) previewPath() string {
	return filepath.Join(m.cfg.DataDir, "preview.mp3")
}

// playAll joins the current clip list into a fresh temporary MP3 on every call,
// then plays it with mpv.
func (m *Model) playAll() (tea.Model, tea.Cmd) {
	if len(m.clips) == 0 {
		m.status = "No clips to play"
		return m, nil
	}
	files := make([]string, 0, len(m.clips))
	for _, clip := range m.clips {
		files = append(files, m.clipPath(clip))
	}
	outPath := m.previewPath()
	// Always rebuild from scratch so changes to the clip list are picked up
	// and a failed join never leaves a stale preview behind.
	_ = os.Remove(outPath)
	if err := ExportMP3(m.cfg.Ffmpeg, files, outPath); err != nil {
		_ = os.Remove(outPath)
		m.status = "Preview failed: " + err.Error()
		return m, nil
	}
	cmd := exec.Command(m.cfg.Mpv, outPath)
	m.status = "Playing all clips"
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
		return playbackDoneMsg{err: err}
	})
}

func (m *Model) beginExport(outPath string, returnPrompt promptMode, quitOnSuccess bool) tea.Cmd {
	files := make([]string, 0, len(m.clips))
	for _, clip := range m.clips {
		files = append(files, m.clipPath(clip))
	}
	ffmpeg := m.cfg.Ffmpeg
	m.exporting = true
	m.promptMode = promptNone
	m.status = "Exporting to " + outPath + "..."
	return func() tea.Msg {
		err := ExportMP3(ffmpeg, files, outPath)
		return exportDoneMsg{
			path:   outPath,
			err:    err,
			quit:   quitOnSuccess,
			prompt: returnPrompt,
		}
	}
}

func (m *Model) clipPath(clip Clip) string {
	return filepath.Join(m.cfg.DataDir, clip.File)
}

func (m *Model) newClipFile() string {
	now := time.Now().UnixNano()
	for i := 0; ; i++ {
		name := fmt.Sprintf("clip-%d-%d.wav", now, i)
		if _, err := os.Stat(filepath.Join(m.cfg.DataDir, name)); err != nil {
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

func (m *Model) cleanupDataDir() {
	if m.cfg.DataDir != "" {
		_ = os.RemoveAll(m.cfg.DataDir)
	}
}

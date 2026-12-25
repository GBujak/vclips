package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func mockPath(t *testing.T, name string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("mock", name))
	if err != nil {
		t.Fatalf("resolve mock path: %v", err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("mock %s missing: %v", name, err)
	}
	return p
}

func newTestModel(t *testing.T, mutate func(*Config)) *Model {
	t.Helper()
	cfg := Config{
		DataDir:   t.TempDir(),
		OutputDir: t.TempDir(),
		PwRecord:  mockPath(t, "pw-record"),
		PwPlay:    mockPath(t, "pw-play"),
		Mpv:       mockPath(t, "mpv"),
		Ffmpeg:    mockPath(t, "ffmpeg"),
	}
	if mutate != nil {
		mutate(&cfg)
	}
	m, err := NewModel(cfg)
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	t.Cleanup(func() {
		if m.monitoring && m.monitor != nil {
			m.monitor.Stop()
		}
		if m.recording {
			_ = m.recorder.Stop()
		}
	})
	return m
}

func keyRunes(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func pressKey(m *Model, msg tea.KeyMsg) tea.Cmd {
	_, cmd := m.Update(msg)
	return cmd
}

func seedClip(t *testing.T, m *Model, name string) Clip {
	t.Helper()
	file := m.newClipFile()
	path := filepath.Join(m.cfg.DataDir, file)
	if err := os.WriteFile(path, []byte("audio-"+name), 0o644); err != nil {
		t.Fatalf("write clip file: %v", err)
	}
	clip := Clip{Name: name, File: file}
	m.clips = append(m.clips, clip)
	if err := m.persist(); err != nil {
		t.Fatalf("persist: %v", err)
	}
	return clip
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if info, err := os.Stat(path); err == nil && info.Size() > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for file %s", path)
}

func TestNavigationAndReorder(t *testing.T) {
	m := newTestModel(t, nil)
	seedClip(t, m, "Alpha")
	seedClip(t, m, "Bravo")
	seedClip(t, m, "Charlie")

	// j / k navigation with clamping.
	pressKey(m, keyRunes("j"))
	if m.cursor != 1 {
		t.Fatalf("cursor after j = %d, want 1", m.cursor)
	}
	pressKey(m, keyRunes("j"))
	pressKey(m, keyRunes("j"))
	if m.cursor != 2 {
		t.Fatalf("cursor should clamp at 2, got %d", m.cursor)
	}
	pressKey(m, keyRunes("k"))
	if m.cursor != 1 {
		t.Fatalf("cursor after k = %d, want 1", m.cursor)
	}
	pressKey(m, tea.KeyMsg{Type: tea.KeyUp})
	if m.cursor != 0 {
		t.Fatalf("cursor after up = %d, want 0", m.cursor)
	}
	pressKey(m, tea.KeyMsg{Type: tea.KeyDown})
	if m.cursor != 1 {
		t.Fatalf("cursor after down = %d, want 1", m.cursor)
	}

	// K moves Bravo up.
	pressKey(m, keyRunes("K"))
	wantNames(t, m, []string{"Bravo", "Alpha", "Charlie"})
	if m.cursor != 0 {
		t.Fatalf("cursor after K = %d, want 0", m.cursor)
	}

	// K at top is a no-op.
	pressKey(m, keyRunes("K"))
	wantNames(t, m, []string{"Bravo", "Alpha", "Charlie"})

	// J moves Bravo down.
	pressKey(m, keyRunes("J"))
	wantNames(t, m, []string{"Alpha", "Bravo", "Charlie"})
	if m.cursor != 1 {
		t.Fatalf("cursor after J = %d, want 1", m.cursor)
	}

	// J on the last clip is a no-op.
	m.cursor = 2
	pressKey(m, keyRunes("J"))
	wantNames(t, m, []string{"Alpha", "Bravo", "Charlie"})
	if m.cursor != 2 {
		t.Fatalf("cursor after no-op J = %d, want 2", m.cursor)
	}

	// Reordered list is persisted.
	state, err := loadState(m.cfg.DataDir)
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	got := make([]string, len(state.Clips))
	for i, c := range state.Clips {
		got[i] = c.Name
	}
	if strings.Join(got, ",") != "Alpha,Bravo,Charlie" {
		t.Fatalf("persisted order = %v", got)
	}

	// View is vertical and in list order.
	m.cursor = 0
	pressKey(m, keyRunes("J")) // move Alpha down -> Bravo, Alpha, Charlie
	view := m.View()
	iBravo := strings.Index(view, "1. Bravo")
	iAlpha := strings.Index(view, "2. Alpha")
	iCharlie := strings.Index(view, "3. Charlie")
	if iBravo < 0 || iAlpha < 0 || iCharlie < 0 || !(iBravo < iAlpha && iAlpha < iCharlie) {
		t.Fatalf("view is not vertical in list order:\n%s", view)
	}
}

func wantNames(t *testing.T, m *Model, want []string) {
	t.Helper()
	if len(m.clips) != len(want) {
		t.Fatalf("clip count = %d, want %d", len(m.clips), len(want))
	}
	for i, name := range want {
		if m.clips[i].Name != name {
			t.Fatalf("clip %d = %q, want %q (all: %v)", i, m.clips[i].Name, name, clipNames(m))
		}
	}
}

func clipNames(m *Model) []string {
	names := make([]string, len(m.clips))
	for i, c := range m.clips {
		names[i] = c.Name
	}
	return names
}

func TestDeleteClip(t *testing.T) {
	m := newTestModel(t, nil)
	a := seedClip(t, m, "Alpha")
	b := seedClip(t, m, "Bravo")
	seedClip(t, m, "Charlie")

	m.cursor = 1
	pressKey(m, keyRunes("d"))
	wantNames(t, m, []string{"Alpha", "Charlie"})
	if m.cursor != 1 {
		t.Fatalf("cursor after delete = %d, want 1", m.cursor)
	}
	if _, err := os.Stat(m.clipPath(b)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted clip file should be removed, stat err = %v", err)
	}
	if _, err := os.Stat(m.clipPath(a)); err != nil {
		t.Fatalf("unrelated clip file should remain: %v", err)
	}

	// Deleting the last item moves the cursor back.
	pressKey(m, keyRunes("d"))
	wantNames(t, m, []string{"Alpha"})
	if m.cursor != 0 {
		t.Fatalf("cursor after deleting last = %d, want 0", m.cursor)
	}

	// State reflects deletions.
	state, err := loadState(m.cfg.DataDir)
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	if len(state.Clips) != 1 || state.Clips[0].Name != "Alpha" {
		t.Fatalf("persisted clips after delete = %+v", state.Clips)
	}

	// Deleting with missing file still removes the entry.
	if err := os.Remove(m.clipPath(a)); err != nil {
		t.Fatalf("remove fixture: %v", err)
	}
	pressKey(m, keyRunes("d"))
	if len(m.clips) != 0 {
		t.Fatalf("clips should be empty, got %v", clipNames(m))
	}
	// Delete on empty list is a no-op.
	pressKey(m, keyRunes("d"))
	if len(m.clips) != 0 {
		t.Fatalf("delete on empty list changed clips: %v", clipNames(m))
	}
}

func TestRenameClip(t *testing.T) {
	m := newTestModel(t, nil)
	seedClip(t, m, "Alpha")
	seedClip(t, m, "Bravo")

	pressKey(m, keyRunes("e"))
	if !m.renaming || string(m.renameInput) != "Alpha" {
		t.Fatalf("rename mode not initialized: renaming=%v input=%q", m.renaming, string(m.renameInput))
	}

	// Empty name is rejected and stays in rename mode.
	for range []rune("Alpha") {
		pressKey(m, tea.KeyMsg{Type: tea.KeyBackspace})
	}
	pressKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.renaming {
		t.Fatal("empty rename should keep rename mode open")
	}
	if m.clips[0].Name != "Alpha" {
		t.Fatalf("name changed on empty input: %q", m.clips[0].Name)
	}

	// Type a name with a space and save.
	pressKey(m, keyRunes("My"))
	pressKey(m, tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
	pressKey(m, keyRunes("Clip"))
	if got := string(m.renameInput); got != "My Clip" {
		t.Fatalf("rename input = %q, want %q", got, "My Clip")
	}
	pressKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.renaming {
		t.Fatal("enter should finish rename")
	}
	if m.clips[0].Name != "My Clip" {
		t.Fatalf("renamed clip = %q, want %q", m.clips[0].Name, "My Clip")
	}

	state, err := loadState(m.cfg.DataDir)
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	if state.Clips[0].Name != "My Clip" {
		t.Fatalf("persisted name = %q", state.Clips[0].Name)
	}

	// Escape cancels a rename.
	m.cursor = 1
	pressKey(m, keyRunes("e"))
	pressKey(m, tea.KeyMsg{Type: tea.KeyCtrlU})
	pressKey(m, keyRunes("Nope"))
	pressKey(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.renaming {
		t.Fatal("esc should leave rename mode")
	}
	if m.clips[1].Name != "Bravo" {
		t.Fatalf("cancelled rename changed name to %q", m.clips[1].Name)
	}

	// Rename with no clips is a no-op.
	m.clips = nil
	m.cursor = 0
	pressKey(m, keyRunes("e"))
	if m.renaming {
		t.Fatal("rename should not start without clips")
	}
}

func TestHelpOverlay(t *testing.T) {
	m := newTestModel(t, nil)
	seedClip(t, m, "Alpha")

	pressKey(m, keyRunes("?"))
	if !m.showHelp {
		t.Fatal("? should show help")
	}
	help := m.View()
	for _, want := range []string{
		"j / down", "k / up", "J ", "K ",
		"Record new clip", "Stop recording", "Re-record selected clip",
		"Play selected clip", "Rename selected clip", "Delete selected clip",
		"Export all clips", "Toggle this help", "Save as MP3 and quit",
		m.cfg.DataDir, m.cfg.OutputDir,
	} {
		if !strings.Contains(help, want) {
			t.Errorf("help view missing %q:\n%s", want, help)
		}
	}

	// Navigation keys are ignored while help is open.
	pressKey(m, keyRunes("j"))
	if m.cursor != 0 {
		t.Fatalf("j while help open moved cursor to %d", m.cursor)
	}

	pressKey(m, keyRunes("?"))
	if m.showHelp {
		t.Fatal("? should close help")
	}
	if strings.Contains(m.View(), "keyboard shortcuts") {
		t.Fatal("normal view should not show help")
	}

	// esc also closes help.
	pressKey(m, keyRunes("?"))
	pressKey(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.showHelp {
		t.Fatal("esc should close help")
	}

	// q opens the save/quit prompt even from help.
	pressKey(m, keyRunes("?"))
	if cmd := pressKey(m, keyRunes("q")); cmd != nil {
		t.Fatal("q in help should not quit immediately")
	}
	if m.showHelp {
		t.Fatal("help should close when quit prompt opens")
	}
	if m.promptMode != promptQuitSave {
		t.Fatalf("promptMode = %v, want promptQuitSave", m.promptMode)
	}
}

func TestRecordNewClipWithMock(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "mock.log")
	t.Setenv("VCLIPS_MOCK_LOG", logPath)

	m := newTestModel(t, nil)
	pressKey(m, keyRunes("r"))
	if !m.recording {
		t.Fatalf("model should be recording, status=%q", m.status)
	}
	if m.recordTarget != -1 || m.recordingName != "Clip 1" {
		t.Fatalf("record state target=%d name=%q", m.recordTarget, m.recordingName)
	}
	if !strings.Contains(m.View(), "RECORDING") {
		t.Fatalf("view should show recording state:\n%s", m.View())
	}

	pendingPath := filepath.Join(m.cfg.DataDir, m.recordFile)
	waitForFile(t, pendingPath)

	// Keys other than stop are ignored while recording.
	pressKey(m, keyRunes("j"))
	pressKey(m, keyRunes("d"))
	if len(m.clips) != 0 {
		t.Fatalf("clips changed during recording: %v", clipNames(m))
	}

	pressKey(m, keyRunes("s"))
	if m.recording {
		t.Fatal("s should stop recording")
	}
	wantNames(t, m, []string{"Clip 1"})
	if _, err := os.Stat(pendingPath); err != nil {
		t.Fatalf("recorded file missing: %v", err)
	}
	state, err := loadState(m.cfg.DataDir)
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	if len(state.Clips) != 1 || state.Clips[0].Name != "Clip 1" {
		t.Fatalf("persisted state = %+v", state.Clips)
	}

	// Second clip is named uniquely and appended; enter also stops recording.
	pressKey(m, keyRunes("r"))
	if m.recordingName != "Clip 2" {
		t.Fatalf("second recording name = %q, want Clip 2", m.recordingName)
	}
	waitForFile(t, filepath.Join(m.cfg.DataDir, m.recordFile))
	pressKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	wantNames(t, m, []string{"Clip 1", "Clip 2"})
	if m.cursor != 1 {
		t.Fatalf("cursor after recording = %d, want 1", m.cursor)
	}

	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read mock log: %v", err)
	}
	logText := string(logData)
	if !strings.Contains(logText, "pw-record") {
		t.Fatalf("mock pw-record was not logged:\n%s", logData)
	}
	if !strings.Contains(logText, "-af afftdn=nf=-25,loudnorm") {
		t.Fatalf("recorded audio was not denoised and normalized with ffmpeg:\n%s", logData)
	}
}

func TestRecordNormalizationFailureWithMock(t *testing.T) {
	t.Setenv("VCLIPS_MOCK_FFMPEG_FAIL", "1")
	m := newTestModel(t, nil)
	pressKey(m, keyRunes("r"))
	waitForFile(t, filepath.Join(m.cfg.DataDir, m.recordFile))
	pendingPath := filepath.Join(m.cfg.DataDir, m.recordFile)

	pressKey(m, keyRunes("s"))
	if m.recording {
		t.Fatal("recording should be stopped")
	}
	if len(m.clips) != 0 {
		t.Fatalf("unnormalized recording should not be kept: %v", clipNames(m))
	}
	if _, err := os.Stat(pendingPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed recording file should be removed, err=%v", err)
	}
	if !strings.Contains(m.status, "Recording failed") {
		t.Fatalf("status = %q", m.status)
	}
}

func TestRecordQuitStopsRecorder(t *testing.T) {
	m := newTestModel(t, nil)
	pressKey(m, keyRunes("r"))
	waitForFile(t, filepath.Join(m.cfg.DataDir, m.recordFile))

	cmd := pressKey(m, keyRunes("q"))
	if cmd != nil {
		t.Fatal("q while recording should open the save/quit prompt, not quit immediately")
	}
	if m.recording {
		t.Fatal("q should stop recording")
	}
	if len(m.clips) != 1 {
		t.Fatalf("clips after q = %v", clipNames(m))
	}
	if m.promptMode != promptQuitSave {
		t.Fatalf("promptMode = %v, want promptQuitSave", m.promptMode)
	}
}

func TestReRecordReplacesSelectedClip(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "mock.log")
	t.Setenv("VCLIPS_MOCK_LOG", logPath)

	m := newTestModel(t, nil)
	a := seedClip(t, m, "Alpha")
	b := seedClip(t, m, "Bravo")
	oldBPath := m.clipPath(b)

	m.cursor = 1
	pressKey(m, keyRunes("R"))
	if !m.recording || m.recordTarget != 1 || m.recordingName != "Bravo" {
		t.Fatalf("re-record state recording=%v target=%d name=%q", m.recording, m.recordTarget, m.recordingName)
	}
	newFile := m.recordFile
	if newFile == b.File {
		t.Fatal("re-record should use a new file name")
	}
	newPath := filepath.Join(m.cfg.DataDir, newFile)
	waitForFile(t, newPath)

	pressKey(m, keyRunes("s"))
	if m.recording {
		t.Fatal("recording should be stopped")
	}
	if len(m.clips) != 2 {
		t.Fatalf("clip count = %d, want 2", len(m.clips))
	}
	if m.clips[0] != a {
		t.Fatalf("first clip changed: %+v", m.clips[0])
	}
	if m.clips[1].Name != "Bravo" || m.clips[1].File != newFile {
		t.Fatalf("re-recorded clip = %+v, want name Bravo file %s", m.clips[1], newFile)
	}
	if m.cursor != 1 {
		t.Fatalf("cursor after re-record = %d, want 1", m.cursor)
	}
	if _, err := os.Stat(oldBPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old clip file should be removed, stat err = %v", err)
	}
	if _, err := os.Stat(newPath); err != nil {
		t.Fatalf("new clip file missing: %v", err)
	}

	state, err := loadState(m.cfg.DataDir)
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	if len(state.Clips) != 2 || state.Clips[1].File != newFile {
		t.Fatalf("persisted clips = %+v", state.Clips)
	}
}

func TestReRecordWithoutClips(t *testing.T) {
	m := newTestModel(t, nil)
	pressKey(m, keyRunes("R"))
	if m.recording {
		t.Fatal("R without clips should not start recording")
	}
	if !strings.Contains(m.status, "No clip") {
		t.Fatalf("status = %q", m.status)
	}
}

type fakeRecorder struct {
	startErr error
	stopErr  error
	started  []string
	stops    int
}

func (f *fakeRecorder) Start(path string) error {
	if f.startErr != nil {
		return f.startErr
	}
	f.started = append(f.started, path)
	return nil
}

func (f *fakeRecorder) Stop() error {
	f.stops++
	return f.stopErr
}

func TestRecordingErrorsWithFakeRecorder(t *testing.T) {
	m := newTestModel(t, nil)
	m.recorder = &fakeRecorder{startErr: errors.New("no microphone")}
	pressKey(m, keyRunes("r"))
	if m.recording {
		t.Fatal("recording should not be active after start error")
	}
	if !strings.Contains(m.status, "Record failed") {
		t.Fatalf("status = %q", m.status)
	}

	fr := &fakeRecorder{stopErr: errors.New("device vanished")}
	m.recorder = fr
	pressKey(m, keyRunes("r"))
	if !m.recording {
		t.Fatal("recording should be active")
	}
	// Simulate pw-record having created a partial file.
	pending := filepath.Join(m.cfg.DataDir, m.recordFile)
	if err := os.WriteFile(pending, []byte("partial"), 0o644); err != nil {
		t.Fatalf("write partial: %v", err)
	}
	pressKey(m, keyRunes("s"))
	if m.recording {
		t.Fatal("recording should be stopped even on error")
	}
	if len(m.clips) != 0 {
		t.Fatalf("failed recording should not add clip: %v", clipNames(m))
	}
	if _, err := os.Stat(pending); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial recording file should be removed, err=%v", err)
	}
	if !strings.Contains(m.status, "Recording failed") {
		t.Fatalf("status = %q", m.status)
	}
	if fr.stops != 1 {
		t.Fatalf("stop calls = %d, want 1", fr.stops)
	}
}

func TestPlayback(t *testing.T) {
	m := newTestModel(t, nil)
	if cmd := pressKey(m, keyRunes("p")); cmd != nil {
		t.Fatal("play with no clips should return nil command")
	}
	if !strings.Contains(m.status, "No clips") {
		t.Fatalf("status = %q", m.status)
	}

	clip := seedClip(t, m, "Alpha")
	cmd := pressKey(m, keyRunes("p"))
	if cmd == nil {
		t.Fatal("play should return a command")
	}
	if !strings.Contains(m.status, "Playing") {
		t.Fatalf("status = %q", m.status)
	}

	playCmd := m.playCommand(clip)
	if playCmd.Args[0] != m.cfg.Mpv {
		t.Fatalf("player binary = %q, want %q", playCmd.Args[0], m.cfg.Mpv)
	}
	if len(playCmd.Args) != 2 || playCmd.Args[1] != m.clipPath(clip) {
		t.Fatalf("player args = %v", playCmd.Args)
	}

	m.Update(playbackDoneMsg{err: nil})
	if !strings.Contains(m.status, "Playback finished") {
		t.Fatalf("status after playback = %q", m.status)
	}
	m.Update(playbackDoneMsg{err: errors.New("boom")})
	if !strings.Contains(m.status, "Playback failed") {
		t.Fatalf("status after playback error = %q", m.status)
	}
}

func TestPreviewAllRebuildsEveryPress(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "mock.log")
	t.Setenv("VCLIPS_MOCK_LOG", logPath)

	m := newTestModel(t, nil)
	if cmd := pressKey(m, keyRunes("P")); cmd != nil {
		t.Fatal("preview with no clips should return nil command")
	}
	if !strings.Contains(m.status, "No clips") {
		t.Fatalf("status = %q", m.status)
	}

	a := seedClip(t, m, "Alpha")
	b := seedClip(t, m, "Bravo")
	cmd := pressKey(m, keyRunes("P"))
	if cmd == nil {
		t.Fatal("preview should return a playback command")
	}
	preview := m.previewPath()
	if filepath.Dir(preview) != m.cfg.DataDir {
		t.Fatalf("preview path %q not in temp dir %q", preview, m.cfg.DataDir)
	}
	if _, err := os.Stat(preview); err != nil {
		t.Fatalf("preview file missing: %v", err)
	}
	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read mock log: %v", err)
	}
	log := string(logData)
	if strings.Count(log, "ffmpeg") != 1 {
		t.Fatalf("expected one ffmpeg join, log:\n%s", log)
	}
	if !strings.Contains(log, m.clipPath(a)) || !strings.Contains(log, m.clipPath(b)) || !strings.Contains(log, preview) {
		t.Fatalf("join args missing clips or preview path:\n%s", log)
	}

	// Reordering the clip list must trigger a fresh join on the next press.
	m.clips[0], m.clips[1] = m.clips[1], m.clips[0]
	if cmd := pressKey(m, keyRunes("P")); cmd == nil {
		t.Fatal("second preview should return a playback command")
	}
	logData, err = os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read mock log: %v", err)
	}
	log = string(logData)
	lines := strings.Split(strings.TrimSpace(log), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "ffmpeg") || !strings.HasPrefix(lines[1], "ffmpeg") {
		t.Fatalf("expected a fresh ffmpeg join on every press, log:\n%s", log)
	}
	if strings.Index(lines[1], m.clipPath(b)) > strings.Index(lines[1], m.clipPath(a)) {
		t.Fatalf("second join did not use updated clip order:\n%s", lines[1])
	}
}

func TestExportWithMock(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "mock.log")
	t.Setenv("VCLIPS_MOCK_LOG", logPath)

	m := newTestModel(t, nil)
	if cmd := pressKey(m, keyRunes("x")); cmd != nil {
		t.Fatal("export with no clips should return nil command")
	}

	a := seedClip(t, m, "Alpha")
	b := seedClip(t, m, "Bravo")

	// x opens the export filename prompt.
	if cmd := pressKey(m, keyRunes("x")); cmd != nil {
		t.Fatal("x should only open the filename prompt")
	}
	if m.promptMode != promptExport {
		t.Fatalf("promptMode = %v, want promptExport", m.promptMode)
	}
	view := m.View()
	if !strings.Contains(view, "Export to MP3") || !strings.Contains(view, m.cfg.OutputDir) {
		t.Fatalf("export prompt view missing info:\n%s", view)
	}

	// Empty name is rejected and keeps the prompt open.
	if cmd := pressKey(m, tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil {
		t.Fatal("empty export name should not start an export")
	}
	if m.promptMode != promptExport || !strings.Contains(m.status, "File name error") {
		t.Fatalf("expected filename error, mode=%v status=%q", m.promptMode, m.status)
	}

	// Esc cancels the export prompt.
	pressKey(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.promptMode != promptNone || !strings.Contains(m.status, "Export cancelled") {
		t.Fatalf("esc did not cancel export prompt: mode=%v status=%q", m.promptMode, m.status)
	}

	// Type a name without .mp3; it should be appended automatically.
	pressKey(m, keyRunes("x"))
	pressKey(m, keyRunes("mix"))
	cmd := pressKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("enter in export prompt should return an export command")
	}
	if !m.exporting {
		t.Fatal("exporting flag should be set")
	}
	if m.promptMode != promptNone {
		t.Fatalf("prompt should close while exporting, got %v", m.promptMode)
	}
	// Keys are ignored while an export is in flight.
	if second := pressKey(m, keyRunes("x")); second != nil {
		t.Fatal("key presses while exporting should be ignored")
	}

	msg := cmd()
	exportMsg, ok := msg.(exportDoneMsg)
	if !ok {
		t.Fatalf("export command returned %T, want exportDoneMsg", msg)
	}
	if exportMsg.err != nil {
		t.Fatalf("export failed: %v", exportMsg.err)
	}
	_, afterCmd := m.Update(exportMsg)
	if afterCmd != nil {
		t.Fatal("manual export should not quit the app")
	}
	if m.exporting {
		t.Fatal("exporting flag should clear after done")
	}

	outPath := filepath.Join(m.cfg.OutputDir, "mix.mp3")
	info, err := os.Stat(outPath)
	if err != nil || info.Size() == 0 {
		t.Fatalf("exported mp3 missing or empty: info=%v err=%v", info, err)
	}
	if _, err := os.Stat(m.cfg.DataDir); err != nil {
		t.Fatalf("manual export should not clean up temp dir: %v", err)
	}
	if !strings.Contains(m.status, "Exported to") {
		t.Fatalf("status = %q", m.status)
	}

	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read mock log: %v", err)
	}
	logText := string(logData)
	for _, want := range []string{
		"ffmpeg", "-y", "-i " + m.clipPath(a), "-i " + m.clipPath(b),
		"-filter_complex", "[0:a][1:a]concat=n=2:v=0:a=1[out]",
		"-map [out]", "-c:a libmp3lame", outPath,
	} {
		if !strings.Contains(logText, want) {
			t.Errorf("ffmpeg mock log missing %q:\n%s", want, logText)
		}
	}
	if strings.Index(logText, m.clipPath(a)) > strings.Index(logText, m.clipPath(b)) {
		t.Fatalf("clips were not passed to ffmpeg in list order:\n%s", logText)
	}
}

func TestExportFailureWithMock(t *testing.T) {
	t.Setenv("VCLIPS_MOCK_FFMPEG_FAIL", "1")
	m := newTestModel(t, nil)
	seedClip(t, m, "Alpha")

	pressKey(m, keyRunes("x"))
	pressKey(m, keyRunes("badname"))
	cmd := pressKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("export should return a command")
	}
	msg := cmd()
	exportMsg, ok := msg.(exportDoneMsg)
	if !ok {
		t.Fatalf("export command returned %T", msg)
	}
	if exportMsg.err == nil {
		t.Fatal("export should fail when mock ffmpeg fails")
	}
	m.Update(exportMsg)
	if m.exporting {
		t.Fatal("exporting flag should clear on failure")
	}
	if !strings.Contains(m.status, "Export failed") {
		t.Fatalf("status = %q", m.status)
	}
	if m.promptMode != promptExport {
		t.Fatalf("failed export should restore prompt, got %v", m.promptMode)
	}
	if string(m.fileNameInput) != "badname" {
		t.Fatalf("failed export should preserve filename, got %q", string(m.fileNameInput))
	}
	if _, err := os.Stat(m.cfg.DataDir); err != nil {
		t.Fatalf("failed export should keep temp dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(m.cfg.OutputDir, "badname.mp3")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed export should not create output, stat err=%v", err)
	}
}

func TestMpvMockLogsInvocation(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "mock.log")
	t.Setenv("VCLIPS_MOCK_LOG", logPath)
	out, err := runCommand(mockPath(t, "mpv"), "/tmp/test-clip.wav")
	if err != nil {
		t.Fatalf("mock mpv: %v\n%s", err, out)
	}
	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(logData), "mpv /tmp/test-clip.wav") {
		t.Fatalf("mock log = %q", logData)
	}
}

func TestStatePersistence(t *testing.T) {
	dir := t.TempDir()

	// Missing state is empty.
	state, err := loadState(dir)
	if err != nil {
		t.Fatalf("load missing state: %v", err)
	}
	if len(state.Clips) != 0 {
		t.Fatalf("empty dir should return no clips: %+v", state.Clips)
	}

	clips := []Clip{{Name: "One", File: "one.wav"}, {Name: "Two", File: "two.wav"}}
	if err := saveState(dir, State{Clips: clips}); err != nil {
		t.Fatalf("saveState: %v", err)
	}
	loaded, err := loadState(dir)
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	if len(loaded.Clips) != 2 || loaded.Clips[0] != clips[0] || loaded.Clips[1] != clips[1] {
		t.Fatalf("loaded = %+v, want %+v", loaded.Clips, clips)
	}
	if _, err := os.Stat(statePath(dir) + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary state file should be gone: %v", err)
	}

	// NewModel reloads previously saved clips.
	cfg := Config{
		DataDir:   dir,
		OutputDir: t.TempDir(),
		PwRecord:  mockPath(t, "pw-record"),
		PwPlay:    mockPath(t, "pw-play"),
		Mpv:       mockPath(t, "mpv"),
		Ffmpeg:    mockPath(t, "ffmpeg"),
	}
	m, err := NewModel(cfg)
	if err != nil {
		t.Fatalf("NewModel: %v", err)
	}
	if len(m.clips) != 2 || m.clips[0].Name != "One" || m.clips[1].Name != "Two" {
		t.Fatalf("reloaded clips = %+v", m.clips)
	}

	// Corrupt state is reported.
	if err := os.WriteFile(statePath(dir), []byte("{not json"), 0o644); err != nil {
		t.Fatalf("write corrupt state: %v", err)
	}
	if _, err := loadState(dir); err == nil {
		t.Fatal("loadState should fail on corrupt JSON")
	}
	if _, err := NewModel(cfg); err == nil {
		t.Fatal("NewModel should fail on corrupt state")
	}
}

func TestQuitSavePromptExportsAndCleansUp(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "mock.log")
	t.Setenv("VCLIPS_MOCK_LOG", logPath)

	m := newTestModel(t, nil)
	seedClip(t, m, "Alpha")

	pressKey(m, keyRunes("q"))
	if m.promptMode != promptQuitSave {
		t.Fatalf("promptMode = %v, want promptQuitSave", m.promptMode)
	}
	view := m.View()
	if !strings.Contains(view, "Save mix as MP3 and quit") ||
		!strings.Contains(view, m.cfg.OutputDir) {
		t.Fatalf("quit prompt view missing info:\n%s", view)
	}

	pressKey(m, keyRunes("my"))
	pressKey(m, tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
	pressKey(m, keyRunes("mix"))
	cmd := pressKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("enter in quit prompt should start export")
	}
	msg := cmd()
	exportMsg, ok := msg.(exportDoneMsg)
	if !ok {
		t.Fatalf("export command returned %T, want exportDoneMsg", msg)
	}
	if exportMsg.err != nil {
		t.Fatalf("export failed: %v", exportMsg.err)
	}
	_, quitCmd := m.Update(exportMsg)
	if quitCmd == nil {
		t.Fatal("successful save-and-quit export should return a quit command")
	}

	outPath := filepath.Join(m.cfg.OutputDir, "my mix.mp3")
	info, err := os.Stat(outPath)
	if err != nil || info.Size() == 0 {
		t.Fatalf("exported mp3 missing or empty: info=%v err=%v", info, err)
	}
	if _, err := os.Stat(m.cfg.DataDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temp data dir should be cleaned up on save-and-quit, stat err=%v", err)
	}
	if !strings.Contains(m.status, "Exported to") {
		t.Fatalf("status = %q", m.status)
	}

	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read mock log: %v", err)
	}
	if !strings.Contains(string(logData), outPath) {
		t.Fatalf("ffmpeg mock log missing output path %q:\n%s", outPath, logData)
	}
}

func TestQuitPromptCancelAndDiscardConfirmation(t *testing.T) {
	m := newTestModel(t, nil)
	seedClip(t, m, "Alpha")

	// ctrl+c opens the save/quit prompt rather than quitting immediately.
	pressKey(m, tea.KeyMsg{Type: tea.KeyCtrlC})
	if m.promptMode != promptQuitSave {
		t.Fatalf("ctrl+c promptMode = %v, want promptQuitSave", m.promptMode)
	}
	pressKey(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.promptMode != promptNone {
		t.Fatalf("esc promptMode = %v, want promptNone", m.promptMode)
	}
	if _, err := os.Stat(m.cfg.DataDir); err != nil {
		t.Fatalf("cancelled prompt should keep temp dir: %v", err)
	}

	// Ctrl+D asks for confirmation; n goes back to the filename prompt.
	pressKey(m, keyRunes("q"))
	pressKey(m, tea.KeyMsg{Type: tea.KeyCtrlD})
	if m.promptMode != promptConfirmDiscard {
		t.Fatalf("ctrl+d promptMode = %v, want promptConfirmDiscard", m.promptMode)
	}
	if !strings.Contains(m.View(), "Exit without saving?") {
		t.Fatalf("confirmation view missing prompt:\n%s", m.View())
	}
	pressKey(m, keyRunes("n"))
	if m.promptMode != promptQuitSave {
		t.Fatalf("n promptMode = %v, want promptQuitSave", m.promptMode)
	}
	if _, err := os.Stat(m.cfg.DataDir); err != nil {
		t.Fatalf("cancelled discard should keep temp dir: %v", err)
	}
	pressKey(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.promptMode != promptNone {
		t.Fatalf("esc promptMode = %v, want promptNone", m.promptMode)
	}

	// Empty filename + enter also asks to confirm exit without saving.
	pressKey(m, keyRunes("q"))
	if cmd := pressKey(m, tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil {
		t.Fatal("empty enter in quit prompt should ask for confirmation, not quit")
	}
	if m.promptMode != promptConfirmDiscard {
		t.Fatalf("empty enter promptMode = %v, want promptConfirmDiscard", m.promptMode)
	}
	cmd := pressKey(m, keyRunes("y"))
	if cmd == nil {
		t.Fatal("y should confirm exit without saving")
	}
	if _, err := os.Stat(m.cfg.DataDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temp data dir should be cleaned up on discard, stat err=%v", err)
	}
	entries, err := os.ReadDir(m.cfg.OutputDir)
	if err != nil {
		t.Fatalf("read output dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("discard should not create MP3 files, found %v", entries)
	}
}

func TestQuitSaveExportFailureRestoresPrompt(t *testing.T) {
	t.Setenv("VCLIPS_MOCK_FFMPEG_FAIL", "1")
	m := newTestModel(t, nil)
	seedClip(t, m, "Alpha")

	pressKey(m, keyRunes("q"))
	pressKey(m, keyRunes("fail"))
	cmd := pressKey(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("enter in quit prompt should start export")
	}
	msg := cmd()
	exportMsg, ok := msg.(exportDoneMsg)
	if !ok {
		t.Fatalf("export command returned %T", msg)
	}
	m.Update(exportMsg)
	if m.promptMode != promptQuitSave {
		t.Fatalf("failed quit export should restore prompt, got %v", m.promptMode)
	}
	if string(m.fileNameInput) != "fail" {
		t.Fatalf("failed quit export should preserve filename, got %q", string(m.fileNameInput))
	}
	if m.exporting {
		t.Fatal("exporting flag should clear on failure")
	}
	if !strings.Contains(m.status, "Export failed") {
		t.Fatalf("status = %q", m.status)
	}
	if _, err := os.Stat(m.cfg.DataDir); err != nil {
		t.Fatalf("failed quit export should keep temp dir: %v", err)
	}

	// ctrl+c from the prompt asks to confirm discard; esc returns to prompt.
	pressKey(m, tea.KeyMsg{Type: tea.KeyCtrlC})
	if m.promptMode != promptConfirmDiscard {
		t.Fatalf("ctrl+c promptMode = %v, want promptConfirmDiscard", m.promptMode)
	}
	pressKey(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.promptMode != promptQuitSave {
		t.Fatalf("esc after discard confirm should return to quit prompt, got %v", m.promptMode)
	}

	// Ctrl+D then y discards and cleans up.
	pressKey(m, tea.KeyMsg{Type: tea.KeyCtrlD})
	cmd = pressKey(m, keyRunes("y"))
	if cmd == nil {
		t.Fatal("y should quit after confirm discard")
	}
	if _, err := os.Stat(m.cfg.DataDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temp data dir should be cleaned up, stat err=%v", err)
	}
}

func TestNewModelCreatesRandomTempDataDir(t *testing.T) {
	re := regexp.MustCompile(`^vclips-[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	baseCfg := func() Config {
		return Config{
			OutputDir: t.TempDir(),
			PwRecord:  mockPath(t, "pw-record"),
			PwPlay:    mockPath(t, "pw-play"),
			Mpv:       mockPath(t, "mpv"),
			Ffmpeg:    mockPath(t, "ffmpeg"),
		}
	}

	m1, err := NewModel(baseCfg())
	if err != nil {
		t.Fatalf("NewModel 1: %v", err)
	}
	defer os.RemoveAll(m1.cfg.DataDir)
	m2, err := NewModel(baseCfg())
	if err != nil {
		t.Fatalf("NewModel 2: %v", err)
	}
	defer os.RemoveAll(m2.cfg.DataDir)

	if m1.cfg.DataDir == m2.cfg.DataDir {
		t.Fatalf("two models shared temp dir %q", m1.cfg.DataDir)
	}
	for _, dir := range []string{m1.cfg.DataDir, m2.cfg.DataDir} {
		if filepath.Dir(dir) != os.TempDir() {
			t.Errorf("temp dir %q is not directly inside %q", dir, os.TempDir())
		}
		if !re.MatchString(filepath.Base(dir)) {
			t.Errorf("temp dir %q does not match vclips-<uuid-v4>", dir)
		}
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			t.Errorf("temp dir %q missing or not a directory: info=%v err=%v", dir, info, err)
		}
	}

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	cfg := baseCfg()
	cfg.DataDir = t.TempDir()
	cfg.OutputDir = ""
	m3, err := NewModel(cfg)
	if err != nil {
		t.Fatalf("NewModel 3: %v", err)
	}
	if m3.cfg.OutputDir != cwd {
		t.Fatalf("default OutputDir = %q, want cwd %q", m3.cfg.OutputDir, cwd)
	}
}

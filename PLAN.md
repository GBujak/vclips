# vclips implementation plan

- [x] Initialize git repository with an initial commit
- [x] Add mock external programs as executable shell scripts under `mock/`
  - [x] `mock/pw-record` (writes a dummy WAV, waits for SIGINT to stop)
  - [x] `mock/mpv` (logs playback and exits cleanly)
  - [x] `mock/ffmpeg` (logs arguments and writes a dummy MP3 output)
- [x] Implement clip data model and JSON state persistence
- [x] Implement audio playback via `mpv` using `tea.ExecProcess` in the current terminal
- [x] Implement recording and re-recording via `pw-record`
  - [x] Start recording into a new clip file
  - [x] Stop recording with keyboard shortcut and append clip
  - [x] Re-record selected clip and replace it in place
- [x] Implement vertical clip list navigation
  - [x] `j` / down and `k` / up selection movement
  - [x] `J` move clip down and `K` move clip up
- [x] Implement delete and rename clip actions
- [x] Implement export of all clips into a single MP3 with `ffmpeg`
- [x] Implement help overlay toggled with `?` listing all commands
- [x] Implement TUI layout, status bar, recording/rename modes, and quit handling
- [x] Add tests for model actions, persistence, recording, re-recording, delete, rename, reorder, help, playback command, and export
- [x] Add tests for mock-backed external command integration
- [x] Run `gofmt`, `go vet`, and `go test ./...`
- [x] Add README usage/build instructions
- [x] Finalize plan checklist and make final commit

## Updated requirements

- [x] Store temporary clips in a randomized `/tmp/vclips-<uuid-v4>` directory
- [x] Export MP3 files to the shell's current working directory (`pwd`)
- [x] Prompt for the MP3 file name on `x` export and on quit
- [x] Automatically add the `.mp3` extension when omitted
- [x] Clean up the temporary `/tmp` directory on exit
- [x] Confirm exit without saving (filename prompt discard or empty-name quit)
- [x] Update tests, mocks integration, README, and e2e validation for the new flow

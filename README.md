# vclips

> **Disclosure:** This project is a throwaway experiment and was vibecoded.
> It is provided as-is, with no promises of maintenance or production readiness.

A keyboard-driven Bubble Tea TUI for recording, arranging, playing, and
exporting temporary audio clips.

Each run creates a randomized temporary directory in `/tmp` named
`vclips-<uuid-v4>` and stores clips there. When you save, the mixed MP3 is
written to the directory where you launched `vclips` (`pwd`). The temporary
directory is removed when the program exits.

## Build

```sh
go build -o vclips .
```

## Run

```sh
./vclips
```

External tools can be overridden with environment variables:

- `VCLIPS_PWRECORD` (default `pw-record`)
- `VCLIPS_PWPLAY` (default `pw-play`) — used for live mic monitoring
- `VCLIPS_MPV` (default `mpv`)
- `VCLIPS_FFMPEG` (default `ffmpeg`)

### Try it with the bundled mocks

Executable mock scripts for all external programs live under `mock/`:

```sh
VCLIPS_PWRECORD="$PWD/mock/pw-record" \
VCLIPS_MPV="$PWD/mock/mpv" \
VCLIPS_FFMPEG="$PWD/mock/ffmpeg" \
go run .
```

The mock scripts log their invocations when `VCLIPS_MOCK_LOG` is set to a file
path.

## Saving and exiting

- Press `x` to export the current clip list to an MP3. You are prompted for the
  file name and the file is written to the current shell directory. The `.mp3`
  extension is added automatically if omitted.
- Press `q` or `ctrl+c` to open the save-and-quit prompt. Enter a file name and
  press `enter` to export the MP3, remove the temporary directory, and quit.
- In the quit prompt, press `ctrl+d` (or press `enter` with an empty name) to
  request exiting without saving. You must confirm with `y`; `n` or `esc`
  returns to the prompt.
- `esc` in a filename prompt cancels it.
- The temporary `/tmp/vclips-<uuid-v4>` directory is always deleted when the
  application exits.

## Live microphone monitoring

While recording, vclips streams the default source through `pw-record` piped
directly into `pw-play`, so you can hear your microphone live. Press `m` while
recording, or before recording, to toggle monitoring on or off (useful with
speakers to avoid a feedback loop; headphones are recommended). The choice is
remembered for subsequent recordings in the session. Monitoring is on by
default and stops automatically when recording stops. If monitoring fails to start,
recording still proceeds and the status shows the monitor as off.

## Keyboard shortcuts

The same list is shown in the app by pressing `?`.

| Key | Action |
| --- | --- |
| `j` / `down` | Move selection down |
| `k` / `up` | Move selection up |
| `J` | Move selected clip down |
| `K` | Move selected clip up |
| `r` | Record a new clip with `pw-record` |
| `s` / `enter` | Stop recording (while recording) |
| `m` | Toggle live microphone monitoring (remembered across recordings) |
| `R` | Re-record selected clip in place |
| `p` / `enter` | Play selected clip with `mpv` in the current terminal |
| `P` | Join all clips into a temporary MP3 and preview-play with `mpv` |
| `e` | Rename selected clip (`enter` save, `esc` cancel) |
| `d` | Delete selected clip |
| `x` | Prompt for an MP3 file name and export to current directory with `ffmpeg` |
| `?` | Toggle help overlay |
| `esc` | Close help / cancel rename or prompt |
| `q` / `ctrl+c` | Prompt to save the mix as MP3 and quit, or confirm discard |

Recorded clips are denoised and loudness-normalized immediately with `ffmpeg`
(`afftdn=nf=-25,loudnorm=I=-16:TP=-1.5:LRA=11`) before being added to the clip list.

Playback uses Bubble Tea's `tea.ExecProcess`, so `mpv` takes over the current
terminal and control returns to the TUI when `mpv` quits.

## Tests

```sh
go test ./...
```

Tests cover navigation, reordering, rename, delete, recording and re-recording,
playback command construction, filename prompting and extension handling,
export to the working directory, discard confirmation, `/tmp` cleanup, UUID v4
naming, and mock-backed integration for `mock/pw-record`, `mock/mpv`, and
`mock/ffmpeg`.

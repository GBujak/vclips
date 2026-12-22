# vclips

A keyboard-driven Bubble Tea TUI for recording, arranging, playing, and
exporting audio clips.

Clips are stored as WAV files in a data directory (default: current directory)
together with a `state.json` that keeps their order, names, and file names.
Export concatenates the clips in list order into a single `export.mp3` using
`ffmpeg`.

## Build

```sh
go build -o vclips .
```

## Run

```sh
./vclips                  # use current directory for clips/state/export
./vclips -dir ./my-clips  # use a custom directory
```

External tools can be overridden with environment variables:

- `VCLIPS_PWRECORD` (default `pw-record`)
- `VCLIPS_MPV` (default `mpv`)
- `VCLIPS_FFMPEG` (default `ffmpeg`)
- `VCLIPS_DIR` (default `.`, overridden by `-dir`)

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
| `R` | Re-record selected clip in place |
| `p` / `enter` | Play selected clip with `mpv` in the current terminal |
| `e` | Rename selected clip (`enter` save, `esc` cancel) |
| `d` | Delete selected clip |
| `x` | Export all clips in order to `export.mp3` with `ffmpeg` |
| `?` | Toggle help overlay |
| `esc` | Close help / cancel rename |
| `q` / `ctrl+c` | Quit |

Playback uses Bubble Tea's `tea.ExecProcess`, so `mpv` takes over the current
terminal and control returns to the TUI when `mpv` quits.

## Tests

```sh
go test ./...
```

Tests cover navigation, reordering, rename, delete, state persistence, help,
recording and re-recording, playback command construction, and ffmpeg export.
Mock-backed integration tests exercise `mock/pw-record`, `mock/mpv`, and
`mock/ffmpeg`.

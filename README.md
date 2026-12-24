# claude-year-recap

[![test](https://github.com/zchee/claude-year-recap/actions/workflows/test.yaml/badge.svg)](https://github.com/zchee/claude-year-recap/actions/workflows/test.yaml)

Plays your [Claude Code](https://claude.com/claude-code) **Year Recap** in the terminal.  
Seven full-screen animated scenes with music, about 72 seconds, built from the sessions that Claude Code keeps on
your machine.  
It shows your prompts, your longest streak, your busiest weekday and hour, your favorite model, your tokens and
tool calls, and your longest conversation.  
The same totals are available as text, JSON, PNG pictures, a card and a GIF to share, and a WAV file.

<p align="center">
  <img src=".github/assets/recap.gif" width="910" alt="The seven scenes of a 2026 Year Recap: the title, 12,665 prompts, 48 days in a row, the favorite model, 327.0 billion tokens, the longest conversation and See you in 2027">
</p>
<p align="center"><sub>The author's own 2026, cut to 30 seconds. The real one runs for 72, with music.</sub></p>

> [!IMPORTANT]
> **Your data stays on your machine.** This program reads your local Claude Code files and sends nothing
> anywhere: no upload, no telemetry, no analytics, no update check. It is **unofficial** and comes with **no
> warranty: you use it at your own risk.** Read [Privacy and disclaimer](#privacy-and-disclaimer) before you run it.

## Run it

It needs a terminal with true color, at least 56 columns by 16 rows. A smaller terminal, or output that is
not a terminal, gets the recap as text. It is developed on macOS.
The tests run on macOS, Linux and Windows. On Linux the animation has been run on a machine without a sound
server, so its sound there is untested; on Windows the animation has not been run on a real console.

### With one command

On macOS and Linux this downloads the program for your system from the
[latest release](https://github.com/zchee/claude-year-recap/releases/latest) and starts it. Nothing is
installed, and no script is run: the file is the program itself.

```sh
curl -fsSL -o claude-year-recap "https://github.com/zchee/claude-year-recap/releases/latest/download/claude-year-recap-$(uname -s)-$(uname -m)" && chmod +x claude-year-recap && ./claude-year-recap
```

After that, `./claude-year-recap` starts it again, with any of the [flags](#flags). On Windows, download
`claude-year-recap-Windows-x86_64.exe` from the same page. Each release lists the SHA-256 of every file in
`SHA256SUMS`.

### With `go run`

With [Go](https://go.dev/dl/) 1.27 or later:

```sh
go run github.com/zchee/claude-year-recap@latest
```

In another language, or for another year:

```sh
go run github.com/zchee/claude-year-recap@latest -lang ja -year 2026
```

### As a Claude Code plugin

The plugin is named `year-recap` and holds one skill, `claude-year-recap`. From a shell:

```sh
claude plugin marketplace add zchee/claude-year-recap
```

```sh
claude plugin install year-recap@claude-year-recap
```

Or inside Claude Code, with slash commands:

```text
/plugin marketplace add zchee/claude-year-recap
```

```text
/plugin install year-recap@claude-year-recap
```

```text
/reload-plugins
```

Then ask for it ("show my Claude Code year recap", "今年のClaude Codeの振り返り") or call the skill:

```text
/year-recap:claude-year-recap
```

The animation needs a terminal of its own, which a Claude Code tool call does not have. Inside tmux the skill
opens a window for it; otherwise it gives you the command to run.

## Share it

One picture of the whole year, 1200 by 630 pixels, the size of a link preview:

```sh
go run github.com/zchee/claude-year-recap@latest -card recap.png
```

<p align="center">
  <img src=".github/assets/card.png" width="600" alt="A card that reads: Claude Code, 2026 Year Recap, Marathon runner, the number of prompts, 48 days in a row, Opus 5.5, 327.0 billion tokens">
</p>

A silent animation of about 30 seconds, a few megabytes, like the one at the top of this page:

```sh
go run github.com/zchee/claude-year-recap@latest -gif recap.gif
```

Both follow `-lang` and `-year`. The card and the last scene carry a title that your year earned:
*Marathon runner* for 30 days in a row or more, else *Night owl* or *Early bird* for your busiest hour, else
*Weekend builder*, else *Steady builder*. What the pictures show is listed under
[Privacy and disclaimer](#privacy-and-disclaimer); look before you post.

## Keys

| Key | Action |
|---|---|
| `Esc`, `q`, `Ctrl-C`, `Ctrl-D` | Quit |
| `Space`, `p` | Pause and resume, the music too |
| `Right`, `n`, `Enter` | Next scene |
| `Left`, `b` | Back to the start of the scene; in its first 2 seconds, the previous scene |
| `m` | Music off and on |
| `l` | Next language: English, Chinese, Japanese, Korean, German, French, Spanish |

## Flags

Output of `go run github.com/zchee/claude-year-recap@latest --help`:

```text
Usage of claude-year-recap:
  -cache
    	save the totals in the user cache directory and reuse them for 24 hours; without it the totals are computed on every run and not saved
  -card file
    	write the whole year as one PNG picture to share, to this file
  -claude-dir directory
    	Claude Code configuration directory (default: $CLAUDE_CONFIG_DIR, else ~/.claude)
  -gif file
    	write a short silent animation of the recap to this GIF file
  -json
    	print the totals as JSON
  -lang string
    	language of the recap: de, en, es, fr, ja, ko, zh (default: the language of the locale)
  -music file
    	write the music to this WAV file
  -mute
    	start without music; the M key turns it on
  -refresh
    	with -cache, read every session again and replace the saved totals
  -snapshot directory
    	write one PNG per scene to this directory
  -text
    	print the recap as text (the default when stdout is not a terminal)
  -version
    	print the version and exit
  -year int
    	year to recap (default: the current year)
```

- `-card`, `-gif`, `-snapshot` and `-music` take a path; give an absolute one when you run from another directory.
- `-lang zh` is Simplified Chinese.
- `-json` prints every total, including prompts by day and by hour.

## Privacy and disclaimer

**Nothing leaves your machine, and nothing is kept unless you ask.**

- **No network.** The program has no code that opens a network connection. On macOS the built program does
  not even contain Go's `net` package (`go list -deps . | grep '^net$'` prints nothing). On Linux the audio
  library connects to your PulseAudio or PipeWire server, normally a local socket (it follows
  `PULSE_SERVER`), and sends it the synthesized music only.
  `go run` itself downloads from the Go module proxy before the program starts: the source and its
  dependencies with `@latest`, the dependencies alone when the plugin runs its own copy. That is the Go
  toolchain, not this program.
- **Reads only Claude Code's own files**, read-only, under `~/.claude` (or `$CLAUDE_CONFIG_DIR`, or
  `-claude-dir`): `history.jsonl`, the session transcripts in `projects/`, and `stats-cache.json`. It never
  changes or deletes them.
- **Writes nothing by default.** A file is written only when you pass a flag that asks for one:
  `-card` (one PNG), `-gif` (an animation), `-snapshot` (PNG pictures), `-music` (a WAV file), or `-cache`
  (the totals, as JSON readable only by you,
  in your user cache directory under `claude-year-recap/`, reused for 24 hours).
- **The output holds totals, not content.** No prompt text, no response text, no folder names and no paths
  appear in the animation, the text, the JSON, the pictures or the cache. Model names and tool names do,
  including the names of your MCP tools. Look at a picture or a JSON file before you share it: what you
  publish is your decision and your responsibility.
- **You can check all of this.** The source is a few thousand lines of Go in this repository. Pin a version
  you have read (`@v…` or a commit hash in place of `@latest`) if you do not want to run code you have not seen.

**Use it at your own risk.** This is an unofficial personal project. It is not made, endorsed or supported by
Anthropic, and "Claude" and "Claude Code" are their trademarks. It is provided "as is", without warranty of any
kind, under the [Apache License 2.0](LICENSE) (sections 7 and 8: no warranty, no liability). The numbers are
estimates from local files in a format that Claude Code may change at any time; do not rely on them for
billing, reporting or any decision.

## What the numbers mean

- **Prompts** come from `history.jsonl`: what you typed in the terminal, without `!` shell commands and
  commands that only operate the interface (`/quit`, `/model`). Days and hours are local time.
- **Responses and tokens** include subagents. Each API response counts once.
- **Tokens** include cache reads, which are most of the total.
- **Subagents** are calls of the Agent tool; agents that a workflow starts are not included.
- **Deleted sessions** (`cleanupPeriodDays`, 30 days by default) are missing from models, tokens, tool calls
  and subagents, so those figures are a minimum. The "Your work" scene shows the shortfall in tool calls when
  there is one (`missing_tool_calls` in the JSON).

## Development

```sh
go test ./...
```

`main.go` only starts the program; everything else is in `internal/recap`. The pixel font is
[Fusion Pixel 12px Monospaced](https://github.com/TakWolf/fusion-pixel-font) under the SIL Open Font License
(`internal/recap/font/OFL.txt`).

## License

[Apache License 2.0](LICENSE)

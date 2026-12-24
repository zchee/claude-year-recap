---
name: claude-year-recap
description: Play an animated year recap of the user's Claude Code use in their terminal (prompts, streak, favorite model, tokens, tool calls, longest conversation), or give the same totals as text, JSON or PNG pictures. Use when the user asks for their Claude Code year recap, year in review, "wrapped" or yearly usage totals ("今年のClaude Codeの振り返り", "2026年のrecapを見せて"). Not for the summary of the current session (/recap) or a report on how they work (/insights).
---

# Year Recap

A Go program at the root of this plugin (`${CLAUDE_SKILL_DIR}/../..`) reads the
sessions that Claude Code keeps on this machine and plays them back as seven
full-screen scenes with music, in about 72 seconds, under the title
"<year> Year Recap". It sends nothing anywhere: it has no code that opens a
network connection (on Linux the audio library connects to the machine's sound
server), and it writes no file unless a flag asks for one. Its output holds no
prompt text, folder names or paths; it does hold model and tool names.

It needs Go 1.27 or later. The first `go run` downloads the program's
dependencies from the Go module proxy. Without the plugin's files, the same
program runs with `go run github.com/zchee/claude-year-recap@latest` in place of
`go run -C '${CLAUDE_SKILL_DIR}/../..' .`; that form downloads the source too.

## Play it

The Bash tool has no terminal, so the animation cannot run inside it. Inside
tmux (`$TMUX` is set), open a window for it; the window closes when it ends:

```sh
tmux new-window -n claude-year-recap "go run -C '${CLAUDE_SKILL_DIR}/../..' . -lang ja || read -r _"
```

On an error the window stays open until Enter. Otherwise give the user this
command to run in their own terminal:

```sh
go run -C '${CLAUDE_SKILL_DIR}/../..' . -lang ja
```

`-lang` takes `en`, `zh` (Simplified Chinese), `ja`, `ko`, `de`, `fr` or `es`. Pass
the language the user writes in; without the flag it follows the locale, which
is often English on a machine whose user is not.

Keys: Esc or q quits, Space pauses, Left and Right change the scene, M mutes, L
switches the language. The terminal
needs true color and at least 56 columns by 16 rows; a smaller one gets the text.

## Other output

| Flag | Result |
|---|---|
| `-text` | The recap as text; also the default without a terminal |
| `-json` | Every total, including prompts by day and hour |
| `-card FILE` | The whole year as one PNG of 1200 by 630 pixels, for sharing |
| `-gif FILE` | A silent animation of about 30 seconds, for sharing |
| `-snapshot DIR` | One PNG per scene |
| `-music FILE` | The music as a WAV file |
| `-mute` | Start without music |
| `-year N` | Another year; the default is the current one |
| `-cache` | Save the totals in the user cache directory and reuse them for 24 hours; without it every run reads the sessions again and saves nothing |
| `-refresh` | With `-cache`, read the sessions again and replace the saved totals |
| `-claude-dir DIR` | Another configuration directory |

Use absolute paths: `go run -C` changes the working directory.

## What the numbers mean

- **Prompts** come from `history.jsonl`: what was typed in the terminal, without
  `!` shell commands and commands that only operate the interface (`/quit`,
  `/model`). Days and hours are local time.
- **Responses and tokens** include subagents. Each API response counts once,
  although transcripts repeat its usage on several lines.
- **Tokens** include cache reads, which are most of the total.
- **Subagents** are calls of the Agent tool; agents that a workflow starts are
  not included.
- **Deleted sessions** (`cleanupPeriodDays`, 30 days by default) are missing from
  models, tokens, tool calls and subagents; prompts are complete as far as
  `history.jsonl` goes back. The program compares tool calls by month with the
  totals Claude Code keeps for `/stats` and shows the shortfall in the "Your work"
  scene (`missing_tool_calls` in the JSON). When there is one, call the other
  figures a minimum, not the total of the year.

## Changing it

- The music is synthesized in `internal/recap/music.go`, one chord for each scene, so it follows
  a change of the scene lengths in `internal/recap/scenes.go` by itself.
- Phrases are in `internal/recap/lang.go`. A character that the recap has not used before needs
  its glyph: `TestFont` then fails and names the command. It reads the BDF files of
  [Fusion Pixel 12px Monospaced](https://github.com/TakWolf/fusion-pixel-font).

// Copyright 2026 The claude-year-recap Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package recap reads the files that Claude Code keeps on this machine and
// plays a year of them back in the terminal, or writes the same totals as
// text, JSON, PNG pictures or a WAV file. It has no code that opens a network
// connection; the only one a run can make is the audio library's, on Linux,
// to the sound server of the machine.
package recap

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"flag"
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"golang.org/x/term"
)

const (
	// statsSchema changes whenever saved aggregates can no longer be reused.
	statsSchema = 2
	// cacheLife is how long aggregates saved with -cache are used before the
	// sessions are read again.
	cacheLife = 24 * time.Hour
)

// Run plays the recap that args ask for, or writes it to stdout in the form
// they name. It returns [flag.ErrHelp] after printing the usage for -help.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fl := flag.NewFlagSet("claude-year-recap", flag.ContinueOnError)
	fl.SetOutput(stderr)
	// The defaults that depend on the machine (the year, the locale, the home
	// directory) are filled in after parsing, so that -help prints the same
	// text everywhere.
	year := fl.Int("year", 0, "year to recap (default: the current year)")
	cache := fl.Bool("cache", false, "save the totals in the user cache directory and reuse them for 24 hours; without it the totals are computed on every run and not saved")
	refresh := fl.Bool("refresh", false, "with -cache, read every session again and replace the saved totals")
	asJSON := fl.Bool("json", false, "print the totals as JSON")
	asText := fl.Bool("text", false, "print the recap as text (the default when stdout is not a terminal)")
	snapshot := fl.String("snapshot", "", "write one PNG per scene to this `directory`")
	cardFile := fl.String("card", "", "write the whole year as one PNG picture to share, to this `file`")
	gifFile := fl.String("gif", "", "write a short silent animation of the recap to this GIF `file`")
	langTag := fl.String("lang", "", "language of the recap: "+languageCodes()+" (default: the language of the locale)")
	mute := fl.Bool("mute", false, "start without music; the M key turns it on")
	showVersion := fl.Bool("version", false, "print the version and exit")
	music := fl.String("music", "", "write the music to this WAV `file`")
	dir := fl.String("claude-dir", "", "Claude Code configuration `directory` (default: $CLAUDE_CONFIG_DIR, else ~/.claude)")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if *showVersion {
		_, err := fmt.Fprintln(stdout, "claude-year-recap", buildVersion())
		return err
	}
	if fl.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fl.Arg(0))
	}

	if *year == 0 {
		*year = time.Now().Year()
	}
	*langTag = cmp.Or(*langTag, systemLanguage(os.Getenv))
	*dir = cmp.Or(*dir, claudeDir())

	lang, ok := findLanguage(*langTag)
	if !ok {
		return fmt.Errorf("unknown language %q, want one of %s", *langTag, languageCodes())
	}
	l := languages[lang]

	st, err := load(ctx, *dir, *year, *cache, *refresh, l, stderr)
	if err != nil {
		return err
	}
	if *asJSON {
		if err := json.MarshalWrite(stdout, st, jsontext.WithIndent("  ")); err != nil {
			return err
		}
		_, err := fmt.Fprintln(stdout)
		return err
	}
	if st.Prompts == 0 {
		return fmt.Errorf("no prompts from %d in %s", *year, *dir)
	}
	switch {
	case *snapshot != "":
		return writeSnapshots(*snapshot, st, l)
	case *cardFile != "":
		return writeFile(*cardFile, func(w io.Writer) error { return png.Encode(w, card(st, l)) })
	case *gifFile != "":
		return writeFile(*gifFile, func(w io.Writer) error { return writeGIF(w, st, l) })
	case *music != "":
		return writeFile(*music, func(w io.Writer) error { return writeWAV(w, compose(scenes(st, l))) })
	case *asText || !term.IsTerminal(int(os.Stdout.Fd())) || !term.IsTerminal(int(os.Stdin.Fd())):
		return writeText(stdout, st, l)
	default:
		if err := play(ctx, os.Stdin, os.Stdout, st, lang, *mute); err != nil {
			return err
		}
		// Only here, after the animation, and not on stdout: text and JSON
		// output stay what a program can read.
		_, err := fmt.Fprintln(stderr, l.share)
		return err
	}
}

// version is the release that a downloaded program was built from. The
// release build sets it; a program built by the go command knows its own.
var version string

// buildVersion returns the version of the running program: the release it was
// built from, else what the go command recorded, which is a version for
// "go run module@version" and a commit for a build in a checkout.
func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "devel"
}

// claudeDir returns the configuration directory that Claude Code itself uses.
func claudeDir() string {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude")
}

// load reads the sessions. Only when cache is set does it use aggregates saved
// by an earlier run, if they are recent and refresh is not set, and save its
// own: the aggregates are derived from private files, so the program leaves
// no copy of them behind unless the user asks for one.
func load(ctx context.Context, dir string, year int, cache, refresh bool, l *language, stderr io.Writer) (*Stats, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	saved := ""
	if cache {
		saved = cachePath(dir, year)
	}
	if saved != "" && !refresh {
		if st, err := readCache(saved); err == nil && st.Schema == statsSchema && time.Since(st.GeneratedAt) < cacheLife {
			return st, nil
		}
	}
	progress := func(int, int) {}
	if f, ok := stderr.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		progress = func(done, total int) {
			fmt.Fprintf(f, "\r\x1b[K"+l.reading, l.number(int64(done)), l.number(int64(total)))
		}
		defer fmt.Fprint(f, "\r\x1b[K")
	}
	st, err := collect(ctx, dir, year, time.Local, progress)
	if err != nil {
		return nil, err
	}
	if err := writeCache(saved, st); err != nil {
		fmt.Fprintln(stderr, "claude-year-recap: totals not saved:", err)
	}
	return st, nil
}

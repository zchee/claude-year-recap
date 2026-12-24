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

package recap

import (
	"context"
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/term"
)

const (
	frameTime = time.Second / 24
	minCols   = 56
	minRows   = 16
	// Larger pictures cost more bytes per frame than a terminal multiplexer draws in time.
	maxCols = 210
	maxRows = 70

	enterScreen = "\x1b[?1049h\x1b[?25l\x1b[?7l\x1b[0m\x1b[2J"
	leaveScreen = "\x1b[?2026l\x1b[0m\x1b[?7h\x1b[?25h\x1b[?1049l"
)

type action int

const (
	actNone action = iota
	actQuit
	actPause
	actNext
	actPrev
	actMute
	actLanguage
)

// keyAction maps the bytes of one key press to an action.
func keyAction(b string) action {
	switch b {
	case "\x1b", "q", "Q", "\x03", "\x04":
		return actQuit
	case " ", "p":
		return actPause
	case "\x1b[C", "\x1bOC", "n", "\r":
		return actNext
	case "\x1b[D", "\x1bOD", "b":
		return actPrev
	case "m", "M":
		return actMute
	case "l", "L":
		return actLanguage
	default:
		return actNone
	}
}

func readKeys(in io.Reader, keys chan<- action) {
	buf := make([]byte, 64)
	for {
		n, err := in.Read(buf)
		if err != nil {
			return
		}
		if a := keyAction(string(buf[:n])); a != actNone {
			keys <- a
		}
	}
}

// show is the position in the recap.
type show struct {
	stats  *Stats
	lang   string
	scenes []scene
	at     int
	t      float64
	paused bool
	muted  bool
}

func newShow(st *Stats, lang string, muted bool) *show {
	return &show{stats: st, lang: lang, scenes: scenes(st, languages[lang]), muted: muted}
}

// elapsed returns the seconds from the start of the recap to its position.
func (s *show) elapsed() float64 {
	t := s.t
	for _, sc := range s.scenes[:s.at] {
		t += sc.seconds
	}
	return t
}

// apply changes the show for a key and reports whether it goes on.
func (s *show) apply(a action) bool {
	switch a {
	case actQuit:
		return false
	case actPause:
		s.paused = !s.paused
	case actMute:
		s.muted = !s.muted
	case actLanguage:
		i := slices.Index(languageOrder, s.lang)
		s.lang = languageOrder[(i+1)%len(languageOrder)]
		s.scenes = scenes(s.stats, languages[s.lang])
	case actNext:
		s.at, s.t = s.at+1, 0
	case actPrev:
		// Like a music player: go to the start of the scene first.
		if s.t < 2 {
			s.at = max(s.at-1, 0)
		}
		s.t = 0
	}
	return s.at < len(s.scenes)
}

// advance moves the position by dt seconds and reports whether the show goes on.
func (s *show) advance(dt float64) bool {
	if s.paused {
		return true
	}
	// The time by which a frame passes the end of a scene belongs to the next
	// scene. The music does not lose that time, so a picture that dropped it
	// would fall behind by up to a frame per scene, until the music jumps back
	// to it in the middle of a chord.
	s.t += dt
	for s.at < len(s.scenes) && s.t >= s.scenes[s.at].seconds {
		s.t -= s.scenes[s.at].seconds
		s.at++
	}
	return s.at < len(s.scenes)
}

// play shows the recap until it ends, a key quits it or ctx is done.
func play(ctx context.Context, in, out *os.File, st *Stats, lang string, muted bool) error {
	cols, rows, err := term.GetSize(int(out.Fd()))
	if err != nil {
		return err
	}
	if cols < minCols || rows < minRows {
		return writeText(out, st, languages[lang])
	}
	// A console that cannot be told to obey escape sequences gets the text.
	restore, err := enableEscapes(out)
	if err != nil {
		return writeText(out, st, languages[lang])
	}
	defer restore()
	s := newShow(st, lang, muted)
	music := newTrack(compose(s.scenes))
	music.follow(0, false, muted)
	state, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return err
	}
	defer term.Restore(int(in.Fd()), state)
	defer io.WriteString(out, leaveScreen)
	if _, err := io.WriteString(out, enterScreen); err != nil {
		return err
	}

	keys := make(chan action, 8)
	go readKeys(in, keys)
	tick := time.NewTicker(frameTime)
	defer tick.Stop()

	// Sound is a bonus: without an output device the pictures play alone.
	if stop, err := openAudio(music); err == nil {
		defer stop()
	}

	var c *canvas
	var p *painter
	cols, rows = 0, 0
	help := ""
	last := time.Now()
	for {
		if w, h, err := term.GetSize(int(out.Fd())); err == nil && (w != cols || h != rows) {
			cols, rows, help = w, h, ""
			// The last row is for the key help.
			c, p = newCanvas(min(max(cols, 1), maxCols), min(max(rows-1, 1), maxRows)), &painter{}
			io.WriteString(out, "\x1b[0m\x1b[2J")
		}
		if keys := languages[s.lang].keys; keys != help {
			help = keys
			fmt.Fprintf(out, "\x1b[0m\x1b[%d;1H\x1b[2K", rows)
			if left := cols - textCells(help); left > 0 {
				fmt.Fprintf(out, "\x1b[%d;%dH\x1b[2m%s\x1b[0m", rows, left, help)
			}
		}
		s.scenes[s.at].render(c, s.t)
		if _, err := out.Write(p.frame(c, (cols-c.cols)/2, (rows-1-c.rows)/2)); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case a := <-keys:
			if !s.apply(a) {
				return nil
			}
		case <-tick.C:
		}
		now := time.Now()
		if !s.advance(now.Sub(last).Seconds()) {
			return nil
		}
		last = now
		music.follow(s.elapsed(), s.paused, s.muted)
	}
}

// oneLine joins the lines of a headline. Japanese has no spaces between words,
// apart from those around Latin ones.
func oneLine(s string, l *language) string {
	before, after, ok := strings.Cut(s, "\n")
	if !ok {
		return s
	}
	last := before[len(before)-1] | 0x20
	if l.font == "ja" && (last < 'a' || last > 'z') {
		return before + after
	}
	return before + " " + after
}

// writeText prints the recap without pictures.
func writeText(w io.Writer, st *Stats, l *language) error {
	var b strings.Builder
	for _, s := range scenes(st, l) {
		fmt.Fprintf(&b, "%s\n  %s\n", s.kicker, oneLine(s.headline, l))
		for _, n := range s.notes {
			if n != "" {
				fmt.Fprintf(&b, "  %s\n", n)
			}
		}
		b.WriteByte('\n')
	}
	_, err := io.WriteString(w, strings.TrimSuffix(b.String(), "\n"))
	return err
}

// writeSnapshots saves one picture of every scene in dir.
func writeSnapshots(dir string, st *Stats, l *language) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	c := newCanvas(180, 56)
	for i, s := range scenes(st, l) {
		s.render(c, s.seconds*0.6)
		if err := writeFile(filepath.Join(dir, fmt.Sprintf("%d-%s.png", i+1, s.name)), func(w io.Writer) error {
			return png.Encode(w, c.picture(s.font))
		}); err != nil {
			return err
		}
	}
	return nil
}

// writeFile creates the file at path with what write puts in it.
func writeFile(path string, write func(io.Writer) error) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}()
	return write(f)
}

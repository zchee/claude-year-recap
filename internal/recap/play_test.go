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
	"bytes"
	"math"
	"strings"
	"testing"

	gocmp "github.com/google/go-cmp/cmp"
)

func sampleStats() *Stats {
	s := &Stats{
		Schema: statsSchema, Year: 2026, Prompts: 400, Conversations: 9, Projects: 3, ActiveDays: 200, LongestStreak: 12,
		Daily:  make([]int, 365),
		Models: []ModelStat{{Name: "claude-opus-5-6", Responses: 90}, {Name: "claude-haiku-5-5", Responses: 40}},
		Tokens: Tokens{1, 2_000_000, 3_000_000_000, 4}, ToolCalls: 7, Tools: []ToolStat{{"Bash", 7}},
		Longest: Conversation{4, 30}, MissingCalls: 1234,
	}
	for i := range s.Daily {
		s.Daily[i] = i % 3
	}
	s.Hourly[9], s.Weekdays[2] = 300, 100
	return s
}

// Every scene must draw at any size and time, also with the least data that is shown.
func TestScenesDraw(t *testing.T) {
	least := &Stats{Year: 2026, Prompts: 1, Daily: make([]int, 365)}
	least.Daily[0], least.Hourly[0], least.Weekdays[0] = 1, 1, 1
	tests := map[string]struct {
		stats      *Stats
		cols, rows int
	}{
		"success: smallest terminal":  {sampleStats(), minCols, minRows - 1},
		"success: largest picture":    {sampleStats(), maxCols, maxRows},
		"success: shrunk to one cell": {sampleStats(), 1, 1},
		"success: least data":         {least, 120, 40},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			c := newCanvas(tt.cols, tt.rows)
			for _, s := range scenes(tt.stats, languages["ja"]) {
				for _, at := range []float64{0, s.seconds / 2, s.seconds} {
					s.render(c, at)
					if len(new(painter).frame(c, 0, 0)) == 0 {
						t.Errorf("scene %s at %v wrote nothing", s.name, at)
					}
				}
			}
		})
	}
}

func TestQuant(t *testing.T) {
	tests := map[string]struct {
		v    float64
		want uint8
	}{
		"success: black":            {0, 0},
		"success: just below white": {0.999, 252},
		"success: white":            {1, 252},
		"success: above white":      {3, 252},
		"success: below black":      {-1, 0},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := (rgb{tt.v, 0, 0}).quant().r; got != tt.want {
				t.Errorf("quant(%v) = %d, want %d", tt.v, got, tt.want)
			}
		})
	}
}

func TestPainterSendsOnlyChanges(t *testing.T) {
	c, p := newCanvas(20, 5), &painter{}
	first := len(p.frame(c, 0, 0))
	c.print(3, 2, "x", cream)
	second := string(p.frame(c, 10, 4))
	if len(second) >= first {
		t.Errorf("second frame has %d bytes, want fewer than the %d of the first", len(second), first)
	}
	if want := "\x1b[7;14H"; !strings.Contains(second, want) {
		t.Errorf("second frame %q does not move to the changed cell with %q", second, want)
	}
}

func TestLargeLines(t *testing.T) {
	tests := map[string]struct {
		headline string
		room     int
		want     []string
	}{
		"success: fits":                 {"48 days\nin a row", 10, []string{"48 days", "in a row"}},
		"success: breaks at a space":    {"326,9 mil millones\nde tokens", 12, []string{"326,9 mil", "millones", "de tokens"}},
		"success: wide letters":         {"10일간\n이어진 대화", 8, []string{"10일간", "이어진", "대화"}},
		"error: one long word":          {"Jahresrückblick", 10, nil},
		"error: letter without a glyph": {"\u2603", 10, nil},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			s := scene{headline: tt.headline, font: letters("ko")}
			if tt.room == 12 || tt.room == 10 {
				s.font = letters("latin")
			}
			got, ok := s.largeLines(tt.room)
			if diff := gocmp.Diff(tt.want, got); diff != "" || ok != (tt.want != nil) {
				t.Errorf("largeLines() = %t, mismatch (-want +got):\n%s", ok, diff)
			}
		})
	}
}

func TestPainterWideText(t *testing.T) {
	c, p := newCanvas(10, 2), &painter{}
	p.frame(c, 0, 0)
	c.print(2, 0, "日本", cream)
	if got := string(p.frame(c, 0, 0)); strings.Count(got, "H") != 1 || !strings.Contains(got, "日本") {
		t.Errorf("wide text is not one run: %q", got)
	}
	c.clear()
	if got := string(p.frame(c, 0, 0)); strings.Count(got, " ") != 4 {
		t.Errorf("removing two wide letters must clear four cells: %q", got)
	}
	c.print(9, 1, "日", cream)
	if got := string(p.frame(c, 0, 0)); strings.Contains(got, "日") {
		t.Errorf("a wide letter was drawn over the right edge: %q", got)
	}
}

func TestShowLanguage(t *testing.T) {
	s := newShow(sampleStats(), "en", false)
	s.apply(actNext)
	s.advance(3)
	before := s.elapsed()
	for range languageOrder {
		s.apply(actLanguage)
		if got := s.elapsed(); got != before {
			t.Errorf("%s: position moved from %v to %v", s.lang, before, got)
		}
	}
	if s.lang != "en" {
		t.Errorf("a full round ends at %q, want en", s.lang)
	}
}

func TestShow(t *testing.T) {
	tests := map[string]struct {
		do     func(s *show) bool
		wantAt int
		wantOn bool
	}{
		"success: next":                {func(s *show) bool { return s.apply(actNext) }, 2, true},
		"success: previous":            {func(s *show) bool { return s.apply(actPrev) }, 0, true},
		"success: previous rewinds":    {func(s *show) bool { s.t = 3; return s.apply(actPrev) }, 1, true},
		"success: a scene ends":        {func(s *show) bool { return s.advance(5) }, 2, true},
		"success: paused":              {func(s *show) bool { s.apply(actPause); return s.advance(5) }, 1, true},
		"success: the last scene ends": {func(s *show) bool { s.at = 2; return s.advance(5) }, 3, false},
		"success: mute stays":          {func(s *show) bool { return s.apply(actMute) && s.muted }, 1, true},
		"success: quit":                {func(s *show) bool { return s.apply(actQuit) }, 1, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			s := &show{scenes: []scene{{seconds: 4}, {seconds: 4}, {seconds: 4}}, at: 1}
			if on := tt.do(s); on != tt.wantOn || s.at != tt.wantAt {
				t.Errorf("got scene %d, on %t; want scene %d, on %t", s.at, on, tt.wantAt, tt.wantOn)
			}
		})
	}
}

// The picture and the music keep the same time only while no part of a frame
// is lost at the end of a scene.
func TestAdvanceKeepsTime(t *testing.T) {
	tests := map[string]struct {
		step   float64 // Seconds per frame.
		frames int
		wantAt int
	}{
		"success: frames of a slow terminal":       {0.07, 150, 2},
		"success: frames that end with the scenes": {0.5, 23, 2},
		"success: a frame longer than a scene":     {5.5, 2, 2},
		"success: a frame that passes two scenes":  {9, 1, 2},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			s := &show{scenes: []scene{{seconds: 4}, {seconds: 4}, {seconds: 4}}}
			for range tt.frames {
				if !s.advance(tt.step) {
					t.Fatalf("the show ended after %v seconds of 12", s.elapsed())
				}
			}
			if want := tt.step * float64(tt.frames); math.Abs(s.elapsed()-want) > 1e-9 || s.at != tt.wantAt {
				t.Errorf("after %v seconds the show is at %v in scene %d, want scene %d", want, s.elapsed(), s.at, tt.wantAt)
			}
		})
	}
}

func TestWriteText(t *testing.T) {
	tests := map[string]struct {
		want []string
	}{
		"en": {[]string{"Claude Code\n  2026 Year Recap", "400 prompts", "Opus 5.6", "3.0 billion tokens", "1,234 more tool calls", "in 2027"}},
		"zh": {[]string{"2026 年度回顾", "400 条提示", "30亿 token", "1月3日"}},
		"ja": {[]string{"400プロンプト", "2026年の振り返り", "30億トークン", "1月3日", "火曜日"}},
		"ko": {[]string{"2026년 연말 결산", "400개 프롬프트", "30억 토큰", "1월 3일"}},
		"de": {[]string{"Jahresrückblick 2026", "400 Prompts", "3,0 Milliarden Tokens", "3. Januar", "dienstags"}},
		"fr": {[]string{"Rétrospective 2026", "400 prompts", "3,0 milliards de tokens", "3 janvier", "1 234 autres"}},
		"es": {[]string{"Resumen anual 2026", "400 prompts", "3,0 mil millones de tokens", "3 de enero", "martes"}},
	}
	for lang, tt := range tests {
		t.Run(lang, func(t *testing.T) {
			var b bytes.Buffer
			if err := writeText(&b, sampleStats(), languages[lang]); err != nil {
				t.Fatal(err)
			}
			for _, want := range tt.want {
				if !strings.Contains(b.String(), want) {
					t.Errorf("text has no %q:\n%s", want, b.String())
				}
			}
			if strings.Contains(b.String(), "%!") {
				t.Errorf("a phrase does not fit its values:\n%s", b.String())
			}
		})
	}
}

func BenchmarkFrame(b *testing.B) {
	c := newCanvas(maxCols, maxRows)
	for _, s := range scenes(sampleStats(), languages["en"]) {
		b.Run(s.name, func(b *testing.B) {
			p, at, sent := &painter{}, 1.0, 0
			for b.Loop() {
				s.render(c, at)
				sent += len(p.frame(c, 0, 0))
				if at += frameTime.Seconds(); at > s.seconds-1 {
					at = 1
				}
			}
			b.ReportMetric(float64(sent)/float64(b.N), "sent-B/op")
		})
	}
}

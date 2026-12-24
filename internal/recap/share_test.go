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
	"image"
	"image/gif"
	"testing"
	"time"
)

func TestTitle(t *testing.T) {
	at := func(hour int, day time.Weekday) *Stats {
		s := &Stats{}
		s.Hourly[hour], s.Weekdays[day] = 5, 5
		return s
	}
	streak := at(23, time.Saturday)
	streak.LongestStreak = 30
	tests := map[string]struct {
		stats *Stats
		want  int
	}{
		"success: a month in a row beats the hour": {streak, titleMarathon},
		"success: late evening":                    {at(22, time.Tuesday), titleNightOwl},
		"success: after midnight":                  {at(4, time.Tuesday), titleNightOwl},
		"success: early morning":                   {at(5, time.Tuesday), titleEarlyBird},
		"success: the hour beats the weekend":      {at(8, time.Sunday), titleEarlyBird},
		"success: a working hour on a Saturday":    {at(14, time.Saturday), titleWeekender},
		"success: a working hour on a working day": {at(9, time.Monday), titleSteady},
		"success: an evening on a working day":     {at(21, time.Friday), titleSteady},
		"error: no prompts is not a night owl":     {&Stats{}, titleSteady},
		"error: prompts without hours or weekdays": {&Stats{Prompts: 1, Daily: make([]int, 365)}, titleSteady},
		"error: a streak one day short of a month": {&Stats{LongestStreak: 29}, titleSteady},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := tt.stats.title(); got != tt.want {
				t.Errorf("title() = %d, want %d", got, tt.want)
			}
		})
	}
}

// A link preview shows a picture of exactly this size without cutting it.
func TestCard(t *testing.T) {
	tests := map[string]struct {
		stats *Stats
		lang  string
	}{
		"success: English":             {sampleStats(), "en"},
		"success: wide letters":        {sampleStats(), "ja"},
		"success: a year without data": {&Stats{Year: 2026, Prompts: 1, Daily: make([]int, 365)}, "de"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			img := card(tt.stats, languages[tt.lang])
			if got, want := img.Bounds(), image.Rect(0, 0, cardWidth, cardHeight); got != want {
				t.Errorf("the card is %v, want %v", got, want)
			}
			// The title is drawn in amber near the top left; a card without
			// text would be the dark background there.
			lit := 0
			for y := range 150 {
				for x := range 600 {
					if r, _, _, _ := img.At(x, y).RGBA(); r>>8 > 200 {
						lit++
					}
				}
			}
			if lit < 500 {
				t.Errorf("the card has %d bright pixels where its title is, want at least 500", lit)
			}
		})
	}
}

func TestAnimation(t *testing.T) {
	var b bytes.Buffer
	if err := writeGIF(&b, sampleStats(), languages["en"]); err != nil {
		t.Fatal(err)
	}
	size := b.Len()
	got, err := gif.DecodeAll(&b)
	if err != nil {
		t.Fatal(err)
	}
	if want := image.Pt(gifCols*cellWidth, gifRows*cellHeight); got.Config.Width != want.X || got.Config.Height != want.Y {
		t.Errorf("the animation is %d by %d, want %v", got.Config.Width, got.Config.Height, want)
	}
	total := 0
	for _, d := range got.Delay {
		total += d
	}
	// Seven scenes, in hundredths of a second, less what rounding the frame time loses.
	if want := int(7 * gifSceneSeconds * 100); total < want*9/10 || total > want {
		t.Errorf("the animation lasts %d hundredths of a second, want about %d", total, want)
	}
	if first := got.Image[0].Bounds(); first != image.Rect(0, 0, got.Config.Width, got.Config.Height) {
		t.Errorf("the first frame covers %v, want the whole picture", first)
	}
	// Frames that repeated the whole picture would be several times this.
	if size > 8<<20 {
		t.Errorf("the animation is %d bytes, want less than 8 MiB", size)
	}
}

func TestQuantize(t *testing.T) {
	tests := map[string]struct {
		counts map[uint32]int
		n      int
		want   int // Palette entries.
	}{
		"success: fewer colors than entries": {map[uint32]int{0x000000: 9, 0xffffff: 1}, 8, 2},
		"success: more colors than entries":  {map[uint32]int{0x000000: 5, 0x040404: 5, 0xf0f0f0: 5, 0xfcfcfc: 5}, 2, 2},
		"success: one color":                 {map[uint32]int{0x123456: 1}, 4, 1},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			palette, index := quantize(tt.counts, tt.n)
			if len(palette) != tt.want {
				t.Fatalf("the palette has %d colors, want %d", len(palette), tt.want)
			}
			for key := range tt.counts {
				i, ok := index[key]
				if !ok || int(i) >= len(palette) {
					t.Errorf("color %06x has palette entry %d, found %t", key, i, ok)
				}
			}
			// Near colors share an entry and far ones do not.
			if len(tt.counts) == 4 && (index[0x000000] != index[0x040404] || index[0x000000] == index[0xfcfcfc]) {
				t.Errorf("dark and light colors are not kept apart: %v", index)
			}
		})
	}
}

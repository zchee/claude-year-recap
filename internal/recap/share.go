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
	"cmp"
	"image"
	"image/color"
	"image/gif"
	"io"
	"slices"
	"time"
)

// The titles a year can earn, in the order of language.titles.
const (
	titleMarathon = iota
	titleNightOwl
	titleEarlyBird
	titleWeekender
	titleSteady
)

// title returns what kind of user the year shows. The rarer habits come
// first, and a year without one of them is a steady one.
func (s *Stats) title() int {
	if s.LongestStreak >= 30 {
		return titleMarathon
	}
	// Without prompts every hour and weekday counts zero, and the first of them
	// is not the busiest.
	if slices.Max(s.Hourly[:]) > 0 {
		switch h := s.BusiestHour(); {
		case h >= 22 || h < 5:
			return titleNightOwl
		case h < 9:
			return titleEarlyBird
		}
	}
	if slices.Max(s.Weekdays[:]) > 0 {
		if d := s.BusiestWeekday(); d == time.Saturday || d == time.Sunday {
			return titleWeekender
		}
	}
	return titleSteady
}

const (
	// A link preview is 1200 by 630 pixels, which is 172 cells by 45.
	cardWidth, cardHeight = 1200, 630
	cardCols, cardRows    = 172, 45
	// source is where a reader of a shared picture finds the program.
	source = "github.com/zchee/claude-year-recap"
)

// card paints the whole year as one picture to share: the title, the kind of
// user, and the headline of every scene that has a number.
func card(st *Stats, l *language) image.Image {
	list := scenes(st, l)
	font := list[0].font
	c := newCanvas(cardCols, cardRows)
	night(c, 3, clay)
	w, h := float64(c.w), float64(c.h)
	sun(c, w*0.84, h*0.46, h*0.20, 2)
	// The text is readable because the picture is darkened under it.
	for y := range c.h {
		for x := range c.w {
			if k := 1 - (float64(x)-w*0.45)/(w*0.25); k > 0 {
				p := &c.pix[y*c.w+x]
				*p = p.mix(ink, 0.85*ease(k))
			}
		}
	}

	const left = 8
	room := (cardCols - 2*left) / letterWidth
	// line draws s large when it fits and the font has its letters.
	line := func(row int, s string, v rgb) {
		large := textCells(s) <= room
		for _, r := range s {
			if _, ok := font[r]; !ok {
				large = false
			}
		}
		if large {
			c.big(left, row*2, s, font, v, 1)
		} else {
			c.print(left, row+letterHeight/4, s, v)
		}
	}
	c.print(left, 3, product, amber)
	line(5, oneLine(list[0].headline, l), amber)
	c.print(left, 12, l.titles[st.title()], cream.mix(muted, 0.4))
	row := 15
	for _, s := range list {
		switch s.name {
		case "year", "rhythm", "model", "work":
			line(row, oneLine(s.headline, l), cream)
			row += letterHeight/2 + 1
		}
	}
	c.print(left, cardRows-2, source, muted)
	return c.picture(font).SubImage(image.Rect(0, 0, cardWidth, cardHeight))
}

const (
	// The animation to share shows this much of every scene, at this step,
	// so that it stays a few megabytes: enough for the headline to appear.
	gifSceneSeconds = 4.2
	gifStep         = 0.12
	gifCols         = 130
	gifRows         = 34
	// The last palette entry is for the pixels that a frame leaves as they were.
	gifColors   = 255
	transparent = gifColors
)

// animation returns the recap as a short silent GIF. Every frame holds only
// the pixels that changed, which is most of what keeps the file small.
func animation(st *Stats, l *language) *gif.GIF {
	// Every frame is painted twice, once to count its colors and once to
	// write it, since keeping the frames would take hundreds of megabytes.
	c := newCanvas(gifCols, gifRows)
	list := scenes(st, l)
	frames := func(yield func(n int, f *image.RGBA)) {
		n := 0
		for _, s := range list {
			s.seconds = gifSceneSeconds
			for t := gifStep / 2; t < s.seconds; t += gifStep {
				s.render(c, t)
				yield(n, c.picture(s.font))
				n++
			}
		}
	}
	bounds := image.Rect(0, 0, gifCols*cellWidth, gifRows*cellHeight)
	width := bounds.Dx()

	counts := map[uint32]int{}
	frames(func(_ int, f *image.RGBA) {
		for i := 0; i < len(f.Pix); i += 4 {
			counts[rgbKey(f.Pix[i:])]++
		}
	})
	palette, index := quantize(counts, gifColors)
	palette = append(palette, color.RGBA{})

	out := &gif.GIF{
		Config: image.Config{ColorModel: palette, Width: width, Height: bounds.Dy()},
	}
	shown := make([]uint8, width*bounds.Dy())
	now := make([]uint8, len(shown))
	frames(func(n int, f *image.RGBA) {
		// The smallest rectangle around the pixels that differ from the picture so far.
		box := image.Rectangle{}
		for i := range now {
			now[i] = index[rgbKey(f.Pix[4*i:])]
			if n == 0 || now[i] != shown[i] {
				box = box.Union(image.Rect(i%width, i/width, i%width+1, i/width+1))
			}
		}
		if box.Empty() {
			out.Delay[len(out.Delay)-1] += int(gifStep * 100)
			return
		}
		img := image.NewPaletted(box, palette)
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				i := y*width + x
				v := now[i]
				if n > 0 && v == shown[i] {
					v = transparent
				}
				img.SetColorIndex(x, y, v)
			}
		}
		shown, now = now, shown
		out.Image = append(out.Image, img)
		out.Delay = append(out.Delay, int(gifStep*100))
		out.Disposal = append(out.Disposal, gif.DisposalNone)
	})
	return out
}

func writeGIF(w io.Writer, st *Stats, l *language) error {
	return gif.EncodeAll(w, animation(st, l))
}

func rgbKey(p []uint8) uint32 { return uint32(p[0])<<16 | uint32(p[1])<<8 | uint32(p[2]) }

// quantize reduces the counted colors to at most n by median cut: the box of
// colors with the most pixels is split at its median along its widest
// channel, until there are n boxes. It returns the average color of every box
// and the palette entry of every counted color.
func quantize(counts map[uint32]int, n int) (color.Palette, map[uint32]uint8) {
	type entry struct {
		key   uint32
		count int
	}
	channel := func(key uint32, ch int) int { return int(key >> (16 - 8*ch) & 255) }
	type box struct {
		colors []entry
		pixels int
		widest int // Channel with the largest range.
	}
	measure := func(colors []entry) box {
		b := box{colors: colors}
		spread := -1
		for ch := range 3 {
			lo, hi := 255, 0
			for _, e := range colors {
				lo, hi = min(lo, channel(e.key, ch)), max(hi, channel(e.key, ch))
			}
			if hi-lo > spread {
				spread, b.widest = hi-lo, ch
			}
		}
		for _, e := range colors {
			b.pixels += e.count
		}
		return b
	}
	all := make([]entry, 0, len(counts))
	for key, count := range counts {
		all = append(all, entry{key, count})
	}
	// A fixed order makes the same year give the same file.
	slices.SortFunc(all, func(a, b entry) int { return cmp.Compare(a.key, b.key) })
	boxes := []box{measure(all)}
	for len(boxes) < n {
		at := -1
		for i, b := range boxes {
			if len(b.colors) > 1 && (at < 0 || b.pixels > boxes[at].pixels) {
				at = i
			}
		}
		if at < 0 {
			break
		}
		b := boxes[at]
		slices.SortFunc(b.colors, func(x, y entry) int {
			return cmp.Or(cmp.Compare(channel(x.key, b.widest), channel(y.key, b.widest)), cmp.Compare(x.key, y.key))
		})
		cut, seen := 1, 0
		for i, e := range b.colors[:len(b.colors)-1] {
			if seen += e.count; seen*2 >= b.pixels {
				cut = i + 1
				break
			}
			cut = i + 1
		}
		boxes[at] = measure(b.colors[:cut])
		boxes = append(boxes, measure(b.colors[cut:]))
	}
	palette := make(color.Palette, len(boxes))
	index := make(map[uint32]uint8, len(counts))
	for i, b := range boxes {
		var sum [3]int
		for _, e := range b.colors {
			for ch := range 3 {
				sum[ch] += channel(e.key, ch) * e.count
			}
			index[e.key] = uint8(i)
		}
		p := max(b.pixels, 1)
		palette[i] = color.RGBA{uint8(sum[0] / p), uint8(sum[1] / p), uint8(sum[2] / p), 255}
	}
	return palette, index
}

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
	"fmt"
	"math"
	"slices"
	"strings"
)

var (
	clay   = color24(0xd97757)
	amber  = color24(0xf2b36b)
	cream  = color24(0xf5efe3)
	muted  = color24(0xa89f94)
	violet = color24(0x7d6bd6)
	teal   = color24(0x4fb0a5)
	rose   = color24(0xc8577a)
	sky    = color24(0x5b8fd9)
	ink    = color24(0x07060c)
)

const (
	tau = 2 * math.Pi
	// fade is the time in seconds in which a scene appears and disappears.
	fade = 1.3
	// motion is the speed of the pictures.
	motion = 0.75
)

// scene is one page of the recap. The headline is drawn large and the notes as
// plain text; draw paints the picture behind them at t seconds into the scene.
type scene struct {
	name     string
	kicker   string
	headline string // Lines that are large when they fit.
	notes    []string
	font     map[rune]bitmap
	seconds  float64
	draw     func(c *canvas, t float64)
}

// noise returns a repeatable value from 0 to 1 for an index.
func noise(i, salt int) float64 {
	h := uint32(i)*0x9e3779b1 ^ uint32(salt)*0x85ebca6b
	h ^= h >> 15
	h *= 0x2c1b3c6d
	h ^= h >> 12
	h *= 0x297a2d39
	h ^= h >> 15
	return float64(h) / math.MaxUint32
}

// ease goes from 0 to 1 while v goes from 0 to 1, slowly at both ends.
func ease(v float64) float64 {
	v = min(max(v, 0), 1)
	return v * v * (3 - 2*v)
}

// center returns the middle of the picture, right of the text, and the radius that fits there.
func (c *canvas) center() (x, y, r float64) {
	w, h := float64(c.w), float64(c.h)
	return w * 0.70, h * 0.5, min(w*0.27, h*0.44)
}

// night paints the background that all scenes share: a dark gradient with stars.
func night(c *canvas, t float64, tint rgb) {
	for y := range c.h {
		k := float64(y) / float64(c.h)
		v := ink.add(tint.mul(0.02 + 0.12*k*k))
		for x := range c.w {
			c.pix[y*c.w+x] = v
		}
	}
	for i := range c.w * c.h / 130 {
		b := noise(i, 3)
		b = 0.1 + 0.5*b*b
		b *= 0.75 + 0.25*math.Sin(t*(0.5+noise(i, 4))+tau*noise(i, 5))
		c.glow(int(noise(i, 1)*float64(c.w)), int(noise(i, 2)*float64(c.h)), cream.mul(b))
	}
}

// sun paints a burning disc with rays that breathe.
func sun(c *canvas, cx, cy, r, t float64) {
	const rays = 14
	c.each(cx, cy, r*2.6, func(x, y int, d float64) {
		a := math.Atan2(float64(y)-cy, float64(x)-cx)
		turn := a/tau*rays + t*0.12
		i := int(math.Floor(turn))
		across := math.Abs(turn-math.Floor(turn)-0.5) * 2
		i = ((i % rays) + rays) % rays
		length := r * (1.65 + 0.55*noise(i, 9) + 0.18*math.Sin(t*1.3+float64(i)*1.9))
		halo := 1 - d/(r*2.6)
		c.glow(x, y, clay.mul(0.42*halo*halo))
		if d > r && d < length {
			k := (1 - (d-r)/(length-r)) * (1 - across*across)
			c.glow(x, y, amber.mix(clay, (d-r)/(length-r)).mul(0.85*k))
		}
		if d <= r {
			swirl := math.Sin(a*5+d*0.5-t*0.9) * math.Sin(d*0.35+t*0.7)
			v := cream.mix(amber, ease(d/r)).mix(clay, 0.55*ease(d/r*1.15-0.15)+0.08*swirl)
			c.blend(x, y, v, r-d+0.5)
		}
	})
}

// sphere paints a lit planet with cloud bands.
func sphere(c *canvas, cx, cy, r, t float64, v rgb, salt int) {
	c.spot(cx, cy, r*1.5, v.mul(0.25))
	c.each(cx, cy, r+0.5, func(x, y int, d float64) {
		nx, ny := (float64(x)-cx)/r, (float64(y)-cy)/r
		nz := math.Sqrt(max(1-nx*nx-ny*ny, 0))
		light := max(-0.55*nx-0.5*ny+0.67*nz, 0)
		band := math.Sin((ny+0.25*nx)*9+float64(salt)*2+0.35*math.Sin(nx*4+t*0.8+float64(salt))) * 0.5
		p := v.mix(cream, 0.18+0.18*band).mul(0.10 + 0.95*light)
		c.blend(x, y, p, r-d+0.5)
	})
}

// drawYear places each day of the year on a spiral of four turns, one per
// quarter, as bright as the day was busy.
func drawYear(st *Stats) func(*canvas, float64) {
	most := float64(max(slices.Max(st.Daily), 1))
	return func(c *canvas, t float64) {
		night(c, t, violet)
		cx, cy, r := c.center()
		c.spot(cx, cy, r*1.15, violet.mul(0.22))
		c.spot(cx, cy, r*0.3, amber.mul(0.5))
		n := len(st.Daily)
		shown := ease(t/3.5) * float64(n)
		for i, prompts := range st.Daily {
			if float64(i) > shown {
				break
			}
			k := (float64(i) + 0.5) / float64(n)
			a := k*4*tau - tau/4 + t*0.05
			d := r * (0.16 + 0.84*k)
			x, y := cx+d*math.Cos(a), cy+d*math.Sin(a)
			if prompts == 0 {
				c.glow(int(math.Round(x)), int(math.Round(y)), violet.mul(0.3))
				continue
			}
			busy := math.Sqrt(float64(prompts) / most)
			fresh := max(1-(shown-float64(i))/12, 0)
			v := clay.mix(amber, busy).mix(cream, busy*busy*0.6)
			c.spot(x, y, r*(0.022+0.045*busy)+0.8+1.5*fresh, v.mul(0.55+0.75*busy+fresh))
		}
	}
}

// drawHours paints a clock of 24 bars, midnight at the top, as long as the hour was busy.
func drawHours(st *Stats) func(*canvas, float64) {
	most := float64(max(slices.Max(st.Hourly[:]), 1))
	return func(c *canvas, t float64) {
		night(c, t, sky)
		cx, cy, r := c.center()
		inner, grown := r*0.36, ease(t/1.8)
		hand := math.Mod(t*2.4, 24)
		c.each(cx, cy, r, func(x, y int, d float64) {
			if d < inner {
				return
			}
			a := math.Mod(math.Atan2(float64(x)-cx, cy-float64(y))+tau, tau) / tau * 24
			hour := int(a) % 24
			if across := a - math.Floor(a); (across < 0.12 || across > 0.88) && r > 20 {
				return
			}
			k := (d - inner) / (r - inner)
			length := (0.12 + 0.88*float64(st.Hourly[hour])/most) * grown
			// Midday hours are warm and midnight hours are cool.
			day := 0.5 - 0.5*math.Cos(float64(hour)/24*tau+tau/48)
			v := sky.mix(violet, 0.35).mix(amber, day)
			if hour == st.BusiestHour() {
				v = clay.mix(cream, 0.15+0.1*math.Sin(t*3))
			}
			if k > length {
				c.glow(x, y, v.mul(0.05))
				return
			}
			since := math.Mod(hand-float64(hour)+24, 24)
			c.blend(x, y, v.mul(0.45+0.4*k+0.35*max(1-since/5, 0)), 1)
		})
		// The sun and the moon share the middle of the dial.
		a := hand / 24 * tau
		sx, sy := math.Sin(a)*inner*0.55, -math.Cos(a)*inner*0.55
		c.spot(cx-sx, cy-sy, inner*0.55, amber.mul(1.1))
		c.spot(cx+sx, cy+sy, inner*0.38, cream.mix(sky, 0.4).mul(0.8))
	}
}

// drawModels shows the models as planets, with areas that follow their share of the responses.
func drawModels(st *Stats) func(*canvas, float64) {
	colors := []rgb{clay, sky, teal, violet, rose, amber}
	return func(c *canvas, t float64) {
		night(c, t, teal)
		if len(st.Models) == 0 {
			return
		}
		cx, cy, r := c.center()
		first := float64(st.Models[0].Responses)
		main := r * 0.36
		others := st.Models[1:min(len(st.Models), len(colors))]
		type planet struct {
			x, y, r float64
			front   bool
			i       int
		}
		var planets []planet
		for i := range others {
			d := r * (0.56 + 0.47*float64(i)/float64(max(len(others)-1, 1)))
			a := noise(i, 21)*tau + t*(0.55-0.07*float64(i)) + float64(i)*2.4
			for j := range int(d * 5) {
				b := float64(j) / (d * 5) * tau
				c.glow(int(math.Round(cx+d*math.Cos(b))), int(math.Round(cy+d*0.42*math.Sin(b))), colors[i+1].mul(0.05))
			}
			size := max(main*math.Sqrt(float64(others[i].Responses)/first)*0.8, 1.6)
			size *= 1 + 0.12*math.Sin(a)
			planets = append(planets, planet{cx + d*math.Cos(a), cy + d*0.42*math.Sin(a), size, math.Sin(a) > 0, i + 1})
		}
		for _, front := range []bool{false, true} {
			for _, p := range planets {
				if p.front == front {
					sphere(c, p.x, p.y, p.r, t, colors[p.i], p.i)
				}
			}
			if !front {
				sphere(c, cx, cy, main*ease(t/1.2+0.3), t, colors[0], 0)
			}
		}
	}
}

// drawWork flies through a tunnel of light, one streak for a share of the tokens.
func drawWork(c *canvas, t float64) {
	night(c, 0, clay)
	cx, cy, r := c.center()
	reach := float64(c.w)
	colors := []rgb{clay, amber, cream, violet, rose}
	for i := range 420 {
		a := noise(i, 31) * tau
		speed := 0.16 + 0.3*noise(i, 32)
		k := math.Mod(noise(i, 33)+t*speed, 1)
		near, far := math.Pow(k, 2.6), math.Pow(max(k-0.05-0.05*k, 0), 2.6)
		d0, d1 := r*0.1+far*reach, r*0.1+near*reach
		v := colors[int(noise(i, 34)*float64(len(colors)))%len(colors)].mul(0.15 + 1.1*k)
		c.line(cx+d0*math.Cos(a), cy+d0*math.Sin(a), cx+d1*math.Cos(a), cy+d1*math.Sin(a), v.mul(0.1), v)
	}
	pulse := 1 + 0.12*math.Sin(t*4)
	c.spot(cx, cy, r*0.75*pulse, clay.mul(0.55))
	c.spot(cx, cy, r*0.28*pulse, cream)
}

// weeks adds up the days of each week of the year.
func weeks(daily []int) []float64 {
	out := make([]float64, (len(daily)+6)/7)
	for i, n := range daily {
		out[i/7] += float64(n)
	}
	return out
}

// drawRidge shows the prompts of each week as a mountain ridge under a comet.
func drawRidge(st *Stats) func(*canvas, float64) {
	week := weeks(st.Daily)
	most := max(slices.Max(week), 1)
	return func(c *canvas, t float64) {
		night(c, t, rose)
		w, h := float64(c.w), float64(c.h)
		k := t / 7.5
		for i := range 46 {
			f := float64(i) / 46
			x, y := w*(1.05-0.75*k)+f*w*0.24, h*(0.10+0.16*k)-f*h*0.13
			c.spot(x, y, 0.8+(1-f)*h*0.022, amber.mix(violet, f).mul(0.8*(1-f)*(1-f)))
		}
		for layer := range 3 {
			depth := float64(2-layer) / 2
			c.ridge(week, most, t, depth, layer == 2)
		}
	}
}

func (c *canvas) ridge(week []float64, most, t, depth float64, front bool) {
	h := float64(c.h)
	for x := range c.w {
		// A canvas one cell wide would divide zero by zero, and the integer
		// that comes of that differs between processors.
		p := float64(x) / float64(max(c.w-1, 1)) * float64(len(week)-1)
		if !front {
			p = math.Mod(p*(1-0.35*depth)+17*depth+t*0.15*(1-depth), float64(len(week)-1))
		}
		i := min(int(p), len(week)-2)
		k := ease(p - float64(i))
		v := (week[i]*(1-k) + week[i+1]*k) / most
		rough := 0.02 * (noise(x/2, 41+int(depth*4)) - 0.5)
		top := h * (0.93 - 0.17*depth - (0.33*math.Sqrt(v)+rough)*ease(t/1.6))
		for y := max(int(top), 0); y < c.h; y++ {
			d := (float64(y) - top) / (h - top)
			body := color24(0x2a1426).mix(color24(0x0d0813), d)
			if depth > 0 {
				body = body.mix(rose, 0.16*depth)
			}
			if front {
				body = body.mix(clay, 0.75*max(1-(float64(y)-top)/3, 0))
			}
			c.blend(x, y, body, 1)
		}
	}
}

// product is the name above the title. It is the same in every language.
const product = "Claude Code"

func scenes(st *Stats, l *language) []scene {
	n := func(v int) int64 { return int64(v) }
	day, most := st.BusiestDay()
	list := []scene{
		{
			name: "title", kicker: product, seconds: 8,
			headline: fmt.Sprintf(l.title, st.Year), notes: []string{l.titleNotes},
			draw: func(c *canvas, t float64) {
				night(c, t, clay)
				cx, cy, r := c.center()
				sun(c, cx, cy+(1-ease(t/3))*r*0.7, r*0.42, t)
			},
		},
		{
			name: "year", kicker: l.year, seconds: 11,
			headline: l.count(l.prompts, n(st.Prompts)),
			notes: []string{
				fmt.Sprintf(l.inFolders, l.count(l.conversations, n(st.Conversations)), l.count(l.folders, n(st.Projects))),
				l.count(l.activeDays, n(st.ActiveDays)),
				fmt.Sprintf(l.busiestDay, l.date(day), l.count(l.promptCount, n(most))),
			},
			draw: drawYear(st),
		},
		{
			name: "rhythm", kicker: l.rhythm, seconds: 10.5,
			headline: l.count(l.streak, n(st.LongestStreak)),
			notes: []string{
				fmt.Sprintf(l.busiestWeekday, l.weekdays[st.BusiestWeekday()]),
				fmt.Sprintf(l.peakHour, st.BusiestHour(), (st.BusiestHour()+1)%24),
			},
			draw: drawHours(st),
		},
	}
	if len(st.Models) > 0 {
		top := st.Models[0]
		notes := []string{l.count(l.responses, top.Responses)}
		for i, m := range st.Models[1:min(len(st.Models), 4)] {
			if i == 0 {
				notes = append(notes, "", l.then)
			}
			notes = append(notes, displayModel(m.Name)+"  "+l.number(m.Responses))
		}
		list = append(list, scene{
			name: "model", kicker: l.model, seconds: 10.5,
			headline: displayModel(top.Name), notes: notes, draw: drawModels(st),
		})
		total := st.Tokens.Total()
		cached := int64(math.Round(float64(st.Tokens.CacheRead) / float64(max(total, 1)) * 100))
		notes = []string{
			fmt.Sprintf(l.cached, l.number(cached), l.scaled(st.Tokens.Output)),
			l.count(l.toolCalls, st.ToolCalls),
			l.count(l.subagents, st.Subagents),
		}
		if len(st.Tools) > 0 {
			notes = append(notes, fmt.Sprintf(l.favoriteTool, st.Tools[0].Name, l.count(l.callCount, st.Tools[0].Calls)))
		}
		// A small difference comes from counting details, not from lost sessions.
		if st.MissingCalls*50 > st.ToolCalls {
			notes = append(notes, "", l.deleted, l.count(l.deletedCalls, st.MissingCalls))
		}
		headline := l.tokens
		if float64(total) < l.units[len(l.units)-1].size {
			headline = cmp.Or(l.tokensFew, l.tokens)
		}
		list = append(list, scene{
			name: "work", kicker: l.work, seconds: 11.5,
			headline: fmt.Sprintf(headline, l.scaled(total)), notes: notes, draw: drawWork,
		})
	}
	list = append(list,
		scene{
			name: "persistence", kicker: l.persistence, seconds: 10.5,
			headline: l.count(l.longest, n(st.Longest.ActiveDays)),
			notes:    []string{l.count(l.longestPrompts, n(st.Longest.Prompts))}, draw: drawRidge(st),
		},
		scene{
			name: "end", kicker: l.end, seconds: 10,
			headline: fmt.Sprintf(l.seeYou, st.Year+1),
			notes:    []string{l.titles[st.title()]},
			draw: func(c *canvas, t float64) {
				night(c, t, violet)
				cx, cy, r := c.center()
				sun(c, cx, cy+ease(t/8)*r*0.35, r*(0.42-0.1*ease(t/8)), t)
			},
		},
	)
	for i := range list {
		list[i].font = letters(l.font)
	}
	return list
}

// largeLines breaks the headline into lines of at most room letters, and
// reports whether that is possible and the font has every letter.
func (s *scene) largeLines(room int) ([]string, bool) {
	var out []string
	for line := range strings.SplitSeq(s.headline, "\n") {
		for _, r := range line {
			if _, ok := s.font[r]; !ok {
				return nil, false
			}
		}
		for textCells(line) > room {
			// The longest beginning that fits and ends at a space.
			cut := -1
			for i, r := range line {
				if r == ' ' && textCells(line[:i]) <= room {
					cut = i
				}
			}
			if cut <= 0 {
				return nil, false
			}
			out, line = append(out, line[:cut]), line[cut+1:]
		}
		out = append(out, line)
	}
	return out, true
}

// render paints a scene t seconds after its start, with its fades.
func (s *scene) render(c *canvas, t float64) {
	c.clear()
	s.draw(c, t*motion)
	left := max(c.cols/14, 2)
	// Text is readable on any picture because the left side is darkened.
	for y := range c.h {
		for x := range c.w {
			if k := 1 - (float64(x)-float64(c.w)*0.26)/(float64(c.w)*0.30); k > 0 {
				p := &c.pix[y*c.w+x]
				*p = p.mix(ink, 0.9*ease(k))
			}
		}
	}

	lines, large := s.largeLines((c.cols*62/100 - left) / letterWidth)
	large = large && c.rows >= 2+len(lines)*(letterHeight/2+1)+1+len(s.notes)
	if !large {
		lines = strings.Split(s.headline, "\n")
	}
	lineRows := 1
	if large {
		lineRows = letterHeight/2 + 1
	}
	row := (c.rows - (2 + len(lines)*lineRows + 1 + len(s.notes))) / 2
	in := func(delay float64) float64 { return ease((t - delay) / 1.1) }
	under := func(v rgb, k float64) rgb { return ink.mix(v, k) }
	c.print(left, row, s.kicker, under(amber, in(0.5)))
	row += 2
	for i, h := range lines {
		k := in(0.8 + 0.3*float64(i))
		if large {
			c.big(left, row*2, h, s.font, cream, k)
		} else {
			c.print(left, row, h, under(cream, k))
		}
		row += lineRows
	}
	row++
	for i, n := range s.notes {
		c.print(left, row+i, n, under(cream.mix(muted, 0.6), in(1.8+0.4*float64(i))))
	}
	c.light = ease(t/fade) * ease((s.seconds-t)/fade)
}

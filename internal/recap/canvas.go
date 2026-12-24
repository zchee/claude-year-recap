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
	"image"
	"image/color"
	"math"
	"strconv"
)

// rgb is a linear blend color with channels from 0 to 1; sums may exceed 1.
type rgb struct{ r, g, b float64 }

func color24(v uint32) rgb {
	return rgb{float64(v>>16&255) / 255, float64(v>>8&255) / 255, float64(v&255) / 255}
}

func (c rgb) mul(k float64) rgb { return rgb{c.r * k, c.g * k, c.b * k} }

func (c rgb) add(o rgb) rgb { return rgb{c.r + o.r, c.g + o.g, c.b + o.b} }

func (c rgb) mix(o rgb, k float64) rgb {
	return c.mul(1 - k).add(o.mul(k))
}

// quantStep is the spacing of the emitted color levels. A coarser spacing makes
// slow gradients change fewer cells per frame.
const quantStep = 4

type rgb8 struct{ r, g, b uint8 }

func (c rgb) quant() rgb8 {
	const top = 255 / quantStep
	q := func(v float64) uint8 { return uint8(min(max(v, 0)*top+0.5, top)) * quantStep }
	return rgb8{q(c.r), q(c.g), q(c.b)}
}

type glyph struct {
	r rune
	c rgb
}

// cell is one emitted terminal cell.
type cell struct {
	r      rune
	fg, bg rgb8
}

// canvas is a picture with two square pixels per terminal cell, one above the
// other, and a layer of terminal text over it.
type canvas struct {
	cols, rows int
	w, h       int // Size in pixels: cols by 2*rows.
	pix        []rgb
	text       []glyph
	light      float64 // Brightness of the whole picture, for fades.
}

func newCanvas(cols, rows int) *canvas {
	return &canvas{
		cols: cols, rows: rows, w: cols, h: 2 * rows,
		pix: make([]rgb, 2*cols*rows), text: make([]glyph, cols*rows), light: 1,
	}
}

func (c *canvas) clear() {
	clear(c.pix)
	clear(c.text)
	c.light = 1
}

func (c *canvas) blend(x, y int, v rgb, k float64) {
	if x >= 0 && x < c.w && y >= 0 && y < c.h {
		p := &c.pix[y*c.w+x]
		*p = p.mix(v, min(max(k, 0), 1))
	}
}

func (c *canvas) glow(x, y int, v rgb) {
	if x >= 0 && x < c.w && y >= 0 && y < c.h {
		p := &c.pix[y*c.w+x]
		*p = p.add(v)
	}
}

// each calls f for the pixels within r of (cx, cy) with their distance from it.
func (c *canvas) each(cx, cy, r float64, f func(x, y int, d float64)) {
	for y := max(int(cy-r), 0); y <= min(int(cy+r)+1, c.h-1); y++ {
		for x := max(int(cx-r), 0); x <= min(int(cx+r)+1, c.w-1); x++ {
			if d := math.Hypot(float64(x)-cx, float64(y)-cy); d <= r {
				f(x, y, d)
			}
		}
	}
}

// spot adds a soft light that fades to nothing at distance r.
func (c *canvas) spot(cx, cy, r float64, v rgb) {
	c.each(cx, cy, r, func(x, y int, d float64) {
		k := 1 - d/r
		c.glow(x, y, v.mul(k*k))
	})
}

// line adds a line of light whose brightness runs from v0 to v1.
func (c *canvas) line(x0, y0, x1, y1 float64, v0, v1 rgb) {
	n := int(max(math.Abs(x1-x0), math.Abs(y1-y0))) + 1
	for i := range n + 1 {
		k := float64(i) / float64(n)
		c.glow(int(math.Round(x0+(x1-x0)*k)), int(math.Round(y0+(y1-y0)*k)), v0.mix(v1, k))
	}
}

// tail marks the cell that the right half of a wide character covers.
const tail rune = -1

// print writes terminal text at a cell position.
func (c *canvas) print(col, row int, s string, v rgb) {
	if row < 0 || row >= c.rows {
		return
	}
	for _, r := range s {
		n := cells(r)
		if col >= 0 && col+n <= c.cols {
			c.text[row*c.cols+col] = glyph{r, v}
			if n == 2 {
				c.text[row*c.cols+col+1] = glyph{tail, v}
			}
		}
		col += n
	}
}

// big draws text with large letters made of pixels, its top left corner at (x0, y0).
func (c *canvas) big(x0, y0 int, s string, font map[rune]bitmap, v rgb, k float64) {
	for _, r := range s {
		g := font[r]
		for y, bits := range g {
			for x := 0; bits != 0; x, bits = x+1, bits<<1 {
				if bits&0x8000 != 0 {
					c.blend(x0+x, y0+y, v, k)
				}
			}
		}
		x0 += cells(r) * letterWidth
	}
}

// cell returns what the terminal shows at a cell position.
func (c *canvas) cell(col, row int) cell {
	top, bottom := c.pix[2*row*c.w+col], c.pix[(2*row+1)*c.w+col]
	t := c.text[row*c.cols+col]
	if t.r == tail {
		return cell{r: tail}
	}
	if t.r > ' ' {
		return cell{t.r, t.c.mul(c.light).quant(), top.mix(bottom, 0.5).mul(c.light).quant()}
	}
	fg, bg := top.mul(c.light).quant(), bottom.mul(c.light).quant()
	if fg == bg {
		return cell{r: ' ', bg: bg}
	}
	return cell{'▀', fg, bg}
}

// painter sends a canvas to a terminal, only the cells that changed.
type painter struct {
	prev []cell
	buf  []byte
}

func appendColor(b []byte, kind byte, c rgb8) []byte {
	b = append(b, '\x1b', '[', kind, '8', ';', '2', ';')
	b = strconv.AppendUint(b, uint64(c.r), 10)
	b = append(b, ';')
	b = strconv.AppendUint(b, uint64(c.g), 10)
	b = append(b, ';')
	b = strconv.AppendUint(b, uint64(c.b), 10)
	return append(b, 'm')
}

// frame returns the bytes that turn the previous frame into c, whose top left
// corner is at the zero-based terminal position (left, top).
func (p *painter) frame(c *canvas, left, top int) []byte {
	all := len(p.prev) != c.cols*c.rows
	if all {
		p.prev = make([]cell, c.cols*c.rows)
	}
	b := append(p.buf[:0], "\x1b[?2026h"...)
	var fg, bg rgb8
	fgSet, bgSet := false, false
	for row := range c.rows {
		at := -1 // Column where the terminal cursor is, when it is in this row.
		for col := range c.cols {
			v, old := c.cell(col, row), &p.prev[row*c.cols+col]
			if !all && v == *old {
				continue
			}
			*old = v
			if v.r == tail {
				continue
			}
			if at != col {
				b = append(b, '\x1b', '[')
				b = strconv.AppendInt(b, int64(top+row+1), 10)
				b = append(b, ';')
				b = strconv.AppendInt(b, int64(left+col+1), 10)
				b = append(b, 'H')
			}
			if v.r != ' ' && (!fgSet || v.fg != fg) {
				b, fg, fgSet = appendColor(b, '3', v.fg), v.fg, true
			}
			if !bgSet || v.bg != bg {
				b, bg, bgSet = appendColor(b, '4', v.bg), v.bg, true
			}
			b = append(b, string(v.r)...)
			at = col + cells(v.r)
		}
	}
	b = append(b, "\x1b[0m\x1b[?2026l"...)
	p.buf = b
	return b
}

// A cell of a picture is this many pixels.
const cellWidth, cellHeight = 7, 14

// picture renders c as an image, with text in the letters of font.
func (c *canvas) picture(font map[rune]bitmap) *image.RGBA {
	const cw, ch = cellWidth, cellHeight
	img := image.NewRGBA(image.Rect(0, 0, c.cols*cw, c.rows*ch))
	fill := func(x0, y0, w, h int, v rgb8) {
		for y := y0; y < y0+h; y++ {
			for x := x0; x < x0+w; x++ {
				img.SetRGBA(x, y, color.RGBA{v.r, v.g, v.b, 255})
			}
		}
	}
	for row := range c.rows {
		for col := range c.cols {
			v, x, y := c.cell(col, row), col*cw, row*ch
			switch v.r {
			case tail:
			case ' ', '▀':
				fill(x, y, cw, ch, v.bg)
				if v.r == '▀' {
					fill(x, y, cw, ch/2, v.fg)
				}
			default:
				fill(x, y, cw*cells(v.r), ch, v.bg)
				for dy, bits := range font[v.r] {
					for dx := range 16 {
						if bits&(0x8000>>dx) != 0 {
							fill(x+dx, y+1+dy, 1, 1, v.fg)
						}
					}
				}
			}
		}
	}
	return img
}

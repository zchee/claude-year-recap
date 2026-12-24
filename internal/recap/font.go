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
	"embed"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"

	"golang.org/x/text/width"
)

// The glyphs are the ones the recap needs from Fusion Pixel 12px Monospaced;
// font/OFL.txt has its license. TestFont writes these files.
//
//go:embed font/*.hex
var fontFiles embed.FS

// Size of a letter in pixels. Chinese, Japanese and Korean letters are twice as wide.
const (
	letterWidth  = 6
	letterHeight = 12
)

// bitmap is a letter with one number per row, its leftmost pixel in the highest of 16 bits.
type bitmap [letterHeight]uint16

// letters returns the glyphs of a glyph set.
var letters = func() func(set string) map[rune]bitmap {
	sets := map[string]func() map[rune]bitmap{}
	for _, l := range languages {
		sets[l.font] = sync.OnceValue(func() map[rune]bitmap { return readFont(l.font) })
	}
	return func(set string) map[rune]bitmap { return sets[set]() }
}()

func readFont(set string) map[rune]bitmap {
	out := map[rune]bitmap{}
	b, err := fontFiles.ReadFile("font/" + set + ".hex")
	if err != nil {
		return out
	}
	for line := range strings.Lines(string(b)) {
		var r rune
		var rows string
		if _, err := fmt.Sscanf(line, "%X:%s", &r, &rows); err != nil {
			continue
		}
		v, err := hex.DecodeString(rows)
		if err != nil || len(v) != 2*letterHeight {
			continue
		}
		var g bitmap
		for y := range g {
			g[y] = uint16(v[2*y])<<8 | uint16(v[2*y+1])
		}
		out[r] = g
	}
	return out
}

// cells returns how many terminal cells a character takes.
func cells(r rune) int {
	switch width.LookupRune(r).Kind() {
	case width.EastAsianWide, width.EastAsianFullwidth:
		return 2
	default:
		return 1
	}
}

// textCells returns how many terminal cells a text takes.
func textCells(s string) int {
	n := 0
	for _, r := range s {
		n += cells(r)
	}
	return n
}

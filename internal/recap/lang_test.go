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
	"bufio"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

var bdf = flag.String("bdf", "", "write the font files from the Fusion Pixel 12px Monospaced BDF files in this directory")

// phrases returns every text of a language, including the dates of a leap year.
func phrases(l *language) string {
	var b strings.Builder
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.String:
			b.WriteString(v.String())
		case reflect.Struct:
			for _, f := range v.Fields() {
				walk(f)
			}
		case reflect.Slice, reflect.Array:
			for i := range v.Len() {
				walk(v.Index(i))
			}
		}
	}
	walk(reflect.ValueOf(l).Elem())
	for d := range 366 {
		b.WriteString(l.date(time.Date(2028, 1, 1+d, 0, 0, 0, 0, time.UTC)))
	}
	return b.String()
}

// TestFont checks that every character of the recap has a glyph. With -bdf it
// writes the font files first.
func TestFont(t *testing.T) {
	need := map[string]map[rune]struct{}{}
	for _, l := range languages {
		if need[l.font] == nil {
			need[l.font] = map[rune]struct{}{}
			for r := ' '; r <= '~'; r++ {
				need[l.font][r] = struct{}{}
			}
		}
		for _, r := range phrases(l) {
			if r >= ' ' {
				need[l.font][r] = struct{}{}
			}
		}
	}
	for set, runes := range need {
		if *bdf != "" {
			if err := writeFont(set, runes); err != nil {
				t.Fatal(err)
			}
			continue
		}
		font := letters(set)
		for r := range runes {
			if _, ok := font[r]; !ok {
				t.Errorf("font %s has no glyph for %q; run go test -run TestFont -bdf DIR", set, r)
			}
		}
	}
}

// writeFont copies the glyphs of runes from a BDF file.
func writeFont(set string, runes map[rune]struct{}) error {
	f, err := os.Open(filepath.Join(*bdf, "fusion-pixel-12px-monospaced-"+set+".bdf"))
	if err != nil {
		return err
	}
	defer f.Close()
	const ascent = 10
	found := map[rune]bitmap{}
	var g bitmap
	var code rune
	var w, h, x, y int
	row := -1
	in := bufio.NewScanner(f)
	for in.Scan() {
		line := in.Text()
		switch key, _, _ := strings.Cut(line, " "); {
		case key == "ENCODING":
			fmt.Sscanf(line, "ENCODING %d", &code)
		case key == "BBX":
			fmt.Sscanf(line, "BBX %d %d %d %d", &w, &h, &x, &y)
		case key == "BITMAP":
			g, row = bitmap{}, ascent-y-h
		case key == "ENDCHAR":
			if _, ok := runes[code]; ok {
				found[code] = g
			}
			row = -1
		case row >= 0:
			var bits uint32
			fmt.Sscanf(line, "%X", &bits)
			if row < letterHeight {
				g[row] = uint16(bits << (32 - 4*len(line)) >> (16 + x))
			}
			row++
		}
	}
	if err := in.Err(); err != nil {
		return err
	}
	var b strings.Builder
	for _, r := range slices.Sorted(maps.Keys(found)) {
		fmt.Fprintf(&b, "%04X:", r)
		for _, bits := range found[r] {
			fmt.Fprintf(&b, "%04X", bits)
		}
		b.WriteByte('\n')
	}
	return os.WriteFile(filepath.Join("font", set+".hex"), []byte(b.String()), 0o644)
}

// Every language must fill in every phrase.
func TestLanguagesAreComplete(t *testing.T) {
	if got := len(languageOrder); got != len(languages) {
		t.Errorf("the L key goes through %d languages, want %d", got, len(languages))
	}
	optional := []string{"zeroIsOne", "tokensFew"}
	for code, l := range languages {
		v := reflect.ValueOf(l).Elem()
		for f, field := range v.Fields() {
			if field.IsZero() && !slices.Contains(optional, f.Name) {
				t.Errorf("%s has no %s", code, f.Name)
			}
		}
	}
}

func TestSystemLanguage(t *testing.T) {
	tests := map[string]struct {
		env  map[string]string
		want string
	}{
		"success: Japanese":                {map[string]string{"LANG": "ja_JP.UTF-8"}, "ja"},
		"success: LC_ALL wins":             {map[string]string{"LC_ALL": "de_DE.UTF-8", "LANG": "ja_JP.UTF-8"}, "de"},
		"error: C locale hides the others": {map[string]string{"LC_ALL": "C.UTF-8", "LANG": "ja_JP.UTF-8"}, "en"},
		"error: language without phrases":  {map[string]string{"LANG": "it_IT.UTF-8"}, "en"},
		"error: nothing set":               {nil, "en"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := systemLanguage(func(k string) string { return tt.env[k] }); got != tt.want {
				t.Errorf("systemLanguage() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNumbers(t *testing.T) {
	tests := map[string]struct {
		got, want string
	}{
		"success: below a thousand":  {languages["en"].number(999), "999"},
		"success: millions":          {languages["en"].number(1234567), "1,234,567"},
		"success: billions":          {languages["en"].scaled(61_600_000_000), "61.6 billion"},
		"success: German decimals":   {languages["de"].scaled(61_600_000_000), "61,6 Milliarden"},
		"success: Japanese units":    {languages["ja"].scaled(326_900_000_000), "3,269億"},
		"success: no unit":           {languages["en"].scaled(12_345), "12,345"},
		"success: one":               {languages["en"].count(counted{"%s day", "%s days"}, 1), "1 day"},
		"success: zero in English":   {languages["en"].count(counted{"%s day", "%s days"}, 0), "0 days"},
		"success: zero in French":    {languages["fr"].count(counted{"%s jour", "%s jours"}, 0), "0 jour"},
		"success: French first day":  {languages["fr"].date(time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)), "1er septembre"},
		"success: French other days": {languages["fr"].date(time.Date(2026, 9, 11, 0, 0, 0, 0, time.UTC)), "11 septembre"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %q, want %q", tt.got, tt.want)
			}
		})
	}
}

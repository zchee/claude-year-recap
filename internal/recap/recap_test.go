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
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every kind of output, from the saved sessions in testdata to the file or
// text a user gets. The sessions are small, in the format Claude Code writes.
func TestRunOnSavedSessions(t *testing.T) {
	open := func(t *testing.T, path string) *os.File {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	tests := map[string]struct {
		args  func(out string) []string
		check func(t *testing.T, out, stdout string)
	}{
		"success: text": {
			func(string) []string { return []string{"-text"} },
			func(t *testing.T, _, stdout string) {
				for _, want := range []string{"2026 Year Recap", "105 prompts", "Opus 5.6", "25 tool calls", "See you in 2027"} {
					if !strings.Contains(stdout, want) {
						t.Errorf("the text has no %q:\n%s", want, stdout)
					}
				}
			},
		},
		"success: JSON": {
			func(string) []string { return []string{"-json"} },
			func(t *testing.T, _, stdout string) {
				for _, want := range []string{`"prompts": 105`, `"tool_calls": 25`, `"subagents": 6`, `"skipped_files": 0`} {
					if !strings.Contains(stdout, want) {
						t.Errorf("the JSON has no %s:\n%s", want, stdout)
					}
				}
			},
		},
		"success: card": {
			func(out string) []string { return []string{"-card", filepath.Join(out, "card.png")} },
			func(t *testing.T, out, _ string) {
				img, err := png.Decode(open(t, filepath.Join(out, "card.png")))
				if err != nil {
					t.Fatal(err)
				}
				if got, want := img.Bounds(), image.Rect(0, 0, cardWidth, cardHeight); got != want {
					t.Errorf("the card is %v, want %v", got, want)
				}
			},
		},
		"success: animation": {
			func(out string) []string { return []string{"-gif", filepath.Join(out, "recap.gif")} },
			func(t *testing.T, out, _ string) {
				g, err := gif.DecodeAll(open(t, filepath.Join(out, "recap.gif")))
				if err != nil {
					t.Fatal(err)
				}
				if len(g.Image) < 100 {
					t.Errorf("the animation has %d frames, want at least 100", len(g.Image))
				}
			},
		},
		"success: pictures": {
			func(out string) []string { return []string{"-snapshot", filepath.Join(out, "pictures")} },
			func(t *testing.T, out, _ string) {
				files, err := filepath.Glob(filepath.Join(out, "pictures", "*.png"))
				if err != nil || len(files) != 7 {
					t.Errorf("pictures: %q, %v; want 7", files, err)
				}
			},
		},
		"success: music": {
			func(out string) []string { return []string{"-music", filepath.Join(out, "music.wav")} },
			func(t *testing.T, out, _ string) {
				b, err := os.ReadFile(filepath.Join(out, "music.wav"))
				if err != nil {
					t.Fatal(err)
				}
				if len(b) < 1<<20 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
					t.Errorf("the music is %d bytes and starts with %q, want a WAV file", len(b), b[:min(len(b), 12)])
				}
			},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			out := t.TempDir()
			var stdout, stderr bytes.Buffer
			args := append([]string{"-year", "2026", "-lang", "en", "-claude-dir", filepath.Join("testdata", "claude")}, tt.args(out)...)
			if err := Run(t.Context(), args, &stdout, &stderr); err != nil {
				t.Fatalf("Run(%q) = %v\n%s", args, err, stderr.String())
			}
			tt.check(t, out, stdout.String())
		})
	}
}

func TestVersion(t *testing.T) {
	tests := map[string]struct {
		release string
		want    string
	}{
		"success: a release build names its release": {"v1.2.3", "claude-year-recap v1.2.3\n"},
		// A test binary has no version of its own.
		"success: another build still names something": {"", "claude-year-recap devel\n"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			defer func(v string) { version = v }(version)
			version = tt.release
			var out, errs bytes.Buffer
			// No configuration directory: the version must not need one.
			if err := Run(t.Context(), []string{"-version", "-claude-dir", filepath.Join(t.TempDir(), "none")}, &out, &errs); err != nil {
				t.Fatal(err)
			}
			if got := out.String(); got != tt.want {
				t.Errorf("-version printed %q, want %q", got, tt.want)
			}
		})
	}
}

// The totals come from private files, so a run leaves a copy of them behind
// only when -cache asks for one.
func TestRunSavesTotalsOnlyWithCache(t *testing.T) {
	tests := map[string]struct {
		args       []string
		wantSaved  bool
		wantReused bool // The second run prints the totals of the first.
	}{
		"success: nothing is saved by default":       {nil, false, false},
		"success: -cache saves and reuses":           {[]string{"-cache"}, true, true},
		"success: -refresh alone saves nothing":      {[]string{"-refresh"}, false, false},
		"success: -cache -refresh saves and rereads": {[]string{"-cache", "-refresh"}, true, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			// Every system's user cache directory is inside the temporary home.
			t.Setenv("HOME", home)
			t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
			t.Setenv("LocalAppData", filepath.Join(home, "AppData"))
			dir := t.TempDir()
			// The least that Claude Code leaves in its configuration directory.
			if err := os.WriteFile(filepath.Join(dir, "history.jsonl"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(dir, "projects"), 0o700); err != nil {
				t.Fatal(err)
			}
			run := func() string {
				var out, errs bytes.Buffer
				args := append([]string{"-json", "-year", "2026", "-claude-dir", dir}, tt.args...)
				if err := Run(t.Context(), args, &out, &errs); err != nil {
					t.Fatalf("Run(%q) = %v\n%s", args, err, errs.String())
				}
				return out.String()
			}
			first, second := run(), run()

			var files []string
			err := filepath.WalkDir(home, func(path string, d os.DirEntry, err error) error {
				if err == nil && d.Type().IsRegular() {
					files = append(files, path)
				}
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			if saved := len(files) > 0; saved != tt.wantSaved {
				t.Errorf("files written: %q, want any: %t", files, tt.wantSaved)
			}
			if reused := first == second; reused != tt.wantReused {
				t.Errorf("the second run reused the totals of the first: %t, want %t", reused, tt.wantReused)
			}
		})
	}
}

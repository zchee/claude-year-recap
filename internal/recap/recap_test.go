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
	"os"
	"path/filepath"
	"testing"
)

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

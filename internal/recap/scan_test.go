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
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gocmp "github.com/google/go-cmp/cmp"
)

func TestCollect(t *testing.T) {
	const usage = `"usage":{"input_tokens":1,"output_tokens":OUT,"cache_read_input_tokens":100,"cache_creation_input_tokens":10}`
	reply := func(id, model, output, content, at string) string {
		return `{"type":"assistant","uuid":"u","timestamp":"` + at + `","message":{"id":"` + id + `","model":"` + model + `","content":` + content + `,` + strings.Replace(usage, "OUT", output, 1) + `}}`
	}
	const day = "2026-05-05T05:05:05Z"
	bash := `[{"type":"tool_use","id":"t1","name":"Bash"}]`
	agent := `[{"type":"tool_use","id":"t2","name":"Agent"}]`
	first := reply("m1", "claude-opus-5-6", "5", `[{"type":"text","text":"hi"}]`, day)

	tests := map[string]struct {
		files map[string][]string
		want  Stats
	}{
		"success: lines of one response count once with the final usage": {
			files: map[string][]string{"a.jsonl": {first, reply("m1", "claude-opus-5-6[1m]", "9", bash, day)}},
			want: Stats{
				Models:    []ModelStat{{"claude-opus-5-6", 1, Tokens{1, 9, 100, 10}}},
				Tokens:    Tokens{1, 9, 100, 10},
				ToolCalls: 1, Tools: []ToolStat{{"Bash", 1}},
			},
		},
		"success: a forked session does not count its parent again": {
			files: map[string][]string{
				"a.jsonl":             {reply("m1", "claude-opus-5-6", "5", agent, day)},
				"b.jsonl":             {reply("m1", "claude-opus-5-6", "5", agent, day)},
				"b/subagents/c.jsonl": {reply("m2", "claude-haiku-5-5", "5", bash, day)},
			},
			want: Stats{
				Models: []ModelStat{
					{"claude-haiku-5-5", 1, Tokens{1, 5, 100, 10}},
					{"claude-opus-5-6", 1, Tokens{1, 5, 100, 10}},
				},
				Tokens:    Tokens{2, 10, 200, 20},
				ToolCalls: 2, Tools: []ToolStat{{"Agent", 1}, {"Bash", 1}}, Subagents: 1,
			},
		},
		"success: a line longer than the buffer": {
			files: map[string][]string{"a.jsonl": {
				reply("m1", "claude-opus-5-6", "5", `[{"type":"text","text":"`+strings.Repeat("x", 3*readBuffer)+`"}]`, day),
				reply("m2", "claude-opus-5-6", "5", bash, day),
			}},
			want: Stats{
				Models:    []ModelStat{{"claude-opus-5-6", 2, Tokens{2, 10, 200, 20}}},
				Tokens:    Tokens{2, 10, 200, 20},
				ToolCalls: 1, Tools: []ToolStat{{"Bash", 1}},
			},
		},
		"error: lines that must not count": {
			files: map[string][]string{"a.jsonl": {
				reply("m1", "<synthetic>", "5", `[]`, day),
				reply("m2", "claude-opus-5-6", "5", `[]`, "2025-05-05T05:05:05Z"),
				`{"type":"user","timestamp":"` + day + `","quoted":` + first + `}`,
				`{"type":"api-request","quoted":` + first + `}`,
				first[:len(first)-4],
			}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for name, lines := range tt.files {
				path := filepath.Join(dir, "projects", "p", name)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(dir, "history.jsonl"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := collect(t.Context(), dir, 2026, time.UTC, func(int, int) {})
			if err != nil {
				t.Fatal(err)
			}
			want := tt.want
			want.Schema, want.Year, want.GeneratedAt, want.Daily = statsSchema, 2026, got.GeneratedAt, make([]int, 365)
			if diff := gocmp.Diff(&want, got); diff != "" {
				t.Errorf("collect() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestReadCounted(t *testing.T) {
	const two = `{"dailyActivity":[{"date":"2025-12-31","toolCallCount":9},{"date":"2026-01-01","toolCallCount":1},{"date":"2026-01-31","toolCallCount":2},{"date":"2026-02-01","toolCallCount":4}]}`
	tests := map[string]struct {
		file string
		want map[time.Month]int64
	}{
		"success: months of the year": {two, map[time.Month]int64{time.January: 3, time.February: 4}},
		"error: not JSON":             {"{", nil},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "stats-cache.json"), []byte(tt.file), 0o644); err != nil {
				t.Fatal(err)
			}
			if diff := gocmp.Diff(tt.want, readCounted(dir, 2026)); diff != "" {
				t.Errorf("readCounted() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestMissingCalls(t *testing.T) {
	s := newScanner(2026, time.UTC)
	s.line([]byte(`{"type":"assistant","timestamp":"2026-02-02T00:00:00Z","message":{"id":"m","model":"x","usage":{},"content":[{"type":"tool_use","id":"t","name":"Bash"}]}}`))
	st := new(Stats)
	// More calls than counted in one month must not hide the loss of another.
	s.fill(st, map[time.Month]int64{time.January: 5, time.February: 0, time.March: 2})
	if st.ToolCalls != 1 || st.MissingCalls != 7 {
		t.Errorf("got %d calls and %d missing, want 1 and 7", st.ToolCalls, st.MissingCalls)
	}
}

func TestCollectWithoutHistory(t *testing.T) {
	if _, err := collect(t.Context(), t.TempDir(), 2026, time.UTC, func(int, int) {}); err == nil {
		t.Error("collect() of an empty directory succeeded, want an error")
	}
}

func TestReadHistory(t *testing.T) {
	tests := map[string]struct {
		text string
		want int
	}{
		"success: text":                    {"fix the test", 1},
		"success: skill":                   {"/commit", 1},
		"success: text that names a path":  {"/usr/bin/env is missing", 1},
		"error: interface command":         {"/quit", 0},
		"error: interface command and arg": {"/model opus", 0},
		"error: shell command":             {"!ls", 0},
		"error: blank":                     {" ", 0},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := readHistory(strings.NewReader(`{"display":"` + tt.text + `","timestamp":1767225600000,"sessionId":"s","project":"p"}` + "\nnot JSON"))
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != tt.want {
				t.Errorf("readHistory() returned %d prompts for %q, want %d", len(got), tt.text, tt.want)
			}
		})
	}
}

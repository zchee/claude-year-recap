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
	"testing"
	"time"

	gocmp "github.com/google/go-cmp/cmp"
)

func TestAddPrompts(t *testing.T) {
	jst := time.FixedZone("JST", 9*60*60)
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	type summary struct {
		Prompts, Conversations, Projects, ActiveDays, Streak int
		Longest                                              Conversation
	}
	tests := map[string]struct {
		prompts []prompt
		want    summary
	}{
		"success: no prompts": {},
		"success: the year starts at local midnight": {
			prompts: []prompt{
				{at: at("2025-12-31T14:59:59Z"), session: "a", project: "p"},
				{at: at("2025-12-31T15:00:00Z"), session: "b", project: "p"},
				{at: at("2026-12-31T15:00:00Z"), session: "c", project: "p"},
			},
			want: summary{1, 1, 1, 1, 1, Conversation{1, 1}},
		},
		"success: a gap ends a streak": {
			prompts: []prompt{
				{at: at("2026-03-01T03:00:00Z"), session: "a", project: "p"},
				{at: at("2026-03-02T03:00:00Z"), session: "a", project: "p"},
				{at: at("2026-03-04T03:00:00Z"), session: "b", project: "q"},
				{at: at("2026-03-04T04:00:00Z"), session: "b", project: "q"},
				{at: at("2026-03-04T05:00:00Z"), session: "b", project: "q"},
			},
			want: summary{5, 2, 2, 3, 2, Conversation{2, 2}},
		},
		"success: an entry without a session is a prompt but no conversation": {
			prompts: []prompt{{at: at("2026-03-01T03:00:00Z")}},
			want:    summary{Prompts: 1, ActiveDays: 1, Streak: 1},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			s := &Stats{Year: 2026}
			s.addPrompts(tt.prompts, jst)
			got := summary{s.Prompts, s.Conversations, s.Projects, s.ActiveDays, s.LongestStreak, s.Longest}
			if diff := gocmp.Diff(tt.want, got); diff != "" {
				t.Errorf("addPrompts() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestDisplayModel(t *testing.T) {
	tests := map[string]struct {
		id, want string
	}{
		"success: version":              {"claude-opus-5-6", "Opus 5.6"},
		"success: context window":       {"claude-gpt-6.2-sol[1m]", "GPT 6.2 Sol"},
		"success: release date":         {"claude-sonnet-4-5-20250929", "Sonnet 4.5"},
		"success: version before name":  {"claude-3-5-haiku-20241022", "3.5 Haiku"},
		"success: model with one digit": {"claude-fable-5", "Fable 5"},
		"error: empty ID":               {"", ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := displayModel(baseModel(tt.id)); got != tt.want {
				t.Errorf("displayModel(baseModel(%q)) = %q, want %q", tt.id, got, tt.want)
			}
		})
	}
}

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
	"slices"
	"strings"
	"time"
)

// Tokens is a token total split the way the API reports usage.
type Tokens struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheRead  int64 `json:"cache_read"`
	CacheWrite int64 `json:"cache_write"`
}

// Total returns the sum of every kind of token.
func (t Tokens) Total() int64 { return t.Input + t.Output + t.CacheRead + t.CacheWrite }

func (t *Tokens) add(o Tokens) {
	t.Input += o.Input
	t.Output += o.Output
	t.CacheRead += o.CacheRead
	t.CacheWrite += o.CacheWrite
}

// ModelStat is the use of one model.
type ModelStat struct {
	Name      string `json:"name"`
	Responses int64  `json:"responses"`
	Tokens    Tokens `json:"tokens"`
}

// ToolStat is the number of calls of one tool.
type ToolStat struct {
	Name  string `json:"name"`
	Calls int64  `json:"calls"`
}

// Conversation describes the conversation that was active on the most days.
type Conversation struct {
	ActiveDays int `json:"active_days"`
	Prompts    int `json:"prompts"`
}

// Stats holds the aggregates of one year. It never holds prompt text, paths or project names.
type Stats struct {
	Schema        int          `json:"schema"`
	Year          int          `json:"year"`
	GeneratedAt   time.Time    `json:"generated_at"`
	Prompts       int          `json:"prompts"`
	Conversations int          `json:"conversations"`
	Projects      int          `json:"projects"`
	ActiveDays    int          `json:"active_days"`
	LongestStreak int          `json:"longest_streak"`
	Daily         []int        `json:"daily"`    // Prompts by day of the year, January 1 first.
	Hourly        [24]int      `json:"hourly"`   // Prompts by local hour.
	Weekdays      [7]int       `json:"weekdays"` // Prompts by weekday, Sunday first.
	Models        []ModelStat  `json:"models"`   // Most responses first.
	Tokens        Tokens       `json:"tokens"`
	ToolCalls     int64        `json:"tool_calls"`
	Tools         []ToolStat   `json:"tools"` // Most calls first.
	Subagents     int64        `json:"subagents"`
	Longest       Conversation `json:"longest_conversation"`
	// MissingCalls is the number of tool calls that Claude Code once counted in
	// sessions that are no longer saved. Responses and tokens lack those sessions too.
	MissingCalls int64 `json:"missing_tool_calls"`
	SkippedFiles int   `json:"skipped_files"`
}

// prompt is one entry of the prompt history.
type prompt struct {
	at      time.Time
	session string
	project string
}

// addPrompts fills every field that comes from the prompt history. Days, hours
// and weekdays are those of loc.
func (s *Stats) addPrompts(prompts []prompt, loc *time.Location) {
	s.Daily = make([]int, time.Date(s.Year, time.December, 31, 0, 0, 0, 0, loc).YearDay())
	type session struct {
		days    map[int]struct{}
		prompts int
	}
	sessions := map[string]*session{}
	projects := map[string]struct{}{}
	for _, p := range prompts {
		at := p.at.In(loc)
		if at.Year() != s.Year {
			continue
		}
		day := at.YearDay() - 1
		s.Prompts++
		s.Daily[day]++
		s.Hourly[at.Hour()]++
		s.Weekdays[at.Weekday()]++
		if p.project != "" {
			projects[p.project] = struct{}{}
		}
		if p.session == "" {
			continue
		}
		c := sessions[p.session]
		if c == nil {
			c = &session{days: map[int]struct{}{}}
			sessions[p.session] = c
		}
		c.days[day] = struct{}{}
		c.prompts++
	}
	s.Projects = len(projects)
	s.Conversations = len(sessions)
	for _, c := range sessions {
		got := Conversation{ActiveDays: len(c.days), Prompts: c.prompts}
		if cmp.Or(cmp.Compare(got.ActiveDays, s.Longest.ActiveDays), cmp.Compare(got.Prompts, s.Longest.Prompts)) > 0 {
			s.Longest = got
		}
	}
	streak := 0
	for _, n := range s.Daily {
		if n == 0 {
			streak = 0
			continue
		}
		streak++
		s.ActiveDays++
		s.LongestStreak = max(s.LongestStreak, streak)
	}
}

// peak returns the index of the largest value, the first one on a tie.
func peak(v []int) int { return slices.Index(v, slices.Max(v)) }

// BusiestWeekday returns the weekday with the most prompts.
func (s *Stats) BusiestWeekday() time.Weekday { return time.Weekday(peak(s.Weekdays[:])) }

// BusiestHour returns the local hour with the most prompts.
func (s *Stats) BusiestHour() int { return peak(s.Hourly[:]) }

// BusiestDay returns the date with the most prompts and their number.
func (s *Stats) BusiestDay() (time.Time, int) {
	i := peak(s.Daily)
	return time.Date(s.Year, time.January, 1+i, 0, 0, 0, 0, time.UTC), s.Daily[i]
}

// baseModel drops the context-window marker and the release date from a model ID,
// so that every way to name one model counts as that model.
func baseModel(id string) string {
	id, _, _ = strings.Cut(id, "[")
	if head, tail, ok := strings.CutLast(id, "-"); ok && len(tail) == 8 && isNumber(tail) {
		return head
	}
	return id
}

func isNumber(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// displayModel turns a model ID into a readable name: claude-opus-5-6 becomes "Opus 5.6".
func displayModel(id string) string {
	var out []string
	number := false
	for part := range strings.SplitSeq(strings.TrimPrefix(id, "claude-"), "-") {
		switch {
		case part == "":
			continue
		case isNumber(part) && number:
			out[len(out)-1] += "." + part
			continue
		case part == "gpt" || part == "glm":
			part = strings.ToUpper(part)
		default:
			part = strings.ToUpper(part[:1]) + part[1:]
		}
		number = isNumber(part)
		out = append(out, part)
	}
	return strings.Join(out, " ")
}

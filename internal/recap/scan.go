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
	"bytes"
	"cmp"
	"context"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"hash/maphash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	shardCount = 64
	readBuffer = 1 << 20
)

// Transcripts are written by many Claude Code versions, so decoding tolerates
// what the strict defaults reject.
var lenient = json.JoinOptions(jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))

var (
	markAssistant = []byte(`"type":"assistant"`)
	markUsage     = []byte(`"usage"`)
	// Request logs quote whole conversations; they are large and never counted.
	markRequestLog = []byte(`{"type":"api-request`)
)

// record is the part of a transcript line that is counted.
type record struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	UUID      string    `json:"uuid"`
	Message   struct {
		ID      string         `json:"id"`
		Model   string         `json:"model"`
		Content jsontext.Value `json:"content"`
		Usage   struct {
			Input      int64 `json:"input_tokens"`
			Output     int64 `json:"output_tokens"`
			CacheRead  int64 `json:"cache_read_input_tokens"`
			CacheWrite int64 `json:"cache_creation_input_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

type block struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Name string `json:"name"`
}

type response struct {
	model  string
	tokens Tokens
}

type toolCall struct {
	name  string
	month time.Month
}

type shard struct {
	mu        sync.Mutex
	responses map[uint64]response
	tools     map[uint64]toolCall
}

// scanner collects responses and tool calls from transcripts. One response is
// written as several lines that repeat its usage, and a resumed or forked
// session repeats lines of its parent, so everything is keyed by its API ID.
type scanner struct {
	year    int
	loc     *time.Location
	seed    maphash.Seed
	shards  [shardCount]shard
	skipped atomic.Int64
}

func newScanner(year int, loc *time.Location) *scanner {
	s := &scanner{year: year, loc: loc, seed: maphash.MakeSeed()}
	for i := range s.shards {
		s.shards[i].responses = map[uint64]response{}
		s.shards[i].tools = map[uint64]toolCall{}
	}
	return s
}

func (s *scanner) shard(id string) (*shard, uint64) {
	h := maphash.String(s.seed, id)
	return &s.shards[h%shardCount], h
}

// line counts one transcript line. Lines that are not JSON, such as a line cut
// short by a crash, are ignored.
func (s *scanner) line(b []byte) {
	if bytes.HasPrefix(b, markRequestLog) {
		return
	}
	if !bytes.Contains(b, markAssistant) || !bytes.Contains(b, markUsage) {
		return
	}
	var r record
	if err := json.Unmarshal(b, &r, lenient); err != nil || r.Timestamp.In(s.loc).Year() != s.year {
		return
	}
	if r.Type == "assistant" && r.Message.Model != "<synthetic>" {
		s.response(&r)
	}
}

func (s *scanner) response(r *record) {
	u := r.Message.Usage
	sh, key := s.shard(cmp.Or(r.Message.ID, r.UUID))
	sh.mu.Lock()
	got, seen := sh.responses[key]
	if !seen {
		got.model = baseModel(strings.Clone(r.Message.Model))
	}
	// The counts grow while a response streams, so the largest is the final one.
	got.tokens.Input = max(got.tokens.Input, u.Input)
	got.tokens.Output = max(got.tokens.Output, u.Output)
	got.tokens.CacheRead = max(got.tokens.CacheRead, u.CacheRead)
	got.tokens.CacheWrite = max(got.tokens.CacheWrite, u.CacheWrite)
	sh.responses[key] = got
	sh.mu.Unlock()

	if r.Message.Content.Kind() != jsontext.KindBeginArray {
		return
	}
	var blocks []block
	if err := json.Unmarshal(r.Message.Content, &blocks, lenient); err != nil {
		return
	}
	for _, b := range blocks {
		if b.Type != "tool_use" {
			continue
		}
		sh, key := s.shard(cmp.Or(b.ID, r.UUID+b.Name))
		sh.mu.Lock()
		sh.tools[key] = toolCall{b.Name, r.Timestamp.In(s.loc).Month()}
		sh.mu.Unlock()
	}
}

func (s *scanner) file(path string, r *bufio.Reader, long []byte) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return long, err
	}
	defer f.Close()
	r.Reset(f)
	return s.lines(r, long)
}

// lines counts every line of r. Lines can be far longer than the buffer of r;
// those are gathered in long, which is returned for reuse.
func (s *scanner) lines(r *bufio.Reader, long []byte) ([]byte, error) {
	long = long[:0]
	for {
		b, err := r.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			long = append(long, b...)
			continue
		}
		if len(long) > 0 {
			long = append(long, b...)
			b = long
		}
		s.line(b)
		long = long[:0]
		if errors.Is(err, io.EOF) {
			return long, nil
		}
		if err != nil {
			return long, err
		}
	}
}

// fill sets every field that comes from transcripts. counted has the tool calls
// that Claude Code itself counted in each month.
func (s *scanner) fill(st *Stats, counted map[time.Month]int64) {
	models := map[string]*ModelStat{}
	tools := map[string]int64{}
	months := map[time.Month]int64{}
	for i := range s.shards {
		for _, r := range s.shards[i].responses {
			m := models[r.model]
			if m == nil {
				m = &ModelStat{Name: r.model}
				models[r.model] = m
			}
			m.Responses++
			m.Tokens.add(r.tokens)
			st.Tokens.add(r.tokens)
		}
		for _, call := range s.shards[i].tools {
			tools[call.name]++
			months[call.month]++
			st.ToolCalls++
		}
	}
	for _, m := range models {
		st.Models = append(st.Models, *m)
	}
	slices.SortFunc(st.Models, func(a, b ModelStat) int {
		return cmp.Or(cmp.Compare(b.Responses, a.Responses), cmp.Compare(a.Name, b.Name))
	})
	for name, n := range tools {
		st.Tools = append(st.Tools, ToolStat{Name: name, Calls: n})
	}
	slices.SortFunc(st.Tools, func(a, b ToolStat) int {
		return cmp.Or(cmp.Compare(b.Calls, a.Calls), cmp.Compare(a.Name, b.Name))
	})
	// The tool that starts a subagent was called Task before it was called Agent.
	st.Subagents = tools["Agent"] + tools["Task"]
	for month, n := range counted {
		st.MissingCalls += max(n-months[month], 0)
	}
	st.SkippedFiles = int(s.skipped.Load())
}

// transcripts lists the session files under dir that were written in or after year.
func transcripts(dir string, year int, loc *time.Location) ([]string, error) {
	start := time.Date(year, time.January, 1, 0, 0, 0, 0, loc)
	type file struct {
		path string
		size int64
	}
	var files []file
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// A session that is still running may remove files during the walk.
			if errors.Is(err, fs.ErrNotExist) && path != dir {
				return nil
			}
			return err
		}
		if !d.Type().IsRegular() || filepath.Ext(path) != ".jsonl" {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.ModTime().Before(start) {
			return nil
		}
		files = append(files, file{path: path, size: info.Size()})
		return nil
	})
	// The largest files go first so that no worker is left alone with one at the end.
	slices.SortFunc(files, func(a, b file) int { return cmp.Compare(b.size, a.size) })
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.path
	}
	return paths, err
}

// controls are the built-in commands that operate the terminal interface. They
// are saved in the prompt history but ask Claude for nothing.
var controls = func() map[string]struct{} {
	m := map[string]struct{}{}
	for name := range strings.FieldsSeq(`
		add-dir advisor agents allowed-tools app bashes bug chrome clear color compact config context
		continue copy cost desktop diff doctor effort exit export extra-usage fast feedback fork gateway
		help hooks ide insights install-github-app install-slack-app keybindings login logout mcp memory
		mobile model new output-style permissions plugin plugins privacy-settings q quit rc recap
		release-notes reload-plugins reload-skills remote-control remote-env rename resume rewind sandbox
		settings skills stats status statusline stickers tasks terminal-setup theme todos upgrade usage
		vim voice`) {
		m[name] = struct{}{}
	}
	return m
}()

// isPrompt reports whether a history entry asked Claude for something, as
// opposed to a shell command or a command that operates the interface.
func isPrompt(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" || text[0] == '!' {
		return false
	}
	name, ok := strings.CutPrefix(text, "/")
	if !ok {
		return true
	}
	if i := strings.IndexAny(name, " \t\n"); i >= 0 {
		name = name[:i]
	}
	_, control := controls[name]
	return !control
}

// readHistory reads the prompts typed in the terminal.
func readHistory(r io.Reader) ([]prompt, error) {
	var out []prompt
	br := bufio.NewReaderSize(r, readBuffer)
	for {
		line, err := br.ReadBytes('\n')
		var e struct {
			Timestamp int64  `json:"timestamp"`
			Session   string `json:"sessionId"`
			Project   string `json:"project"`
			Display   string `json:"display"`
		}
		if json.Unmarshal(line, &e, lenient) == nil && e.Timestamp > 0 && isPrompt(e.Display) {
			out = append(out, prompt{at: time.UnixMilli(e.Timestamp), session: e.Session, project: e.Project})
		}
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// readCounted returns the tool calls of each month of year from the totals that
// Claude Code keeps for /stats, which outlive the sessions. Months are precise
// enough here, and unlike days they hardly depend on the time zone that the
// version of Claude Code that counted them used. Without the file nothing is
// known to be missing.
func readCounted(dir string, year int) map[time.Month]int64 {
	b, err := os.ReadFile(filepath.Join(dir, "stats-cache.json"))
	if err != nil {
		return nil
	}
	var saved struct {
		Daily []struct {
			Date  string `json:"date"`
			Calls int64  `json:"toolCallCount"`
		} `json:"dailyActivity"`
	}
	if err := json.Unmarshal(b, &saved, lenient); err != nil {
		return nil
	}
	out := map[time.Month]int64{}
	for _, d := range saved.Daily {
		if day, err := time.Parse(time.DateOnly, d.Date); err == nil && day.Year() == year {
			out[day.Month()] += d.Calls
		}
	}
	return out
}

// collect reads the Claude Code data under dir and returns the aggregates of year.
// progress is called with the number of finished files and of all files.
func collect(ctx context.Context, dir string, year int, loc *time.Location, progress func(done, total int)) (*Stats, error) {
	st := &Stats{Schema: statsSchema, Year: year, GeneratedAt: time.Now()}
	h, err := os.Open(filepath.Join(dir, "history.jsonl"))
	if err != nil {
		return nil, fmt.Errorf("open the prompt history: %w", err)
	}
	defer h.Close()
	prompts, err := readHistory(h)
	if err != nil {
		return nil, fmt.Errorf("read the prompt history: %w", err)
	}
	st.addPrompts(prompts, loc)

	paths, err := transcripts(filepath.Join(dir, "projects"), year, loc)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	s := newScanner(year, loc)
	var next, done atomic.Int64
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			r := bufio.NewReaderSize(nil, readBuffer)
			var long []byte
			for ctx.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= len(paths) {
					return
				}
				var err error
				if long, err = s.file(paths[i], r, long); err != nil {
					s.skipped.Add(1)
				}
				done.Add(1)
			}
		})
	}
	finished := make(chan struct{})
	go func() {
		wg.Wait()
		close(finished)
	}()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for running := true; running; {
		select {
		case <-finished:
			running = false
		case <-tick.C:
		}
		progress(int(done.Load()), len(paths))
	}
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	s.fill(st, readCounted(dir, year))
	return st, nil
}

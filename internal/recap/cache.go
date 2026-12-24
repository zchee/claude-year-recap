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
	json "encoding/json/v2"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
)

// cachePath returns where the aggregates of one configuration directory and
// year are saved, or "" when the system has no cache directory.
func cachePath(dir string, year int) string {
	base, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	h := fnv.New32a()
	h.Write([]byte(dir))
	return filepath.Join(base, "claude-year-recap", fmt.Sprintf("%d-%08x.json", year, h.Sum32()))
}

func readCache(path string) (*Stats, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	st := new(Stats)
	return st, json.Unmarshal(b, st)
}

func writeCache(path string, st *Stats) error {
	if path == "" {
		return nil
	}
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

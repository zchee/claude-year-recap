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
	"encoding/binary"
	"math"
	"testing"
)

// read plays seconds of k and returns its left channel.
func read(k *track, seconds float64) []float64 {
	b := make([]byte, int(seconds*sampleRate)*bytesPerFrame)
	k.Read(b)
	out := make([]float64, len(b)/bytesPerFrame)
	for i := range out {
		out[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(b[i*bytesPerFrame:])))
	}
	return out
}

func flat(seconds float64) [][2]float32 {
	pcm := make([][2]float32, int(seconds*sampleRate))
	for i := range pcm {
		pcm[i] = [2]float32{1, 1}
	}
	return pcm
}

func TestTrack(t *testing.T) {
	last := func(v []float64) float64 { return v[len(v)-1] }
	tests := map[string]struct {
		do       func(k *track)
		wantAt   float64 // Seconds.
		wantGain float64
	}{
		"success: small drift is left alone": {func(k *track) { k.follow(1.1, false, false) }, 1.5, 1},
		"success: jump":                      {func(k *track) { k.follow(5, false, false) }, 5.38, 1},
		"success: jump while paused":         {func(k *track) { k.follow(5, true, false) }, 5, 0},
		"success: pause holds the position":  {func(k *track) { k.follow(1, true, false) }, 1.12, 0},
		"success: mute keeps moving":         {func(k *track) { k.follow(1, false, true) }, 1.5, 0},
		"success: silence after the end":     {func(k *track) { k.follow(60, false, false) }, 60, 0},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			k := newTrack(flat(10))
			read(k, 1)
			tt.do(k)
			got := read(k, 0.5)
			for i := range got[1:] {
				if step := math.Abs(got[i+1] - got[i]); step > 0.01 && tt.wantAt < 10 {
					t.Fatalf("the sound jumps by %v at sample %d", step, i)
				}
			}
			if math.Abs(last(got)-tt.wantGain) > 0.001 {
				t.Errorf("loudness is %v, want %v", last(got), tt.wantGain)
			}
			if at := float64(k.at) / sampleRate; math.Abs(at-tt.wantAt) > 0.01 {
				t.Errorf("position is %v, want %v", at, tt.wantAt)
			}
		})
	}
}

func TestCompose(t *testing.T) {
	list := scenes(sampleStats(), languages["en"])
	pcm := compose(list)
	length := 0.0
	for _, s := range list {
		if _, ok := passages[s.name]; !ok {
			t.Errorf("scene %s has no music", s.name)
		}
		length += s.seconds
	}
	if got := float64(len(pcm)) / sampleRate; math.Abs(got-length) > 0.01 {
		t.Errorf("the music lasts %v seconds, want %v", got, length)
	}
	loudest, step := 0.0, 0.0
	for i, f := range pcm {
		for ch, v := range f {
			if math.IsNaN(float64(v)) {
				t.Fatalf("sample %d is not a number", i)
			}
			loudest = max(loudest, math.Abs(float64(v)))
			if i > 0 {
				step = max(step, math.Abs(float64(v-pcm[i-1][ch])))
			}
		}
	}
	if loudest < 0.1 || loudest > 0.8 {
		t.Errorf("the loudest sample is %v, want it to be audible and not to clip", loudest)
	}
	if step > 0.05 {
		t.Errorf("the largest step between samples is %v, which clicks", step)
	}
	if v := pcm[len(pcm)-1][0]; math.Abs(float64(v)) > 0.001 {
		t.Errorf("the music ends at %v, want silence", v)
	}
}

func BenchmarkCompose(b *testing.B) {
	list := scenes(sampleStats(), languages["en"])
	for b.Loop() {
		compose(list)
	}
}

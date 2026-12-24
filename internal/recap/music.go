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
	"math"
	"runtime"
	"sync"
	"sync/atomic"
)

// sampleRate is the number of stereo samples per second of the music.
const sampleRate = 44100

// voice is one of the synthesized instruments.
type voice int

const (
	voiceBass voice = iota
	voicePad
	voiceBell
	voiceGlint
)

// note is one tone. Its start and length are in seconds.
type note struct {
	voice      voice
	pitch      int // MIDI note number.
	gain       float64
	start, len float64
	pan        float64 // From -1, left, to 1, right.
}

// bell is a melody tone at a fraction of its scene.
type bell struct {
	at    float64
	pitch int
	gain  float64
}

// passage is the music of one scene: a slow chord with a sparse melody.
type passage struct {
	bass   int
	pad    []int
	bells  []bell
	glints []int   // A quiet figure that repeats under the melody, if any.
	pulse  float64 // Seconds between its tones.
	level  float64
}

// The piece is called "Slow Orbit". It is in F major and has one chord for each
// scene: F, D minor, B flat, C, A minor, G minor and F again. The tokens
// scene is the loudest point.
var passages = map[string]passage{
	"title": {
		bass: 41, pad: []int{53, 60, 67, 69}, level: 0.85,
		bells: []bell{{0.24, 72, 0.7}, {0.50, 79, 0.6}, {0.74, 77, 0.65}},
	},
	"year": {
		bass: 38, pad: []int{57, 60, 65, 76}, level: 0.95,
		bells: []bell{{0.08, 81, 0.6}, {0.27, 76, 0.7}, {0.43, 77, 0.55}, {0.63, 72, 0.65}, {0.84, 69, 0.5}},
	},
	"rhythm": {
		bass: 46, pad: []int{53, 57, 62, 72}, level: 0.95,
		bells:  []bell{{0.06, 74, 0.7}, {0.31, 77, 0.6}, {0.56, 72, 0.65}, {0.81, 69, 0.55}},
		glints: []int{77, 84}, pulse: 1.3125,
	},
	"model": {
		bass: 36, pad: []int{55, 62, 64, 69}, level: 1,
		bells: []bell{{0.10, 79, 0.65}, {0.29, 76, 0.6}, {0.50, 74, 0.7}, {0.71, 81, 0.5}, {0.88, 79, 0.5}},
	},
	"work": {
		bass: 45, pad: []int{52, 60, 64, 71}, level: 1.2,
		bells:  []bell{{0.05, 84, 0.7}, {0.24, 83, 0.6}, {0.42, 79, 0.65}, {0.61, 76, 0.6}, {0.80, 81, 0.65}},
		glints: []int{69, 76, 72, 79, 76, 83}, pulse: 0.4375,
	},
	"persistence": {
		bass: 43, pad: []int{53, 58, 62, 69}, level: 0.95,
		bells: []bell{{0.09, 74, 0.7}, {0.32, 82, 0.5}, {0.52, 81, 0.6}, {0.76, 77, 0.6}},
	},
	"end": {
		bass: 41, pad: []int{48, 57, 60, 67}, level: 0.8,
		bells: []bell{{0.08, 72, 0.7}, {0.30, 79, 0.55}, {0.52, 77, 0.6}, {0.70, 84, 0.35}},
	},
}

// ramp is a loudness at a time.
type ramp struct{ at, level float64 }

// score writes the notes for the scenes, so that every chord starts with its scene.
func score(list []scene) (notes []note, levels []ramp, length float64) {
	for i, s := range list {
		p := passages[s.name]
		start, last := length, i == len(list)-1
		length += s.seconds
		// Chords overlap, which hides the change of one into the next, but their
		// bass tones do not, since two close low tones sound rough. The last chord
		// ends early enough for its echo to fade.
		over := 1.2
		if last {
			over = -3.5
		}
		notes = append(notes, note{voiceBass, p.bass, 0.9, start, s.seconds + min(over, -1), 0})
		for j, pitch := range p.pad {
			side := 0.6
			if (i+j)%2 == 0 {
				side = -0.6
			}
			late := 0.55 * float64(j)
			notes = append(notes, note{voicePad, pitch, 0.8 - 0.08*float64(j), start + late, s.seconds + over - late, side})
		}
		for j, b := range p.bells {
			notes = append(notes, note{voiceBell, b.pitch, b.gain, start + b.at*s.seconds, 4.5, 0.5 * math.Sin(float64(i*7+j)*2.1)})
		}
		if p.pulse > 0 {
			n := int((s.seconds - 1) / p.pulse)
			for j := range n {
				// The figure swells in and out instead of starting like a beat.
				swell := math.Sin(math.Pi * (float64(j) + 0.5) / float64(n))
				notes = append(notes, note{
					voiceGlint, p.glints[j%len(p.glints)], swell, start + 0.4 + float64(j)*p.pulse, 1.6,
					0.7 * math.Sin(float64(j)*1.7),
				})
			}
		}
		levels = append(levels, ramp{start + s.seconds*0.35, p.level})
	}
	return notes, levels, length
}

// partial is one sine wave of a tone: its frequency relative to the tone, its
// strength, and how fast it dies away.
type partial struct{ ratio, gain, decay float64 }

var timbres = [...]struct {
	attack, release float64
	level, room     float64
	partials        []partial
}{
	voiceBass: {1.8, 1.7, 0.058, 0.12, []partial{{1, 1, 0}, {2, 0.22, 0.05}, {3, 0.05, 0.1}}},
	// The close pairs beat against each other slowly, like several players.
	voicePad: {2.6, 3.4, 0.034, 0.55, []partial{
		{0.9985, 0.55, 0}, {1.0015, 0.55, 0}, {2.001, 0.16, 0}, {2.996, 0.07, 0}, {4.003, 0.02, 0},
	}},
	// Upper partials that are not quite whole multiples make a small glass bell.
	voiceBell:  {0.045, 1.6, 0.054, 0.60, []partial{{1, 1, 0.75}, {2.003, 0.20, 1.6}, {3.01, 0.07, 2.8}, {5.4, 0.018, 6}}},
	voiceGlint: {0.030, 0.9, 0.013, 0.80, []partial{{1, 1, 1.9}, {2, 0.12, 3.5}}},
}

// play adds the part of n between two frames to the dry sound and, more or less
// of it, to the sound sent to the room.
func (n note) play(dry, room [][2]float32, from, to int) {
	tm := timbres[n.voice]
	first := int(n.start * sampleRate)
	to = min(to, first+int((n.len+tm.release)*sampleRate))
	freq := 440 * math.Pow(2, float64(n.pitch-69)/12)
	angle := (n.pan + 1) * math.Pi / 4
	left, right := math.Cos(angle), math.Sin(angle)
	gain := n.gain * tm.level
	for i := max(from, first); i < to; i++ {
		t := float64(i-first) / sampleRate
		env := ease(t/tm.attack) * (1 - ease((t-n.len)/tm.release))
		if n.voice == voicePad {
			env *= 1 + 0.18*math.Sin(tau*0.11*t+float64(n.pitch))
		}
		v := 0.0
		for _, p := range tm.partials {
			a := p.gain
			if p.decay > 0 {
				a *= math.Exp(-p.decay * t)
			}
			v += a * math.Sin(tau*freq*p.ratio*t)
		}
		v *= env * gain
		l, r := float32(v*left), float32(v*right)
		dry[i][0] += l
		dry[i][1] += r
		send := float32(tm.room)
		room[i][0] += l * send
		room[i][1] += r * send
	}
}

// reverb adds the echo of a large room to out. Eight delay lines feed each
// other through a reflection matrix, and each pass loses some high frequencies.
func reverb(room, out [][2]float32) {
	lengths := [8]int{1553, 1877, 2203, 2539, 2903, 3271, 3643, 4057}
	const (
		seconds = 4.5  // Time for the echo to fall by 60 dB.
		dark    = 0.42 // Share of the previous sample in the damping filter.
		wet     = 0.42
	)
	var lines [8][]float32
	var back, damp [8]float32
	for i, n := range lengths {
		lines[i] = make([]float32, n)
		back[i] = float32(math.Pow(10, -3*float64(n)/(seconds*sampleRate)))
	}
	for t := range out {
		var got [8]float32
		var sum float32
		for i := range lines {
			v := lines[i][t%lengths[i]]
			damp[i] += (v - damp[i]) * (1 - dark)
			got[i] = damp[i] * back[i]
			sum += got[i]
		}
		var wide [2]float32
		for i := range lines {
			lines[i][t%lengths[i]] = got[i] - sum/4 + room[t][i%2]
			wide[i%2] += got[i]
		}
		out[t][0] += wet * wide[0]
		out[t][1] += wet * wide[1]
	}
}

// compose synthesizes the music for the scenes. Its length is theirs.
func compose(list []scene) [][2]float32 {
	notes, levels, length := score(list)
	frames := int(length * sampleRate)
	out, room := make([][2]float32, frames), make([][2]float32, frames)
	// Every goroutine writes its own second of the piece, so they share the buffers.
	var next atomic.Int64
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for from := int(next.Add(sampleRate)) - sampleRate; from < frames; from = int(next.Add(sampleRate)) - sampleRate {
				for _, n := range notes {
					n.play(out, room, from, min(from+sampleRate, frames))
				}
			}
		})
	}
	wg.Wait()
	reverb(room, out)
	for i := range out {
		t := float64(i) / sampleRate
		g := float32(loudness(levels, t) * ease(t/1.5) * ease((length-t)/2.5))
		out[i][0] *= g
		out[i][1] *= g
	}
	return out
}

// loudness follows the levels smoothly from one to the next.
func loudness(levels []ramp, t float64) float64 {
	for i, l := range levels {
		if t < l.at {
			if i == 0 {
				return l.level
			}
			before := levels[i-1]
			return before.level + (l.level-before.level)*ease((t-before.at)/(l.at-before.at))
		}
	}
	return levels[len(levels)-1].level
}
